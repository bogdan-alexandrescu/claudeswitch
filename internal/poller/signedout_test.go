package poller

import (
	"context"
	"errors"
	"testing"

	"github.com/bogdan-alexandrescu/claudeswitch/internal/keychain"
)

// endedItem is a live item as Claude Code leaves it when it ends a login: in
// place, with no access token and no refresh token.
type endedItem struct{}

func (endedItem) Name() string { return "ended-item" }
func (endedItem) Read() (*keychain.Blob, error) {
	return &keychain.Blob{ClaudeAIOAuth: &keychain.OAuth{Scopes: []string{"user:inference"}}}, nil
}
func (endedItem) Write(*keychain.Blob) error { return nil }

// A profile whose login Claude Code ended holds no account. Its poll sent the
// empty token to the usage API every time (a refusal, and a strike), and state
// went on recording the last account as live there, so no other profile could
// have it (observed 2026-12-11: work's login had ended, and status still said
// its last account was "in use by work").
func TestPollActiveInRecordsASignedOutProfile(t *testing.T) {
	p, api := testPoller()
	ps := p.st.Profile("work")
	ps.SetActive("x")
	ps.LiveKey, ps.LiveOrg = "key", "org"
	p.SetLive("work", endedItem{})

	_, err := p.PollActiveIn(context.Background(), "work")
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v, want ErrSignedOut", err)
	}
	if len(api.calls) != 0 {
		t.Errorf("calls made with a signed-out item: %v, want none", api.calls)
	}
	if ps.Active != "" || !ps.SignedOut || ps.LiveKey != "" || ps.LiveOrg != "" {
		t.Errorf("state after = active %q, signed out %v, key %q, org %q; want nothing live and signed out",
			ps.Active, ps.SignedOut, ps.LiveKey, ps.LiveOrg)
	}
}
