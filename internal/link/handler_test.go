package link

import (
	"URLS/internal/platform/jwtauth"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"go.uber.org/mock/gomock"
)

const handlerTestSecret = "0123456789abcdef0123456789abcdef"

// ---------- helpers ----------

// newHandlerEnv wires routes the same way app.NewApi does:
// a public group and a protected group with JWT middleware.
// Returns the server, repository mock, and a token for `owner`.
func newHandlerEnv(t *testing.T) (*echo.Echo, *MockRepository, string) {
	t.Helper()
	svc, repo := newTestService(t)

	e := echo.New()
	public := e.Group("")
	protected := e.Group("", jwtauth.NewJWT(handlerTestSecret))
	NewHandler(svc).RegisterRoutes(public, protected)

	iss, err := jwtauth.NewIssuer(handlerTestSecret, "1h")
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}
	token, err := iss.Issue(owner.String())
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return e, repo, token
}

func call(e *echo.Echo, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// ---------- POST /links ----------

func TestHandlerCreate_RequiresToken(t *testing.T) {
	e, _, _ := newHandlerEnv(t) // repository must not be called

	rec := call(e, http.MethodPost, "/links", "", `{"original_url":"https://example.com"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestHandlerCreate_Success_OwnerComesFromToken(t *testing.T) {
	e, repo, token := newHandlerEnv(t)

	repo.EXPECT().
		CreateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *Link) error {
			if l.Owner_id != owner {
				t.Errorf("Owner_id=%v, want %v (from token)", l.Owner_id, owner)
			}
			if l.Orig_url != "https://example.com/page" || !l.Monet_enabled {
				t.Errorf("unexpected link: %+v", l)
			}
			return nil
		})

	rec := call(e, http.MethodPost, "/links", token,
		`{"original_url":"https://example.com/page","monetization_enabled":true}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Code) != 7 {
		t.Fatalf("want JSON with 7-char code, got %s (err=%v)", rec.Body.String(), err)
	}
}

// Clients cannot set owner or expiration via the request body.
func TestHandlerCreate_IgnoresOwnerAndExpiresFromBody(t *testing.T) {
	e, repo, token := newHandlerEnv(t)

	repo.EXPECT().
		CreateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *Link) error {
			if l.Owner_id != owner {
				t.Errorf("Owner_id=%v, want %v: body must not override it", l.Owner_id, owner)
			}
			if l.Expires_at != nil {
				t.Errorf("Expires_at must come only from duration, got %v", l.Expires_at)
			}
			return nil
		})

	rec := call(e, http.MethodPost, "/links", token,
		`{"original_url":"https://example.com","owner_id":"22222222-2222-4222-8222-222222222222","Expires_at":"2099-01-01T00:00:00Z"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerCreate_BadInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"invalid json", `{not json`},
		{"missing url", `{}`},
		{"javascript url", `{"original_url":"javascript:alert(1)"}`},
		{"negative duration", `{"original_url":"https://example.com","duration":-1}`},
		{"duration above max", `{"original_url":"https://example.com","duration":21601}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, token := newHandlerEnv(t) // repository must not be called

			rec := call(e, http.MethodPost, "/links", token, tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

// ---------- GET /:code ----------

func TestHandlerRedirect(t *testing.T) {
	past := time.Now().Add(-time.Minute)

	tests := []struct {
		name       string
		repoLink   *Link
		repoErr    error
		wantStatus int
		wantLoc    string
	}{
		{"found", &Link{Code: "abc", Orig_url: "https://example.com/target"}, nil, http.StatusFound, "https://example.com/target"},
		{"expired", &Link{Code: "abc", Orig_url: "https://example.com", Expires_at: &past}, nil, http.StatusGone, ""},
		{"not found", nil, ErrNotFound, http.StatusNotFound, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, repo, _ := newHandlerEnv(t)
			repo.EXPECT().GetByCode(gomock.Any(), "abc").Return(tc.repoLink, tc.repoErr)

			rec := call(e, http.MethodGet, "/abc", "", "") // public route: no token required
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tc.wantLoc {
				t.Fatalf("Location=%q, want %q", got, tc.wantLoc)
			}
		})
	}
}

// ---------- PATCH /links/:code ----------

func TestHandlerUpdate_RequiresToken(t *testing.T) {
	e, _, _ := newHandlerEnv(t)

	rec := call(e, http.MethodPatch, "/links/abc", "", `{"monetization_enabled":true}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestHandlerUpdate_PartialBody_OwnerFromToken(t *testing.T) {
	e, repo, token := newHandlerEnv(t)

	repo.EXPECT().
		UpdateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *PatchLink) (int64, error) {
			if l.Owner_id != owner || l.Code != "abc" {
				t.Errorf("got owner=%v code=%q, want owner=%v code=abc", l.Owner_id, l.Code, owner)
			}
			if l.Orig_url != nil {
				t.Errorf("Orig_url must stay nil for a partial PATCH, got %q", *l.Orig_url)
			}
			if l.Monet_enabled == nil || !*l.Monet_enabled {
				t.Errorf("Monet_enabled must be true")
			}
			return 1, nil
		})

	rec := call(e, http.MethodPatch, "/links/abc", token, `{"monetization_enabled":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerUpdate_InvalidURL(t *testing.T) {
	e, _, token := newHandlerEnv(t) // repository must not be called

	rec := call(e, http.MethodPatch, "/links/abc", token, `{"original_url":"javascript:alert(1)"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

// Link belongs to someone else or does not exist: repository affected 0 rows.
// Currently the handler returns 400; 404 would be more accurate. The test accepts both,
// as long as it is a client error rather than success.
func TestHandlerUpdate_NothingAffected_IsClientError(t *testing.T) {
	e, repo, token := newHandlerEnv(t)
	repo.EXPECT().UpdateLink(gomock.Any(), gomock.Any()).Return(int64(0), nil)

	rec := call(e, http.MethodPatch, "/links/abc", token, `{"monetization_enabled":true}`)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 400 or 404", rec.Code)
	}
}

// ---------- DELETE /links/:code ----------

func TestHandlerDelete_RequiresToken(t *testing.T) {
	e, _, _ := newHandlerEnv(t)

	rec := call(e, http.MethodDelete, "/links/abc", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestHandlerDelete_OwnerFromToken(t *testing.T) {
	e, repo, token := newHandlerEnv(t)

	repo.EXPECT().
		DeleteLinks(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *Link) (int64, error) {
			if l.Owner_id != owner || l.Code != "abc" {
				t.Errorf("got owner=%v code=%q, want owner=%v code=abc", l.Owner_id, l.Code, owner)
			}
			return 1, nil
		})

	rec := call(e, http.MethodDelete, "/links/abc", token, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d, want 204", rec.Code)
	}
}

func TestHandlerDelete_NothingAffected_IsClientError(t *testing.T) {
	e, repo, token := newHandlerEnv(t)
	repo.EXPECT().DeleteLinks(gomock.Any(), gomock.Any()).Return(int64(0), nil)

	rec := call(e, http.MethodDelete, "/links/abc", token, "")
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 400 or 404", rec.Code)
	}
}