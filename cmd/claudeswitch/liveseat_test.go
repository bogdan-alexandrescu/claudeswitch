package main

import (
	"context"
	"testing"
	"time"

	"github.com/bogdan-alexandrescu/claudeswitch/internal/config"
	"github.com/bogdan-alexandrescu/claudeswitch/internal/keychain"
	"github.com/bogdan-alexandrescu/claudeswitch/internal/state"
)

type seatRecorder struct {
	known   map[string]string // what the check was told
	proved  map[string]string // what its lookups proved
	holders map[string]string // which account each live token is attributed to
}

func (r *seatRecorder) HoldsAccountWhy(context.Context, keychain.Live, string, string) (bool, bool, time.Time) {
	return false, true, time.Time{}
}
func (r *seatRecorder) KnowSeat(key, seat string) {
	if key != "" && seat != "" {
		r.known[key] = seat
	}
}
func (r *seatRecorder) ProvedSeat(key string) string { return r.proved[key] }
func (r *seatRecorder) KnowHolder(key, id string) {
	if r.holders == nil {
		r.holders = map[string]string{}
	}
	r.holders[key] = id
}

// The §3 check hands the checker the seat proved behind each profile's live
// token, and records what its own lookups prove, so the answer outlives the
// token's expiry and this process.
func TestLiveElsewhereCarriesProvedSeats(t *testing.T) {
	st := &state.State{Profiles: map[string]*state.ProfileState{
		"work":    {Active: "work-team", LiveKey: "k-work", SeatKey: "k-work", Seat: "uw@org"},
		"other":   {Active: "lab", LiveKey: "k-other"},
		"default": {Active: "personal"},
	}}
	r := &seatRecorder{known: map[string]string{}, proved: map[string]string{"k-other": "uo@org"}}
	liveElsewhereOf(context.Background(), r, &config.Config{}, st, "default", nil, "research")
	if r.known["k-work"] != "uw@org" || len(r.known) != 1 {
		t.Fatalf("known seats = %v, want only work's", r.known)
	}
	if r.holders["k-work"] != "work-team" || r.holders["k-other"] != "lab" {
		t.Errorf("holders = %v, want each profile's live token with its account", r.holders)
	}
	if o := st.Profiles["other"]; o.SeatKey != "k-other" || o.Seat != "uo@org" {
		t.Errorf("other's proved seat = (%q, %q), want what the lookup proved", o.SeatKey, o.Seat)
	}
}
