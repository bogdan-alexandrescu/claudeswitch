package main

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bogdan-alexandrescu/claudeswitch/internal/state"
	"github.com/bogdan-alexandrescu/claudeswitch/internal/usage"
)

// Phase 1 S and G (owner decisions 2026-10-21), the plugin's hooks around
// claude.ai tool calls, `claudeswitch hook pre|post`:
//
//   - S. After a switch, Claude Code's claude.ai tools act as the previous
//     account for up to about half a minute (GROUND_TRUTH §55). Before a
//     Claude in Chrome, Artifact or Docs call, the hook waits until
//     settle_after_swap (45s) after the profile's last switch, then lets the
//     call go on through the normal flow: it never answers a permission.
//   - G. After a publish, the hook records which account owns the artifact.
//     Before a call on it while another account is live, it refuses, with
//     whose it is and what to do: `cs use <owner>` when that account has
//     room, or publish a new artifact.

const hookTOML = `priority = ["a", "b"]

[[account]]
id           = "a"
account_uuid = "ua"
org_id       = "oa"

[[account]]
id           = "b"
account_uuid = "ub"
org_id       = "oa"
`

var hookClock = time.Date(2026, 10, 21, 20, 0, 0, 0, time.UTC)

// hookWorld is the default profile live on b, switched to it switchedAgo
// before hookClock, with a at aPct of its session window. The clock stands
// still unless the hook sleeps; every sleep is recorded.
func hookWorld(t *testing.T, switchedAgo time.Duration, aPct float64) (cfg string, sleeps *[]time.Duration) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	setCCDir(t, "")
	cfg = writeConfig(t, hookTOML)
	st, err := state.Load("", "default")
	if err != nil {
		t.Fatal(err)
	}
	five, seven := aPct, 20.0
	reset := hookClock.Add(2 * time.Hour)
	st.Get("a").Last = &usage.Usage{FiveHour: usage.Window{Utilization: &five, ResetsAt: &reset},
		SevenDay: usage.Window{Utilization: &seven, ResetsAt: &reset}, FetchedAt: hookClock}
	st.Get("a").LastAt = hookClock
	st.Get("b")
	st.Default().SetActive("b")
	st.Default().LastSwitch = hookClock.Add(-switchedAgo)
	st.Default().LastFrom = "a"
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	now := hookClock
	var slept []time.Duration
	oldNow, oldSleep := hookNow, hookSleep
	t.Cleanup(func() { hookNow, hookSleep = oldNow, oldSleep })
	hookNow = func() time.Time { return now }
	hookSleep = func(d time.Duration) { slept = append(slept, d); now = now.Add(d) }
	return cfg, &slept
}

func runHookT(t *testing.T, cfg, verb, payload string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runHook([]string{verb}, strings.NewReader(payload), &out, &errOut, cfg)
	return out.String(), errOut.String(), code
}

func preCall(tool, input string) string {
	return `{"hook_event_name":"PreToolUse","session_id":"s1","tool_name":"` + tool + `","tool_input":` + input + `}`
}

// S: a claude.ai call ten seconds after a switch waits the other 35.
func TestThePreHookWaitsOutTheSettleAfterASwitch(t *testing.T) {
	for _, tool := range []string{"Artifact", "ArtifactComments", "ArtifactData",
		"mcp__claude_ai_Claude_Docs__read", "mcp__claude-in-chrome__navigate"} {
		cfg, sleeps := hookWorld(t, 10*time.Second, 40)
		out, _, code := runHookT(t, cfg, "pre", preCall(tool, `{"action":"list"}`))
		if code != 0 || out != "" {
			t.Fatalf("%s: code %d out %q; a wait answers nothing", tool, code, out)
		}
		if len(*sleeps) != 1 || (*sleeps)[0] != 35*time.Second {
			t.Fatalf("%s: slept %v, want 35s", tool, *sleeps)
		}
	}
}

// Nothing waits long after a switch, for another tool, for another event, or
// with settle_after_swap = 0.
func TestThePreHookDoesNotWaitWhenThereIsNothingToSettle(t *testing.T) {
	cfg, sleeps := hookWorld(t, time.Minute, 40)
	runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"list"}`))
	cfg2, sleeps2 := hookWorld(t, 10*time.Second, 40)
	runHookT(t, cfg2, "pre", preCall("Bash", `{"command":"ls"}`))
	runHookT(t, cfg2, "pre", preCall("mcp__claude_ai_Notion__search", `{}`))
	runHookT(t, cfg2, "pre", strings.Replace(preCall("Artifact", `{}`), "PreToolUse", "PostToolUse", 1))
	if len(*sleeps) != 0 || len(*sleeps2) != 0 {
		t.Fatalf("slept %v and %v", *sleeps, *sleeps2)
	}
	cfg3, sleeps3 := hookWorld(t, 10*time.Second, 40)
	if err := os.WriteFile(cfg3, []byte("settle_after_swap = \"0s\"\n"+hookTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	runHookT(t, cfg3, "pre", preCall("Artifact", `{"action":"list"}`))
	if len(*sleeps3) != 0 {
		t.Fatalf("settle_after_swap = 0 slept %v", *sleeps3)
	}
}

// A switch made while it waits starts the wait again.
func TestThePreHookWaitsOnceMoreForASwitchDuringItsWait(t *testing.T) {
	cfg, sleeps := hookWorld(t, 40*time.Second, 40)
	first := true
	inner := hookSleep
	hookSleep = func(d time.Duration) {
		inner(d)
		if first {
			first = false
			st, _ := state.Load("", "default")
			st.Default().SetActive("a")
			st.Default().LastSwitch = hookNow().Add(-2 * time.Second)
			_ = st.Save()
		}
	}
	runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"list"}`))
	if len(*sleeps) != 2 || (*sleeps)[0] != 5*time.Second || (*sleeps)[1] != 43*time.Second {
		t.Fatalf("slept %v, want 5s then 43s", *sleeps)
	}
}

func postPublish(input, response string) string {
	return `{"hook_event_name":"PostToolUse","session_id":"s1","tool_name":"Artifact","tool_input":` + input +
		`,"tool_response":` + response + `}`
}

// G: a publish is recorded for the live account, by id and by the session's
// file path.
func TestThePostHookRecordsWhoPublished(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	_, _, code := runHookT(t, cfg, "post", postPublish(`{"file_path":"/w/page.html"}`,
		`{"artifact_id":"abc","url":"https://claude.ai/code/artifact/abc","path":"/w/page.html","owned":true}`))
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	got, ok, err := state.ArtifactOwner("abc")
	if err != nil || !ok || got.Account != "b" || got.Seat != "ub@oa" || got.Session != "s1" ||
		got.Path != "/w/page.html" || !got.At.Equal(hookClock) {
		t.Fatalf("recorded %+v %v %v", got, ok, err)
	}

	// A result given as text still names its URL.
	runHookT(t, cfg, "post", postPublish(`{"file_path":"/w/two.html","action":"publish"}`,
		`"Published https://claude.ai/code/artifact/def to the gallery."`))
	if got, ok, _ := state.ArtifactOwner("def"); !ok || got.Account != "b" {
		t.Fatalf("from text: %+v %v", got, ok)
	}
}

// Nothing is recorded when the owner is not certain (a switch within the
// settle window, so the call may have gone out as the account before), nor
// for an asset upload or any other action.
func TestThePostHookRecordsOnlyACertainPublish(t *testing.T) {
	cfg, _ := hookWorld(t, 10*time.Second, 40)
	runHookT(t, cfg, "post", postPublish(`{"file_path":"/w/page.html"}`, `{"url":"https://claude.ai/code/artifact/abc"}`))
	cfg2, _ := hookWorld(t, time.Minute, 40)
	runHookT(t, cfg2, "post", postPublish(`{"file_path":"/w/i.png","asset":true,"url":"https://claude.ai/code/artifact/abc"}`,
		`{"url":"https://claude.ai/code/artifact/abc/assets/1"}`))
	runHookT(t, cfg2, "post", postPublish(`{"action":"read","url":"https://claude.ai/code/artifact/abc"}`,
		`{"url":"https://claude.ai/code/artifact/abc"}`))
	if got, ok, _ := state.ArtifactOwner("abc"); ok {
		t.Fatalf("recorded %+v", got)
	}
}

func record(t *testing.T, a state.Artifact) {
	t.Helper()
	if err := state.RecordArtifact(a); err != nil {
		t.Fatal(err)
	}
}

func denial(t *testing.T, out string) string {
	t.Helper()
	var r struct {
		Hook struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Hook.Event != "PreToolUse" || r.Hook.Decision != "deny" {
		t.Fatalf("not a denial: %q (%v)", out, err)
	}
	return r.Hook.Reason
}

// guardNote is the context a pre hook adds to a call it lets go on.
func guardNote(t *testing.T, out string) string {
	t.Helper()
	var r struct {
		Hook struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Context  string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Hook.Event != "PreToolUse" ||
		r.Hook.Decision != "" || r.Hook.Context == "" {
		t.Fatalf("not a note on a call that goes on: %q (%v)", out, err)
	}
	return r.Hook.Context
}

// G, as corrected 2026-12-01: claude.ai lets an account an artifact was
// shared with read it, and one given edit access publish to it, and the plugin
// cannot see who it was shared with. So a call on a's artifact while b is
// live goes on, to be answered by claude.ai, and Claude is told whose it is
// and the way back if claude.ai refuses. A share link (?sk=) is the same
// artifact.
func TestThePreHookLetsACallOnAnotherAccountsArtifactGoOn(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", URL: "https://claude.ai/code/artifact/abc", Account: "a", Seat: "ua@oa", At: hookClock})
	for _, call := range []string{
		preCall("Artifact", `{"url":"https://claude.ai/code/artifact/abc","file_path":"/w/page.html"}`),
		preCall("Artifact", `{"action":"read","url":"https://claude.ai/code/artifact/abc"}`),
		preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/abc?sk=k3y"}`),
		preCall("Artifact", `{"action":"pin","url":"https://claude.ai/code/artifact/abc"}`),
		preCall("ArtifactComments", `{"url":"https://claude.ai/code/artifact/abc"}`),
		preCall("ArtifactData", `{"url":"https://claude.ai/code/artifact/abc","collection":"c"}`),
	} {
		out, _, code := runHookT(t, cfg, "pre", call)
		if code != 0 {
			t.Fatalf("code %d", code)
		}
		note := guardNote(t, out)
		for _, want := range []string{"published while a was live", "now uses b", "shared", "cs use a", "publish"} {
			if !strings.Contains(note, want) {
				t.Errorf("%s: note lacks %q: %s", call, want, note)
			}
		}
		if strings.Contains(note, "only the account that published an artifact read") {
			t.Errorf("%s: note says only the publisher can read it: %s", call, note)
		}
	}
}

// Deleting is the publisher's alone, so a delete of a's artifact while b is
// live is still refused, with `cs use a`.
func TestThePreHookRefusesDeletingAnotherAccountsArtifact(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"delete","url":"https://claude.ai/code/artifact/abc?sk=k3y"}`))
	why := denial(t, out)
	for _, want := range []string{"published while a was live", "delete", "now uses b", "cs use a"} {
		if !strings.Contains(why, want) {
			t.Errorf("reason lacks %q: %s", want, why)
		}
	}
	if strings.Contains(why, "publish it again") {
		t.Errorf("a delete is told to publish again: %s", why)
	}
}

// With no room on the owner, the way back is not offered.
func TestThePreHookOffersNoWayBackToAnOwnerWithoutRoom(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 97)
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	why := guardNote(t, func() string {
		out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/abc"}`))
		return out
	}())
	if strings.Contains(why, "cs use a") || !strings.Contains(why, "publish") || !strings.Contains(why, "no room") {
		t.Fatalf("reason: %s", why)
	}
}

// The owner's own calls, unknown artifacts and `open` go on.
func TestThePreHookLetsTheOwnersAndUnknownCallsGoOn(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "mine", Account: "b", Seat: "ub@oa", At: hookClock})
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	for _, call := range []string{
		preCall("Artifact", `{"action":"read","url":"https://claude.ai/code/artifact/mine"}`),
		preCall("Artifact", `{"action":"read","url":"https://claude.ai/code/artifact/unknown"}`),
		preCall("Artifact", `{"action":"open","url":"https://claude.ai/code/artifact/abc"}`),
		preCall("Artifact", `{"file_path":"/w/new.html"}`),
		preCall("mcp__claude-in-chrome__navigate", `{"url":"https://claude.ai/code/artifact/abc"}`),
	} {
		if out, _, code := runHookT(t, cfg, "pre", call); code != 0 || out != "" {
			t.Errorf("%s: code %d out %q", call, code, out)
		}
	}
}

// A file path is the conversation's handle on its artifact: a publish of the
// same path in the same session updates it, so it gets the note; another
// session's publish of that path makes a new one.
func TestThePreHookGuardsARepublishByPathInTheSameSessionOnly(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", Path: "/w/page.html", Session: "s1", Account: "a", Seat: "ua@oa", At: hookClock})
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"file_path":"/w/page.html"}`))
	guardNote(t, out)
	other := strings.Replace(preCall("Artifact", `{"file_path":"/w/page.html"}`), `"s1"`, `"s2"`, 1)
	if out, _, _ := runHookT(t, cfg, "pre", other); out != "" {
		t.Fatalf("another session's publish was refused: %q", out)
	}
}

// Owners are matched by seat, so a renamed account still owns its artifacts,
// and is named as it is called now.
func TestTheOwnerIsMatchedBySeatAcrossARename(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "old", Account: "b-before", Seat: "ub@oa", At: hookClock})
	record(t, state.Artifact{ID: "abc", Account: "a-before", Seat: "ua@oa", At: hookClock})
	if out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/old"}`)); out != "" {
		t.Fatalf("a renamed live account's own artifact was refused: %q", out)
	}
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/abc"}`))
	if why := guardNote(t, out); !strings.Contains(why, "while a was live") || strings.Contains(why, "a-before") {
		t.Fatalf("reason does not name a as it is called now: %s", why)
	}
}

// A guard waits out the settle first: the note is about the account the
// call will act as.
func TestThePreHookSettlesBeforeItGuards(t *testing.T) {
	cfg, sleeps := hookWorld(t, 10*time.Second, 40)
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/abc"}`))
	guardNote(t, out)
	if len(*sleeps) != 1 {
		t.Fatalf("slept %v before refusing, want the settle first", *sleeps)
	}
}

func TestTheHookIsQuiet(t *testing.T) {
	if !quietCommand("hook", []string{"pre"}) || !quietCommand("hook", []string{"post"}) {
		t.Fatal("the plugin's hooks are not quiet")
	}
}

// The plugin registers the hook before the claude.ai tools, with a timeout
// past the longest settle, and after a publish.
func TestPluginRegistersTheClaudeAIHooks(t *testing.T) {
	b, err := os.ReadFile("../../plugin/hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string  `json:"command"`
				Timeout float64 `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	find := func(event, verb string) (*regexp.Regexp, float64) {
		for _, g := range f.Hooks[event] {
			for _, h := range g.Hooks {
				if strings.Contains(h.Command, "claude-ai.sh") && strings.HasSuffix(strings.TrimSpace(h.Command), " "+verb) {
					return regexp.MustCompile(g.Matcher), h.Timeout
				}
			}
		}
		t.Fatalf("no %s hook on %s", verb, event)
		return nil, 0
	}
	pre, timeout := find("PreToolUse", "pre")
	for _, tool := range []string{"Artifact", "ArtifactComments", "ArtifactData", "mcp__claude_ai_Claude_Docs__batch",
		"mcp__claude-in-chrome__navigate"} {
		if !pre.MatchString(tool) {
			t.Errorf("pre does not run before %s", tool)
		}
	}
	for _, tool := range []string{"Bash", "Artifacts", "mcp__claude_ai_Notion__search", "Agent"} {
		if pre.MatchString(tool) {
			t.Errorf("pre runs before %s", tool)
		}
	}
	if timeout <= 300 {
		t.Errorf("pre's timeout %vs does not exceed the longest settle, 5m", timeout)
	}
	post, _ := find("PostToolUse", "post")
	if !post.MatchString("Artifact") || post.MatchString("ArtifactData") || post.MatchString("Bash") {
		t.Errorf("post matcher %q", post)
	}
	if _, err := os.Stat("../../plugin/hooks/claude-ai.sh"); err != nil {
		t.Error(err)
	}
}

// An owner no longer set up here cannot be switched to: only the new
// artifact is offered.
func TestThePreHookOffersNoWayBackToAnOwnerNoLongerSetUp(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", Account: "gone", Seat: "ug@og", At: hookClock})
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"read","url":"https://claude.ai/artifact/abc"}`))
	why := guardNote(t, out)
	if strings.Contains(why, "cs use") || !strings.Contains(why, "no longer set up") || !strings.Contains(why, "publish") {
		t.Fatalf("reason: %s", why)
	}
}

// Phase 3 C1 (owner decision 2026-10-22): claude.ai shows an artifact only
// to its owner, so opening another account's in the browser Claude in Chrome
// reaches shows "This artifact is private". When the live account has a
// Chrome profile of its own, that browser is signed in as the live account
// (GROUND_TRUTH §45), and a navigation to another account's artifact is
// refused, as G refuses the Artifact tools. A browser shared by several
// accounts is signed in as one of them, nobody knows which: nothing is
// refused there. Corrected 2026-12-01: an artifact a shared with b opens
// there too, so the navigation goes on, with a note in place of the refusal.

// chromeFor maps accounts to Chrome profile folders in the hook world.
func chromeFor(t *testing.T, dirs map[string]string) {
	t.Helper()
	st, err := state.Load("", "default")
	if err != nil {
		t.Fatal(err)
	}
	for id, dir := range dirs {
		st.SetChrome(id, dir, hookClock)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestThePreHookNotesOpeningAnotherAccountsArtifactInItsOwnBrowser(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	chromeFor(t, map[string]string{"a": "claudeswitch-a", "b": "claudeswitch-b"})
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	for _, call := range []string{
		preCall("mcp__claude-in-chrome__navigate", `{"url":"https://claude.ai/code/artifact/abc"}`),
		preCall("mcp__claude-in-chrome__navigate", `{"url":"claude.ai/artifact/abc","tabId":7}`),
		preCall("mcp__claude-in-chrome__browser_batch",
			`{"actions":[{"tool":"navigate","input":{"tabId":7,"url":"https://claude.ai/code/artifact/abc"}}]}`),
	} {
		out, _, code := runHookT(t, cfg, "pre", call)
		if code != 0 {
			t.Fatalf("code %d", code)
		}
		why := guardNote(t, out)
		for _, want := range []string{"published while a was live", "shared", "b's browser", "cs use a"} {
			if !strings.Contains(why, want) {
				t.Errorf("%s: reason lacks %q: %s", call, want, why)
			}
		}
		if strings.Contains(why, "publish it again") {
			t.Errorf("a navigation is told to publish: %s", why)
		}
	}
}

func TestThePreHookLetsANavigationGoOnWhenTheBrowserIsNotTheLiveAccountsAlone(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock})
	nav := preCall("mcp__claude-in-chrome__navigate", `{"url":"https://claude.ai/code/artifact/abc"}`)
	if out, _, _ := runHookT(t, cfg, "pre", nav); out != "" {
		t.Fatalf("no Chrome profile mapped, refused: %q", out)
	}
	chromeFor(t, map[string]string{"a": "Profile 25", "b": "Profile 25"})
	if out, _, _ := runHookT(t, cfg, "pre", nav); out != "" {
		t.Fatalf("a shared Chrome profile, refused: %q", out)
	}
	chromeFor(t, map[string]string{"a": "claudeswitch-a", "b": "claudeswitch-b"})
	for _, call := range []string{
		preCall("mcp__claude-in-chrome__navigate", `{"url":"https://example.com/artifact/abc"}`),
		preCall("mcp__claude-in-chrome__navigate", `{"url":"https://claude.ai/code/artifact/unknown"}`),
		preCall("mcp__claude-in-chrome__computer", `{"action":"screenshot"}`),
	} {
		if out, _, _ := runHookT(t, cfg, "pre", call); out != "" {
			t.Errorf("%s refused: %q", call, out)
		}
	}
	record(t, state.Artifact{ID: "mine", Account: "b", Seat: "ub@oa", At: hookClock})
	if out, _, _ := runHookT(t, cfg, "pre", preCall("mcp__claude-in-chrome__navigate",
		`{"url":"https://claude.ai/code/artifact/mine"}`)); out != "" {
		t.Fatalf("the live account's own artifact refused: %q", out)
	}
}

// Owner decision 2026-10-23 (instead of moving tabs between Chrome
// profiles): on a session's first Claude in Chrome call after its profile
// switched accounts, the plugin's hook tells Claude what changed (from which
// account to which, and which Chrome profile a new connection reaches) and
// to reopen the pages it needs there if its tabs are gone. It adds context
// only: no refusal, no permission answer. A session's first call ever, or a
// call with no switch since the last, says nothing.
func TestThePreHookTellsClaudeItsBrowserMovedAfterASwitch(t *testing.T) {
	cfg, _ := hookWorld(t, time.Hour, 40) // live b since an hour ago, from a
	chromeFor(t, map[string]string{"a": "claudeswitch-a", "b": "claudeswitch-b"})
	call := preCall("mcp__claude-in-chrome__navigate", `{"url":"https://example.com"}`)
	// First call of the session: nothing to say.
	if out, _, _ := runHookT(t, cfg, "pre", call); out != "" {
		t.Fatalf("first call said %q", out)
	}
	// Then the profile switches to a (after that first call).
	st, _ := state.Load("", "default")
	st.Default().SetActive("a")
	st.Default().LastFrom = "b"
	st.Default().LastSwitch = hookClock.Add(time.Minute)
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	old := hookNow
	hookNow = func() time.Time { return hookClock.Add(10 * time.Minute) }
	t.Cleanup(func() { hookNow = old })
	out, _, code := runHookT(t, cfg, "pre", call)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var r struct {
		Hook struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Context  string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Hook.Event != "PreToolUse" || r.Hook.Decision != "" {
		t.Fatalf("not context alone: %q (%v)", out, err)
	}
	for _, want := range []string{"from b to a", "claudeswitch-a", "claudeswitch-b", "reopen"} {
		if !strings.Contains(r.Hook.Context, want) {
			t.Errorf("context lacks %q: %s", want, r.Hook.Context)
		}
	}
	// Said once: the next call has nothing new.
	if out, _, _ := runHookT(t, cfg, "pre", call); out != "" {
		t.Fatalf("said again: %q", out)
	}
	// Another session's first call says nothing either.
	other := strings.Replace(call, `"s1"`, `"s2"`, 1)
	if out, _, _ := runHookT(t, cfg, "pre", other); out != "" {
		t.Fatalf("a new session was told: %q", out)
	}
}

// Accounts that share one Chrome profile moved nothing: the tabs are where
// they were, and nothing is said.
func TestThePreHookSaysNothingWhenTheAccountsShareABrowser(t *testing.T) {
	cfg, _ := hookWorld(t, time.Hour, 40)
	chromeFor(t, map[string]string{"a": "Default", "b": "Default"})
	call := preCall("mcp__claude-in-chrome__tabs_context_mcp", `{}`)
	if out, _, _ := runHookT(t, cfg, "pre", call); out != "" {
		t.Fatalf("first call said %q", out)
	}
	st, _ := state.Load("", "default")
	st.Default().SetActive("a")
	st.Default().LastFrom = "b"
	st.Default().LastSwitch = hookClock.Add(time.Minute)
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	old := hookNow
	hookNow = func() time.Time { return hookClock.Add(10 * time.Minute) }
	t.Cleanup(func() { hookNow = old })
	if out, _, _ := runHookT(t, cfg, "pre", call); out != "" {
		t.Fatalf("a shared browser was reported moved: %q", out)
	}
}

// A writer's republish of a's artifact goes on while b is live; the record
// still names a, so a later delete from b is refused as a's, and a's own
// calls stay a's.
func TestAWritersRepublishLeavesTheArtifactThePublishers(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	record(t, state.Artifact{ID: "abc", Account: "a", Seat: "ua@oa", At: hookClock.Add(-time.Hour)})
	runHookT(t, cfg, "post", postPublish(`{"url":"https://claude.ai/code/artifact/abc","file_path":"/w/page.html"}`,
		`{"artifact_id":"abc","url":"https://claude.ai/code/artifact/abc","path":"/w/page.html"}`))
	if got, ok, _ := state.ArtifactOwner("abc"); !ok || got.Account != "a" {
		t.Fatalf("after b's republish the owner is %+v %v, want a", got, ok)
	}
	out, _, _ := runHookT(t, cfg, "pre", preCall("Artifact", `{"action":"delete","url":"https://claude.ai/code/artifact/abc"}`))
	if why := denial(t, out); !strings.Contains(why, "while a was live") {
		t.Fatalf("the delete names the wrong publisher: %s", why)
	}
}

// A publish that names a url updates an artifact that already exists, so the
// live account need not be its publisher: one the plugin never recorded is
// not recorded then, under whoever is live.
func TestAPublishToAnUnrecordedArtifactRecordsNoPublisher(t *testing.T) {
	cfg, _ := hookWorld(t, time.Minute, 40)
	runHookT(t, cfg, "post", postPublish(`{"url":"https://claude.ai/code/artifact/xyz","file_path":"/w/page.html"}`,
		`{"artifact_id":"xyz","url":"https://claude.ai/code/artifact/xyz","path":"/w/page.html"}`))
	if got, ok, _ := state.ArtifactOwner("xyz"); ok {
		t.Fatalf("recorded %+v as its publisher", got)
	}
}
