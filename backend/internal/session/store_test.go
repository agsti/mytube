package session

import (
	"testing"
	"time"
)

func TestExpiresAtUsesEarlierUpstreamDeadline(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	got := ExpiresAt(
		"https://rr.example/v?expire=1700001000",
		"https://rr.example/a?expire=1700000500",
		now,
	)
	if !got.Equal(time.Unix(1700000500, 0)) {
		t.Fatalf("expires %s", got)
	}
}

func TestExpiresAtFallsBackWithoutQuery(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	got := ExpiresAt("https://rr.example/v", "https://rr.example/a", now)
	if !got.Equal(now.Add(5 * time.Hour)) {
		t.Fatalf("expires %s", got)
	}
}

func TestStoreDropsExpiredSession(t *testing.T) {
	store := NewStore()
	store.Put(Session{ID: "gone", Expires: time.Now().Add(-time.Second)})
	if _, ok := store.Get("gone"); ok {
		t.Fatal("expired session was returned")
	}
}
