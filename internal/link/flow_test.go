//go:build integration

package integration

import (
	"URLS/internal/auth"
	"URLS/internal/link"
	"URLS/internal/platform/jwtauth"
	"URLS/pkg/shortcode"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// End-to-end tests: HTTP -> middleware -> handler -> service -> repository -> real Postgres.

const flowSecret = "0123456789abcdef0123456789abcdef"

// newApp wires the app the same way app.NewApi does. Update here if you change wiring there.
func newApp(t *testing.T) *echo.Echo {
	t.Helper()
	resetDB(t)

	e := echo.New()
	public := e.Group("")
	protected := e.Group("", jwtauth.NewJWT(flowSecret))

	issuer, err := jwtauth.NewIssuer(flowSecret, "1h")
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}

	linkSvc := link.NewService(link.NewPostgresRepository(testDB), shortcode.NewShortcode())
	link.NewHandler(linkSvc).RegisterRoutes(public, protected)

	authSvc := auth.NewService(auth.NewPostgresRepository(testDB), issuer)
	auth.NewHandler(authSvc).RegisterRoutes(public)

	return e
}

func send(e *echo.Echo, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// signUp registers a user, logs in, and returns their token.
func signUp(t *testing.T, e *echo.Echo, login string) string {
	t.Helper()
	body := `{"login":"` + login + `","password":"secret123"}`

	if rec := send(e, http.MethodPost, "/register", "", body); rec.Code != http.StatusCreated {
		t.Fatalf("register %s: status=%d, want 201; body=%s", login, rec.Code, rec.Body.String())
	}

	rec := send(e, http.MethodPost, "/login", "", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: status=%d, want 200; body=%s", login, rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || strings.Count(resp.AccessToken, ".") != 2 {
		t.Fatalf("login %s: want one JSON document with a 3-part JWT, got %q (err=%v)", login, rec.Body.String(), err)
	}
	return resp.AccessToken
}

// createLink creates a link as the user and returns its code.
func createLink(t *testing.T, e *echo.Echo, token, body string) string {
	t.Helper()
	rec := send(e, http.MethodPost, "/links", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create link: status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Code == "" {
		t.Fatalf("create link: bad response %q (err=%v)", rec.Body.String(), err)
	}
	return resp.Code
}

func redirectTarget(t *testing.T, e *echo.Echo, code string) (status int, location string) {
	t.Helper()
	rec := send(e, http.MethodGet, "/"+code, "", "")
	return rec.Code, rec.Header().Get("Location")
}

type linkInfo struct {
	OriginalURL         string `json:"original_url"`
	MonetizationEnabled bool   `json:"monetization_enabled"`
}

func getInfo(t *testing.T, e *echo.Echo, code string) linkInfo {
	t.Helper()
	rec := send(e, http.MethodGet, "/links/"+code, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get info: status=%d; body=%s", rec.Code, rec.Body.String())
	}
	var info linkInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("get info: %v; body=%s", err, rec.Body.String())
	}
	return info
}

func isClientError(code int) bool { return code >= 400 && code < 500 }

// ---------- scenarios ----------

func TestFlow_AnonymousCannotCreate(t *testing.T) {
	e := newApp(t)

	rec := send(e, http.MethodPost, "/links", "", `{"original_url":"https://example.com"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestFlow_CreateThenRedirect(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")

	code := createLink(t, e, alice, `{"original_url":"https://example.com/target","monetization_enabled":true}`)

	// short-link redirect is public: no token required
	status, loc := redirectTarget(t, e, code)
	if status != http.StatusFound || loc != "https://example.com/target" {
		t.Fatalf("redirect: status=%d location=%q", status, loc)
	}
	if info := getInfo(t, e, code); info.OriginalURL != "https://example.com/target" || !info.MonetizationEnabled {
		t.Fatalf("unexpected info: %+v", info)
	}
}

// Core invariant: a user cannot modify or delete another user's links.
func TestFlow_OtherUserCannotModifyOrDelete(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")
	bob := signUp(t, e, "bob")

	code := createLink(t, e, alice, `{"original_url":"https://example.com/alice","monetization_enabled":true}`)

	// Bob tries to overwrite the URL. Currently the handler returns 400; 404 would be more accurate.
	// The test requires a client error, and most importantly that the link did not change.
	rec := send(e, http.MethodPatch, "/links/"+code, bob, `{"original_url":"https://evil.example/"}`)
	if !isClientError(rec.Code) {
		t.Fatalf("bob PATCH: status=%d, want 4xx", rec.Code)
	}
	rec = send(e, http.MethodDelete, "/links/"+code, bob, "")
	if !isClientError(rec.Code) {
		t.Fatalf("bob DELETE: status=%d, want 4xx", rec.Code)
	}

	status, loc := redirectTarget(t, e, code)
	if status != http.StatusFound || loc != "https://example.com/alice" {
		t.Fatalf("alice's link was affected: status=%d location=%q", status, loc)
	}
	if info := getInfo(t, e, code); !info.MonetizationEnabled {
		t.Fatalf("alice's settings were affected: %+v", info)
	}
}

func TestFlow_PatchKeepsUntouchedFields(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")
	code := createLink(t, e, alice, `{"original_url":"https://example.com/old","monetization_enabled":true}`)

	// update only URL: monetization must stay enabled
	if rec := send(e, http.MethodPatch, "/links/"+code, alice, `{"original_url":"https://example.com/new"}`); rec.Code != http.StatusOK {
		t.Fatalf("patch url: status=%d; body=%s", rec.Code, rec.Body.String())
	}
	if info := getInfo(t, e, code); info.OriginalURL != "https://example.com/new" || !info.MonetizationEnabled {
		t.Fatalf("after url patch: %+v", info)
	}

	// update only flag: URL must stay the same
	if rec := send(e, http.MethodPatch, "/links/"+code, alice, `{"monetization_enabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("patch flag: status=%d; body=%s", rec.Code, rec.Body.String())
	}
	if info := getInfo(t, e, code); info.OriginalURL != "https://example.com/new" || info.MonetizationEnabled {
		t.Fatalf("after flag patch: %+v", info)
	}
}

func TestFlow_PatchRejectsDangerousURL(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")
	code := createLink(t, e, alice, `{"original_url":"https://example.com/safe"}`)

	rec := send(e, http.MethodPatch, "/links/"+code, alice, `{"original_url":"javascript:alert(1)"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if _, loc := redirectTarget(t, e, code); loc != "https://example.com/safe" {
		t.Fatalf("link must keep its previous URL, got %q", loc)
	}
}

func TestFlow_DeleteLifecycle(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")
	code := createLink(t, e, alice, `{"original_url":"https://example.com"}`)

	if rec := send(e, http.MethodDelete, "/links/"+code, alice, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status=%d, want 204; body=%s", rec.Code, rec.Body.String())
	}
	if status, _ := redirectTarget(t, e, code); status != http.StatusNotFound {
		t.Fatalf("redirect after delete: status=%d, want 404", status)
	}
	if rec := send(e, http.MethodDelete, "/links/"+code, alice, ""); !isClientError(rec.Code) {
		t.Fatalf("second delete: status=%d, want 4xx", rec.Code)
	}
}

func TestFlow_ExpiredLinkIsGone(t *testing.T) {
	e := newApp(t)
	alice := signUp(t, e, "alice")
	code := createLink(t, e, alice, `{"original_url":"https://example.com","duration":600}`)

	if status, _ := redirectTarget(t, e, code); status != http.StatusFound {
		t.Fatalf("before expiry: status=%d, want 302", status)
	}

	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE links SET expires_at = now() - interval '1 minute' WHERE code = $1`, code); err != nil {
		t.Fatal(err)
	}
	if status, _ := redirectTarget(t, e, code); status != http.StatusGone {
		t.Fatalf("after expiry: status=%d, want 410", status)
	}
}

func TestFlow_LoginFailures(t *testing.T) {
	e := newApp(t)
	signUp(t, e, "alice")

	for _, tc := range []struct{ name, body string }{
		{"wrong password", `{"login":"alice","password":"WRONG-password"}`},
		{"unknown user", `{"login":"nobody","password":"secret123"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(e, http.MethodPost, "/login", "", tc.body)
			if !isClientError(rec.Code) {
				t.Fatalf("status=%d, want 4xx", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "access_token") {
				t.Fatalf("no token must be issued, body=%s", rec.Body.String())
			}
		})
	}
}

func TestFlow_RegisterDuplicateLogin(t *testing.T) {
	e := newApp(t)
	signUp(t, e, "alice")

	rec := send(e, http.MethodPost, "/register", "", `{"login":"alice","password":"another-pass"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}