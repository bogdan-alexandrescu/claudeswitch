# cs and Claude Code

The commands Claude Code itself runs (the status line and the session-start context), the usage and history reports, what Claude Code reads from `~/.claude` and each profile (`claude show`, `claude write`, `claude plugin`), and the plugin's `/cs` commands.

See also: [cs status](status.md) · [cs chrome](chrome.md) · [setup](setup.md) · [GUIDE → Inside Claude Code](../GUIDE.md#inside-claude-code) · [GUIDE → Sessions that span accounts](../GUIDE.md#sessions-that-span-accounts)

## Synopsis

```
cs statusline                  [--config PATH]
cs statusline install          [--force]
cs statusline uninstall
cs context                     [--config PATH]
cs session                     [--since DURATION] [--profile NAME] [--detail] [--json] [--config PATH]
cs history                     [--days N] [--profile NAME] [--config PATH]
cs history --usage             [--days N] [--json] [--config PATH]
cs audit                       [-n N] [--kind KIND] [--since DURATION] [--json]
cs claude show                 [--profile NAME] [--json] [--config PATH]
cs claude write CLAUDE.md|settings.json [--profile NAME] [--if-unchanged SHA256] [--json]
cs claude plugin enable|disable <plugin> [--profile NAME] [--json]
```

Flags may come before or after the arguments. An unknown flag prints the
command's flag list and exits 2.

## cs statusline

One compact line for Claude Code's status line:

```
personal  session ▓▓░░░░░░░░ 24% 3h48m  ▸week ▓▓▓▓░░░░░░ 44% 4d15h
```

It is strictly read-only: no polling, no API calls, no keychain, no state
writes, so it is safe to run on every render. It shows the profile of the
session it runs in (found from that session's `CLAUDE_CONFIG_DIR`), and with
several profiles it starts with the profile's name, as in `work: work-team`.

- `▸` marks the window that binds. An arrow (`↑` or `↓`) after its figure
  shows which way it moved since the reading before.
- Each figure is coloured by band: below 60%, from 60%, from the profile's
  `switch_at`, and from its `hard_floor`.
- `~4h left` after the week is how many hours of use the account has left
  before its switch point at its speed (orange under an hour; `lasts to
  reset` when it outlasts its week, `∞ left` when it is not being spent;
  nothing when that is unknown or it is drained):
  [→ cs forecast](status.md#cs-forecast).
- A per-model weekly limit appears only when it binds or is at the weekly
  trigger.
- A refused account reads `personal  refused until 14:30  week ...`.
- After a switch is due the line says what happens next, and
  `· read 12m ago` means the readings have stopped moving.
- `· login lab3 ≠` means Claude Code in this profile is logged in as
  another account than the one it uses, so Claude in Chrome will not connect.
  Every swap lines the two up, and the daemon puts a stray one right on its
  next poll; `cs whoami --sync` does it now.
- `⚠ daemon outdated` at the end means the running daemon is older than this
  binary: restart it.

Colour is on unless `NO_COLOR` is set (to anything) or
`CLAUDESWITCH_NO_COLOR` is non-empty.

| flag | default | meaning |
|---|---|---|
| `--config PATH` | `~/.config/claudeswitch/config.toml` | the config file |

It never fails a prompt: an unreadable config prints nothing, and other
problems print a short `claudeswitch  ...` note (`no account selected`,
`no reading yet`, `this session's CLAUDE_CONFIG_DIR is no configured profile`).
Exit status is 0 in all those cases.

The bands, trend arrows and every message in detail:
[GUIDE → Status line](../GUIDE.md#status-line).

### cs statusline install / uninstall

`install` writes `"statusLine": {"type": "command", "command": "claudeswitch statusline"}`
to Claude Code's `settings.json` (`~/.claude/settings.json`, or the one in
`CLAUDE_CONFIG_DIR` when that is set). It keeps the order of your keys and
leaves a copy of the previous file as `settings.json.claudeswitch.bak`.

```
$ cs statusline install
  ✓ status line set in ~/.claude/settings.json (takes effect on the next render)
```

| flag | default | meaning |
|---|---|---|
| `--force` | off | `install` only: replace a status line that is not claudeswitch's |

Without `--force`, someone else's status line is left alone and `install`
fails, exit 1, with `... already has a status line (...); leaving it`. A
status line that already runs `claudeswitch statusline` or `cs statusline`
is reported as `nothing to do`.

`uninstall` removes the status line only if it is claudeswitch's; otherwise it
says `status line is not claudeswitch's (...); leaving it` and exits 0.

`cs setup` and `/cs setup` offer the same install.

## cs context

The lines the plugin's SessionStart hook hands Claude at the start of every
session:

```
[claudeswitch] active personal · session 24% (resets 3h47m) · week 44% (resets 4d15h)
[claudeswitch] rotates at session 85% / week 98%, mid-turn at 99% · daemon running, rotates automatically
```

Like the status line it is read-only (no keychain, no API, no state writes)
and describes the session's own profile; with several profiles each line
starts `[claudeswitch] profile work · `. Two lines is the normal case. Extra
lines, all from the source:

| line | means |
|---|---|
| `· reading 12m old` (appended) | no reading newer than 10 minutes |
| `personal was refused until 14:30` | the live account hit a limit |
| `daemon NOT running, so nothing rotates automatically` | in place of `daemon running, ...` |
| `daemon in dry-run: it reports swaps but does not make them` | likewise |
| `next: <decision>. \`claudeswitch use <id>\` swaps now, no restart` | a switch is due |
| `next: <decision>` | every account is out; it says which recovers first |
| `the running daemon is older than this claudeswitch, ...` | restart the daemon |
| `no accounts set up yet; run \`claudeswitch setup\` in a terminal` | nothing configured |
| `config unreadable; run \`claudeswitch doctor\` in a terminal` | the config failed to load |

| flag | default | meaning |
|---|---|---|
| `--config PATH` | `~/.config/claudeswitch/config.toml` | the config file |

It always exits 0, so it can never fail a session start.
[GUIDE → Every session starts knowing where quota stands](../GUIDE.md#every-session-starts-knowing-where-quota-stands).

## cs session

Adds up token usage for a span of work across every account that served it.
Rotation splits one stretch of work over several accounts, and each account
only knows its own share, so this is the one place the total exists. It reads
Claude Code's transcripts, in every profile's directory.

```sh
cs session
```

<p align="center"><img src="../images/cli-session.svg" width="720" alt="Output of cs session: eight hours split between research and personal, with tokens, share, messages and active time, and the one switch in the span"></p>

The span, then one row per account (tokens, share of the total, messages,
active time), `(unattributed)` for usage it cannot place, the total, output
and thinking tokens, and the switches in the span with their reasons
(`no switches in this span` when there were none).

It covers every profile (decided 2026-10-08): each message counts against
the account live in its own profile when it was written, so an account's
row adds up its work in whichever profile used it, and the switch list
merges every profile's switches, each labelled with its profile when there
are several. `--profile NAME` reports one profile only.

| flag | default | meaning |
|---|---|---|
| `--since DURATION` | see below | how far back to look, e.g. `2h`, `24h` |
| `--profile NAME` | every profile | report only this profile's work and switches |
| `--detail` | off | per account: input, output and cache tokens, and messages per model |
| `--json` | off | machine-readable output |
| `--config PATH` | `~/.config/claudeswitch/config.toml` | the config file |

Without `--since` the span starts at today's first switch in any profile
reported, or 8 hours ago if that is earlier. So a day of work across
rotations reads as one session, and a quiet day is the last 8 hours.
"Today" is your local calendar day; `--profile` limits the switches it
looks at to that profile.

`--json`:

```
{"from": ..., "to": ..., "profiles": ["default", ...],
  "accounts": [{"account", "tokens", "messages", "active_seconds",
  "input", "output", "cache_read", "cache_write"}], "total_tokens": ..., "messages": ...,
  "switches": <count>,
  "switch_events": [{"at", "profile", "from", "to", "reason"}]}
```

A transcript problem is printed as `note: ...` on stderr and the report still
runs. Exit 0, or 1 if the config or state cannot be loaded.
[GUIDE → Sessions that span accounts](../GUIDE.md#sessions-that-span-accounts).

## cs history

Reads Claude Code's transcripts for limit refusals and lists each one once,
newest first. Claude Code writes a record for every retry of a refused
request, so a refusal's records are counted as one:

```
  3 limit refusals in the last 21 days, from 412 records (Claude Code writes one per retry)
  read ~/.claude/projects, ~/.claude-work/projects

  WHEN         ACCOUNT  WINDOW  CLEARS
  today 09:12  work-1   week    Fri 01:10
  Mon 14:02    -        session Mon 18:00
```

It reads every profile's transcripts (each profile's `CLAUDE_CONFIG_DIR`,
`~/.claude` for the one without), and says which folders. Each row is when
the refusal happened (its first record), the account the daemon saw refused
(`-` when the daemon did not record it: the transcripts do not say whose a
refusal was), the window (`session`, `week`, or the limit's own name for any
other kind) and when that window clears or cleared. Dates read as in
[cs audit](#cs-audit). With none: `no refusals recorded`. (The numbers here
are illustrative.)

| flag | default | meaning |
|---|---|---|
| `--days N` | `21` | how far back to read; at least 1 |
| `--profile NAME` | every profile | read only this profile's transcripts |
| `--config PATH` | `~/.config/claudeswitch/config.toml` | the config whose profiles are read |

Exit 0; 1 if the config cannot be loaded; 2 for `--days` under 1 or an
argument.

### cs history --usage

Each account's session and weekly utilization over the last `--days`
(default 30), from the daemon's readings log, and the switches from its
audit log (IMPROVEMENTS F7). It reads those two files and the config, and
writes nothing; no keychain, no API.

```
  usage over the last 30 days, from the daemon's readings log

  ACCOUNT        READINGS  PEAK SESSION  PEAK WEEK  LAST
  work-1              412           91%        64%  today 11:58
  work-2             none
  old-one (gone)        3           12%        40%  2 Oct 09:30

  7 switches; claudeswitch history --usage --json lists every reading and switch
```

An account the log names that the config no longer has is marked `(gone)`,
as in `cs status`. The text form counts the switches; `--json` lists them.

`--json`:

```json
{"days": 30, "from": "2026-09-09T12:00:00Z", "to": "2026-10-09T12:00:00Z",
 "accounts": [
  {"id": "work-1", "profile": "work", "pool": "work", "profiles": ["work"], "configured": true,
   "series": [{"at": "2026-10-09T11:58:02Z", "five_hour": 42, "seven_day": 61.5}, …]},
  {"id": "work-2", "profile": "work", "pool": "work", "profiles": ["work"], "configured": true,
   "series": []}],
 "switches": [
  {"at": "2026-10-09T10:01:00Z", "profile": "work", "from": "work-1", "to": "work-2",
   "reason": "active account at 86% of its session, over the 85% trigger", "forced": false}]}
```

- `accounts`: the configured ones in rotation order (disabled ones after),
  then any the log names that the config no longer does (`configured`
  `false`, `profile` and `pool` `null`, `profiles` empty), by name. `pool`
  is the pool the account is in (`null` for none), `profiles` every profile
  that may use it, and `profile` the first of them.
- `series`: oldest first. `five_hour` / `seven_day` are percentages, `null`
  when the reading did not report that window (never `0`).
- `switches`: every `switch` in the audit log in the span, oldest first —
  the daemon's, `cs use`'s and a profile seed's. `from` is `null` when none
  was recorded.
- `--json` without `--usage`, and `--days` under 1, are `usage` errors.

The readings log (`~/.local/state/claudeswitch/readings.jsonl`) is written
by the daemon only: one line per new reading of each account, kept 30
days (the last day whole, older days thinned to one reading per account per
15 minutes) and under 4 MiB. Its format is in
[GUIDE → Usage history](../GUIDE.md#usage-history). With no daemon running,
there is nothing new to show.

## cs audit

What the daemon observed, decided and did, newest first, from its audit log:

```
  WHEN         WHAT       PROFILE  DETAIL
  today 15:01  switch     work     work-1 → work-team  active account at 86% of its session, over the 85% …
  today 15:01  decision   work     switch → work-team  ...
  Sun 23:42    refused    default  research on its session window, cleared Mon 01:10
  18 Oct 02:36 clean      -        run 20261018-023600 moved 1.4 GiB to the Trash: ...
```

WHEN is `today 15:04` or a weekday within six days of today, and a date
(`18 Oct 02:36`, with the year when it is not this one) further off. The
PROFILE column appears once any event shown names a profile other than
`default`; a `severity` row belongs to an account, not a profile, and reads
`-`. Each row is cut to the terminal's width (`COLUMNS` when set), ending
in `…`.

Kinds and what their DETAIL shows:

| kind | shown as | detail |
|---|---|---|
| `switch` | switch | `from → to` and the reason |
| `rejection` | refused | the account, the window (session or week), when it clears or cleared |
| `decision` | decision | stay, switch or wait, the target, the reason |
| `unpin` | unpin | the pin the safety valve lifted, and why (`pin on work-1 lifted: it was refused`) |
| `severity` | severity | an account's limit changing severity, with the percentage; green back to normal, orange for a warning, red for critical |
| `error` | error | the error |
| `login` | login | Claude Code's recorded login lined up with the live account: `was → now` |
| `clean` | clean | the daemon's cleanup run, or why it failed ([cs clean](clean.md)) |
| `refresh` | refresh | the daemon renewing a quiet profile's live token: the account and why, or the error |

`[dry-run]` marks what a dry-run daemon would have done; `[forced]` a switch
made mid-turn. With an empty log: `no audit events yet (the daemon writes
them: claudeswitch daemon start)`; with events of which none pass the
filters: `no events match --kind unpin (the log holds 412 events)`.

| flag | default | meaning |
|---|---|---|
| `-n N` | `30` | how many events; at least 1 |
| `--kind KIND` | all | only `decision`, `switch`, `rejection`, `unpin`, `severity`, `error`, `login`, `clean` or `refresh` |
| `--since DURATION` | all | only events newer than this, e.g. `24h` |
| `--json` | off | `{"events": [...]}`: the events that pass the filters, oldest first, each as the log holds it (`at`, `kind`, `profile`, `from`, `to`, `reason`, ...) |

`cs audit --kind decision` is how to check a dry-run daemon's judgement before
`cs daemon live` ([cs daemon](daemon.md)). Exit 0; 1 if the log cannot be
read; 2 for an argument, an `-n` under 1 or a kind it does not know (the
message lists the kinds). The rows above show the layout; their values are
illustrative.

## cs claude show

What Claude Code reads from `~/.claude`, and what every profile shares with
it. It reads files only: no state, no credential, no keychain.

```
  ~/.claude
    CLAUDE.md      42 lines, changed 2d ago
    settings.json  model opus · 12 allowed · 2 denied · hooks PreToolUse, Stop · status line · env
                   DISABLE_TELEMETRY, HTTP_PROXY
    skills         release-notes  Drafts release notes from merged pull requests
    agents         code-reviewer  Reviews a diff for bugs before it is pushed
    commands       git/sync  Pull and rebase
                   standup   Yesterday's commits as a stand-up note
    plugins        cs@claudeswitch 0.8.19, on
                   slack@claude-plugins-official 1.0.0, off
    MCP servers    files   stdio, npx
                   linear  http, mcp.linear.example

  profiles
    default        ~/.claude
    work           ~/.claude-work
      CLAUDE.md      shared    42 lines
      settings.json  own       model sonnet · 3 allowed
      skills         shared    7 skills
      commands       shared    3 commands
      agents         missing
      plugins        cs@claudeswitch (on)
      MCP servers    3
```

- **CLAUDE.md**: its lines and when it last changed.
- **settings.json**: the model, how many permission rules allow and deny,
  the hooks set, whether a status line is, and the *names* of its `env`
  variables, never their values. One that is not valid JSON says so, with
  the parser's line and column.
- **skills**, **agents**, **commands**: each with the `description:` of its
  front matter. A skill is a folder in `skills/` with a `SKILL.md`; an agent
  an `agents/*.md`; a command any `.md` below `commands/`, named by its path
  (`git/sync`).
- **plugins**: what `plugins/installed_plugins.json` lists, each on or off
  as settings.json's `enabledPlugins` says.
- **MCP servers**: the user-scope servers in `~/.claude.json`, each with its
  type and target only: a URL's host, or a command's program name. Their
  arguments, env, headers and URL paths are never shown.
- **profiles**: for each profile other than `~/.claude` itself, whether each
  of the five items `profile create` links is `shared` (a link to
  `~/.claude`'s), `own`, `elsewhere` (a link to somewhere else) or `missing`,
  and what the profile reads there; then its own plugins and how many MCP
  servers its `.claude.json` has. `cs profile share` and `cs profile own`
  change an item ([Profiles](profiles.md#profile-share)).

`--profile NAME` shows what that one profile reads instead, through its
links (a shared `skills/` lists `~/.claude`'s), with a `shares` line, its
own plugins and its own MCP servers. An unknown profile is `invalid_value`.
`--json` is in [APP_CLI → claude](../APP_CLI.md#claude).

## cs claude write

```sh
cs claude write settings.json --profile work < settings.json
```

Replaces the `CLAUDE.md` or `settings.json` a profile reads (`default`
without `--profile`) with what is on stdin: the app's editor saves this way.
Where the profile shares the file, the shared one changes, for every profile
that shares it, and it says which:

```
  wrote ~/.claude/settings.json (1234 bytes)
  profile work reads it too
```

The new file replaces the old one whole (a temp file renamed over it), with
the old one's mode; a new `CLAUDE.md` is 0644 and a new `settings.json`
0600. A `settings.json` that is not a JSON object is refused with the
parser's line and column, and nothing is written; so is more than 1 MiB.
`--if-unchanged SHA256` takes the hex SHA-256 of the content the editor
opened, and refuses (`config_changed`: reopen it to see the change) when
the file has changed since.

## cs claude plugin

```sh
cs claude plugin disable slack@claude-plugins-official
cs claude plugin enable cs@claudeswitch --profile work
```

Turns a plugin on or off by running Claude Code's own `claude plugin
enable|disable` in the profile: `CLAUDE_CONFIG_DIR` set to its dir, or unset
for `~/.claude`, whatever your shell has. Without `--profile` it is
`default`. It prints `  cs@claudeswitch is on in profile work`. It fails if
`claude` is not on `PATH`, if `claude` fails (its last line of error output
is the message), or after 30 seconds.

## The plugin

The Claude Code plugin `cs@claudeswitch` (installing it:
[README → Claude Code plugin](../../README.md#claude-code-plugin)) adds four
hooks and the `/cs` command. It carries no logic of its own: each piece calls
the binary, found on `PATH` or at `~/.local/bin/claudeswitch`.

### Hooks

| hook | runs | what it does |
|---|---|---|
| `SessionStart` | `cs context` | the lines above. Without the binary it says `plugin installed but \`claudeswitch\` is not on PATH`; with one too old for `context`, `the installed binary is older than this plugin`. Always exits 0 |
| `PostToolUseFailure` on `mcp__claude-in-chrome__*` | `cs chrome hint` | when a browser tool failed because the extension is on another claude.ai account or not connected, opens the live account's own Chrome profile and tells Claude to retry, never to ask for a sign-in, once per rotation. Only lines starting `[claudeswitch]` reach Claude ([cs chrome](chrome.md#cs-chrome-hint-plugin-hook)) |
| `PreToolUse` on `Artifact`, `ArtifactComments`, `ArtifactData`, `mcp__claude_ai_Claude_Docs__*` and `mcp__claude-in-chrome__*` | `cs hook pre` | **settles**, then **guards**, and on a browser call after a switch tells Claude where its tabs went ([below](#claudeai-calls-across-a-switch)). It never answers a permission prompt: a call it lets through goes on as it would without the plugin |
| `PostToolUse` on `Artifact` | `cs hook post` | records which account published an artifact, for the guard |

`cs hook pre` times out after 330 seconds, past the longest settle (5
minutes); the others after 10. Every hook exits 0: none is ever why a tool
call or a session fails.

### claude.ai calls across a switch

After a switch, Claude Code's claude.ai tools (Claude in Chrome, Artifact,
Claude Docs) go on acting as the previous account for up to about half a
minute: measured at up to 35 seconds over four switches. And claude.ai keeps
an artifact for the account that published it: only that account can read,
change or delete it. So the plugin does two things around those calls.

**Settle.** Before such a call, `cs hook pre` waits until
`settle_after_swap` (45 seconds; `0s` turns it off) after the session's
profile last switched, and again if another switch comes while it waits, so
the call acts as the account now live. A call made long after a switch does
not wait at all.

**Guard.** After a publish, `cs hook post` records the artifact's id, the
file it came from and the session, for the account live then (and its seat,
so a renamed account still owns its artifacts). A republish by an account
given edit access keeps the publisher as the owner, and a publish to an
artifact the plugin never recorded (one named by its url) records nothing,
since whoever is live need not be its publisher. If a switch came while the
call ran, the owner is uncertain and nothing is recorded. Before an
Artifact, ArtifactComments or ArtifactData call on a recorded artifact
(named by its URL, a share link's `?sk=` included, or, in the session that
published it, by its file) while another account is live, `cs hook pre`
lets the call go on and tells Claude whose it is. claude.ai decides: it lets
an account the artifact was shared with read it, and one given edit access
publish to it, and who it was shared with is not something the plugin can
see. Claude reads:

```
[claudeswitch] This artifact was published while work-a was live; this session now uses
work-b (claudeswitch rotated its profile). claude.ai answers this call as work-b: it can read
the artifact if work-a shared it with work-b, and publish to it only with edit access. If
claude.ai refuses, it was not shared that way. Either run `cs use work-a` (work-a has room:
session 40%, week 20%) and retry, or publish it again as a new artifact under work-b.
```

Only a delete is refused (an asset's delete is not): claude.ai lets only the
account that published an artifact delete it, so the refusal offers `cs use
work-a` or leaving it for work-a to delete. When the owner has no room it
offers only the other way. `open` never gets a note (it shows the page in the
person's own browser), nor does an artifact the plugin did not see published.
Until 2026-12-01 every such call was refused, shared or not.

**In Chrome too.** An artifact that was not shared with an account shows as
"This artifact is private" to it. When the live account has a Chrome profile
of its own (`cs chrome add`, mapped to no other account), a new Claude in
Chrome connection reaches a browser signed in as the live account (a session
already connected keeps its browser until it reconnects, below), and before a `navigate`
(or a `browser_batch` navigate) to a recorded artifact of another account
Claude is told the same: it opens there if it was shared, and otherwise
`cs use <owner>` or one of the live account's own will do. With a Chrome
profile shared by several accounts, or none, nothing is said: whose claude.ai it
shows is not known. The record is
`~/.local/state/claudeswitch/artifacts.json`, the newest 500.

After a switch, claudeswitch opens the new account's own Chrome profile in
the background, so Claude in Chrome finds its browser (C4). A session already
connected keeps its browser; one that started on another account and lost its
connection moves to the live account's browser with `/mcp` → claude-in-chrome
→ Reconnect (`/chrome` does not do it). Without the person, the dependable
route is to run each browser step in a fresh process, `echo '<the whole browser
task>' | claude -p --chrome --allowedTools mcp__claude-in-chrome`: a new process
always reaches the live account's browser (a deck session finished its Google
Slides edits this way, 2026-10-23). `cs chrome check` shows what such a process
finds.

**Tabs after a switch.** The tabs a session opened stay in the Chrome profile
they were opened in; claudeswitch never moves or closes the person's windows.
On a session's first Claude in Chrome call after its profile switched
accounts, `cs hook pre` adds a note for Claude, once:

```
[claudeswitch] Since this session's last Claude in Chrome call, claudeswitch switched Claude
Code from work-a to work-b at 14:02. Claude in Chrome follows the live account: a new
connection reaches work-b's Chrome profile "Work B". The tabs this session opened before are
in work-a's ("Work A"), out of its reach, and their tab ids no longer work. Do not ask the
person to sign in or to move tabs: call tabs_context_mcp, then reopen the pages you still
need with navigate.
```

A session's first browser call has nothing to compare with, and accounts that
share one Chrome profile moved nothing: neither says anything. The record of
which account each session's last call ran as is
`~/.local/state/claudeswitch/chrome-sessions.json`, the 200 most recent.

Rotation itself waits for claude.ai work too: `hold_for_claude_ai`
([GUIDE → Configuration](../GUIDE.md#configuration)).

### /cs

`/cs <command> [args]` works like `cs` in a terminal. With no command it is
`status`. An unknown command lists the commands. You can also just ask, and
Claude picks the matching skill.

| command | skill | what it runs | changes anything |
|---|---|---|---|
| `/cs status` | `cs:status` | `cs status` | no |
| `/cs why` | `cs:why` | `cs why` | no |
| `/cs session` | `cs:session` | `cs session` | no |
| `/cs doctor` | `cs:doctor` | `cs doctor` | no |
| `/cs switch <id>`, `/cs use <id>` | `cs:switch` | `cs why --json`, then `cs use <id>` | yes, without asking: a swap is hot and reversible |
| `/cs login <id>`, `/cs add <id>` | `cs:login` | `cs login <id> --direct` | yes, after confirming the account and browser |
| `/cs pool` | `cs:pool` | `cs pool list`, then `cs pool …` or `cs profile pools` | the config, after confirming; listing changes nothing |
| `/cs clean` | `cs:clean` | `cs clean`, then `cs clean --apply` | moves to the Trash, after confirming; the plan changes nothing |
| `/cs setup` | `cs:setup` | checks the binary, `cs statusline install`, `cs doctor` | `settings.json`; asks before replacing a status line |

The commands live under `/cs` because `/status`, `/login` and `/doctor` belong
to Claude Code. A switch made from `/cs switch` takes effect from Claude's
next request, in the current session too. First-time account setup stays in
a terminal (`cs setup`).
[GUIDE → Skills](../GUIDE.md#skills).

[← Documentation index](../README.md)
