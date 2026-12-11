package policy

import (
	"testing"
	"time"

	"github.com/bogdan-alexandrescu/claudeswitch/internal/state"
)

// A profile whose login Claude Code ended has no active account, and "no
// active account yet" takes the best one: the daemon would sign the profile
// back in by itself. A signed-out profile is watched, never rotated, as one
// that was never logged in is; signing in is the person's to do.
func TestDecideNeverSignsASignedOutProfileBackIn(t *testing.T) {
	s := st("", map[string]*state.Account{
		"work-a": reading(1, 1, now.Add(time.Hour)),
	})
	live := s.Profile(state.DefaultProfile)
	live.SetSignedOut()
	d := Decide(Input{Cfg: cfg(), Now: now, Pool: []string{"work-a"}, St: s, Live: live})
	// Not a Wait either: that announces "nowhere to rotate to, every account
	// is out", which sent a false alarm for a profile that is merely signed out.
	if d.Kind != Stay {
		t.Fatalf("got %v, want it left alone (stay): the profile is signed out", d)
	}
}

// Establishing an account there, by a swap or a hand login, ends that.
func TestSetActiveEndsSignedOut(t *testing.T) {
	var ps state.ProfileState
	ps.SetSignedOut()
	ps.SetActive("work-a")
	if ps.SignedOut || ps.Active != "work-a" {
		t.Fatalf("after SetActive: signed out %v, active %q", ps.SignedOut, ps.Active)
	}
}
