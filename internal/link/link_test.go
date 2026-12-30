//go:build integration

package integration

import (
	"URLS/internal/link"
	"URLS/pkg/shortcode"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	ownerA = uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	ownerB = uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
)

func newLinkRepo(t *testing.T) *link.PostgresRepository {
	t.Helper()
	resetDB(t)
	return link.NewPostgresRepository(testDB)
}

func mustCreate(t *testing.T, repo *link.PostgresRepository, l link.Link) {
	t.Helper()
	if err := repo.CreateLink(context.Background(), &l); err != nil {
		t.Fatalf("create %q: %v", l.Code, err)
	}
}

func mustGet(t *testing.T, repo *link.PostgresRepository, code string) *link.Link {
	t.Helper()
	got, err := repo.GetByCode(context.Background(), code)
	if err != nil {
		t.Fatalf("get %q: %v", code, err)
	}
	return got
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

// Postgres stores timestamps with microsecond precision.
func usec(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// ---------- CreateLink / GetByCode ----------

func TestLinkRepo_CreateAndGet(t *testing.T) {
	repo := newLinkRepo(t)
	exp := usec(time.Now().Add(time.Hour))

	mustCreate(t, repo, link.Link{
		Code: "abc1234", Orig_url: "https://example.com/a?x=1", Owner_id: ownerA,
		Monet_enabled: true, Expires_at: &exp,
	})

	got := mustGet(t, repo, "abc1234")
	if got.Code != "abc1234" || got.Orig_url != "https://example.com/a?x=1" || !got.Monet_enabled {
		t.Fatalf("unexpected link: %+v", got)
	}
	if got.Expires_at == nil || !got.Expires_at.Equal(exp) {
		t.Fatalf("Expires_at=%v, want %v", got.Expires_at, exp)
	}
}

func TestLinkRepo_NoExpiration(t *testing.T) {
	repo := newLinkRepo(t)
	mustCreate(t, repo, link.Link{Code: "abc1234", Orig_url: "https://example.com", Owner_id: ownerA})

	if got := mustGet(t, repo, "abc1234"); got.Expires_at != nil {
		t.Fatalf("Expires_at must be NULL, got %v", got.Expires_at)
	}
}

func TestLinkRepo_DuplicateCode(t *testing.T) {
	repo := newLinkRepo(t)
	mustCreate(t, repo, link.Link{Code: "abc1234", Orig_url: "https://example.com/1", Owner_id: ownerA})

	err := repo.CreateLink(context.Background(), &link.Link{Code: "abc1234", Orig_url: "https://example.com/2", Owner_id: ownerB})
	if !errors.Is(err, link.ErrCodeTaken) {
		t.Fatalf("err=%v, want ErrCodeTaken", err)
	}
	// original link is untouched
	if got := mustGet(t, repo, "abc1234"); got.Orig_url != "https://example.com/1" {
		t.Fatalf("original link was overwritten: %+v", got)
	}
}

func TestLinkRepo_GetUnknown(t *testing.T) {
	repo := newLinkRepo(t)

	got, err := repo.GetByCode(context.Background(), "nope")
	if !errors.Is(err, link.ErrNotFound) || got != nil {
		t.Fatalf("got (%v, %v), want (nil, ErrNotFound)", got, err)
	}
}

// A single user can have any number of links.
func TestLinkRepo_OwnerCanHaveManyLinks(t *testing.T) {
	repo := newLinkRepo(t)

	mustCreate(t, repo, link.Link{Code: "link0001", Orig_url: "https://example.com/1", Owner_id: ownerA})
	mustCreate(t, repo, link.Link{Code: "link0002", Orig_url: "https://example.com/2", Owner_id: ownerA})
}

// ---------- UpdateLink ----------

func seedFull(t *testing.T, repo *link.PostgresRepository) time.Time {
	t.Helper()
	exp := usec(time.Now().Add(time.Hour))
	mustCreate(t, repo, link.Link{
		Code: "abc1234", Orig_url: "https://example.com/old", Owner_id: ownerA,
		Monet_enabled: true, Expires_at: &exp,
	})
	return exp
}

func TestLinkRepo_Update_PartialKeepsOtherFields(t *testing.T) {
	ctx := context.Background()

	t.Run("only url", func(t *testing.T) {
		repo := newLinkRepo(t)
		exp := seedFull(t, repo)

		n, err := repo.UpdateLink(ctx, &link.PatchLink{Code: "abc1234", Owner_id: ownerA, Orig_url: strPtr("https://example.com/new")})
		if err != nil || n != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", n, err)
		}
		got := mustGet(t, repo, "abc1234")
		if got.Orig_url != "https://example.com/new" || !got.Monet_enabled || got.Expires_at == nil || !got.Expires_at.Equal(exp) {
			t.Fatalf("other fields must stay as they were: %+v", got)
		}
	})

	t.Run("only monetization", func(t *testing.T) {
		repo := newLinkRepo(t)
		exp := seedFull(t, repo)

		n, err := repo.UpdateLink(ctx, &link.PatchLink{Code: "abc1234", Owner_id: ownerA, Monet_enabled: boolPtr(false)})
		if err != nil || n != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", n, err)
		}
		got := mustGet(t, repo, "abc1234")
		if got.Monet_enabled || got.Orig_url != "https://example.com/old" || got.Expires_at == nil || !got.Expires_at.Equal(exp) {
			t.Fatalf("only monetization must change: %+v", got)
		}
	})

	t.Run("only expiration", func(t *testing.T) {
		repo := newLinkRepo(t)
		seedFull(t, repo)
		newExp := usec(time.Now().Add(2 * time.Hour))

		n, err := repo.UpdateLink(ctx, &link.PatchLink{Code: "abc1234", Owner_id: ownerA, Expires_at: &newExp})
		if err != nil || n != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", n, err)
		}
		got := mustGet(t, repo, "abc1234")
		if got.Expires_at == nil || !got.Expires_at.Equal(newExp) || !got.Monet_enabled || got.Orig_url != "https://example.com/old" {
			t.Fatalf("only expiration must change: %+v", got)
		}
	})

	t.Run("empty patch changes nothing", func(t *testing.T) {
		repo := newLinkRepo(t)
		exp := seedFull(t, repo)

		if _, err := repo.UpdateLink(ctx, &link.PatchLink{Code: "abc1234", Owner_id: ownerA}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := mustGet(t, repo, "abc1234")
		if got.Orig_url != "https://example.com/old" || !got.Monet_enabled || got.Expires_at == nil || !got.Expires_at.Equal(exp) {
			t.Fatalf("nothing must change: %+v", got)
		}
	})
}

// Someone else's link cannot be modified, and the repository reports zero affected rows.
func TestLinkRepo_Update_WrongOwnerOrUnknownCode(t *testing.T) {
	ctx := context.Background()
	repo := newLinkRepo(t)
	seedFull(t, repo)

	n, err := repo.UpdateLink(ctx, &link.PatchLink{Code: "abc1234", Owner_id: ownerB, Orig_url: strPtr("https://evil.example/")})
	if err != nil || n != 0 {
		t.Fatalf("wrong owner: got (%d, %v), want (0, nil)", n, err)
	}
	if got := mustGet(t, repo, "abc1234"); got.Orig_url != "https://example.com/old" {
		t.Fatalf("someone else's link was changed: %+v", got)
	}

	n, err = repo.UpdateLink(ctx, &link.PatchLink{Code: "unknown", Owner_id: ownerA, Monet_enabled: boolPtr(true)})
	if err != nil || n != 0 {
		t.Fatalf("unknown code: got (%d, %v), want (0, nil)", n, err)
	}
}

// ---------- DeleteLinks ----------

func TestLinkRepo_Delete(t *testing.T) {
	ctx := context.Background()
	repo := newLinkRepo(t)
	seedFull(t, repo)

	// wrong user: nothing deleted
	n, err := repo.DeleteLinks(ctx, &link.Link{Code: "abc1234", Owner_id: ownerB})
	if err != nil || n != 0 {
		t.Fatalf("wrong owner: got (%d, %v), want (0, nil)", n, err)
	}
	mustGet(t, repo, "abc1234") // still present

	// nonexistent code
	if n, err := repo.DeleteLinks(ctx, &link.Link{Code: "unknown", Owner_id: ownerA}); err != nil || n != 0 {
		t.Fatalf("unknown code: got (%d, %v), want (0, nil)", n, err)
	}

	// owner
	n, err = repo.DeleteLinks(ctx, &link.Link{Code: "abc1234", Owner_id: ownerA})
	if err != nil || n != 1 {
		t.Fatalf("owner: got (%d, %v), want (1, nil)", n, err)
	}
	if _, err := repo.GetByCode(ctx, "abc1234"); !errors.Is(err, link.ErrNotFound) {
		t.Fatalf("link must be gone, err=%v", err)
	}

	// second delete
	if n, err := repo.DeleteLinks(ctx, &link.Link{Code: "abc1234", Owner_id: ownerA}); err != nil || n != 0 {
		t.Fatalf("second delete: got (%d, %v), want (0, nil)", n, err)
	}
}

// ---------- DeleteExpired ----------

func TestLinkRepo_DeleteExpired(t *testing.T) {
	ctx := context.Background()
	repo := newLinkRepo(t)

	past := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Hour)
	mustCreate(t, repo, link.Link{Code: "expired1", Orig_url: "https://example.com/1", Owner_id: ownerA, Expires_at: &past})
	mustCreate(t, repo, link.Link{Code: "alive001", Orig_url: "https://example.com/2", Owner_id: ownerA, Expires_at: &future})
	mustCreate(t, repo, link.Link{Code: "forever1", Orig_url: "https://example.com/3", Owner_id: ownerA})

	n, err := repo.DeleteExpired(ctx)
	if err != nil || n != 1 {
		t.Fatalf("got (%d, %v), want (1, nil)", n, err)
	}
	if _, err := repo.GetByCode(ctx, "expired1"); !errors.Is(err, link.ErrNotFound) {
		t.Fatalf("expired link must be deleted, err=%v", err)
	}
	mustGet(t, repo, "alive001")
	mustGet(t, repo, "forever1")

	if n, err := repo.DeleteExpired(ctx); err != nil || n != 0 {
		t.Fatalf("second run: got (%d, %v), want (0, nil)", n, err)
	}
}

// ---------- service with a real database ----------

func TestLinkService_WithRealDB(t *testing.T) {
	ctx := context.Background()
	repo := newLinkRepo(t)
	svc := link.NewService(repo, shortcode.NewShortcode())

	created, err := svc.CreateLink(ctx, &link.Link{Owner_id: ownerA, Orig_url: "https://example.com/page", Duration: 600})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(created.Code) != 7 {
		t.Fatalf("code=%q, want 7 chars", created.Code)
	}

	got, err := svc.GetLinkInfo(ctx, created.Code)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Expires_at == nil {
		t.Fatalf("expiration must be saved")
	}
	if d := time.Until(*got.Expires_at); d < 9*time.Minute || d > 10*time.Minute+time.Second {
		t.Fatalf("expires in %v, want about 10m", d)
	}

	// link expired in the database: the service must return ErrExpired, not the link
	if _, err := testDB.ExecContext(ctx, `UPDATE links SET expires_at = now() - interval '1 minute' WHERE code = $1`, created.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetLinkInfo(ctx, created.Code); !errors.Is(err, link.ErrExpired) {
		t.Fatalf("err=%v, want ErrExpired", err)
	}
}