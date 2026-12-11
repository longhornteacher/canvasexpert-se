package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/localui"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

func runRemote(ctx context.Context, root, cmd string, args []string, out, progress io.Writer) int {
	arities := map[string][2]int{"courses": {0, 2}, "modules": {1, 1}, "external-resources": {1, 5}, "inbox-list": {0, 6}, "inbox-read": {1, 2}, "inbox-reply": {4, 4}, "inbox-send": {4, 200}, "inbox-set-state": {3, 200}, "groups": {1, 6}, "pull-group-set": {2, 2}, "pull-group-memberships": {2, 2}, "push": {1, 1}, "pull-page": {2, 4}, "pull-quiz": {2, 2}, "rubrics": {1, 2}, "pull-rubric": {2, 2}, "page-history": {2, 6}, "pull-discussion": {2, 4}, "upload-file": {3, 12}, "pull-item": {2, 2}, "pull-assignment-dates": {2, 2}, "prepare-audience": {2, 3}, "pull-work": {0, 6}, "prepare-late-timing": {1, 1}, "late-sweep": {1, 3}, "personal-dates": {1, 3}, "retake": {3, 200}, "carry-grades": {3, 200}, "clear-work": {2, 6}, "fudge-points": {3, 200}, "set-grade": {3, 200}, "set-late": {3, 200}, "item-score": {3, 200}, "parent-report": {1, 200}, "work-habits": {1, 200}, "stad": {2, 8}, "copy-module": {3, 200}, "copy-assignment": {3, 8}, "family-contact-prepare": {1, 1}, "parent-review": {1, 1}, "student-report": {1, 1}, "post": {1, 1}, "push-quiz": {2, 3}, "api": {1, 1}, "quiz-points": {2, 200}, "tags": {1, 1}, "quiz-accommodations": {3, 4}, "set-tags": {1, 2}, "assign-to": {1, 2}, "assign-modules": {1, 24}, "audience-report": {1, 3}, "set-file-access": {2, 4}, "replace-text": {5, 200}}
	n := arities[cmd]
	if len(args) < n[0] || len(args) > n[1] {
		return fail(inputError(fmt.Errorf("wrong arguments for %s; run cse help", cmd)), progress)
	}
	var file string
	var accommodationRequest workflow.QuizAccommodationRequest
	var accommodationQuizID int64
	if cmd == "quiz-accommodations" {
		var e error
		accommodationQuizID, e = strconv.ParseInt(args[1], 10, 64)
		if e != nil || accommodationQuizID <= 0 {
			return fail(inputError(fmt.Errorf("quiz ID must be a positive assignment ID")), progress)
		}
		if len(args) == 4 && args[3] != "--preview" {
			return fail(inputError(fmt.Errorf("expected optional --preview")), progress)
		}
		if args[2] == "--from-saved" {
			accommodationRequest.FromSaved = true
		} else {
			p, e := documentPath(root, args[2])
			if e != nil {
				return fail(inputError(e), progress)
			}
			f, e := os.Open(p)
			if e != nil {
				return fail(inputError(e), progress)
			}
			accommodationRequest, e = workflow.DecodeQuizAccommodations(f)
			_ = f.Close()
			if e != nil {
				return fail(inputError(e), progress)
			}
		}
	}
	var uploadOptions workflow.CourseUploadOptions
	var uploadSource string
	var assignmentCopyOptions workflow.AssignmentCopyOptions
	if cmd == "copy-assignment" {
		var e error
		assignmentCopyOptions, e = parseAssignmentCopyOptions(args[3:])
		if e != nil {
			return fail(inputError(e), progress)
		}
	}
	if cmd == "upload-file" {
		var e error
		uploadSource, uploadOptions, e = parseCourseUpload(root, args)
		if e != nil {
			return fail(inputError(e), progress)
		}
	}
	if cmd == "assign-to" || cmd == "set-tags" {
		p, e := documentPath(root, args[0])
		if e == nil {
			e = validateDocument(p, root)
		}
		if e != nil {
			return fail(inputError(e), progress)
		}
		file = p
	}
	if cmd == "push-quiz" {
		if len(args) == 3 && args[2] != "--skip-accommodations" {
			return fail(inputError(fmt.Errorf("expected optional --skip-accommodations")), progress)
		}
		p, e := documentPath(root, args[1])
		if e != nil {
			return fail(inputError(e), progress)
		}
		if _, e = workflow.ReadQuizForge(p); e != nil {
			return fail(inputError(e), progress)
		}
		file = p
	}
	if cmd == "parent-review" || cmd == "family-contact-prepare" || cmd == "student-report" {
		p, e := documentPath(root, args[0])
		if e != nil {
			return fail(inputError(e), progress)
		}
		file = p
	}
	if cmd == "push" || cmd == "post" {
		p, e := documentPath(root, args[0])
		if e != nil {
			return fail(inputError(e), progress)
		}
		file = p
		if e = validateDocument(file, root); e != nil {
			return fail(inputError(e), progress)
		}
		b, e := os.ReadFile(file)
		if e != nil {
			return fail(inputError(e), progress)
		}
		kind := documentKind(b)
		if cmd == "push" && kind != "new-quiz-edit" && kind != "assignment" && kind != "assignment-dates" && kind != "page" && kind != "discussion" && kind != "discussion-reply" && kind != "module" && kind != "group-set" && kind != "group-memberships" && kind != "assign-to" {
			return fail(inputError(fmt.Errorf("push supports new-quiz-edit, assignment, assignment-dates, assign-to, page, discussion/reply, module, group-set, or group-memberships documents")), progress)
		}
		if cmd == "post" && kind != "results" && kind != "group-results" {
			return fail(inputError(fmt.Errorf("post requires a results or group-results document")), progress)
		}
	}
	var config domain.CourseConfig
	if _, e := workspace.ReadTeacherDocument(root, "context/courses.md", &config); e != nil {
		return fail(inputError(e), progress)
	}
	team, e := workspace.ReadTeam(root)
	if e == nil {
		e = workspace.CheckOwners(config, team)
	}
	if e != nil {
		return fail(inputError(e), progress)
	}
	if cmd == "prepare-late-timing" {
		prepared, e := (&workflow.Service{Root: root, Config: config}).PrepareLateTiming(args[0])
		if e != nil {
			return fail(inputError(e), progress)
		}
		encoded, e := json.MarshalIndent(prepared, "", "  ")
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(encoded))
		return 0
	}
	credential, e := platform.LoadCredential()
	if e != nil {
		return fail(e, progress)
	}
	c, e := canvas.New(credential.Origin, credential.Token)
	credential.Token = ""
	if e != nil {
		return fail(e, progress)
	}
	configuredOrigin, originErr := canvas.New(config.Instance, "validate-origin-only")
	if originErr != nil || configuredOrigin.Origin() != c.Origin() {
		return fail(inputError(errors.New(workspace.OriginMismatchMessage(config.Instance, c.Origin()))), progress)
	}
	status := statusWriter(progress)
	service := &workflow.Service{Root: root, Client: c, Config: config, Team: team, Keys: workflow.PlatformKeys(), InstallRoot: root, Status: status}
	start := time.Now()
	defer func() {
		fmt.Fprintf(status, "%s: %s, %d HTTP requests\n", cmd, time.Since(start).Round(time.Millisecond), c.Requests()+service.RoutedRequests())
	}()
	fmt.Fprintf(status, "%s…\n", cmd)
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	switch cmd {
	case "inbox-list":
		options, e := parseInboxListOptions(args)
		if e != nil {
			return fail(inputError(e), progress)
		}
		list, e := service.InboxList(ctx, options)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, e := json.MarshalIndent(list, "", "  ")
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(b))
	case "inbox-read":
		markRead := len(args) == 2 && args[1] == "--mark-read"
		if len(args) == 2 && !markRead {
			return fail(inputError(fmt.Errorf("expected optional --mark-read")), progress)
		}
		thread, e := service.InboxRead(ctx, args[0], markRead)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, e := json.MarshalIndent(thread, "", "  ")
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(b))
	case "inbox-reply":
		if args[2] != "--after-message" {
			return fail(inputError(fmt.Errorf("use inbox-reply CONVERSATION BODY --after-message MESSAGE_REF")), progress)
		}
		result, e := service.InboxReply(ctx, args[0], args[1], args[3])
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, e := json.Marshal(result)
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(b))
	case "inbox-send":
		result, e := service.InboxSend(ctx, workflow.InboxSendOptions{Course: args[0], Subject: args[1], Body: args[2], Students: args[3:]})
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, e := json.Marshal(result)
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(b))
	case "inbox-set-state":
		refs, state, e := parseInboxSetState(args)
		if e != nil {
			return fail(inputError(e), progress)
		}
		results := service.InboxSetState(ctx, refs, state)
		b, e := json.MarshalIndent(results, "", "  ")
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(b))
	case "tags":
		catalog, e := service.ReadTags(ctx, args[0])
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(catalog, "", "  ")
		fmt.Fprintln(out, string(b))
	case "assign-to":
		preview := false
		if len(args) == 2 {
			if args[1] != "--preview" {
				return fail(inputError(fmt.Errorf("expected optional --preview")), progress)
			}
			preview = true
		}
		var report workflow.AssignToReport
		var e error
		if preview {
			report, e = service.PreviewAssignTo(ctx, file)
		} else {
			report, e = service.PushAssignTo(ctx, file)
		}
		return finishAssignTo(report, e, out, progress)
	case "assign-modules":
		opts, e := parseAssignModules(args[1:])
		if e != nil {
			return fail(inputError(e), progress)
		}
		report, e := service.AssignModulesByTag(ctx, args[0], opts)
		return finishAssignTo(report, e, out, progress)
	case "audience-report":
		module := ""
		if len(args) > 1 {
			if len(args) != 3 || args[1] != "--module" {
				return fail(inputError(fmt.Errorf("usage: audience-report COURSE [--module TITLE|ID]")), progress)
			}
			module = args[2]
		}
		report, e := service.ReportAudience(ctx, args[0], module)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Fprintln(out, string(b))
	case "set-file-access":
		id, access, e := parseSetFileAccess(args[1:])
		if e != nil {
			return fail(inputError(e), progress)
		}
		report, e := service.SetFileAccess(ctx, args[0], id, access)
		if report.File.ID > 0 {
			f := report.File
			fmt.Fprintf(out, "Canvas file %d: %s\nActual locked: %s, hidden: %s, visibility: %s\n", f.ID, f.DisplayName, optionalBool(f.Locked), optionalBool(f.Hidden), knownText(f.VisibilityLevel))
		}
		if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			if report.Status == "held" {
				fmt.Fprintln(progress, e)
				return 3
			}
			return fail(workflowError(e), progress)
		}
	case "prepare-audience":
		if len(args) == 3 && args[2] != "--refresh" {
			return fail(inputError(fmt.Errorf("expected optional --refresh")), progress)
		}
		p, e := documentPath(root, args[1])
		if e != nil {
			return fail(inputError(e), progress)
		}
		state, e := service.PrepareAudience(ctx, args[0], p, len(args) == 3)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(state, "", "  ")
		fmt.Fprintln(out, string(b))
	case "groups":
		setID, memberID, groupID, allGroups, err := parseGroupsArgs(args[1:])
		if err != nil {
			return fail(inputError(err), progress)
		}
		if setID == 0 && memberID == 0 && groupID == 0 && !allGroups {
			sets, e := service.ListGroupSets(ctx, args[0])
			if e != nil {
				return fail(workflowError(e), progress)
			}
			b, _ := json.MarshalIndent(sets, "", "  ")
			fmt.Fprintln(out, string(b))
			return 0
		}
		if memberID > 0 {
			groupID = memberID
		}
		if setID > 0 && memberID == 0 && groupID == 0 {
			roster, e := service.ReadGroupRoster(ctx, args[0], setID)
			if e != nil {
				return fail(workflowError(e), progress)
			}
			b, _ := json.MarshalIndent(roster, "", "  ")
			fmt.Fprintln(out, string(b))
			return 0
		}
		groups, e := service.ListGroups(ctx, args[0], setID, groupID, memberID > 0)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(groups, "", "  ")
		fmt.Fprintln(out, string(b))
		return 0
	case "pull-group-set":
		id, e := strconv.ParseInt(args[1], 10, 64)
		if e != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("group-set ID must be a positive integer")), progress)
		}
		p, e := service.PullGroupSet(ctx, args[0], id)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, p)
	case "pull-group-memberships":
		id, e := strconv.ParseInt(args[1], 10, 64)
		if e != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("group-set ID must be a positive integer")), progress)
		}
		p, e := service.PullGroupMemberships(ctx, args[0], id)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, p)
	case "upload-file":
		report, e := service.UploadCourseFile(ctx, args[0], uploadSource, uploadOptions)
		fmt.Fprintf(out, "%s: %s\n", report.Status, report.Path)
		if report.Receipt.File.ID > 0 {
			fmt.Fprintf(out, "Canvas file %d: %s (%d bytes, %s)\n%s\n", report.Receipt.File.ID, report.Receipt.File.DisplayName, report.Receipt.File.Size, report.Receipt.File.ContentType, report.Receipt.URL)
			f := report.Receipt.File
			fmt.Fprintf(out, "Access requested: %s; actual locked: %s, hidden: %s, visibility: %s, upload status: %s, lock at: %s, unlock at: %s\n", report.Receipt.Access, optionalBool(f.Locked), optionalBool(f.Hidden), knownText(f.VisibilityLevel), knownText(f.UploadStatus), knownText(f.LockAt), knownText(f.UnlockAt))
		}
		if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			if report.Status == "held" {
				fmt.Fprintln(progress, e)
				return 3
			}
			return fail(workflowError(e), progress)
		}
		if report.Status != "completed" {
			return 3
		}
	case "quiz-accommodations":
		report, e := service.SetQuizAccommodations(ctx, args[0], accommodationQuizID, accommodationRequest, len(args) == 4)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if e = json.NewEncoder(out).Encode(report); e != nil {
			return fail(e, progress)
		}
		if report.Status != "completed" && report.Status != "preview" {
			return 3
		}
		return 0
	case "set-tags":
		preview := len(args) == 2 && args[1] == "--preview"
		if len(args) == 2 && !preview {
			return fail(inputError(fmt.Errorf("set-tags accepts only --preview")), progress)
		}
		r, e := service.SetTags(ctx, file, preview)
		fmt.Fprintf(out, "%s: differentiation tag set %d\n%s\n", r.Status, r.SetID, r.Path)
		if r.Message != "" {
			fmt.Fprintln(out, r.Message)
		}
		if r.Structure.Status != "" {
			fmt.Fprintf(out, "structure: %s %s\n", r.Structure.Status, r.Structure.Message)
		}
		for _, row := range r.Rows {
			fmt.Fprintf(out, "%s (tag %d): %d -> %d; %s %s\n", row.Name, row.TagID, row.Current, row.Desired, row.Status, row.Message)
			if len(row.Added) > 0 {
				fmt.Fprintln(out, "  add:", strings.Join(row.Added, ", "))
			}
			if len(row.Removed) > 0 {
				fmt.Fprintln(out, "  remove:", strings.Join(row.Removed, ", "))
			}
			if len(row.Usage) > 0 {
				fmt.Fprintln(out, "  used by:", strings.Join(row.Usage, "; "))
			}
		}
		for _, member := range r.Members {
			label := member.Alias
			if label == "" {
				label = member.StudentRef
			}
			fmt.Fprintf(out, "%s tag %d %s: %s %s\n", label, member.TagID, member.Operation, member.Outcome.Status, member.Outcome.Message)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if r.Status != "completed" && r.Status != "preview" {
			return 3
		}
	case "pull-quiz":
		id, e := strconv.ParseInt(args[1], 10, 64)
		if e != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("assignment ID must be a positive integer")), progress)
		}
		p, e := service.PullQuiz(ctx, args[0], id)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, p)
	case "rubrics":
		includeAccount := len(args) == 2 && args[1] == "--include-account"
		if len(args) == 2 && !includeAccount {
			return fail(inputError(fmt.Errorf("rubrics accepts only --include-account")), progress)
		}
		r, e := service.ListRubrics(ctx, args[0], includeAccount)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		for _, rubric := range r.Rubrics {
			count := "unknown"
			if rubric.CriteriaCount != nil {
				count = strconv.Itoa(*rubric.CriteriaCount)
			}
			fmt.Fprintf(out, "%s rubric %d: %s; %s points; %s criteria\n", rubric.Context, rubric.ID, rubric.Title, rubric.Points, count)
		}
		if len(r.Rubrics) == 0 {
			fmt.Fprintln(out, "No rubrics returned.")
		}
		for _, limitation := range r.Limitations {
			fmt.Fprintln(out, limitation)
		}
	case "pull-rubric":
		id, e := strconv.ParseInt(args[1], 10, 64)
		if e != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("rubric ID must be a positive integer")), progress)
		}
		r, e := service.PullRubric(ctx, args[0], id)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, r.Path)
		if r.UsedCourses != nil && r.UsedAssignments != nil {
			fmt.Fprintf(out, "Used in %d courses and %d assignments.\n", *r.UsedCourses, *r.UsedAssignments)
		}
		for _, limitation := range r.Limitations {
			fmt.Fprintln(out, limitation)
		}
	case "replace-text":
		req, err := parseReplaceText(args)
		if err != nil {
			return fail(inputError(err), progress)
		}
		report, e := service.ReplaceBody(ctx, req)
		if report.Path != "" {
			fmt.Fprintf(out, "%s: %s %s %s\n", report.Status, req.Target, req.Query, report.Path)
			fmt.Fprintf(out, "baseline read: updated_at %s, body_sha256 %s\n", knownText(report.UpdatedAt), report.BodySHA256)
		}
		for i, n := range report.Counts {
			fmt.Fprintf(out, "replacement %d: %d match(es)\n", i+1, n)
		}
		if report.Page != nil && report.Page.URL != "" {
			fmt.Fprintln(out, report.Page.URL)
		}
		if report.Assignment != nil && report.Assignment.URL != "" {
			fmt.Fprintln(out, report.Assignment.URL)
		}
		if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if report.Status != "completed" && report.Status != "succeeded" && report.Status != "prepared" {
			return 3
		}
	case "pull-page":
		groupID, err := parseOptionalPageGroup(args[2:])
		if err != nil {
			return fail(inputError(err), progress)
		}
		p, e := service.PullPageScoped(ctx, args[0], args[1], groupID)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, p)
	case "pull-discussion":
		groupID, err := parseOptionalPageGroup(args[2:])
		if err != nil {
			return fail(inputError(err), progress)
		}
		topicID, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || topicID <= 0 {
			return fail(inputError(fmt.Errorf("topic ID must be a positive integer")), progress)
		}
		p, e := service.PullDiscussion(ctx, args[0], topicID, groupID)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, p)
	case "page-history":
		pageID, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || pageID <= 0 {
			return fail(inputError(fmt.Errorf("page ID must be a positive integer")), progress)
		}
		groupID, revisionID, err := parsePageHistoryFlags(args[2:])
		if err != nil {
			return fail(inputError(err), progress)
		}
		revisions, e := service.PageHistory(ctx, args[0], pageID, groupID, revisionID)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(revisions, "", "  ")
		fmt.Fprintln(out, string(b))
	case "quiz-points":
		changes := map[int]domain.Decimal{}
		for _, arg := range args[2:] {
			pos, pts, ok := strings.Cut(arg, "=")
			n, e := strconv.Atoi(pos)
			d, de := domain.ParseDecimal(pts)
			if !ok || e != nil || n <= 0 || de != nil {
				return fail(inputError(fmt.Errorf("quiz-points changes look like 2=50 (question position = points), got %q", arg)), progress)
			}
			changes[n] = d
		}
		report, e := service.QuizPoints(ctx, args[0], args[1], changes)
		if report.AssignmentID > 0 {
			fmt.Fprintf(out, "%s: New Quiz %d %s\n%s\n", report.Status, report.AssignmentID, report.Title, report.URL)
			fmt.Fprintln(table, "Position\tType\tPoints\tWas\tQuestion")
			for _, it := range report.Items {
				fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\n", it.Position, it.Type, it.Points, it.Was, it.Stem)
			}
			_ = table.Flush()
			fmt.Fprintf(out, "Items total %s; quiz worth %s; assignment worth %s; %d changed\n", report.ItemTotal, report.QuizPoints, report.AssignmentPoints, report.Changed)
		}
		if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if report.Status == "held" || report.Status == "partial" {
			return 3
		}
	case "api":
		var hide *identityRedactor
		if config.Aliases {
			hide = newIdentityRedactor(root, c.Origin())
		}
		return fail(apiGet(ctx, c, args[0], out, hide), progress)
	case "courses":
		client := c
		if len(args) > 0 {
			if len(args) != 2 || args[0] != "--as" {
				return fail(inputError(fmt.Errorf("usage: cse courses [--as TEAMMATE]")), progress)
			}
			mate, ok := team.Find(args[1])
			if !ok {
				return fail(inputError(fmt.Errorf("%q isn't on the Team page", args[1])), progress)
			}
			var e error
			if client, e = service.TeammateClient(mate); e != nil {
				return fail(inputError(e), progress)
			}
		}
		list, e := workflow.Courses(ctx, client)
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(table, "ID\tCourse\tCode\tState")
		for _, item := range list {
			fmt.Fprintf(table, "%d\t%s\t%s\t%s\n", item.ID, compact(item.Name), compact(item.Code), compact(item.State))
		}
		_ = table.Flush()
	case "modules":
		course, e := service.Course(args[0])
		if e != nil {
			return fail(inputError(e), progress)
		}
		scoped, e := service.ForCourse(ctx, course)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		list, e := workflow.Modules(ctx, scoped.Client, course.ID)
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(table, "ID\tPosition\tModule")
		for _, item := range list {
			fmt.Fprintf(table, "%d\t%d\t%s\n", item.ID, item.Position, compact(item.Name))
		}
		_ = table.Flush()
	case "external-resources":
		groupID, resourceType, e := parseExternalResourceFlags(args[1:])
		if e != nil {
			return fail(inputError(e), progress)
		}
		report, e := service.ListExternalResources(ctx, args[0], groupID, resourceType)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Fprintln(out, string(b))
	case "pull-item":
		p, e := service.PullItem(ctx, args[0], args[1])
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, p)
	case "pull-assignment-dates":
		id, parseErr := strconv.ParseInt(args[1], 10, 64)
		if parseErr != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("assignment ID must be positive")), progress)
		}
		report, e := service.PullAssignmentDates(ctx, args[0], id)
		fmt.Fprintf(out, "%s: %d override rows, %s\n", report.Status, len(report.Rows), report.Path)
		if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if report.Status != "completed" {
			return 3
		}
	case "push":
		b, _ := os.ReadFile(file)
		if kind := documentKind(b); kind == "new-quiz-edit" {
			report, e := service.PushQuizEdit(ctx, file)
			fmt.Fprintf(out, "%s: New Quiz %d, course %d, %s\n%s\n", report.Status, report.AssignmentID, report.CourseID, report.Instance, report.Path)
			for _, action := range report.Actions {
				label := "quiz fields"
				if action.ItemID != "" {
					label = fmt.Sprintf("item %s (position %d)", action.ItemID, action.Position)
				}
				fmt.Fprintf(out, "%s: %s %s\n", label, action.Outcome.Status, action.Outcome.Message)
			}
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind == "assign-to" {
			report, e := service.PushAssignTo(ctx, file)
			return finishAssignTo(report, e, out, progress)
		} else if kind == "assignment-dates" {
			report, e := service.PushAssignmentDates(ctx, file)
			fmt.Fprintf(out, "%s: %d override rows, %s\n", report.Status, len(report.Rows), report.Path)
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			for _, row := range report.Rows {
				fmt.Fprintf(out, "%s: %s override %d %s\n", row.Key, row.Outcome.Status, row.OverrideID, row.Outcome.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind == "group-set" {
			report, e := service.PushGroupSet(ctx, file)
			fmt.Fprintf(out, "%s: group set %d, %s\n", report.Status, report.GroupCategoryID, report.Path)
			for _, g := range report.Groups {
				fmt.Fprintf(out, "%s: %s group %d %s\n", g.Key, g.Outcome.Status, g.GroupID, g.URL)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind := documentKind(b); kind == "group-memberships" {
			report, e := service.PushGroupMemberships(ctx, file)
			fmt.Fprintf(out, "%s: %s\n", report.Status, report.Message)
			for _, outcome := range report.Outcomes {
				fmt.Fprintf(out, "%s: %s %s\n", outcome.StudentRef, outcome.Outcome.Status, outcome.Outcome.Message)
			}
			if report.Assigned != nil {
				fmt.Fprintf(out, "assigned student refs: %s\n", strings.Join(report.Assigned, ", "))
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind == "page" {
			report, e := service.PushPage(ctx, file)
			fmt.Fprintf(out, "%s: Page %d %s\n", report.Status, report.PageID, report.Path)
			if report.URL != "" {
				fmt.Fprintln(out, report.URL)
			}
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" && report.Status != "succeeded" {
				return 3
			}
			return 0
		} else if kind == "discussion" {
			report, e := service.PushDiscussion(ctx, file)
			fmt.Fprintf(out, "%s: discussion %d %s\n", report.Status, report.TopicID, report.Path)
			if report.URL != "" {
				fmt.Fprintln(out, report.URL)
			}
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind == "discussion-reply" {
			report, e := service.PushDiscussionReply(ctx, file)
			fmt.Fprintf(out, "%s: teacher reply on discussion %d %s\n", report.Status, report.TopicID, report.Path)
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" {
				return 3
			}
			return 0
		} else if kind == "module" {
			report, e := service.PushModule(ctx, file)
			if report.AlreadyCompleted {
				fmt.Fprintf(out, "%s: module %d, previously recorded actions\n%s\n", report.Status, report.ModuleID, file)
			} else {
				fmt.Fprintf(out, "%s: module %d, %d of %d entries, published: %t\n%s\n", report.Status, report.ModuleID, report.ItemsAdded, report.ItemsTotal, report.Published, file)
			}
			for _, item := range report.Items {
				fmt.Fprintf(out, "Entry %d %s %d: item %d, %s %s\n", item.Index+1, item.Type, item.ContentID, item.ModuleItemID, item.Outcome.Status, item.Outcome.Message)
			}
			if report.ChildAccess != "" {
				fmt.Fprintln(out, report.ChildAccess)
			}
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if report.Status != "completed" && report.Status != "succeeded" {
				return 3
			}
			return 0
		}
		report, e := service.Push(ctx, file)
		if report.Status != "" {
			fmt.Fprintf(out, "%s: %s\n", report.Status, report.Path)
			if report.URL != "" {
				fmt.Fprintln(out, report.URL)
			}
			if report.Message != "" {
				fmt.Fprintln(out, report.Message)
			}
			if report.Timetable != "" {
				fmt.Fprintln(out, "Grading timetable:", report.Timetable)
			}
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if report.Status != "completed" && report.Status != "succeeded" {
			return 3
		}
	case "push-quiz":
		report, e := service.PushQuiz(ctx, args[0], file, workflow.QuizPushOptions{SkipAccommodations: len(args) == 3})
		for _, warning := range report.Warnings {
			fmt.Fprintln(progress, "Warning:", warning)
		}
		if report.Path != "" {
			fmt.Fprintln(out, "Results:", report.Path)
		}
		if report.AssignmentID > 0 {
			fmt.Fprintf(out, "%s: New Quiz %d, %d of %d items, published: %t\n%s\n", report.Status, report.AssignmentID, report.ItemsAdded, report.ItemsTotal, report.Published, report.URL)
		}
		if report.Hub != "" {
			fmt.Fprintln(out, report.Hub)
		}
		if report.Accommodations != "" {
			fmt.Fprintln(out, report.Accommodations)
		}
		if report.Message != "" && report.AssignmentID == 0 && report.Status != "" {
			fmt.Fprintf(out, "%s: %s\n", report.Status, report.Message)
		} else if report.Message != "" {
			fmt.Fprintln(out, report.Message)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if report.Status != "completed" {
			return 3
		}
	case "copy-assignment":
		report, e := service.CopyAssignment(ctx, args[0], args[1], args[2], assignmentCopyOptions)
		if encodeErr := json.NewEncoder(out).Encode(report); encodeErr != nil {
			return fail(encodeErr, progress)
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
	case "copy-module":
		outcomes, e := service.CopyModule(ctx, args[0], args[1], args[2:])
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(table, "Course\tTeacher\tStatus\tIssues\tMessage")
		code := 0
		for _, o := range outcomes {
			fmt.Fprintf(table, "%s\t%s\t%s\t%d\t%s\n", compact(o.Course), compact(o.Teacher), o.Status, o.Issues, compact(o.Message))
			if o.Status != "succeeded" {
				code = 3
			}
		}
		_ = table.Flush()
		fmt.Fprintln(out, "Copied as in Collab: due dates and published state are unchanged.")
		var checks []string
		for _, o := range outcomes {
			checks = append(checks, workflow.CopyCheckLines(o)...)
		}
		if len(checks) > 0 {
			fmt.Fprintln(out, "Check after copy")
			for _, l := range checks {
				fmt.Fprintln(out, l)
			}
		}
		if code != 0 {
			return code
		}
	case "stad":
		switch args[0] {
		case "teams":
			rep, e := service.STADTeams(ctx, args[1], time.Now())
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(rep))
			if !rep.OK() {
				return 3
			}
		case "standings":
			week, round := "", ""
			for i := 2; i < len(args); i++ {
				if (args[i] == "--week" || args[i] == "--round") && i+1 < len(args) {
					if args[i] == "--week" {
						week = args[i+1]
					} else {
						round = args[i+1]
					}
					i++
				} else {
					return fail(inputError(fmt.Errorf("stad standings takes COURSE [--week DATE] [--round NAME]")), progress)
				}
			}
			rep, e := service.STADStandings(ctx, args[1], week, round, time.Now())
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(rep))
		case "publish":
			title, bodyFile, published := "", "", false
			for i := 2; i < len(args); i++ {
				switch {
				case args[i] == "--page-title" && i+1 < len(args):
					title = args[i+1]
					i++
				case args[i] == "--body" && i+1 < len(args):
					bodyFile = args[i+1]
					i++
				case args[i] == "--published":
					published = true
				default:
					return fail(inputError(fmt.Errorf("stad publish takes COURSE --page-title TITLE --body FILE [--published]")), progress)
				}
			}
			if bodyFile != "" && !filepath.IsAbs(bodyFile) {
				bodyFile = filepath.Join(service.Root, bodyFile)
			}
			rep, e := service.STADPublish(ctx, args[1], title, bodyFile, published, time.Now())
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(rep))
			if rep.Status == "held" {
				return 3
			}
		case "print-teams":
			round := ""
			if len(args) == 4 && args[2] == "--round" {
				round = args[3]
			} else if len(args) != 2 {
				return fail(inputError(fmt.Errorf("stad print-teams takes COURSE [--round NAME]")), progress)
			}
			doc, label, n, e := service.STADTeamSheet(args[1], round)
			if e != nil {
				return fail(workflowError(e), progress)
			}
			saved, e := localui.SaveTeamSheet(ctx, doc, label)
			note, e := localui.PrintableNote(e)
			if saved != "" {
				fmt.Fprintf(out, "Saved the team list (%d teams, with student names): %s\n", n, saved)
			}
			if note != "" {
				fmt.Fprintln(out, note)
			}
			if e != nil {
				return fail(e, progress)
			}
		case "push-teams":
			rep, e := service.STADPushTeams(ctx, args[1], time.Now())
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(rep))
			if rep.Status != "completed" {
				return 3
			}
		default:
			return fail(inputError(fmt.Errorf("stad needs teams, push-teams, print-teams, standings or publish")), progress)
		}
	case "personal-dates":
		var assignmentID int64
		preview := false
		for _, arg := range args[1:] {
			if arg == "--preview" {
				preview = true
				continue
			}
			id, convErr := strconv.ParseInt(arg, 10, 64)
			if convErr != nil || id <= 0 || assignmentID != 0 {
				return fail(inputError(fmt.Errorf("usage: personal-dates COURSE [ASSIGNMENT_ID] [--preview]")), progress)
			}
			assignmentID = id
		}
		report, e := service.PersonalDates(ctx, args[0], assignmentID, preview, time.Now())
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Held > 0 {
			return 3
		}
	case "retake":
		usage := fmt.Errorf("usage: retake assign COURSE ORIGINAL_ID [--preview] | retake apply COURSE ORIGINAL_ID [--preview] [--genuine REF ...]")
		originalID, convErr := strconv.ParseInt(args[2], 10, 64)
		if convErr != nil || originalID <= 0 || (args[0] != "assign" && args[0] != "apply") {
			return fail(inputError(usage), progress)
		}
		preview, genuine, inGenuine := false, []string{}, false
		for _, arg := range args[3:] {
			switch {
			case arg == "--preview":
				preview, inGenuine = true, false
			case arg == "--genuine" && args[0] == "apply":
				inGenuine = true
			case inGenuine && !strings.HasPrefix(arg, "--"):
				genuine = append(genuine, arg)
			default:
				return fail(inputError(usage), progress)
			}
		}
		held := false
		if args[0] == "assign" {
			report, e := service.RetakeAssign(ctx, args[1], originalID, preview)
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(report))
			for _, row := range report.Rows {
				held = held || row.Status == "held"
			}
		} else {
			report, e := service.RetakeApply(ctx, args[1], originalID, genuine, preview)
			if e != nil {
				return fail(workflowError(e), progress)
			}
			fmt.Fprintln(out, mustJSON(report))
			for _, row := range report.Rows {
				held = held || row.Status == "held"
			}
		}
		if held {
			return 3
		}
	case "carry-grades":
		preview, ids := false, []int64{}
		for _, arg := range args[1:] {
			if arg == "--preview" {
				preview = true
				continue
			}
			id, convErr := strconv.ParseInt(arg, 10, 64)
			if convErr != nil || id <= 0 {
				ids = nil
				break
			}
			ids = append(ids, id)
		}
		if len(ids) < 2 {
			return fail(inputError(fmt.Errorf("usage: carry-grades COURSE TARGET_ID SOURCE_ID [SOURCE_ID ...] [--preview]")), progress)
		}
		report, e := service.CarryGrades(ctx, args[0], ids[0], ids[1:], preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 {
			return 3
		}
	case "clear-work":
		var clearGrades, clearComments, preview bool
		var idText string
		for _, arg := range args[1:] {
			switch arg {
			case "--grades":
				clearGrades = true
			case "--comments":
				clearComments = true
			case "--preview":
				preview = true
			default:
				if idText == "" {
					idText = arg
				} else {
					idText = "invalid" // a second positional argument fails the ID parse below
				}
			}
		}
		id, convErr := strconv.ParseInt(idText, 10, 64)
		if len(args) < 2 || convErr != nil || id <= 0 {
			return fail(inputError(fmt.Errorf("usage: clear-work COURSE ASSIGNMENT_ID [--grades] [--comments] [--preview]")), progress)
		}
		if !clearGrades && !clearComments {
			clearGrades, clearComments = true, true
		}
		report, e := service.ClearWork(ctx, args[0], id, clearGrades, clearComments, preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 {
			return 3
		}
	case "fudge-points":
		id, convErr := strconv.ParseInt(args[1], 10, 64)
		usage := fmt.Errorf("usage: fudge-points COURSE ASSIGNMENT_ID REF=POINTS ... [--preview]; POINTS 0 removes them")
		if convErr != nil || id <= 0 {
			return fail(inputError(usage), progress)
		}
		preview := false
		var targets []workflow.FudgeTarget
		for _, arg := range args[2:] {
			if arg == "--preview" {
				preview = true
				continue
			}
			ref, value, ok := strings.Cut(arg, "=")
			points, e := domain.ParseDecimal(strings.TrimSpace(value))
			if !ok || strings.TrimSpace(ref) == "" || e != nil {
				return fail(inputError(usage), progress)
			}
			targets = append(targets, workflow.FudgeTarget{Student: ref, Points: points})
		}
		report, e := service.SetFudgePoints(ctx, args[0], id, targets, preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 || report.Counts["uncertain"] > 0 {
			return 3
		}
	case "set-grade":
		id, convErr := strconv.ParseInt(args[1], 10, 64)
		usage := fmt.Errorf("usage: set-grade COURSE ASSIGNMENT_ID REF=POINTS ... [--preview]; POINTS is the grade before late deduction")
		if convErr != nil || id <= 0 {
			return fail(inputError(usage), progress)
		}
		preview := false
		var targets []workflow.GradeTarget
		for _, arg := range args[2:] {
			if arg == "--preview" {
				preview = true
				continue
			}
			ref, value, ok := strings.Cut(arg, "=")
			points, e := domain.ParseDecimal(strings.TrimSpace(value))
			if !ok || strings.TrimSpace(ref) == "" || e != nil {
				return fail(inputError(usage), progress)
			}
			targets = append(targets, workflow.GradeTarget{Student: ref, Points: points})
		}
		report, e := service.SetGrade(ctx, args[0], id, targets, preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 || report.Counts["uncertain"] > 0 {
			return 3
		}
	case "set-late":
		id, convErr := strconv.ParseInt(args[1], 10, 64)
		usage := fmt.Errorf("usage: set-late COURSE ASSIGNMENT_ID REF=DAYS ... [--preview]; DAYS is the gradebook's Days Late (0 or none clears it)")
		if convErr != nil || id <= 0 {
			return fail(inputError(usage), progress)
		}
		preview := false
		var targets []workflow.LateTarget
		for _, arg := range args[2:] {
			if arg == "--preview" {
				preview = true
				continue
			}
			ref, value, ok := strings.Cut(arg, "=")
			value = strings.TrimSpace(value)
			if strings.EqualFold(value, "none") {
				value = "0"
			}
			days, e := domain.ParseDecimal(value)
			if !ok || strings.TrimSpace(ref) == "" || e != nil {
				return fail(inputError(usage), progress)
			}
			targets = append(targets, workflow.LateTarget{Student: ref, Days: days})
		}
		report, e := service.SetLate(ctx, args[0], id, targets, preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 || report.Counts["uncertain"] > 0 {
			return 3
		}
	case "item-score":
		id, convErr := strconv.ParseInt(args[1], 10, 64)
		usage := fmt.Errorf("usage: item-score COURSE ASSIGNMENT_ID REF:ITEM_ID=POINTS [--comment TEXT] ... [--preview]")
		if convErr != nil || id <= 0 {
			return fail(inputError(usage), progress)
		}
		preview := false
		var targets []workflow.ItemScoreTarget
		for i := 2; i < len(args); i++ {
			arg := args[i]
			if arg == "--preview" {
				preview = true
				continue
			}
			if arg == "--comment" {
				if i+1 >= len(args) || len(targets) == 0 {
					return fail(inputError(usage), progress)
				}
				i++
				targets[len(targets)-1].Comment = args[i]
				continue
			}
			left, value, ok := strings.Cut(arg, "=")
			ref, item, ok2 := strings.Cut(left, ":")
			points, e := domain.ParseDecimal(strings.TrimSpace(value))
			if !ok || !ok2 || strings.TrimSpace(ref) == "" || strings.TrimSpace(item) == "" || e != nil {
				return fail(inputError(usage), progress)
			}
			targets = append(targets, workflow.ItemScoreTarget{Student: ref, ItemID: item, Points: points})
		}
		report, e := service.SetItemScores(ctx, args[0], id, targets, preview)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
		if report.Counts["held"] > 0 || report.Counts["uncertain"] > 0 {
			return 3
		}
	case "late-sweep":
		period := ""
		if len(args) > 1 {
			if len(args) != 3 || args[1] != "--period" {
				return fail(inputError(fmt.Errorf("usage: late-sweep COURSE [--period NAME]")), progress)
			}
			period = args[2]
		}
		report, e := service.LateSweep(ctx, args[0], period, time.Now())
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, mustJSON(report))
	case "work-habits":
		var from, to time.Time
		var refList []string
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--from", "--to":
				if i+1 >= len(args) {
					return fail(inputError(fmt.Errorf("%s needs a date like 2026-11-02", args[i])), progress)
				}
				d, perr := time.Parse("2006-01-02", args[i+1])
				if perr != nil {
					return fail(inputError(fmt.Errorf("%s needs a date like 2026-11-02", args[i])), progress)
				}
				if args[i] == "--from" {
					from = d
				} else {
					to = d
				}
				i++
			default:
				refList = append(refList, args[i])
			}
		}
		path, packet, e := service.WorkHabits(ctx, args[0], from, to, refList, time.Now())
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, path)
		fmt.Fprintf(out, "%d students, %s to %s\n", len(packet.Students), packet.From, packet.To)
	case "parent-report":
		var options workflow.ParentReportOptions
		var filtered []string
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if arg == "--full-period" {
				continue
			}
			if arg == "--from" || arg == "--through" || arg == "--period" || arg == "--timezone" {
				if i+1 == len(args) || strings.HasPrefix(args[i+1], "--") {
					return fail(inputError(fmt.Errorf("%s requires a value", arg)), progress)
				}
				i++
				var dst *string
				switch arg {
				case "--from":
					dst = &options.From
				case "--through":
					dst = &options.Through
				case "--period":
					dst = &options.Period
				case "--timezone":
					dst = &options.Timezone
				}
				if *dst != "" {
					return fail(inputError(fmt.Errorf("%s specified more than once", arg)), progress)
				}
				*dst = args[i]
			} else if strings.HasPrefix(arg, "--") {
				return fail(inputError(fmt.Errorf("unknown parent-report option %s", arg)), progress)
			} else {
				filtered = append(filtered, arg)
			}
		}
		courseList, refList := splitParentArgs(filtered)
		path, packet, e := service.ParentReportWithOptions(ctx, courseList, refList, time.Now(), options)
		if e != nil {
			return fail(workflowError(e), progress)
		}
		fmt.Fprintln(out, path)
		fmt.Fprintf(out, "%d students\n", len(packet.Students))
	case "pull-work":
		nickname, query := "", ""
		var groupID int64
		groupScoped, session, list := false, false, false
		positionals := []string{}
		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "--session":
				if session {
					return fail(fmt.Errorf("--session may be supplied once"), progress)
				}
				session = true
			case "--list":
				if list {
					return fail(fmt.Errorf("--list may be supplied once"), progress)
				}
				list = true
			case "--group":
				if groupScoped || i+1 >= len(args) {
					return fail(fmt.Errorf("--group requires one positive ID"), progress)
				}
				i++
				parsed, parseErr := strconv.ParseInt(args[i], 10, 64)
				if parseErr != nil || parsed <= 0 {
					return fail(fmt.Errorf("group ID must be a positive integer"), progress)
				}
				groupID, groupScoped = parsed, true
			default:
				if strings.HasPrefix(args[i], "--") {
					return fail(fmt.Errorf("unknown pull-work option %q", args[i]), progress)
				}
				positionals = append(positionals, args[i])
			}
		}
		if len(positionals) > 2 {
			return fail(fmt.Errorf("usage: pull-work [COURSE [ASSIGNMENT]] [--group ID] [--session [--list]]"), progress)
		}
		if len(positionals) > 0 {
			nickname = positionals[0]
		}
		if len(positionals) > 1 {
			query = positionals[1]
		}
		if groupScoped && (nickname == "" || query == "") {
			return fail(fmt.Errorf("--group requires explicit course and assignment"), progress)
		}
		if list && (!session || query != "" || groupScoped) {
			return fail(fmt.Errorf("usage: pull-work [COURSE] --session --list (--list takes no assignment or --group)"), progress)
		}
		var report workflow.PullReport
		var e error
		options := workflow.PullWorkOptions{Session: session, List: list}
		if groupScoped {
			report, e = service.PullWorkGroupWithOptions(ctx, nickname, query, groupID, options)
		} else {
			report, e = service.PullWorkWithOptions(ctx, nickname, query, options)
		}
		if session {
			if report.Partial {
				fmt.Fprintln(out, "Pull outcome: partial; use the available packets and retry only failed or not-reached assignments.")
			}
			printSessionReport(out, report.Assignments, list)
		} else {
			if len(report.Assignments) > 0 {
				fmt.Fprintln(table, "Course\tAssignment\tTitle\tPulled\tLate\tMissing\tExcused\tInactive\tUnsupported\tHandled\tUnavailable files\tDetails")
				for _, summary := range report.Assignments {
					fmt.Fprintf(table, "%s\t%d\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n", compact(summary.Course), summary.AssignmentID, compact(summary.Title), summary.Students, summary.Late, summary.Missing, summary.Excused, summary.Inactive, summary.Unsupported, summary.Handled, summary.UnavailableAttachments, compact(strings.Join([]string{summary.Outcome, summary.SkipReason, summary.FailurePhase, summary.FailureReason}, "; ")))
				}
				_ = table.Flush()
				for _, summary := range report.Assignments {
					for _, line := range summary.BlankWritten {
						fmt.Fprintf(out, "Blank written answers, %s: %s\n", compact(summary.Title), line)
					}
				}
			}
			if report.Partial {
				fmt.Fprintln(out, "Pull outcome: partial; available packets are preserved.")
			}
			printPullRetries(out, report.Assignments, false)
		}
		for _, p := range report.Packets {
			// results files name the packet by its workspace-relative path
			if rel, e := filepath.Rel(root, p); e == nil && !strings.HasPrefix(rel, "..") {
				p = filepath.ToSlash(rel)
			}
			fmt.Fprintln(out, p)
		}
		if list {
			fmt.Fprintln(out, "Listed only; nothing pulled.")
		} else {
			fmt.Fprintf(out, "%d students in %d packets\n", report.Students, len(report.Packets))
		}
		counts := map[string]int{}
		order := []string{}
		for _, m := range report.Skipped {
			if counts[m] == 0 {
				order = append(order, m)
			}
			counts[m]++
		}
		for _, m := range order {
			if counts[m] > 1 {
				fmt.Fprintf(progress, "Skipped: %s (%d rows)\n", m, counts[m])
			} else {
				fmt.Fprintln(progress, "Skipped:", m)
			}
		}
		for _, m := range report.Warnings {
			fmt.Fprintln(progress, "Note:", m)
		}
		fmt.Fprintf(status, "Discovery: %s, %d HTTP requests; fetch/download: %s, %d HTTP requests\n", report.DiscoveryElapsed.Round(time.Millisecond), report.DiscoveryRequests, report.FetchElapsed.Round(time.Millisecond), report.FetchRequests)
		if e != nil {
			var partial *workflow.PullIncompleteError
			if errors.As(e, &partial) {
				return fail(&cliError{3, e}, progress)
			}
			return fail(e, progress)
		}
	case "family-contact-prepare":
		audience, e := service.PrepareFamilyContact(ctx, file)
		if e != nil {
			return fail(inputError(e), progress)
		}
		encoded, e := json.MarshalIndent(audience, "", "  ")
		if e != nil {
			return fail(e, progress)
		}
		fmt.Fprintln(out, string(encoded))
	case "student-report":
		sheets, label, e := service.BuildStudentSheets(file)
		if e != nil {
			return fail(inputError(e), progress)
		}
		saved, e := localui.SaveStudentReports(ctx, sheets, label)
		note, e := localui.PrintableNote(e)
		if saved != "" {
			fmt.Fprintf(out, "Saved %d student reports, one per page: %s\n", len(sheets), saved)
		}
		if note != "" {
			fmt.Fprintln(out, note)
		}
		if e != nil {
			return fail(e, progress)
		}
	case "parent-review":
		sender := workflow.OutlookSender{}
		outcome, e := localui.ReviewWithTest(ctx, workflow.ParentReviewSource(file), func() (workflow.ReviewModel, error) {
			return service.BuildParentReview(file)
		}, func(ctx context.Context, skip map[string]bool) (localui.ReviewPostResult, error) {
			status, summary, e := service.SendParentUpdates(ctx, file, skip, localui.ReviewActionFrom(ctx) == "drafts", sender)
			return localui.ReviewPostResult{Status: status, Summary: summary, Path: filepath.Join(file, "outcomes.json")}, e
		}, func(ctx context.Context) (string, error) {
			return service.SendParentTest(file, sender)
		}, progress, root)
		if e != nil {
			return fail(inputError(e), progress)
		}
		fmt.Fprintf(out, "Review finished. Outcome: %s\n", outcome.Status)
		if outcome.PostSummary != "" {
			fmt.Fprintln(out, "Delivery:", outcome.PostSummary)
		}
		encoded, _ := json.Marshal(struct {
			Status string                   `json:"outcome"`
			Path   string                   `json:"result_path,omitempty"`
			Revise []localui.ReviewRevision `json:"revision_notes,omitempty"`
		}{outcome.Status, outcome.Path, outcome.Revise})
		fmt.Fprintf(out, "Review result: %s\n", encoded)
	case "post":
		if fileKind(file) == "group-results" {
			report, e := service.PostGroupResults(ctx, file)
			partial := false
			fmt.Fprintln(table, "Group\tOperation\tStatus\tRubric\tGrade\tShared comment\tLate\tPrivate comments\tDetails")
			for _, r := range report.Groups {
				private := []string{}
				for ref, o := range r.Private {
					private = append(private, ref+"="+o.Status)
				}
				sort.Strings(private)
				fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.GroupID, r.Operation, r.Status, r.Outcomes.Rubric.Status, r.Outcomes.Grade.Status, r.Outcomes.Comment.Status, r.Outcomes.Late.Status, strings.Join(private, " "), compact(r.Message))
				for _, st := range r.Students {
					fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t\t%s\n", r.GroupID, st.StudentRef, st.Status, st.Outcomes.Rubric.Status, st.Outcomes.Grade.Status, st.Outcomes.Comment.Status, st.Outcomes.Late.Status, compact(st.Message))
				}
				if r.Status != "completed" {
					partial = true
				}
			}
			_ = table.Flush()
			if line := report.OwnerSummary(); line != "" {
				fmt.Fprintln(out, line)
			}
			fmt.Fprintln(out, "Results:", report.Path)
			if report.StoppedBefore > 0 {
				fmt.Fprintf(out, "Stopped: "+workflow.StoppedMessage+"\n", report.StoppedBefore)
				partial = true
			}
			if e != nil {
				return fail(workflowError(e), progress)
			}
			if partial {
				return 3
			}
			return 0
		}
		report, e := service.Post(ctx, file)
		partial := false
		fmt.Fprintln(table, "Student ref\tOperation\tStatus\tRubric\tGrade\tComment\tLate\tDetails")
		for _, r := range report.Students {
			comment := r.Outcomes.Comment.Status
			if r.Operation == "revise-feedback" {
				comment = r.Revision.Status
			}
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.StudentRef, r.Operation, r.Status, r.Outcomes.Rubric.Status, r.Outcomes.Grade.Status, comment, r.Outcomes.Late.Status, compact(r.Message))
			if r.Status != "completed" && r.Status != "succeeded" {
				partial = true
			}
		}
		_ = table.Flush()
		if line := report.OwnerSummary(); line != "" {
			fmt.Fprintln(out, line)
		}
		fmt.Fprintln(out, "Results:", report.Path)
		if report.StoppedBefore > 0 {
			fmt.Fprintf(out, "Stopped: "+workflow.StoppedMessage+"\n", report.StoppedBefore)
			partial = true
		}
		if e != nil {
			return fail(workflowError(e), progress)
		}
		if partial {
			return 3
		}
	}
	return 0
}

func parseGroupsArgs(args []string) (int64, int64, int64, bool, error) {
	var setID, memberID int64
	var groupID int64
	var allGroups bool
	for i := 0; i < len(args); i++ {
		if args[i] == "--groups" {
			allGroups = true
			continue
		}
		if i+1 >= len(args) {
			return 0, 0, 0, false, fmt.Errorf("%s requires an ID", args[i])
		}
		id, e := strconv.ParseInt(args[i+1], 10, 64)
		if e != nil || id <= 0 {
			return 0, 0, 0, false, fmt.Errorf("%s requires a positive integer ID", args[i])
		}
		switch args[i] {
		case "--set":
			if setID != 0 {
				return 0, 0, 0, false, fmt.Errorf("--set may be supplied once")
			}
			setID = id
		case "--members":
			if memberID != 0 {
				return 0, 0, 0, false, fmt.Errorf("--members may be supplied once")
			}
			memberID = id
		case "--group":
			groupID = id
		default:
			return 0, 0, 0, false, fmt.Errorf("unknown groups option %q", args[i])
		}
		i++
	}
	return setID, memberID, groupID, allGroups, nil
}

// parseReplaceText reads COURSE page|assignment TARGET followed by one or more
// --find TEXT --replace TEXT [--all] pairs and optional baseline/push flags.
func parseReplaceText(args []string) (workflow.BodyReplaceRequest, error) {
	req := workflow.BodyReplaceRequest{Course: args[0], Target: args[1], Query: args[2]}
	if req.Target != "page" && req.Target != "assignment" {
		return req, fmt.Errorf("replace-text target must be page or assignment")
	}
	for i := 3; i < len(args); i++ {
		value := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", args[i])
			}
			i++
			return args[i], nil
		}
		switch args[i] {
		case "--find":
			v, e := value()
			if e != nil {
				return req, e
			}
			if i+2 >= len(args) || args[i+1] != "--replace" {
				return req, fmt.Errorf("each --find needs a following --replace (use \"\" to delete)")
			}
			i += 2
			req.Replacements = append(req.Replacements, workflow.BodyReplacement{Find: v, Replace: args[i]})
		case "--all":
			if len(req.Replacements) == 0 {
				return req, fmt.Errorf("--all follows the --find/--replace pair it applies to")
			}
			req.Replacements[len(req.Replacements)-1].All = true
		case "--expect-updated-at":
			v, e := value()
			if e != nil {
				return req, e
			}
			req.ExpectUpdatedAt = v
		case "--expect-sha256":
			v, e := value()
			if e != nil {
				return req, e
			}
			req.ExpectBodySHA256 = v
		case "--push":
			req.Push = true
		default:
			return req, fmt.Errorf("unknown replace-text option %q", args[i])
		}
	}
	if len(req.Replacements) == 0 {
		return req, fmt.Errorf("replace-text requires at least one --find TEXT --replace TEXT pair")
	}
	return req, nil
}

func parseOptionalPageGroup(args []string) (int64, error) {
	if len(args) == 0 {
		return 0, nil
	}
	if len(args) != 2 || args[0] != "--group" {
		return 0, fmt.Errorf("use --group ID")
	}
	id, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("--group requires a positive integer ID")
	}
	return id, nil
}

func parseExternalResourceFlags(args []string) (int64, string, error) {
	groupID, resourceType := int64(0), "all"
	typeSet := false
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return 0, "", fmt.Errorf("%s requires a value", args[i])
		}
		switch args[i] {
		case "--group":
			id, err := strconv.ParseInt(args[i+1], 10, 64)
			if err != nil || id <= 0 || groupID != 0 {
				return 0, "", fmt.Errorf("--group requires one positive integer ID")
			}
			groupID = id
		case "--type":
			if typeSet {
				return 0, "", fmt.Errorf("--type may be supplied once")
			}
			typeSet = true
			resourceType = args[i+1]
		default:
			return 0, "", fmt.Errorf("unknown external-resources option %q", args[i])
		}
	}
	if resourceType != "all" && resourceType != "collaborations" && resourceType != "conferences" {
		return 0, "", fmt.Errorf("--type must be collaborations, conferences, or all")
	}
	return groupID, resourceType, nil
}

func parseInboxListOptions(args []string) (workflow.InboxListOptions, error) {
	var options workflow.InboxListOptions
	seen := map[string]bool{}
	for i := 0; i < len(args); {
		switch args[i] {
		case "--unread":
			if seen[args[i]] {
				return options, fmt.Errorf("--unread may be supplied once")
			}
			options.Unread = true
			seen[args[i]] = true
			i++
		case "--scope", "--course":
			option := args[i]
			if seen[option] || i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return options, fmt.Errorf("%s requires one value and may be supplied once", option)
			}
			seen[option] = true
			if option == "--scope" {
				options.Scope = args[i+1]
			} else {
				options.Course = args[i+1]
			}
			i += 2
		default:
			return options, fmt.Errorf("unknown inbox-list option %q", args[i])
		}
	}
	switch options.Scope {
	case "", "inbox", "archived", "sent":
	default:
		return options, fmt.Errorf("--scope must be inbox, archived, or sent")
	}
	return options, nil
}

func parseInboxSetState(args []string) ([]string, string, error) {
	if len(args) < 3 || args[len(args)-2] != "--state" {
		return nil, "", fmt.Errorf("use inbox-set-state CONVERSATION... --state read|unread|archived|inbox")
	}
	state := args[len(args)-1]
	switch state {
	case "read", "unread", "archived", "inbox":
	default:
		return nil, "", fmt.Errorf("--state must be read, unread, archived, or inbox")
	}
	refs := append([]string(nil), args[:len(args)-2]...)
	for _, ref := range refs {
		if strings.TrimSpace(ref) == "" {
			return nil, "", fmt.Errorf("conversation refs must not be empty")
		}
	}
	return refs, state, nil
}

func parsePageHistoryFlags(args []string) (groupID, revisionID int64, err error) {
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return 0, 0, fmt.Errorf("%s requires a positive integer ID", args[i])
		}
		id, e := strconv.ParseInt(args[i+1], 10, 64)
		if e != nil || id <= 0 {
			return 0, 0, fmt.Errorf("%s requires a positive integer ID", args[i])
		}
		switch args[i] {
		case "--group":
			if groupID != 0 {
				return 0, 0, fmt.Errorf("--group may be supplied once")
			}
			groupID = id
		case "--revision":
			if revisionID != 0 {
				return 0, 0, fmt.Errorf("--revision may be supplied once")
			}
			revisionID = id
		default:
			return 0, 0, fmt.Errorf("unknown page-history option %q", args[i])
		}
	}
	return groupID, revisionID, nil
}

func compact(s string) string { return strings.Join(strings.Fields(s), " ") }
func workflowError(e error) error {
	var ce *canvas.Error
	if errors.As(e, &ce) {
		return e
	}
	if workflow.IsHeld(e) {
		return &cliError{3, e}
	}
	return inputError(e)
}

func documentKind(b []byte) string { k, _ := workspace.DocumentKind(b); return k }

func optionalBool(value *bool) string {
	if value == nil {
		return "unknown"
	}
	return strconv.FormatBool(*value)
}
func knownText(value string) string {
	if value == "" {
		return "not reported"
	}
	return value
}

func parseCourseUpload(root string, args []string) (string, workflow.CourseUploadOptions, error) {
	var opts workflow.CourseUploadOptions
	if len(args) < 3 {
		return "", opts, fmt.Errorf("upload-file requires COURSE FILE --access course|hidden|locked")
	}
	flags := flag.NewFlagSet("upload-file", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.Access, "access", "", "file access: course, hidden (links work), or locked")
	flags.Int64Var(&opts.FolderID, "folder", 0, "existing course folder ID")
	flags.StringVar(&opts.ReceiptPath, "receipt", "", "local receipt path")
	flags.BoolVar(&opts.NewUpload, "new-upload", false, "explicitly upload new bytes without replacing a live file")
	if e := flags.Parse(args[2:]); e != nil {
		return "", opts, e
	}
	if flags.NArg() != 0 || opts.FolderID < 0 || (opts.Access != "course" && opts.Access != "hidden" && opts.Access != "locked") {
		return "", opts, fmt.Errorf("upload-file requires --access course|hidden|locked and an optional positive --folder ID")
	}
	resolve := func(path string) (string, error) {
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		return filepath.Abs(path)
	}
	source, e := resolve(args[1])
	if e != nil {
		return "", opts, e
	}
	if opts.ReceiptPath != "" {
		opts.ReceiptPath, e = resolve(opts.ReceiptPath)
		if e != nil {
			return "", opts, e
		}
	}
	return source, opts, nil
}

// statusWriter returns where routine status lines ("courses…", timings) go.
// When stderr is redirected or captured (an agent shell, a pipe), those lines
// are dropped: Windows PowerShell 5.1 turns any captured native stderr into a
// NativeCommandError even for a successful command. Errors still use progress.
func statusWriter(progress io.Writer) io.Writer {
	if f, ok := progress.(*os.File); ok {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return io.Discard
		}
	}
	return progress
}

// splitParentArgs separates course nicknames from student refs: refs are the
// Engine's s-prefixed identifiers; everything before the first one is a course.
func splitParentArgs(args []string) (courses, refs []string) {
	for i, a := range args {
		if strings.HasPrefix(a, "s-") && i > 0 {
			return args[:i], args[i:]
		}
	}
	return args, nil
}

func fileKind(path string) string { b, _ := os.ReadFile(path); return documentKind(b) }

// finishAssignTo prints one line per target and exits 3 when any is held.
func finishAssignTo(report workflow.AssignToReport, e error, out, progress io.Writer) int {
	if e != nil {
		return fail(workflowError(e), progress)
	}
	fmt.Fprintf(out, "%s: %d target(s)", report.Status, len(report.Results))
	if report.Path != "" {
		fmt.Fprintf(out, ", %s", report.Path)
	}
	fmt.Fprintln(out)
	for _, r := range report.Results {
		fmt.Fprintf(out, "%s %q: %s", r.Kind, r.Target, r.Status)
		if r.Before != "" || r.After != "" {
			fmt.Fprintf(out, " (%s -> %s)", r.Before, r.After)
		}
		if r.Message != "" {
			fmt.Fprintf(out, " %s", r.Message)
		}
		fmt.Fprintln(out)
		for _, n := range r.Notes {
			fmt.Fprintf(out, "  note: %s\n", n)
		}
	}
	if report.Status == "partial" {
		return 3
	}
	return 0
}

type mapFlag map[string]string

func (m mapFlag) String() string { return "" }
func (m mapFlag) Set(v string) error {
	module, tag, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(module) == "" || strings.TrimSpace(tag) == "" {
		return fmt.Errorf("--map looks like \"Module title=Tag\"")
	}
	m[strings.TrimSpace(module)] = strings.TrimSpace(tag)
	return nil
}

func parseAssignModules(args []string) (workflow.AssignModulesOptions, error) {
	opts := workflow.AssignModulesOptions{Map: map[string]string{}}
	flags := flag.NewFlagSet("assign-modules", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.Pattern, "pattern", "", "module title pattern containing {tag}")
	flags.StringVar(&opts.TagSet, "tag-set", "", "restrict tags to this tag set")
	flags.BoolVar(&opts.Preview, "preview", false, "show the changes without writing")
	flags.Var(mapFlag(opts.Map), "map", "module title=tag (repeatable)")
	if e := flags.Parse(args); e != nil {
		return opts, e
	}
	if flags.NArg() != 0 {
		return opts, fmt.Errorf("usage: assign-modules COURSE (--pattern \"Book Club: {tag}\" | --map \"Module=Tag\" ...) [--tag-set NAME] [--preview]")
	}
	return opts, nil
}

func parseSetFileAccess(args []string) (int64, string, error) {
	flags := flag.NewFlagSet("set-file-access", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	access := flags.String("access", "", "course, hidden (links work), or locked")
	if len(args) == 0 {
		return 0, "", fmt.Errorf("usage: set-file-access COURSE FILE_ID --access course|hidden|locked")
	}
	id, e := strconv.ParseInt(args[0], 10, 64)
	if e != nil || id <= 0 {
		return 0, "", fmt.Errorf("file ID must be a positive integer")
	}
	if e := flags.Parse(args[1:]); e != nil {
		return 0, "", e
	}
	if flags.NArg() != 0 || (*access != "course" && *access != "hidden" && *access != "locked") {
		return 0, "", fmt.Errorf("set-file-access requires --access course|hidden|locked")
	}
	return id, *access, nil
}

func mustJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
