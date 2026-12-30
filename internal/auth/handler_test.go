package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"go.uber.org/mock/gomock"
)

// ---------- helpers ----------

// newTestServer sets up Echo with the real auth routes. The service is real;
// the repository and token issuer are replaced with mocks.
func newTestServer(t *testing.T) (*echo.Echo, *MockRepository, *MockTokenIssuer) {
	t.Helper()
	svc, repo, tokens := newTestService(t)

	e := echo.New()
	NewHandler(svc).RegisterRoutes(e.Group(""))
	return e, repo, tokens
}

func postJSON(e *echo.Echo, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// ---------- Login ----------

func TestHandlerLogin_Success(t *testing.T) {
	e, repo, tokens := newTestServer(t)
	ownerID := uuid.New()

	repo.EXPECT().
		Login(gomock.Any(), gomock.Any()).
		Return(&Auth{Owner_id: ownerID, Login: "alice", Password: hashFor(t, "secret123")}, nil)
	tokens.EXPECT().Issue(ownerID.String()).Return("signed.token.value", nil)

	rec := postJSON(e, "/login", `{"login":"alice","password":"secret123"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not a single valid JSON document: %v; body=%s", err, rec.Body.String())
	}
	if resp.AccessToken != "signed.token.value" || resp.TokenType != "Bearer" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// On a failed login, the client must not receive access_token in any form.
func TestHandlerLogin_Failures_NoToken(t *testing.T) {
	tests := []struct {
		name       string
		repoRet    func(t *testing.T) (*Auth, error)
		wantStatus int // 0 = any 4xx is acceptable
	}{
		{
			name: "wrong password",
			repoRet: func(t *testing.T) (*Auth, error) {
				return &Auth{Owner_id: uuid.New(), Password: hashFor(t, "other")}, nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:    "unknown user",
			repoRet: func(t *testing.T) (*Auth, error) { return nil, ErrNotFound },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, repo, _ := newTestServer(t) // tokens has no EXPECT: Issue must not be called
			u, err := tc.repoRet(t)
			repo.EXPECT().Login(gomock.Any(), gomock.Any()).Return(u, err)

			rec := postJSON(e, "/login", `{"login":"alice","password":"secret123"}`)

			if tc.wantStatus != 0 && rec.Code != tc.wantStatus {
				t.Errorf("status=%d, want %d", rec.Code, tc.wantStatus)
			}
			if rec.Code < 400 || rec.Code >= 500 {
				t.Errorf("status=%d, want a 4xx", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "access_token") {
				t.Errorf("response must not contain a token on failure; body=%s", rec.Body.String())
			}
		})
	}
}

func TestHandlerLogin_InvalidJSON(t *testing.T) {
	e, _, _ := newTestServer(t) // repository must not be called

	rec := postJSON(e, "/login", `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

// ---------- Register ----------

func TestHandlerRegister_Success(t *testing.T) {
	e, repo, _ := newTestServer(t)
	repo.EXPECT().Register(gomock.Any(), gomock.Any()).Return(nil)

	rec := postJSON(e, "/register", `{"login":"alice","password":"secret123"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerRegister_LoginTaken(t *testing.T) {
	e, repo, _ := newTestServer(t)
	repo.EXPECT().Register(gomock.Any(), gomock.Any()).Return(ErrCodeTaken)

	rec := postJSON(e, "/register", `{"login":"alice","password":"secret123"}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerRegister_InvalidJSON(t *testing.T) {
	e, _, _ := newTestServer(t)

	rec := postJSON(e, "/register", `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}