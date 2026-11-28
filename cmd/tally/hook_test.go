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

// fire runs `tally hook <event>` with an input. A hook always exits 0 and
// prints nothing on stdout; fire gives its stderr.
func (w *world) fire(event, input string) string {
	w.t.Helper()
	w.stdin = input
	code, stdout, stderr := w.tally("hook", event)
	w.stdin = ""
	if code != 0 || stdout != "" {
		w.t.Fatalf("tally hook %s: exit %d, stdout %q", event, code, stdout)
	}
	return stderr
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
	// The end of the session closes a turn that is open, at now.
	w.at(800)
	w.fire("UserPromptSubmit", in)
	w.at(820)
	w.fire("SessionEnd", in)
	s = w.session()
	if s.Turn != nil || s.Sums["346"].Seconds != 170 {
		t.Fatalf("after SessionEnd: turn %+v, %d seconds, want none and 170", s.Turn, s.Sums["346"].Seconds)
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
	appendTo(t, transcript, `{"type":"user","timestamp":"2026-11-27T12:00:50.000Z"}`+"\n")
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
	appendTo(t, transcript, `{"type":"user","timestamp":"2026-11-27T12:02:05.000Z"}`+"\n")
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
		Hooks map[string][]struct {
			Hooks []hook `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("hooks.json is no JSON of the expected shape: %v", err)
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
	if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.Name != "tally" || manifest.Version != "0.0.0" || manifest.Description == "" {
		t.Fatalf("plugin.json: %v, %+v", err, manifest)
	}
}
