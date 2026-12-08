package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"canvasexpertse/internal/platform"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPOptions configures the loopback Streamable HTTP MCP server.
type HTTPOptions struct {
	ListenAddr   string // default "127.0.0.1:8787"; must be loopback
	PublicURL    string // optional explicit https:// origin; derived from request headers when empty
	ClientID     string // optional pre-registered static OAuth client ID
	ClientSecret string // optional pre-registered static OAuth client secret
	ApprovalCode string // optional; generated randomly when empty
	TokenPath    bool   // when true, mount MCP at /mcp/<saved-secret> without OAuth redirect
	RotateToken  bool   // with TokenPath, generate and persist a fresh secret path token
	ShowURL      bool   // with TokenPath, print the secret path on startup even when reusing a saved token
	LoadToken    func() (string, error)
	SaveToken    func(string) error
	Log          io.Writer
}

type oauthClient struct {
	ID           string
	Secret       string
	Name         string
	RedirectURIs []string
	AuthMethod   string
	Static       bool
}

type authCodeRecord struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	ExpiresAt     time.Time
}

type tokenRecord struct {
	ClientID  string
	Scope     string
	ExpiresAt time.Time
}

type pendingConsent struct {
	ClientID      string
	ClientName    string
	RedirectURI   string
	State         string
	CodeChallenge string
	Scope         string
	ExpiresAt     time.Time
}

type oauthStore struct {
	mu           sync.Mutex
	approvalCode string
	clients      map[string]*oauthClient
	consents     map[string]*pendingConsent
	codes        map[string]*authCodeRecord
	access       map[string]*tokenRecord
	refresh      map[string]*tokenRecord
}

func newOAuthStore(opts HTTPOptions) (*oauthStore, string, error) {
	code := strings.TrimSpace(opts.ApprovalCode)
	if code == "" {
		raw, err := randomCode(8)
		if err != nil {
			return nil, "", err
		}
		code = raw[:4] + "-" + raw[4:]
	}
	st := &oauthStore{
		approvalCode: normalizeApprovalCode(code),
		clients:      make(map[string]*oauthClient),
		consents:     make(map[string]*pendingConsent),
		codes:        make(map[string]*authCodeRecord),
		access:       make(map[string]*tokenRecord),
		refresh:      make(map[string]*tokenRecord),
	}
	if opts.ClientID != "" {
		method := "none"
		if opts.ClientSecret != "" {
			method = "client_secret_post"
		}
		st.clients[opts.ClientID] = &oauthClient{
			ID:         opts.ClientID,
			Secret:     opts.ClientSecret,
			Name:       "Configured MCP Client",
			AuthMethod: method,
			Static:     true,
		}
	}
	return st, code, nil
}

func normalizeApprovalCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomCode(n int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range b {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out), nil
}

// RunHTTP serves the CE-SE MCP server over Streamable HTTP with OAuth 2.1 on a
// loopback address, intended to be fronted by a local HTTPS tunnel (such as
// Cloudflare Tunnel or Tailscale Funnel).
func RunHTTP(ctx context.Context, root string, opts HTTPOptions) error {
	addr := strings.TrimSpace(opts.ListenAddr)
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	if err := validateLoopbackAddr(addr); err != nil {
		return err
	}
	if opts.PublicURL != "" {
		u, err := url.Parse(opts.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("invalid --public-url %q: expected https://host", opts.PublicURL)
		}
		opts.PublicURL = strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	}
	logOut := opts.Log
	if logOut == nil {
		logOut = os.Stderr
	}

	server, cleanup := NewServer(ctx, root)
	defer cleanup()

	handler, approvalCode, mcpPath, createdToken, err := newHTTPHandler(server, opts, logOut)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	defer ln.Close()

	httpSrv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 30 * time.Second,
	}

	fmt.Fprintf(logOut, "CanvasExpert-SE MCP Streamable HTTP listening on http://%s\n", ln.Addr().String())
	if opts.TokenPath {
		if opts.ShowURL || createdToken {
			fmt.Fprintf(logOut, "  MCP endpoint:  %s\n", mcpPath)
			if opts.PublicURL != "" {
				fmt.Fprintf(logOut, "  Public URL:    %s%s\n", opts.PublicURL, mcpPath)
			}
		} else {
			fmt.Fprintf(logOut, "  MCP endpoint:  /mcp/<saved-secret>  (pass --show-url to display, --rotate-token to replace)\n")
			if opts.PublicURL != "" {
				fmt.Fprintf(logOut, "  Public URL:    %s/mcp/<saved-secret>\n", opts.PublicURL)
			}
		}
		if opts.PublicURL == "" {
			fmt.Fprintf(logOut, "  Public URL:    derived from tunnel Host/X-Forwarded-Proto headers\n")
		}
	} else {
		fmt.Fprintf(logOut, "  MCP endpoint:  %s\n", mcpPath)
		if opts.PublicURL != "" {
			fmt.Fprintf(logOut, "  Public URL:    %s%s\n", opts.PublicURL, mcpPath)
		} else {
			fmt.Fprintf(logOut, "  Public URL:    derived from tunnel Host/X-Forwarded-Proto headers\n")
		}
		fmt.Fprintf(logOut, "  Approval code: %s  (enter this in your browser when Gemini asks to authorize)\n", approvalCode)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func validateLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid --listen address %q: %w", addr, err)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("--listen must bind to a loopback address (127.0.0.1 or ::1), got %q", host)
	}
	return nil
}

func newHTTPHandler(server *mcp.Server, opts HTTPOptions, logOut io.Writer) (http.Handler, string, string, bool, error) {
	store, approvalCode, err := newOAuthStore(opts)
	if err != nil {
		return nil, "", "", false, err
	}

	originFor := func(r *http.Request) string {
		if opts.PublicURL != "" {
			return opts.PublicURL
		}
		scheme := "https"
		if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); proto != "" {
			scheme = proto
		} else if r.TLS == nil && isLocalHostHeader(r.Host) {
			scheme = "http"
		}
		host := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0])
		if host == "" {
			host = r.Host
		}
		return scheme + "://" + host
	}

	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})

	verifier := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		store.mu.Lock()
		rec, ok := store.access[token]
		store.mu.Unlock()
		if !ok {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{
			Scopes:     strings.Fields(rec.Scope),
			Expiration: rec.ExpiresAt,
			UserID:     rec.ClientID,
		}, nil
	}

	mcpProtected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metaURL := originFor(r) + "/.well-known/oauth-protected-resource"
		mw := auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
			ResourceMetadataURL: metaURL,
		})
		mw(streamable).ServeHTTP(w, r)
	})

	mux := http.NewServeMux()

	handleProtectedResource := func(w http.ResponseWriter, r *http.Request) {
		origin := originFor(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"resource":                 origin + "/mcp",
			"authorization_servers":    []string{origin},
			"bearer_methods_supported": []string{"header"},
			"scopes_supported":         []string{"mcp"},
		})
	}
	handleAuthServerMeta := func(w http.ResponseWriter, r *http.Request) {
		origin := originFor(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                         origin,
			"authorization_endpoint":                         origin + "/oauth/authorize",
			"token_endpoint":                                 origin + "/oauth/token",
			"registration_endpoint":                          origin + "/oauth/register",
			"response_types_supported":                       []string{"code"},
			"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
			"code_challenge_methods_supported":               []string{"S256"},
			"authorization_response_iss_parameter_supported": true,
			"scopes_supported":                               []string{"mcp"},
		})
	}

	mcpPath := "/mcp"
	createdToken := false
	if opts.TokenPath {
		tok, created, err := resolveTokenPathSecret(opts)
		if err != nil {
			return nil, "", "", false, err
		}
		createdToken = created
		mcpPath = "/mcp/" + tok
		mux.Handle(mcpPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			streamable.ServeHTTP(w, r)
		}))
	} else {
		mux.HandleFunc("GET /.well-known/oauth-protected-resource", handleProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", handleProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-authorization-server", handleAuthServerMeta)
		mux.HandleFunc("GET /.well-known/openid-configuration", handleAuthServerMeta)

		mux.HandleFunc("POST /oauth/register", func(w http.ResponseWriter, r *http.Request) {
			handleRegister(w, r, store, logOut)
		})
		mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
			handleAuthorizeGet(w, r, store, logOut)
		})
		mux.HandleFunc("POST /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
			handleAuthorizePost(w, r, store, originFor(r))
		})
		mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
			handleToken(w, r, store, logOut)
		})

		mux.Handle("/mcp", mcpProtected)
	}

	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setCORSHeaders(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		mux.ServeHTTP(rec, r)
		if logOut != nil {
			loggedPath := r.URL.Path
			if opts.TokenPath && loggedPath == mcpPath {
				loggedPath = "/mcp/<secret>"
			}
			fmt.Fprintf(logOut, "[mcp-http] %s %s -> %d\n", r.Method, loggedPath, rec.status)
		}
	})

	return wrapped, approvalCode, mcpPath, createdToken, nil
}

func resolveTokenPathSecret(opts HTTPOptions) (token string, created bool, err error) {
	load := opts.LoadToken
	if load == nil {
		load = platform.LoadMCPHTTPToken
	}
	save := opts.SaveToken
	if save == nil {
		save = platform.SaveMCPHTTPToken
	}
	if !opts.RotateToken {
		existing, loadErr := load()
		if loadErr == nil && strings.TrimSpace(existing) != "" {
			return strings.TrimSpace(existing), false, nil
		}
		if loadErr != nil && !errors.Is(loadErr, platform.ErrNoCredential) {
			return "", false, loadErr
		}
	}
	tok, err := randomHex(20)
	if err != nil {
		return "", false, err
	}
	if err := save(tok); err != nil {
		return "", false, err
	}
	return tok, true, nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func setCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, MCP-Protocol-Version")
}

func isLocalHostHeader(host string) bool {
	h := host
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		h = parsedHost
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func handleRegister(w http.ResponseWriter, r *http.Request, store *oauthStore, logOut io.Writer) {
	var req struct {
		ClientName              string   `json:"client_name"`
		RedirectURIs            []string `json:"redirect_uris"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	if len(req.RedirectURIs) == 0 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "at least one redirect_uri is required")
		return
	}
	for _, raw := range req.RedirectURIs {
		if !validRedirectURI(raw) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uri must be https or loopback http")
			return
		}
	}
	clientID, err := randomHex(16)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "id generation failed")
		return
	}
	authMethod := req.TokenEndpointAuthMethod
	if authMethod == "" {
		authMethod = "client_secret_basic"
	}
	var secret string
	if authMethod != "none" {
		secret, err = randomHex(24)
		if err != nil {
			writeOAuthError(w, http.StatusInternalServerError, "server_error", "secret generation failed")
			return
		}
	}
	name := strings.TrimSpace(req.ClientName)
	if name == "" {
		name = "MCP Client"
	}
	c := &oauthClient{
		ID:           clientID,
		Secret:       secret,
		Name:         name,
		RedirectURIs: append([]string(nil), req.RedirectURIs...),
		AuthMethod:   authMethod,
	}
	store.mu.Lock()
	store.clients[clientID] = c
	store.mu.Unlock()
	if logOut != nil {
		fmt.Fprintf(logOut, "[mcp-http] registered client name=%q auth_method=%q redirects=%v\n", c.Name, c.AuthMethod, c.RedirectURIs)
	}

	resp := map[string]any{
		"client_id":                  c.ID,
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": c.AuthMethod,
	}
	if c.Secret != "" {
		resp["client_secret"] = c.Secret
		resp["client_secret_expires_at"] = 0
	}
	writeJSON(w, http.StatusCreated, resp)
}

func validRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		return isLocalHostHeader(u.Host)
	}
	return false
}

func clientAllowsRedirect(c *oauthClient, redirectURI string) bool {
	if !validRedirectURI(redirectURI) {
		return false
	}
	if c.Static && len(c.RedirectURIs) == 0 {
		return true
	}
	for _, allowed := range c.RedirectURIs {
		if allowed == redirectURI {
			return true
		}
	}
	return false
}

func handleAuthorizeGet(w http.ResponseWriter, r *http.Request, store *oauthStore, logOut io.Writer) {
	q := r.URL.Query()
	if logOut != nil {
		fmt.Fprintf(logOut, "[mcp-http] authorize redirect=%q challenge_method=%q state_len=%d scope=%q\n",
			q.Get("redirect_uri"), q.Get("code_challenge_method"), len(q.Get("state")), q.Get("scope"))
	}
	if q.Get("response_type") != "code" {
		http.Error(w, "unsupported response_type", http.StatusBadRequest)
		return
	}
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	challenge := q.Get("code_challenge")
	challengeMethod := q.Get("code_challenge_method")
	state := q.Get("state")
	scope := strings.TrimSpace(q.Get("scope"))
	if scope == "" {
		scope = "mcp"
	}

	store.mu.Lock()
	client, ok := store.clients[clientID]
	store.mu.Unlock()
	if !ok {
		http.Error(w, "unknown client_id", http.StatusBadRequest)
		return
	}
	if !clientAllowsRedirect(client, redirectURI) {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	if challenge != "" && challengeMethod != "S256" {
		http.Error(w, "only S256 code_challenge_method is supported", http.StatusBadRequest)
		return
	}
	if challenge == "" && client.Secret == "" {
		http.Error(w, "PKCE code_challenge is required for public clients", http.StatusBadRequest)
		return
	}

	nonce, err := randomHex(16)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	store.mu.Lock()
	store.consents[nonce] = &pendingConsent{
		ClientID:      client.ID,
		ClientName:    client.Name,
		RedirectURI:   redirectURI,
		State:         state,
		CodeChallenge: challenge,
		Scope:         scope,
		ExpiresAt:     time.Now().Add(10 * time.Minute),
	}
	store.mu.Unlock()

	renderConsentPage(w, nonce, client.Name, redirectURI, "")
}

func handleAuthorizePost(w http.ResponseWriter, r *http.Request, store *oauthStore, issuer string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	nonce := r.FormValue("nonce")
	action := r.FormValue("action")
	entered := normalizeApprovalCode(r.FormValue("approval_code"))

	store.mu.Lock()
	consent, ok := store.consents[nonce]
	if ok && time.Now().After(consent.ExpiresAt) {
		delete(store.consents, nonce)
		ok = false
	}
	store.mu.Unlock()
	if !ok {
		http.Error(w, "authorization request expired; start again from Gemini", http.StatusBadRequest)
		return
	}

	if action == "deny" {
		store.mu.Lock()
		delete(store.consents, nonce)
		store.mu.Unlock()
		redirectWithParams(w, r, consent.RedirectURI, map[string]string{
			"error": "access_denied",
			"state": consent.State,
		})
		return
	}

	if subtle.ConstantTimeCompare([]byte(entered), []byte(store.approvalCode)) != 1 {
		renderConsentPage(w, nonce, consent.ClientName, consent.RedirectURI, "Approval code did not match the code shown in the CE-SE terminal.")
		return
	}

	code, err := randomHex(24)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	store.mu.Lock()
	delete(store.consents, nonce)
	store.codes[code] = &authCodeRecord{
		ClientID:      consent.ClientID,
		RedirectURI:   consent.RedirectURI,
		CodeChallenge: consent.CodeChallenge,
		Scope:         consent.Scope,
		ExpiresAt:     time.Now().Add(5 * time.Minute),
	}
	store.mu.Unlock()

	redirectWithParams(w, r, consent.RedirectURI, map[string]string{
		"code":  code,
		"state": consent.State,
		"iss":   issuer,
	})
}

func redirectWithParams(w http.ResponseWriter, r *http.Request, base string, params map[string]string) {
	u, err := url.Parse(base)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func renderConsentPage(w http.ResponseWriter, nonce, clientName, redirectURI, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	errHTML := ""
	if errMsg != "" {
		errHTML = fmt.Sprintf(`<p style="color:#b91c1c;background:#fee2e2;padding:10px 12px;border-radius:6px;">%s</p>`, html.EscapeString(errMsg))
	}
	fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Authorize CanvasExpert-SE</title>
<style>
body{font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f8fafc;color:#0f172a;margin:0;padding:32px;}
.card{max-width:460px;margin:0 auto;background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:24px;box-shadow:0 4px 16px rgba(0,0,0,.06);}
h1{font-size:20px;margin:0 0 8px;}
p{font-size:14px;line-height:1.5;color:#334155;}
code{background:#f1f5f9;padding:2px 6px;border-radius:4px;word-break:break-all;}
label{display:block;font-size:13px;font-weight:600;margin:16px 0 6px;}
input[type=text]{width:100%%;box-sizing:border-box;padding:10px 12px;font-size:16px;letter-spacing:.08em;text-transform:uppercase;border:1px solid #cbd5e1;border-radius:8px;}
.actions{display:flex;gap:10px;margin-top:18px;}
button{flex:1;padding:10px 14px;border-radius:8px;font-size:14px;font-weight:600;cursor:pointer;border:1px solid transparent;}
.approve{background:#0f766e;color:#fff;}
.deny{background:#fff;color:#334155;border-color:#cbd5e1;}
</style></head><body><div class="card">
<h1>Connect CanvasExpert-SE</h1>
<p><strong>%s</strong> wants to connect to your local CanvasExpert-SE MCP server.</p>
<p>Redirect URI: <code>%s</code></p>
%s
<form method="post" action="/oauth/authorize">
<input type="hidden" name="nonce" value="%s">
<label for="approval_code">Local approval code (from the CE-SE terminal)</label>
<input id="approval_code" name="approval_code" type="text" autocomplete="off" autofocus required placeholder="XXXX-XXXX">
<div class="actions">
<button class="deny" type="submit" name="action" value="deny">Deny</button>
<button class="approve" type="submit" name="action" value="approve">Approve</button>
</div></form></div></body></html>`,
		html.EscapeString(clientName),
		html.EscapeString(redirectURI),
		errHTML,
		html.EscapeString(nonce),
	)
}

func handleToken(w http.ResponseWriter, r *http.Request, store *oauthStore, logOut io.Writer) {
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
		return
	}
	if logOut != nil {
		fmt.Fprintf(logOut, "[mcp-http] token grant_type=%q has_verifier=%v\n", r.FormValue("grant_type"), r.FormValue("code_verifier") != "")
	}
	clientID := r.FormValue("client_id")
	clientSecret := r.FormValue("client_secret")
	if basicID, basicSecret, ok := r.BasicAuth(); ok {
		if clientID == "" {
			clientID = basicID
		}
		if clientSecret == "" {
			clientSecret = basicSecret
		}
	}

	store.mu.Lock()
	client, ok := store.clients[clientID]
	store.mu.Unlock()
	if !ok {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "unknown client_id")
		return
	}
	if client.Secret != "" && subtle.ConstantTimeCompare([]byte(clientSecret), []byte(client.Secret)) != 1 {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "invalid client_secret")
		return
	}

	grantType := r.FormValue("grant_type")
	switch grantType {
	case "authorization_code":
		code := r.FormValue("code")
		redirectURI := r.FormValue("redirect_uri")
		verifier := r.FormValue("code_verifier")

		store.mu.Lock()
		rec, exists := store.codes[code]
		if exists {
			delete(store.codes, code)
		}
		store.mu.Unlock()

		if !exists || time.Now().After(rec.ExpiresAt) || rec.ClientID != client.ID {
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired authorization code")
			return
		}
		if redirectURI != "" && redirectURI != rec.RedirectURI {
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "redirect_uri mismatch")
			return
		}
		if rec.CodeChallenge != "" && !verifyPKCES256(verifier, rec.CodeChallenge) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
			return
		}
		issueTokens(w, store, client.ID, rec.Scope)

	case "refresh_token":
		rt := r.FormValue("refresh_token")
		store.mu.Lock()
		rec, exists := store.refresh[rt]
		if exists {
			delete(store.refresh, rt)
		}
		store.mu.Unlock()

		if !exists || time.Now().After(rec.ExpiresAt) || rec.ClientID != client.ID {
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired refresh_token")
			return
		}
		issueTokens(w, store, client.ID, rec.Scope)

	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "supported grant types: authorization_code, refresh_token")
	}
}

func issueTokens(w http.ResponseWriter, store *oauthStore, clientID, scope string) {
	accessTok, err := randomHex(32)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "token generation failed")
		return
	}
	refreshTok, err := randomHex(32)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "token generation failed")
		return
	}
	const accessTTL = 12 * time.Hour
	const refreshTTL = 30 * 24 * time.Hour
	now := time.Now()
	store.mu.Lock()
	store.access[accessTok] = &tokenRecord{ClientID: clientID, Scope: scope, ExpiresAt: now.Add(accessTTL)}
	store.refresh[refreshTok] = &tokenRecord{ClientID: clientID, Scope: scope, ExpiresAt: now.Add(refreshTTL)}
	store.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessTok,
		"token_type":    "Bearer",
		"expires_in":    int(accessTTL.Seconds()),
		"refresh_token": refreshTok,
		"scope":         scope,
	})
}

func verifyPKCES256(verifier, challenge string) bool {
	if verifier == "" || challenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}
