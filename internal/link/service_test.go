package link

import (
	"URLS/pkg/shortcode"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

// ---------- helpers ----------

func newTestService(t *testing.T) (*Service, *MockRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	return NewService(repo, shortcode.NewShortcode()), repo
}

// owner: user ID from the token. The service does not interpret it, only forwards it to the repository.
var owner = uuid.MustParse("11111111-1111-4111-8111-111111111111")

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

var invalidURLs = []struct {
	name string
	url  string
}{
	{"empty string", ""},
	{"no scheme", "example.com"},
	{"scheme-relative", "//evil.com"},
	{"javascript scheme", "javascript:alert(1)"},
	{"data scheme", "data:text/html,<script>alert(1)</script>"},
	{"ftp scheme", "ftp://example.com"},
	{"no host", "http://"},
	{"parse error", "http://%zz"},
}

func requireExpiresAround(t *testing.T, got *time.Time, d time.Duration, before time.Time) {
	t.Helper()
	if got == nil {
		t.Fatalf("Expires_at must be set, got nil")
	}
	low := before.Add(d)
	high := time.Now().Add(d)
	if got.Before(low) || got.After(high) {
		t.Fatalf("Expires_at=%v, want within [%v, %v]", got, low, high)
	}
}

// ---------- Update ----------

func TestUpdate_NilURL_OnlyMonetization(t *testing.T) {
	svc, repo := newTestService(t)

	repo.EXPECT().
		UpdateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *PatchLink) (int64, error) {
			if l.Orig_url != nil {
				t.Errorf("Orig_url must stay nil")
			}
			if l.Monet_enabled == nil || !*l.Monet_enabled {
				t.Errorf("Monet_enabled must be passed through as true")
			}
			if l.Code != "abc" {
				t.Errorf("Code=%q, want abc", l.Code)
			}
			return 1, nil
		}).
		Times(1)

	n, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Monet_enabled: boolPtr(true)})
	if err != nil || n != 1 {
		t.Fatalf("got (%d, %v), want (1, nil)", n, err)
	}
}

func TestUpdate_URLValidation(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		for _, u := range []string{"https://example.com/path?q=1", "http://example.com", "https://sub.example.com:8080/x"} {
			svc, repo := newTestService(t)
			repo.EXPECT().UpdateLink(gomock.Any(), gomock.Any()).Return(int64(1), nil).Times(1)

			if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Orig_url: strPtr(u)}); err != nil {
				t.Fatalf("url %q: unexpected error: %v", u, err)
			}
		}
	})

	cases := append(invalidURLs, struct {
		name string
		url  string
	}{"port without host", "http://:80"})

	for _, tc := range cases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)

			n, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Orig_url: strPtr(tc.url)})
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if n != 0 {
				t.Fatalf("want 0 affected, got %d", n)
			}
		})
	}
}

func TestUpdate_Duration(t *testing.T) {
	t.Run("zero keeps expires_at untouched", func(t *testing.T) {
		svc, repo := newTestService(t)
		repo.EXPECT().
			UpdateLink(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, l *PatchLink) (int64, error) {
				if l.Expires_at != nil {
					t.Errorf("Expires_at must be nil when Duration == 0, got %v", l.Expires_at)
				}
				return 1, nil
			})

		if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Duration: 0}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("positive sets expires_at", func(t *testing.T) {
		svc, repo := newTestService(t)
		before := time.Now()
		repo.EXPECT().
			UpdateLink(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, l *PatchLink) (int64, error) {
				requireExpiresAround(t, l.Expires_at, 3600*time.Second, before)
				return 1, nil
			})

		if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Duration: 3600}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("max boundary is allowed", func(t *testing.T) {
		svc, repo := newTestService(t)
		repo.EXPECT().UpdateLink(gomock.Any(), gomock.Any()).Return(int64(1), nil).Times(1)

		if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Duration: liveTimeLink}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	for _, tc := range []struct {
		name     string
		duration int
	}{
		{"negative", -1},
		{"above max", liveTimeLink + 1},
	} {
		t.Run("rejected/"+tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)

			n, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Duration: tc.duration})
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if n != 0 {
				t.Fatalf("want 0 affected, got %d", n)
			}
		})
	}
}

func TestUpdate_PassesRepoResultThrough(t *testing.T) {
	boom := errors.New("db down")
	for _, tc := range []struct {
		name  string
		n     int64
		err   error
		wantN int64
	}{
		{"updated", 1, nil, 1},
		{"nothing updated", 0, nil, 0},
		{"not found", 0, ErrNotFound, 0},
		{"db error", 0, boom, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newTestService(t)
			repo.EXPECT().UpdateLink(gomock.Any(), gomock.Any()).Return(tc.n, tc.err).Times(1)

			n, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Monet_enabled: boolPtr(false)})
			if n != tc.wantN {
				t.Fatalf("n=%d, want %d", n, tc.wantN)
			}
			if !errors.Is(err, tc.err) {
				t.Fatalf("err=%v, want %v", err, tc.err)
			}
		})
	}
}

func TestUpdate_ContextHasDeadline(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().
		UpdateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ *PatchLink) (int64, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("repo must receive a context with a timeout")
			}
			return 1, nil
		})

	if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Monet_enabled: boolPtr(true)}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Owner and code must reach the repository unchanged:
// SQL uses them to ensure a user cannot modify someone else's link.
func TestUpdate_ForwardsOwnerAndCode(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().
		UpdateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *PatchLink) (int64, error) {
			if l.Owner_id != owner || l.Code != "abc" {
				t.Errorf("got owner=%v code=%q, want owner=%v code=abc", l.Owner_id, l.Code, owner)
			}
			return 1, nil
		})

	if _, err := svc.Update(context.Background(), &PatchLink{Code: "abc", Owner_id: owner, Monet_enabled: boolPtr(true)}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ---------- CreateLink ----------

func TestCreateLink_Success(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(nil).Times(1)

	got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || len(got.Code) != 7 {
		t.Fatalf("want link with 7-char code, got %+v", got)
	}
	if got.Expires_at != nil {
		t.Fatalf("Expires_at must be nil without duration, got %v", got.Expires_at)
	}
}

func TestCreateLink_ForwardsOwnerAndFields(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().
		CreateLink(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, l *Link) error {
			if l.Owner_id != owner {
				t.Errorf("Owner_id=%v, want %v", l.Owner_id, owner)
			}
			if l.Orig_url != "https://example.com" || !l.Monet_enabled {
				t.Errorf("fields were changed on the way: %+v", l)
			}
			if len(l.Code) != 7 {
				t.Errorf("code must be generated before the repository call, got %q", l.Code)
			}
			return nil
		})

	if _, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com", Monet_enabled: true}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateLink_URLValidation(t *testing.T) {
	for _, tc := range invalidURLs {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)

			got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: tc.url})
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if got != nil {
				t.Fatalf("want nil link, got %+v", got)
			}
		})
	}
}

func TestCreateLink_Duration(t *testing.T) {
	t.Run("positive sets expires_at", func(t *testing.T) {
		svc, repo := newTestService(t)
		before := time.Now()
		repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(nil).Times(1)

		got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com", Duration: 600})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		requireExpiresAround(t, got.Expires_at, 600*time.Second, before)
	})

	t.Run("max boundary is allowed", func(t *testing.T) {
		svc, repo := newTestService(t)
		repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(nil).Times(1)

		if _, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com", Duration: liveTimeLink}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	for _, tc := range []struct {
		name     string
		duration int
	}{
		{"negative", -1},
		{"above max", liveTimeLink + 1},
	} {
		t.Run("rejected/"+tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)

			got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com", Duration: tc.duration})
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if got != nil {
				t.Fatalf("want nil link, got %+v", got)
			}
		})
	}
}

func TestCreateLink_RetriesOnCodeCollision(t *testing.T) {
	svc, repo := newTestService(t)

	repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(ErrCodeTaken).Times(2)
	repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(nil).Times(1)

	got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.Code == "" {
		t.Fatalf("want created link with code, got %+v", got)
	}
}

func TestCreateLink_GivesUpAfter5Collisions(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(ErrCodeTaken).Times(5)

	got, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com"})
	if !errors.Is(err, ErrCodeTaken) {
		t.Fatalf("want ErrCodeTaken, got %v", err)
	}
	if got != nil {
		t.Fatalf("want nil link, got %+v", got)
	}
}

func TestCreateLink_OtherRepoErrorStopsImmediately(t *testing.T) {
	svc, repo := newTestService(t)
	boom := errors.New("db down")
	repo.EXPECT().CreateLink(gomock.Any(), gomock.Any()).Return(boom).Times(1)

	_, err := svc.CreateLink(context.Background(), &Link{Owner_id: owner, Orig_url: "https://example.com"})
	if !errors.Is(err, boom) {
		t.Fatalf("want %v, got %v", boom, err)
	}
}

// ---------- GetLinkInfo ----------

func TestGetLinkInfo(t *testing.T) {
	past := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Hour)
	boom := errors.New("db down")

	tests := []struct {
		name     string
		repoLink *Link
		repoErr  error
		wantErr  error
		wantLink bool
	}{
		{"no expiration", &Link{Code: "abc", Orig_url: "https://example.com"}, nil, nil, true},
		{"not expired yet", &Link{Code: "abc", Orig_url: "https://example.com", Expires_at: &future}, nil, nil, true},
		{"expired", &Link{Code: "abc", Orig_url: "https://example.com", Expires_at: &past}, nil, ErrExpired, false},
		{"not found", nil, ErrNotFound, ErrNotFound, false},
		{"db error", nil, boom, boom, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newTestService(t)
			repo.EXPECT().GetByCode(gomock.Any(), "abc").Return(tc.repoLink, tc.repoErr).Times(1)

			got, err := svc.GetLinkInfo(context.Background(), "abc")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v, want %v", err, tc.wantErr)
			}
			if tc.wantLink && got == nil {
				t.Fatalf("want link, got nil")
			}
			if !tc.wantLink && got != nil {
				t.Fatalf("want nil link, got %+v", got)
			}
		})
	}
}

// ---------- Delete ----------

func TestDelete(t *testing.T) {
	boom := errors.New("db down")
	for _, tc := range []struct {
		name string
		n    int64
		err  error
	}{
		{"deleted", 1, nil},
		{"nothing deleted", 0, nil},
		{"not found", 0, ErrNotFound},
		{"db error", 0, boom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newTestService(t)
			repo.EXPECT().
				DeleteLinks(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, l *Link) (int64, error) {
					if l.Code != "abc" || l.Owner_id != owner {
						t.Errorf("got code=%q owner=%v, want code=abc owner=%v", l.Code, l.Owner_id, owner)
					}
					return tc.n, tc.err
				}).
				Times(1)

			n, err := svc.Delete(context.Background(), &Link{Code: "abc", Owner_id: owner})
			if n != tc.n {
				t.Fatalf("n=%d, want %d", n, tc.n)
			}
			if !errors.Is(err, tc.err) {
				t.Fatalf("err=%v, want %v", err, tc.err)
			}
		})
	}
}

func TestDelete_ContextHasDeadline(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().
		DeleteLinks(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ *Link) (int64, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("repo must receive a context with a timeout")
			}
			return 1, nil
		})

	if _, err := svc.Delete(context.Background(), &Link{Code: "abc", Owner_id: owner}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ---------- clean / Cleaner ----------

func TestClean(t *testing.T) {
	boom := errors.New("db down")
	for _, tc := range []struct {
		name string
		n    int64
		err  error
	}{
		{"nothing to delete", 0, nil},
		{"deleted some", 2, nil},
		{"repo error", 0, boom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newTestService(t)
			repo.EXPECT().DeleteExpired(gomock.Any()).Return(tc.n, tc.err).Times(1)

			if err := svc.clean(context.Background()); !errors.Is(err, tc.err) {
				t.Fatalf("err=%v, want %v", err, tc.err)
			}
		})
	}
}

func TestCleaner_StopsOnContextCancel(t *testing.T) {
	svc, repo := newTestService(t)
	repo.EXPECT().DeleteExpired(gomock.Any()).Return(int64(0), nil).AnyTimes()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Cleaner(ctx, time.Hour)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Cleaner did not stop after context cancel")
	}
}