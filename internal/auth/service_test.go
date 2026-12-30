package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

// ---------- helpers ----------

func newTestService(t *testing.T) (*Service, *MockRepository, *MockTokenIssuer) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	tokens := NewMockTokenIssuer(ctrl)
	return NewService(repo, tokens), repo, tokens
}

// hashFor creates a bcrypt hash with minimal cost so tests stay fast.
func hashFor(t *testing.T, password string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	return string(h)
}

// ---------- Register ----------

func TestRegister_Success(t *testing.T) {
	svc, repo, _ := newTestService(t)

	repo.EXPECT().
		Register(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, u *Auth) error {
			if u.Login != "alice" {
				t.Errorf("Login=%q, want alice", u.Login)
			}
			if u.Password == "secret123" {
				t.Errorf("password must be hashed before it reaches the repository")
			}
			if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte("secret123")); err != nil {
				t.Errorf("stored value is not a valid bcrypt hash of the password: %v", err)
			}
			if u.Owner_id == uuid.Nil {
				t.Errorf("Owner_id must be generated")
			}
			return nil
		}).
		Times(1)

	if err := svc.Register(context.Background(), &BindUser{Login: "alice", Password: "secret123"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegister_GeneratesDifferentOwnerIDs(t *testing.T) {
	svc, repo, _ := newTestService(t)

	var ids []uuid.UUID
	repo.EXPECT().
		Register(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, u *Auth) error {
			ids = append(ids, u.Owner_id)
			return nil
		}).
		Times(2)

	for _, login := range []string{"alice", "bob"} {
		if err := svc.Register(context.Background(), &BindUser{Login: login, Password: "secret123"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ids[0] == ids[1] {
		t.Fatalf("two users got the same Owner_id %v", ids[0])
	}
}

func TestRegister_PropagatesRepoErrors(t *testing.T) {
	boom := errors.New("db down")
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"login already taken", ErrCodeTaken},
		{"db error", boom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, _ := newTestService(t)
			repo.EXPECT().Register(gomock.Any(), gomock.Any()).Return(tc.err).Times(1)

			err := svc.Register(context.Background(), &BindUser{Login: "alice", Password: "secret123"})
			if !errors.Is(err, tc.err) {
				t.Fatalf("err=%v, want %v", err, tc.err)
			}
		})
	}
}

// bcrypt accepts at most 72 password bytes. If longer, the service should reject without hitting the DB.
func TestRegister_PasswordTooLong(t *testing.T) {
	svc, _, _ := newTestService(t) // no EXPECT: any repository call will fail the test

	err := svc.Register(context.Background(), &BindUser{Login: "alice", Password: strings.Repeat("a", 73)})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err=%v, want ErrInvalidInput", err)
	}
}

func TestRegister_ContextHasDeadline(t *testing.T) {
	svc, repo, _ := newTestService(t)
	repo.EXPECT().
		Register(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ *Auth) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("repository must receive a context with a timeout")
			}
			return nil
		})

	if err := svc.Register(context.Background(), &BindUser{Login: "alice", Password: "secret123"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ---------- Login ----------

func TestLogin_Success(t *testing.T) {
	svc, repo, tokens := newTestService(t)
	ownerID := uuid.New()

	repo.EXPECT().
		Login(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, u *Auth) (*Auth, error) {
			if u.Login != "alice" {
				t.Errorf("Login=%q, want alice", u.Login)
			}
			if u.Password != "" {
				t.Errorf("plain password must not be sent to the repository")
			}
			return &Auth{Owner_id: ownerID, Login: "alice", Password: hashFor(t, "secret123")}, nil
		}).
		Times(1)

	// issue the token specifically for the user ID from the database
	tokens.EXPECT().Issue(ownerID.String()).Return("signed.token.value", nil).Times(1)

	got, err := svc.Login(context.Background(), &BindUser{Login: "alice", Password: "secret123"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "signed.token.value" {
		t.Fatalf("token=%q, want signed.token.value", got)
	}
}

// Note: currently "user not found" (ErrInvalidInput) and "wrong password" (ErrIncorrectPassword)
// return different errors, and therefore different client responses, which leaks which logins exist.
// This test locks in the current behavior; update it once both cases return the same error.
func TestLogin_Failures(t *testing.T) {
	boom := errors.New("db down")

	tests := []struct {
		name    string
		repoRet func(t *testing.T) (*Auth, error)
		wantErr error
	}{
		{
			name:    "unknown user",
			repoRet: func(t *testing.T) (*Auth, error) { return nil, ErrNotFound },
			wantErr: ErrInvalidInput,
		},
		{
			name: "wrong password",
			repoRet: func(t *testing.T) (*Auth, error) {
				return &Auth{Owner_id: uuid.New(), Login: "alice", Password: hashFor(t, "other-password")}, nil
			},
			wantErr: ErrIncorrectPassword,
		},
		{
			name:    "repository error",
			repoRet: func(t *testing.T) (*Auth, error) { return nil, boom },
			wantErr: boom,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, _ := newTestService(t) // tokens has no EXPECT: no token should be issued on failure

			u, err := tc.repoRet(t)
			repo.EXPECT().Login(gomock.Any(), gomock.Any()).Return(u, err).Times(1)

			got, gotErr := svc.Login(context.Background(), &BindUser{Login: "alice", Password: "secret123"})
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("err=%v, want %v", gotErr, tc.wantErr)
			}
			if got != "" {
				t.Fatalf("token must be empty on failure, got %q", got)
			}
		})
	}
}

func TestLogin_IssuerError(t *testing.T) {
	svc, repo, tokens := newTestService(t)
	boom := errors.New("sign failed")

	repo.EXPECT().
		Login(gomock.Any(), gomock.Any()).
		Return(&Auth{Owner_id: uuid.New(), Login: "alice", Password: hashFor(t, "secret123")}, nil)
	tokens.EXPECT().Issue(gomock.Any()).Return("", boom)

	got, err := svc.Login(context.Background(), &BindUser{Login: "alice", Password: "secret123"})
	if !errors.Is(err, boom) {
		t.Fatalf("err=%v, want %v", err, boom)
	}
	if got != "" {
		t.Fatalf("token must be empty, got %q", got)
	}
}

func TestLogin_ContextHasDeadline(t *testing.T) {
	svc, repo, tokens := newTestService(t)

	repo.EXPECT().
		Login(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ *Auth) (*Auth, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("repository must receive a context with a timeout")
			}
			return &Auth{Owner_id: uuid.New(), Login: "alice", Password: hashFor(t, "secret123")}, nil
		})
	tokens.EXPECT().Issue(gomock.Any()).Return("tok", nil)

	if _, err := svc.Login(context.Background(), &BindUser{Login: "alice", Password: "secret123"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}