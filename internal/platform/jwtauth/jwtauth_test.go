package jwtauth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

// ---------- Issuer ----------

func TestNewIssuer(t *testing.T) {
	if _, err := NewIssuer(testSecret, "1h"); err != nil {
		t.Fatalf("valid ttl rejected: %v", err)
	}
	for _, bad := range []string{"", "abc", "10"} {
		if _, err := NewIssuer(testSecret, bad); err == nil {
			t.Errorf("ttl %q must be rejected", bad)
		}
	}
}

func TestIssuer_IssueProducesVerifiableToken(t *testing.T) {
	iss, err := NewIssuer(testSecret, "1h")
	if err != nil {
		t.Fatal(err)
	}
	subject := uuid.NewString()

	signed, err := iss.Issue(subject)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	var claims jwt.RegisteredClaims
	tok, err := jwt.ParseWithClaims(signed, &claims,
		func(*jwt.Token) (any, error) { return []byte(testSecret), nil },
		jwt.WithValidMethods([]string{"HS256"}),
	)
	if err != nil || !tok.Valid {
		t.Fatalf("token does not verify with the same secret: %v", err)
	}
	if claims.Subject != subject {
		t.Errorf("sub=%q, want %q", claims.Subject, subject)
	}
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatalf("iat and exp must be set: %+v", claims)
	}
	if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != time.Hour {
		t.Errorf("exp-iat=%v, want 1h", got)
	}
}

func TestIssuer_TokenRejectedWithAnotherSecret(t *testing.T) {
	iss, _ := NewIssuer(testSecret, "1h")
	signed, _ := iss.Issue(uuid.NewString())

	_, err := jwt.ParseWithClaims(signed, &jwt.RegisteredClaims{},
		func(*jwt.Token) (any, error) { return []byte("another-secret-another-secret-123"), nil })
	if err == nil {
		t.Fatal("token must not verify with a different secret")
	}
}

// ---------- NewJWT (middleware), вместе с Issuer, как в настоящей работе ----------
// Такой «сквозной» тест нужен, чтобы убедиться, что токен, выданный Issuer,
// действительно принимается echo-jwt (формат claims, секрет, версия jwt).

func newProtectedServer() *echo.Echo {
	e := echo.New()
	e.GET("/me", func(c *echo.Context) error {
		id, err := OwnerID(c)
		if err != nil {
			return echo.ErrUnauthorized
		}
		return c.String(http.StatusOK, id.String())
	}, NewJWT(testSecret))
	return e
}

func getMe(e *echo.Echo, authHeader string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	if authHeader != "" {
		req.Header.Set(echo.HeaderAuthorization, authHeader)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestMiddleware_ValidToken_ExposesOwnerID(t *testing.T) {
	iss, _ := NewIssuer(testSecret, "1h")
	owner := uuid.New()
	signed, err := iss.Issue(owner.String())
	if err != nil {
		t.Fatal(err)
	}

	rec := getMe(newProtectedServer(), "Bearer "+signed)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != owner.String() {
		t.Fatalf("OwnerID=%q, want %q", rec.Body.String(), owner.String())
	}
}

func TestMiddleware_Rejects(t *testing.T) {
	good, _ := NewIssuer(testSecret, "1h")
	goodToken, _ := good.Issue(uuid.NewString())

	expired, _ := NewIssuer(testSecret, "-1m")
	expiredToken, _ := expired.Issue(uuid.NewString())

	otherSecret, _ := NewIssuer("another-secret-another-secret-123", "1h")
	otherToken, _ := otherSecret.Issue(uuid.NewString())

	notUUID, _ := good.Issue("not-a-uuid")

	tests := []struct {
		name   string
		header string
	}{
		{"no header", ""},
		{"garbage token", "Bearer abc.def.ghi"},
		{"empty token", "Bearer "},
		{"wrong scheme", "Token " + goodToken},
		{"token cut off (two parts)", "Bearer " + goodToken[:len(goodToken)-10]},
		{"expired token", "Bearer " + expiredToken},
		{"signed with another secret", "Bearer " + otherToken},
		{"subject is not a UUID", "Bearer " + notUUID},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := getMe(newProtectedServer(), tc.header)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
