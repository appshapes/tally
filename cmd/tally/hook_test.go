package main

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/state"
)

// fire runs `tally hook <event>` with an input. A hook always exits 0. It
// prints nothing on stdout, but for SessionStart, which prints the one
// object that hands the model the start line. fire gives the hook's stderr.
func (w *world) fire(event, input string) string {
	w.t.Helper()
	w.stdin = input
	code, stdout, stderr := w.tally("hook", event)
	w.stdin = ""
	if code != 0 {
		w.t.Fatalf("tally hook %s: exit %d", event, code)
	}
	if event == "SessionStart" {
		w.said = startText(w.t, stdout)
	} else if stdout != "" {
		w.t.Fatalf("tally hook %s printed on stdout: %q", event, stdout)
	}
	return stderr
}

// startText gives the text that a SessionStart hook's stdout hands the
// model. The stdout is one JSON object and a newline, with the event's
// name and the text, and no other member.
func startText(t *testing.T, stdout string) string {
	t.Helper()
	if !strings.HasSuffix(stdout, "\n") || strings.Count(stdout, "\n") != 1 {
		t.Fatalf("the SessionStart hook's stdout is not one line: %q", stdout)
	}
	var out map[string]map[string]string
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("the SessionStart hook's stdout is no JSON of the expected shape: %v, %q", err, stdout)
	}
	inner := out["hookSpecificOutput"]
	if len(out) != 1 || len(inner) != 2 || inner["hookEventName"] != "SessionStart" {
		t.Fatalf("the SessionStart hook's object: %q", stdout)
	}
	return inner["additionalContext"]
}

// theLine is the plan's point 30, word for word.
const theLine = "Tally is installed in this session: it counts the time and the tokens of each work item. " +
	"When you start work on a work item, first run `tally on <number>` with the Bash tool. " +
	"Leave it on from turn to turn while the work on it goes on. " +
	"Run `tally off <number>` only when that work item is finished or landed, or the user moves this session to other work. " +
	"When you go from one work item to another, run `tally on` for the new one before `tally off` for the old one. " +
	"Run each `tally` command as a Bash call of its own, never joined to another command."

// tally hook SessionStart prints the one object of point 30, with each of
// the sources startup, resume, clear and compact, and the sentence about
// what is on when something is. The other four hooks print nothing.
func TestSessionStartHandsTheModelTheLine(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	for _, source := range []string{"startup", "resume", "clear", "compact", "fork", ""} {
		w.fire("SessionStart", input(transcript, `,"source":"`+source+`"`))
		if w.said != theLine {
			t.Fatalf("with the source %q and nothing on, the hook said:\n%s\nwant:\n%s", source, w.said, theLine)
		}
	}
	w.ok("on", "346")
	w.fire("SessionStart", input(transcript, `,"source":"compact"`))
	if w.said != theLine+" It is on now: 346." {
		t.Fatalf("with 346 on, the hook said: %q", strings.TrimPrefix(w.said, theLine))
	}
	w.ok("on", "349")
	for _, source := range []string{"startup", "resume", "clear", "compact"} {
		w.fire("SessionStart", input(transcript, `,"source":"`+source+`"`))
		if w.said != theLine+" It is on now: 346, 349." {
			t.Fatalf("with the source %q and two on, the hook said: %q", source, strings.TrimPrefix(w.said, theLine))
		}
	}
	// The other four hooks print nothing: fire fails the test if one does.
	for _, event := range []string{"UserPromptSubmit", "SubagentStop", "Stop", "SessionEnd"} {
		w.fire(event, input(transcript, ""))
	}
	// A session with no file gets the line at its first SessionStart.
	other := newWorld(t)
	other.fire("SessionStart", input(filepath.Join(other.home, "t.jsonl"), `,"source":"startup"`))
	if other.said != theLine {
		t.Fatalf("a new session: %q", other.said)
	}
}

// A SessionStart whose reading fails still prints the line, with no
// sentence about what is on, and exits 0. So does one with a bad input.
func TestSessionStartSaysTheLineWhenItsReadingFails(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	w.ok("on", "346")
	if err := os.Mkdir(transcript, 0o700); err != nil {
		t.Fatal(err)
	}
	if stderr := w.fire("SessionStart", input(transcript, `,"source":"resume"`)); stderr != "tally: hook SessionStart: transcript is not a regular file\n" {
		t.Fatalf("stderr %q", stderr)
	}
	if w.said != theLine {
		t.Fatalf("with a reading that failed, the hook said: %q", strings.TrimPrefix(w.said, theLine))
	}
	if stderr := w.fire("SessionStart", `{"session_id":`); stderr != "tally: hook SessionStart: the input is no JSON\n" || w.said != theLine {
		t.Fatalf("with a bad input: stderr %q, said %q", stderr, strings.TrimPrefix(w.said, theLine))
	}
	// A hook of another event with a bad input prints nothing on stdout.
	w.fire("Stop", `{"session_id":`)
}

// input is a hook's input for the session s-1, with more members.
func input(transcript, more string) string {
	return `{"session_id":"s-1","transcript_path":"` + transcript + `","cwd":"/work","hook_event_name":"not used","prompt":"a prompt"` + more + `}`
}

func (w *world) at(seconds int) { w.now = t0.Add(time.Duration(seconds) * time.Second) }

// The five hooks over two turns: the first reading is the baseline, each
// turn adds its seconds and its calls, and the wait between them adds
// nothing. A hook needs no CLAUDE_CODE_SESSION_ID: the id is the input's.
func TestHooksCountTurnsAndNotTheWait(t *testing.T) {
	w := newWorld(t)
	delete(w.env, sessionVariable)
	transcript := filepath.Join(w.home, "t.jsonl")
	appendTo(t, transcript, call("msg_before"))
	in := input(transcript, "")
	if stderr := w.fire("SessionStart", input(transcript, `,"source":"startup"`)); stderr != "" {
		t.Fatalf("SessionStart: %q", stderr)
	}
	s := w.session()
	if s.Unread || s.TranscriptPath != transcript || len(s.Files) != 1 || s.Turn != nil {
		t.Fatalf("after SessionStart: %+v", s)
	}
	w.env[sessionVariable] = "s-1"
	w.ok("on", "346")

	w.at(0)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_turn_1"))
	w.at(30)
	w.fire("SubagentStop", in)
	if s := w.session(); s.Turn == nil || s.Sums["346"].Models[fable].Calls != 1 || s.Sums["346"].Seconds != 0 {
		t.Fatalf("after SubagentStop: turn %+v, sums %+v", s.Turn, s.Sums["346"])
	}
	w.at(60)
	w.fire("Stop", input(transcript, `,"background_tasks":[]`))
	// Ten minutes of waiting, then a second turn of 90 seconds.
	w.at(660)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_turn_2a")+call("msg_turn_2b"))
	w.at(750)
	w.fire("Stop", in)
	s = w.session()
	if got := s.Sums["346"]; got.Seconds != 150 || got.Models[fable].Calls != 3 || got.Models[fable].Input != 3000 || s.Turn != nil {
		t.Fatalf("after two turns: %+v, turn %+v; want 150 seconds and 3 calls", got, s.Turn)
	}
	// A prompt with a turn open closes it at the newest record as it is
	// after the prompt's own reading: the reading comes before the rule.
	w.at(760)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, `{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:12:55.000Z"}`+"\n")
	w.at(790)
	w.fire("UserPromptSubmit", in)
	if s := w.session(); s.Sums["346"].Seconds != 165 {
		t.Fatalf("a prompt with a turn open: %d seconds, want 165", s.Sums["346"].Seconds)
	}
	w.fire("Stop", in)
	// The end of the session closes a turn that is open at the newest
	// record: an Esc in a turn, an hour of nothing, then the session's end.
	w.at(800)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, `{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:13:30.000Z"}`+"\n")
	w.at(4420)
	w.fire("SessionEnd", in)
	s = w.session()
	if s.Turn != nil || s.Sums["346"].Seconds != 175 {
		t.Fatalf("after SessionEnd: turn %+v, %d seconds, want none and 175", s.Turn, s.Sums["346"].Seconds)
	}
	if len(s.Sums) != 1 {
		t.Fatalf("something went to another key: %+v", s.Sums)
	}
}

// A Stop whose background_tasks has a running subagent leaves the turn
// open, and a running shell task alone does not. A SessionStart closes an
// open turn at last_record_at when its source is startup or resume, and
// only reads for another source.
func TestHookTurnRulesFromTheInput(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	in := input(transcript, "")
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	w.ok("on", "346")
	w.at(0)
	w.fire("UserPromptSubmit", in)
	w.at(40)
	w.fire("Stop", input(transcript, `,"background_tasks":[{"type":"shell","status":"running"},{"type":"subagent","status":"running","id":"a1"}]`))
	if s := w.session(); s.Turn == nil || s.Sums["346"] != nil {
		t.Fatalf("a Stop with a running subagent: turn %+v, sums %+v", s.Turn, s.Sums)
	}

	// A compaction in the turn only reads: the turn stays open.
	appendTo(t, transcript, `{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:00:50.000Z"}`+"\n")
	w.at(55)
	w.fire("SessionStart", input(transcript, `,"source":"compact"`))
	if s := w.session(); s.Turn == nil || !s.Turn.StartedAt.Equal(t0) || !s.LastRecordAt.Equal(t0.Add(50*time.Second)) {
		t.Fatalf("a SessionStart with the source compact: %+v, last record %v", s.Turn, s.LastRecordAt)
	}
	w.at(70)
	w.fire("Stop", input(transcript, `,"background_tasks":[{"type":"shell","status":"running"}]`))
	if s := w.session(); s.Turn != nil || s.Sums["346"].Seconds != 70 {
		t.Fatalf("a Stop with a shell task alone: turn %+v, sums %+v", s.Turn, s.Sums["346"])
	}

	// A turn is left open by a process that ends with no SessionEnd. The
	// session is resumed a day later: the turn is closed at the last record.
	w.at(100)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, `{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:02:05.000Z"}`+"\n")
	w.at(86500)
	w.fire("SessionStart", input(transcript, `,"source":"resume"`))
	if s := w.session(); s.Turn != nil || s.Sums["346"].Seconds != 95 {
		t.Fatalf("a SessionStart with the source resume: turn %+v, %d seconds, want none and 95", s.Turn, s.Sums["346"].Seconds)
	}
	// The same for the source startup, and not for the source clear.
	w.fire("UserPromptSubmit", in)
	w.at(172900)
	w.fire("SessionStart", input(transcript, `,"source":"clear"`))
	if s := w.session(); s.Turn == nil {
		t.Fatal("a SessionStart with the source clear closed the turn")
	}
	w.fire("SessionStart", input(transcript, `,"source":7`))
	if s := w.session(); s.Turn == nil {
		t.Fatal("a SessionStart with a source that is no text closed the turn")
	}
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	if s := w.session(); s.Turn != nil || s.Sums["346"].Seconds != 95 {
		t.Fatalf("a SessionStart with the source startup: turn %+v, %d seconds, want none and 95", s.Turn, s.Sums["346"].Seconds)
	}
	// One task of a shape the hook does not know is passed over; a running
	// subagent beside it still keeps the turn open.
	w.at(86500)
	w.fire("UserPromptSubmit", in)
	w.at(86510)
	w.fire("Stop", input(transcript, `,"background_tasks":[5,{"type":"subagent","status":"running"}]`))
	if s := w.session(); s.Turn == nil {
		t.Fatal("a running subagent after a task of another shape did not keep the turn open")
	}
	w.at(86500)
	// A background_tasks of a shape the hook does not know does not lose
	// the Stop: the turn is closed.
	w.fire("UserPromptSubmit", in)
	w.at(86530)
	if stderr := w.fire("Stop", input(transcript, `,"background_tasks":"many"`)); stderr != "" {
		t.Fatalf("a Stop with background_tasks of another shape: %q", stderr)
	}
	if s := w.session(); s.Turn != nil || s.Sums["346"].Seconds != 125 {
		t.Fatalf("after that Stop: turn %+v, %d seconds", s.Turn, s.Sums["346"].Seconds)
	}
}

// A hook given broken JSON on stdin exits 0, prints nothing on stdout,
// writes one line to stderr and changes nothing; the next turn is counted
// in full. The same for an input with no session_id or transcript_path,
// one over the cap, and an event that is none of the five.
func TestHookWithABadInputChangesNothing(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	in := input(transcript, "")
	w.fire("SessionStart", in)
	w.ok("on", "346")
	before, err := os.ReadFile(filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json"))
	if err != nil {
		t.Fatal(err)
	}
	w.at(0)
	for name, bad := range map[string]struct{ event, input, line string }{
		"broken JSON":         {"UserPromptSubmit", `{"session_id":"s-1","transcript_`, "the input is no JSON"},
		"nothing":             {"UserPromptSubmit", ``, "the input is no JSON"},
		"no session_id":       {"Stop", `{"transcript_path":"` + transcript + `"}`, "the input has no session_id or no transcript_path that is a text"},
		"no transcript_path":  {"Stop", `{"session_id":"s-1"}`, "the input has no session_id or no transcript_path that is a text"},
		"an id of a number":   {"Stop", `{"session_id":7,"transcript_path":"` + transcript + `"}`, "the input has no session_id or no transcript_path that is a text"},
		"a path of bad UTF-8": {"Stop", "{\"session_id\":\"s-1\",\"transcript_path\":\"" + transcript + "\xff\"}", "the input has no session_id or no transcript_path that is a text"},
		"over the cap":        {"UserPromptSubmit", input(transcript, `,"big":"`+strings.Repeat("x", maxHookInputBytes)+`"`), "the input is over its cap"},
		"another event":       {"PostToolUse", in, "it is none of the five events"},
	} {
		stderr := w.fire(bad.event, bad.input)
		if want := "tally: hook " + bad.event + ": " + bad.line + "\n"; stderr != want {
			t.Fatalf("%s: stderr %q, want %q", name, stderr, want)
		}
	}
	w.stdin = in
	if code, stdout, stderr := w.tally("hook"); code != 0 || stdout != "" || stderr != "tally: hook : it is none of the five events\n" {
		t.Fatalf("hook with no event: exit %d, %q, %q", code, stdout, stderr)
	}
	if after, _ := os.ReadFile(filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json")); string(after) != string(before) {
		t.Fatalf("a bad input changed the file:\n%s\nwas:\n%s", after, before)
	}

	// The prompt's hook was lost; the next turn is counted in full.
	appendTo(t, transcript, call("msg_lost_turn"))
	w.at(100)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_next_turn"))
	w.at(160)
	w.fire("Stop", in)
	if got := w.session().Sums["346"]; got.Seconds != 60 || got.Models[fable].Calls != 2 {
		t.Fatalf("after the next turn: %+v, want 60 seconds and both calls", got)
	}

	// A reading that fails is one line, with no path, and changes nothing.
	w.fire("UserPromptSubmit", in)
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(transcript, 0o700); err != nil {
		t.Fatal(err)
	}
	if stderr := w.fire("Stop", in); stderr != "tally: hook Stop: transcript is not a regular file\n" {
		t.Fatalf("a transcript that is a directory: %q", stderr)
	}
	if s := w.session(); s.Turn == nil {
		t.Fatal("a hook that failed closed the turn")
	}
	delete(w.env, "HOME")
	if stderr := w.fire("Stop", in); stderr != "tally: hook Stop: HOME is not set\n" {
		t.Fatalf("with no HOME: %q", stderr)
	}
}

// A hook that finds no file for its session creates it as SessionStart
// does: with the offsets at the files' sizes. A file that a command made
// has its baseline at the first hook.
func TestHookMakesTheFileWithABaseline(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	appendTo(t, transcript, call("msg_before_1")+call("msg_before_2"))
	in := input(transcript, "")
	// Tally is enabled in a running session: the first hook is a Stop.
	w.fire("Stop", in)
	fi, _ := os.Stat(transcript)
	if s := w.session(); s.Unread || s.Files[transcript].Offset != fi.Size() || len(s.Sums) != 0 {
		t.Fatalf("after the first hook: %+v", s)
	}

	other := newWorld(t)
	appendTo(t, filepath.Join(other.home, "t.jsonl"), call("msg_before"))
	otherIn := input(filepath.Join(other.home, "t.jsonl"), "")
	other.ok("on", "346")
	other.fire("UserPromptSubmit", otherIn)
	appendTo(t, filepath.Join(other.home, "t.jsonl"), call("msg_after"))
	other.at(10)
	other.fire("Stop", otherIn)
	if s := other.session(); s.Unread || s.Sums["346"].Models[fable].Calls != 1 || s.Sums["346"].Seconds != 10 {
		t.Fatalf("a file that a command made, after its first turn: %+v, sums %+v", s, s.Sums["346"])
	}
}

// A hook that makes the session's file when the subagents folder cannot
// be listed writes it with the unread mark, and says which folder it left
// out, by its name.
func TestHookWithNoListingLeavesTheMark(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists a folder of mode 000")
	}
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	appendTo(t, transcript, call("msg_before"))
	sub := filepath.Join(w.home, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })
	in := input(transcript, "")
	if stderr := w.fire("UserPromptSubmit", in); stderr != "tally: hook UserPromptSubmit: left out \"subagents\": it cannot be read\n" {
		t.Fatalf("stderr %q", stderr)
	}
	if s := w.session(); s == nil || !s.Unread || len(s.Files) != 0 {
		t.Fatalf("the file a hook made with no listing: %+v", s)
	}
	if err := os.Chmod(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if stderr := w.fire("Stop", in); stderr != "" {
		t.Fatalf("stderr with the listing: %q", stderr)
	}
	if s := w.session(); s.Unread || len(s.Sums[state.NoWorkItem].Models) != 0 {
		t.Fatalf("after the hook with the listing: %+v", s)
	}
}

// The plugin names the five hooks in the exec form, each with its own
// event as the argument in Claude Code's spelling, a timeout of ten
// seconds and no async.
func TestPluginFiles(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	type hook struct {
		Type    string   `json:"type"`
		Command string   `json:"command"`
		Args    []string `json:"args"`
		Timeout int      `json:"timeout"`
		Async   bool     `json:"async"`
	}
	var file struct {
		Modules []string `json:"modules"`
		Hooks   map[string][]struct {
			Hooks []hook `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("hooks.json is no JSON of the expected shape: %v", err)
	}
	if len(file.Modules) != 1 || file.Modules[0] != "./limits.js" {
		t.Fatalf("the modules: %q, want the one of the limits", file.Modules)
	}
	events := []string{eventSessionStart, eventUserPromptSubmit, eventStop, eventSubagentStop, eventSessionEnd}
	if len(file.Hooks) != len(events) {
		t.Fatalf("%d events, want %d", len(file.Hooks), len(events))
	}
	for _, event := range events {
		groups := file.Hooks[event]
		if len(groups) != 1 || len(groups[0].Hooks) != 1 {
			t.Fatalf("%s: want one hook, have %+v", event, groups)
		}
		h := groups[0].Hooks[0]
		if h.Type != "command" || h.Command != "${CLAUDE_PLUGIN_ROOT}/bin/tally" || len(h.Args) != 2 || h.Args[0] != "hook" || h.Args[1] != event || h.Timeout != 10 || h.Async {
			t.Fatalf("%s: %+v", event, h)
		}
	}
	var manifest struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	data, err = os.ReadFile(filepath.Join("..", "..", "plugin", ".claude-plugin", "plugin.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.Name != "tally" || manifest.Description == "" {
		t.Fatalf("plugin.json: %v, %+v", err, manifest)
	}
	// The manifest's version is the one of plugin/bin/VERSION: a release
	// writes both, and the launcher fetches the binary of that version.
	version, err := os.ReadFile(filepath.Join("..", "..", "plugin", "bin", "VERSION"))
	if err != nil || manifest.Version == "" || manifest.Version+"\n" != string(version) {
		t.Fatalf("plugin.json holds the version %q, and plugin/bin/VERSION holds %q (%v)", manifest.Version, version, err)
	}
}

// A Stop that closes a turn after 1 second, then a Stop with
// stop_hook_active true ten seconds later: 11 seconds in all. The same
// second Stop with stop_hook_active false, or of another shape, adds
// nothing of that time; so does one after a prompt in between.
func TestStopThatAnotherHookTurnedBack(t *testing.T) {
	for name, c := range map[string]struct {
		second string
		prompt bool
		want   int64
	}{
		"turned back":         {`,"stop_hook_active":true`, false, 11},
		"turned back, a wait": {`,"stop_hook_active":true`, false, 5},
		"not turned back":     {`,"stop_hook_active":false`, false, 1},
		"no member":           {``, false, 1},
		"a text":              {`,"stop_hook_active":"true"`, false, 1},
		"a prompt in between": {`,"stop_hook_active":true`, true, 4},
	} {
		w := newWorld(t)
		transcript := filepath.Join(w.home, "t.jsonl")
		in := input(transcript, "")
		w.fire("SessionStart", input(transcript, `,"source":"startup"`))
		w.ok("on", "346")
		w.at(0)
		w.fire("UserPromptSubmit", in)
		w.at(1)
		w.fire("Stop", input(transcript, `,"stop_hook_active":false`))
		if s := w.session(); !s.StoppedAt.Equal(t0.Add(time.Second)) {
			t.Fatalf("%s: stopped_at %v", name, s.StoppedAt)
		}
		if c.prompt {
			w.at(8)
			w.fire("UserPromptSubmit", in)
			if s := w.session(); !s.StoppedAt.IsZero() {
				t.Fatalf("%s: a prompt left stopped_at", name)
			}
		}
		if name == "turned back, a wait" {
			// A call of the turned-back part waited 6 seconds for a person.
			appendTo(t, transcript, stamped("msg_asks", 2)+`{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:00:08.000Z","toolDenialBeforeRun":true}`+"\n")
		}
		w.at(11)
		w.fire("Stop", input(transcript, c.second))
		if got := w.session().Sums["346"].Seconds; got != c.want {
			t.Fatalf("%s: %d seconds, want %d", name, got, c.want)
		}
	}
}

// A hook keeps the time it made the file as counted_from, and a record of
// a session before it, which turns up in the transcript later, is not
// counted: a forked session that made one call has one.
func TestHookPassesOverTheSessionBefore(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	in := input(transcript, "")
	w.at(100)
	w.fire("SessionStart", input(transcript, `,"source":"fork"`))
	if s := w.session(); !s.CountedFrom.Equal(t0.Add(100*time.Second)) || len(s.Files) != 0 {
		t.Fatalf("after the first hook: counted_from %v, files %v", s.CountedFrom, s.Files)
	}
	w.fire("UserPromptSubmit", in)
	// The transcript is made now, with the old session's four calls.
	appendTo(t, transcript, stamped("msg_old_1", 10)+stamped("msg_old_2", 20)+stamped("msg_old_3", 30)+stamped("msg_old_4", 40)+stamped("msg_own", 103))
	w.at(105)
	w.fire("Stop", in)
	s := w.session()
	if got := s.Sums[state.NoWorkItem]; got.Models[fable].Calls != 1 || got.Seconds != 5 {
		t.Fatalf("the forked session: %+v, want one call and 5 seconds", got)
	}
	// A file that a command made gets counted_from at its first hook.
	other := newWorld(t)
	other.ok("on", "346")
	if s := other.session(); !s.CountedFrom.IsZero() {
		t.Fatalf("a file that a command made has counted_from %v", s.CountedFrom)
	}
	other.at(50)
	other.fire("UserPromptSubmit", input(filepath.Join(other.home, "t.jsonl"), ""))
	if s := other.session(); !s.CountedFrom.Equal(t0.Add(50 * time.Second)) {
		t.Fatalf("after its first hook: counted_from %v", s.CountedFrom)
	}
}

// A call at second 10, then a record of type system at second 200 and a
// record of type user with no sourceToolAssistantUUID at second 300:
// last_record_at is second 10, and the next prompt closes a turn that was
// open there. A record of type user with a sourceToolAssistantUUID at
// second 20 moves it to 20.
func TestOnlyTheModelsWorkMovesTheLastRecord(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	in := input(transcript, "")
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	w.ok("on", "346")
	w.at(0)
	w.fire("UserPromptSubmit", in)
	// The member presses Esc after the call. Then Claude Code writes records
	// while nobody works.
	appendTo(t, transcript, stamped("msg_a", 10)+
		`{"type":"system","subtype":"away_summary","timestamp":"2026-11-27T12:03:20.000Z"}`+"\n"+
		`{"type":"user","timestamp":"2026-11-27T12:05:00.000Z","message":{"role":"user","content":"a queued prompt"}}`+"\n"+
		`{"type":"attachment","timestamp":"2026-11-27T12:05:10.000Z"}`+"\n")
	w.at(400)
	w.fire("UserPromptSubmit", in)
	s := w.session()
	if !s.LastRecordAt.Equal(t0.Add(10*time.Second)) || s.Sums["346"].Seconds != 10 {
		t.Fatalf("last_record_at %v, %d seconds; want second 10 and 10 seconds", s.LastRecordAt, s.Sums["346"].Seconds)
	}
	// A tool's result at second 420 of this turn moves it.
	appendTo(t, transcript, `{"type":"user","sourceToolAssistantUUID":"a-1","timestamp":"2026-11-27T12:07:00.000Z"}`+"\n")
	w.at(500)
	w.fire("SessionEnd", in)
	s = w.session()
	if !s.LastRecordAt.Equal(t0.Add(420*time.Second)) || s.Sums["346"].Seconds != 30 {
		t.Fatalf("after a tool's result: last_record_at %v, %d seconds; want second 420 and 30 seconds", s.LastRecordAt, s.Sums["346"].Seconds)
	}
}
