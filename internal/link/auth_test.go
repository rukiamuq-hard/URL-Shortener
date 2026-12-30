//go:build integration

package integration

import (
	"URLS/internal/auth"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newAuthRepo(t *testing.T) *auth.PostgresRepository {
	t.Helper()
	resetDB(t)
	return auth.NewPostgresRepository(testDB)
}

func TestAuthRepo_RegisterAndLogin(t *testing.T) {
	ctx := context.Background()
	repo := newAuthRepo(t)
	id := uuid.New()

	if err := repo.Register(ctx, &auth.Auth{Owner_id: id, Login: "alice", Password: "bcrypt-hash"}); err != nil {
		t.Fatalf("register: %v", err)
	}

	got, err := repo.Login(ctx, &auth.Auth{Login: "alice"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if got.Owner_id != id || got.Login != "alice" || got.Password != "bcrypt-hash" {
		t.Fatalf("unexpected user: %+v", got)
	}

	// created_at is populated by the database
	var createdAt time.Time
	if err := testDB.QueryRowContext(ctx, `SELECT created_at FROM users WHERE id = $1`, id).Scan(&createdAt); err != nil {
		t.Fatal(err)
	}
	if time.Since(createdAt) > time.Minute || createdAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("created_at=%v looks wrong", createdAt)
	}
}

// Login uniqueness constraint must map to a domain error.
// This also verifies the users_login_key constraint name relied on by the repository.
func TestAuthRepo_DuplicateLogin(t *testing.T) {
	ctx := context.Background()
	repo := newAuthRepo(t)

	if err := repo.Register(ctx, &auth.Auth{Owner_id: uuid.New(), Login: "alice", Password: "h1"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	err := repo.Register(ctx, &auth.Auth{Owner_id: uuid.New(), Login: "alice", Password: "h2"})
	if !errors.Is(err, auth.ErrCodeTaken) {
		t.Fatalf("err=%v, want ErrCodeTaken", err)
	}

	// first user's password is not overwritten
	got, err := repo.Login(ctx, &auth.Auth{Login: "alice"})
	if err != nil || got.Password != "h1" {
		t.Fatalf("first user must stay intact: %+v, err=%v", got, err)
	}
}

func TestAuthRepo_LoginUnknown(t *testing.T) {
	repo := newAuthRepo(t)

	got, err := repo.Login(context.Background(), &auth.Auth{Login: "nobody"})
	if !errors.Is(err, auth.ErrNotFound) || got != nil {
		t.Fatalf("got (%v, %v), want (nil, ErrNotFound)", got, err)
	}
}