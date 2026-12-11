package vault

import (
	"context"
	"testing"
	"time"

	"github.com/bogdan-alexandrescu/claudeswitch/internal/keychain"
	"github.com/bogdan-alexandrescu/claudeswitch/internal/usage"
)

func expiredItem(name, token string) *recordingItem {
	return &recordingItem{name: name, blob: &keychain.Blob{ClaudeAIOAuth: &keychain.OAuth{
		AccessToken: token, RefreshToken: "r-" + token,
		ExpiresAt: time.Now().Add(-time.Hour).UnixMilli()}}}
}

// A token's seat never changes. An expired live token is never asked with
// (R2), so a quiet profile whose login had died refused every account of its
// organization in every other profile until Claude Code emptied the item
// (2026-12-11). The seat an identity lookup proved for that token while it
// still answered settles the question, with no call.
func TestHoldsAccountWhySettlesAnExpiredTokenByItsProvedSeat(t *testing.T) {
	v, ep := testVaultWith(t, map[string]*keychain.Blob{
		"x": vaulted("x-vaulted", "ux@org"), "w": vaulted("w-vaulted", "uw@org")}, nil, nil)
	// Without it: unknown.
	if _, known, _ := v.HoldsAccountWhy(context.Background(), expiredItem("b", "w-live"), "x", "ux@org"); known {
		t.Fatal("setup: an expired token of the same organization must be unknown before its seat is proved")
	}
	v.KnowSeat(usage.CredKey("w-live"), "uw@org")
	holds, known, at := v.HoldsAccountWhy(context.Background(), expiredItem("b", "w-live"), "x", "ux@org")
	if holds || !known || !at.IsZero() {
		t.Fatalf("(holds %v, known %v, retry %v); a token proved to be uw's cannot hold ux's account", holds, known, at)
	}
	// The proved seat's own account is held, and that is known too.
	if holds, known, _ := v.HoldsAccountWhy(context.Background(), expiredItem("b", "w-live"), "w", "uw@org"); !holds || !known {
		t.Errorf("(holds %v, known %v) for the proved seat's own account, want held and known", holds, known)
	}
	// Another token is another question.
	if _, known, _ := v.HoldsAccountWhy(context.Background(), expiredItem("b", "w-other"), "x", "ux@org"); known {
		t.Error("a seat proved for one token must not answer for another")
	}
	if ep.profiles != 0 {
		t.Errorf("%d identity lookups, want 0: none can be made with an expired token", ep.profiles)
	}
}

// Every identity lookup that succeeds on a live token is remembered by the
// token's key, for the caller to record (ProvedSeat).
func TestASuccessfulLookupProvesTheTokensSeat(t *testing.T) {
	v, _ := testVaultWith(t, map[string]*keychain.Blob{"x": vaulted("x-vaulted", "ux@org")},
		nil, map[string]string{"w-live": "uw@org"})
	if got := v.ProvedSeat(usage.CredKey("w-live")); got != "" {
		t.Fatalf("proved seat before any lookup = %q", got)
	}
	if _, known, _ := v.HoldsAccountWhy(context.Background(), item("b", "w-live"), "x", "ux@org"); !known {
		t.Fatal("setup: the lookup should have settled it")
	}
	if got := v.ProvedSeat(usage.CredKey("w-live")); got != "uw@org" {
		t.Errorf("proved seat after the lookup = %q, want uw@org", got)
	}
}
