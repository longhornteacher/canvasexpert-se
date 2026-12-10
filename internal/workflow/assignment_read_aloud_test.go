package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

const (
	readAloudTestReceipt = "courses/ela7/river.json"
	readAloudDirections  = "<p>Read the passage and answer the questions.</p>\n"
	readAloudPassage     = "\n<p>At dawn, the river was <em>still rising</em>.</p>\n<p>Another paragraph.</p>\n"
	readAloudTestPlayer  = `<p id="read-aloud-label">Listen to this passage</p>` + "\n" + `<audio controls="" aria-label="Listen to this passage" src="/courses/1/files/9/download?download_frd=1"></audio>`
	readAloudTestRewrite = "&amp;verifier=12fa985b-1031-40eb-b4a5-88ffa094dde2"
)

func readAloudTestDoc() domain.AssignmentDocument {
	return domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "TEST", Title: "River", Points: domain.MustDecimal("0"), SubmissionTypes: []string{"none"}, BodyFormat: "html", ReadAloudReceipt: readAloudTestReceipt}
}

func readAloudTestUpload(origin string) CourseUploadReceipt {
	off := false
	return CourseUploadReceipt{Schema: 1, Kind: "course-file", Instance: origin, CourseID: 1, Status: "completed", Access: "course",
		SourcePath: `C:\Teacher\river.MP3`, File: canvas.File{ID: 9, FolderID: 4, ContentType: "audio/mpeg", Locked: &off, Hidden: &off, VisibilityLevel: "inherit", UploadStatus: "success"},
		URL: "https://example.invalid/ignore-me?signature=not-a-player-url"}
}

func writeReadAloudTestReceipt(t *testing.T, root string, receipt CourseUploadReceipt) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(readAloudTestReceipt))
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAssignmentReadAloudReviewAndUncertainCreateReuseVerifiedUpload(t *testing.T) {
	var requests []string
	var live Assignment
	var receipt CourseUploadReceipt
	var draftPath string
	body := readAloudDirections + domain.ReadAloudMarker + readAloudPassage
	wantSent := readAloudDirections + readAloudTestPlayer + readAloudPassage
	s, server := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/courses/1/files/9":
			_ = json.NewEncoder(w).Encode(receipt.File)
		case "GET /api/v1/courses/1/folders/4":
			_ = json.NewEncoder(w).Encode(courseAssetFolder{ID: 4, ContextID: 1, ContextType: "Course"})
		case "POST /api/v1/courses/1/assignments":
			var payload struct {
				Assignment Assignment `json:"assignment"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			live = payload.Assignment
			if live.Description != wantSent || live.Published {
				t.Errorf("wrong unpublished assignment body: %q", live.Description)
			}
			var pending domain.AssignmentDocument
			if original, err := workspace.ReadDocument(draftPath, &pending); err != nil || original != body || pending.Created == nil || pending.Created.Assignment.Status != "pending" || pending.Created.ReadAloudFileID != 9 {
				t.Errorf("assignment intent not durable before POST: %+v %v", pending.Created, err)
			}
			live.ID, live.CourseID = 10, 1
			live.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			live.Description = strings.Replace(wantSent, `download_frd=1"`, `download_frd=1`+readAloudTestRewrite+`"`, 1)
			http.Error(w, "lost response after Canvas accepted create", http.StatusServiceUnavailable)
		case "GET /api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{live})
		case "GET /api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(live)
		case "PUT /api/v1/courses/1/assignments/10":
			live.Published = true
			_ = json.NewEncoder(w).Encode(live)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	receipt = readAloudTestUpload(server.URL)
	writeReadAloudTestReceipt(t, s.Root, receipt)
	doc := readAloudTestDoc()
	doc.Published = true
	draftPath = filepath.Join(s.Root, filepath.FromSlash("courses/ela7/river.md"))
	if err := workspace.WriteDocument(draftPath, doc, body); err != nil {
		t.Fatal(err)
	}
	review, err := BuildReview(s.Root, draftPath)
	if err != nil || len(review.Cards) != 1 || len(requests) > 0 {
		t.Fatalf("offline draft review: %+v, %v, requests %v", review, err, requests)
	}
	preview := review.Cards[0].Frames[0].PrintHTML
	if !strings.Contains(preview, readAloudDirections+"<p>Listen to this passage</p>\n<p>[MP3 player for river.MP3]</p>"+readAloudPassage) {
		t.Fatalf("review did not show the label and asset in place before the passage: %q", preview)
	}
	first, err := s.Push(context.Background(), draftPath)
	if err != nil || first.Status != "uncertain" || len(requests) != 3 {
		t.Fatalf("unclear create outcome: %+v %v, requests %v", first, err, requests)
	}
	changed := receipt
	changed.File.ID = 11
	writeReadAloudTestReceipt(t, s.Root, changed)
	held, err := s.Push(context.Background(), draftPath)
	if err != nil || held.Status != "held" || len(requests) != 3 || !strings.Contains(held.Message, readAloudTestReceipt) {
		t.Fatalf("changed receipt should hold the same attempt: %+v %v, requests %v", held, err, requests)
	}
	writeReadAloudTestReceipt(t, s.Root, receipt)
	second, err := s.Push(context.Background(), draftPath)
	if err != nil || second.Status != "completed" || second.AssignmentID != 10 || !live.Published {
		t.Fatalf("resume did not recover and publish the original assignment: %+v %v, requests %v", second, err, requests)
	}
	if got := strings.Join(requests[3:], "\n"); got != "GET /api/v1/courses/1/files/9\nGET /api/v1/courses/1/folders/4\nGET /api/v1/courses/1/assignments\nGET /api/v1/courses/1/assignments/10\nPUT /api/v1/courses/1/assignments/10" {
		t.Fatalf("resume reuploaded, recreated, or published out of order: %s", got)
	}
	var stored domain.AssignmentDocument
	if original, err := workspace.ReadDocument(second.Path, &stored); err != nil || original != body || stored.Created == nil || stored.Created.IntendedHTML != wantSent {
		t.Fatalf("pushed document lost original passage or intended HTML: %+v %v", stored.Created, err)
	}
	for _, changedDescription := range []string{
		strings.Replace(live.Description, "/files/9/", "/files/11/", 1),
		strings.Replace(live.Description, "At dawn", "At noon", 1),
		strings.Replace(live.Description, readAloudTestRewrite, readAloudTestRewrite+"&amp;other=value", 1),
	} {
		candidate := live
		candidate.Description = changedDescription
		if sameCreateCore(candidate, stored, wantSent) {
			t.Errorf("recovery ignored a real change: %s", changedDescription)
		}
	}
}

func TestAssignmentReadAloudRejectsUnusableReceiptBeforeRelatedWrites(t *testing.T) {
	for _, tc := range []struct {
		name         string
		edit         func(*CourseUploadReceipt)
		locked       bool
		absent       bool
		parentLocked bool
	}{
		{name: "missing receipt"},
		{name: "pending", edit: func(r *CourseUploadReceipt) { r.Status = "pending" }},
		{name: "wrong course", edit: func(r *CourseUploadReceipt) { r.CourseID = 2 }},
		{name: "wrong instance", edit: func(r *CourseUploadReceipt) { r.Instance = "https://other.example.edu" }},
		{name: "original filename", edit: func(r *CourseUploadReceipt) { r.SourcePath = "river.wav" }},
		{name: "Canvas content type", edit: func(r *CourseUploadReceipt) { r.File.ContentType = "audio/wav" }},
		{name: "locked live file", edit: func(r *CourseUploadReceipt) {}, locked: true},
		{name: "missing live file", edit: func(r *CourseUploadReceipt) {}, absent: true},
		{name: "locked ancestor folder", edit: func(r *CourseUploadReceipt) {}, parentLocked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var receipt CourseUploadReceipt
			s, server := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/courses/1/files/9":
					if tc.absent {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					file := receipt.File
					file.Locked = &tc.locked
					_ = json.NewEncoder(w).Encode(file)
				case "GET /api/v1/courses/1/folders/4":
					folder := courseAssetFolder{ID: 4, ContextID: 1, ContextType: "Course"}
					if tc.parentLocked {
						folder.ParentID = 3
					}
					_ = json.NewEncoder(w).Encode(folder)
				case "GET /api/v1/courses/1/folders/3":
					_ = json.NewEncoder(w).Encode(courseAssetFolder{ID: 3, ContextID: 1, ContextType: "Course", Locked: true})
				default:
					t.Errorf("unusable upload should stop before unrelated calls: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			})
			receipt = readAloudTestUpload(server.URL)
			if tc.edit != nil {
				tc.edit(&receipt)
				writeReadAloudTestReceipt(t, s.Root, receipt)
			}
			doc := readAloudTestDoc()
			doc.Tiers = []domain.Tier{{Label: "Support", Tag: "Support", Supports: "Think about the setting."}}
			body := readAloudDirections + domain.ReadAloudMarker + readAloudPassage + `<a href="{{tier:Support}}">Support</a>`
			path := filepath.Join(s.Root, "river.md")
			if err := workspace.WriteDocument(path, doc, body); err != nil {
				t.Fatal(err)
			}
			if got, err := s.Push(context.Background(), path); err == nil || !strings.Contains(err.Error(), readAloudTestReceipt) || got.AssignmentID != 0 {
				t.Fatalf("unusable upload was not rejected with a receipt error: %+v %v", got, err)
			}
		})
	}
}

func TestAssignmentWithoutReadAloudUsesOrdinaryHTMLPath(t *testing.T) {
	body := readAloudDirections + readAloudPassage
	var live Assignment
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/courses/1/assignments":
			var payload struct {
				Assignment Assignment `json:"assignment"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			live = payload.Assignment
			live.ID, live.CourseID = 10, 1
			if live.Description != body {
				t.Errorf("ordinary HTML description changed: %q", live.Description)
			}
			_ = json.NewEncoder(w).Encode(live)
		case "GET /api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(live)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	doc := readAloudTestDoc()
	doc.ReadAloudReceipt = ""
	path := filepath.Join(s.Root, "river.md")
	if err := workspace.WriteDocument(path, doc, body); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Push(context.Background(), path); err != nil || got.Status != "completed" || got.Resources.ReadAloudFileID != 0 {
		t.Fatalf("ordinary assignment did not complete: %+v %v", got, err)
	}
}
