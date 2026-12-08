package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"canvasexpertse/internal/platform"
)

func TestValidateLoopbackAddr(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:8787", "[::1]:8787", "localhost:8787"} {
		if err := validateLoopbackAddr(ok); err != nil {
			t.Fatalf("expected %q valid, got %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:8787", "192.168.1.5:8787", "example.com:8787", "notanaddr"} {
		if err := validateLoopbackAddr(bad); err == nil {
			t.Fatalf("expected %q rejected", bad)
		}
	}
}

func TestStreamableHTTPOAuthFlow(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "context"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "context", "courses.md"), []byte("# Courses\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, cleanup := NewServer(ctx, root)
	defer cleanup()

	handler, approvalCode, _, _, err := newHTTPHandler(srv, HTTPOptions{
		ApprovalCode: "TEST-9876",
		Log:          io.Discard,
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if approvalCode != "TEST-9876" {
		t.Fatalf("unexpected approvalCode %q", approvalCode)
	}

	ts := httptest.NewServer(handler)
	defer ts.Close()
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 1. Unauthenticated /mcp returns 401 with resource_metadata derived from tunnel headers.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "spike.trycloudflare.com")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
	wwwAuth := resp.Header.Get("WWW-Authenticate")
	if !strings.Contains(wwwAuth, `resource_metadata="https://spike.trycloudflare.com/.well-known/oauth-protected-resource"`) {
		t.Fatalf("unexpected WWW-Authenticate: %q", wwwAuth)
	}

	// 2. Discovery metadata endpoints.
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/.well-known/oauth-authorization-server", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "spike.trycloudflare.com")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var asMeta map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&asMeta); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if asMeta["issuer"] != "https://spike.trycloudflare.com" {
		t.Fatalf("unexpected issuer: %v", asMeta["issuer"])
	}

	// 3. Dynamic Client Registration (RFC 7591).
	redirectURI := "https://oauth-redirect.googleusercontent.com/r/gemini-test"
	regBody := `{"client_name":"Gemini","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none"}`
	resp, err = client.Post(ts.URL+"/oauth/register", "application/json", strings.NewReader(regBody))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 from register, got %d", resp.StatusCode)
	}
	var regResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&regResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	clientID, _ := regResp["client_id"].(string)
	if clientID == "" {
		t.Fatalf("missing client_id in register response: %v", regResp)
	}

	// 4. Authorize GET + POST with long opaque state and PKCE S256.
	verifier := "a-very-long-pkce-verifier-string-with-sufficient-entropy-1234567890"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	longState := strings.Repeat("S", 512)

	authURL := ts.URL + "/oauth/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {longState},
	}.Encode()
	resp, err = client.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	pageBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 consent page, got %d", resp.StatusCode)
	}
	m := regexp.MustCompile(`name="nonce" value="([^"]+)"`).FindSubmatch(pageBytes)
	if len(m) != 2 {
		t.Fatalf("could not find nonce in consent HTML")
	}
	nonce := string(m[1])

	// Wrong approval code stays on page with 200 (no redirect).
	resp, err = client.PostForm(ts.URL+"/oauth/authorize", url.Values{
		"nonce":         {nonce},
		"approval_code": {"WRONG-CODE"},
		"action":        {"approve"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 retry on bad approval code, got %d", resp.StatusCode)
	}

	// Valid approval code (case/hyphen insensitive) redirects with code and exact long state.
	resp, err = client.PostForm(ts.URL+"/oauth/authorize", url.Values{
		"nonce":         {nonce},
		"approval_code": {"test9876"},
		"action":        {"approve"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 redirect on approval, got %d", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Query().Get("state") != longState {
		t.Fatalf("state was not preserved verbatim")
	}
	authCode := loc.Query().Get("code")
	if authCode == "" {
		t.Fatalf("missing code in redirect")
	}

	// 5. Token exchange with PKCE verification.
	resp, err = client.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"code":          {authCode},
		"code_verifier": {verifier},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200 token response, got %d: %s", resp.StatusCode, string(body))
	}
	var tokResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&tokResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	accessToken, _ := tokResp["access_token"].(string)
	refreshToken, _ := tokResp["refresh_token"].(string)
	if accessToken == "" || refreshToken == "" {
		t.Fatalf("missing tokens: %v", tokResp)
	}

	// 6. Authenticated Streamable HTTP MCP calls (tools/list) with tunneled Host header.
	rpcReq := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(rpcReq))
	req.Host = "spike.trycloudflare.com"
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /mcp tools/list, got %d: %s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), `"list_courses"`) || !strings.Contains(string(body), `"read_workspace_file"`) {
		t.Fatalf("expected CE-SE tools in tools/list response, got: %s", string(body))
	}

	// 7. Refresh token rotation.
	resp, err = client.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from refresh_token, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestTokenPathPersistenceAndReadOnlyAnnotations(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "context"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "context", "courses.md"), []byte("# Courses\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, cleanup := NewServer(ctx, root)
	defer cleanup()

	var saved string
	loadFn := func() (string, error) {
		if saved == "" {
			return "", platform.ErrNoCredential
		}
		return saved, nil
	}
	saveFn := func(tok string) error {
		saved = tok
		return nil
	}

	// First start creates and persists a secret path token.
	h1, _, path1, created1, err := newHTTPHandler(srv, HTTPOptions{
		TokenPath: true,
		LoadToken: loadFn,
		SaveToken: saveFn,
		Log:       io.Discard,
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !created1 || !strings.HasPrefix(path1, "/mcp/") || saved == "" {
		t.Fatalf("expected new saved token path, got path=%q created=%v saved=%q", path1, created1, saved)
	}

	// Second start reuses the exact saved secret path.
	_, _, path2, created2, err := newHTTPHandler(srv, HTTPOptions{
		TokenPath: true,
		LoadToken: loadFn,
		SaveToken: saveFn,
		Log:       io.Discard,
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if created2 || path2 != path1 {
		t.Fatalf("expected reused path %q, got %q (created=%v)", path1, path2, created2)
	}

	// RotateToken replaces the saved secret path.
	_, _, path3, created3, err := newHTTPHandler(srv, HTTPOptions{
		TokenPath:   true,
		RotateToken: true,
		LoadToken:   loadFn,
		SaveToken:   saveFn,
		Log:         io.Discard,
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !created3 || path3 == path1 {
		t.Fatalf("expected rotated path distinct from %q, got %q (created=%v)", path1, path3, created3)
	}

	// Verify /mcp returns 404 while active secret path returns 200 on HEAD and POST tools/list,
	// and read-only tools explicitly advertise destructiveHint=false.
	ts := httptest.NewServer(h1)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on bare /mcp, got %d", resp.StatusCode)
	}

	headResp, err := http.Head(ts.URL + path1)
	if err != nil {
		t.Fatal(err)
	}
	headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on HEAD secret path, got %d", headResp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+path1, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	postResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on POST tools/list, got %d", postResp.StatusCode)
	}
	var listResp struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Annotations struct {
					ReadOnlyHint    bool  `json:"readOnlyHint"`
					DestructiveHint *bool `json:"destructiveHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(postResp.Body).Decode(&listResp); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, tool := range listResp.Result.Tools {
		if tool.Name == "list_courses" || tool.Name == "canvas_get" {
			checked++
			if !tool.Annotations.ReadOnlyHint {
				t.Fatalf("expected %s readOnlyHint=true", tool.Name)
			}
			if tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint {
				t.Fatalf("expected %s destructiveHint=false, got %v", tool.Name, tool.Annotations.DestructiveHint)
			}
		}
	}
	if checked != 2 {
		t.Fatalf("expected to inspect 2 read-only tools, found %d", checked)
	}
}
