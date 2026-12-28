package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// Step 9a. Claude Code's own total for a session is kept in the session's
// file. Nothing new is printed.

// modelUsed is one model's entry of a record's modelUsage, as Claude Code
// 2.1.332 writes it (experiment E4).
func modelUsed(input, output, cacheRead, cacheWrite int64) string {
	return fmt.Sprintf(`{"inputTokens":%d,"outputTokens":%d,"cacheReadInputTokens":%d,"cacheCreationInputTokens":%d,`+
		`"cacheCreationEphemeral5mInputTokens":0,"cacheCreationEphemeral1hInputTokens":%d,"thinkingTokens":3,"webSearchRequests":0,"costUSD":0.25}`,
		input, output, cacheRead, cacheWrite, cacheWrite)
}

// costState is a record of Claude Code's own total, as a line. It has no
// timestamp, as the real one.
func costState(session, modelUsage string) string {
	return `{"type":"cost-state","sessionId":"` + session + `","startTime":1795780800000,"modelUsage":` + modelUsage +
		`,"totalCostUSD":0.5,"hasUnknownModelCost":false,"totalAPIDuration":1200,"totalAPIDurationWithoutRetries":1100,` +
		`"totalToolDuration":10,"totalDuration":5000,"totalLinesAdded":4,"totalLinesRemoved":2}` + "\n"
}

// theRecord is a record of the session s-1 with one model, and theTotal is
// what a file keeps of it.
func theRecord(output int64) string {
	return costState("s-1", `{"`+fable+`":`+modelUsed(24, output, 483229, 14469)+`}`)
}

func theTotal(output int64) map[string]reader.Total {
	return map[string]reader.Total{fable: {Input: 24, Output: output, CacheRead: 483229, CacheWrite: 14469}}
}

// file gives the bytes of the file of the session s-1.
func (w *world) file() string {
	w.t.Helper()
	data, err := os.ReadFile(filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json"))
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

func (w *world) lockFile() string {
	return filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".lock")
}

// kept gives what the file of s-1 keeps of Claude Code's total, or nil.
func (w *world) kept() map[string]reader.Total {
	w.t.Helper()
	if s := w.session(); s.ClaudeCode != nil {
		return s.ClaudeCode.Models
	}
	return nil
}

// started is a world whose session Tally counts from its start.
func started(t *testing.T) (w *world, transcript, in string) {
	w = newWorld(t)
	transcript = filepath.Join(w.home, "t.jsonl")
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	return w, transcript, input(transcript, "")
}

// A file that SessionStart makes with the source startup or clear has
// `"from_start": true`. A file that anything else makes has no such
// member, and never gets it. A file that has it keeps it over every later
// hook and command.
func TestFileFromTheStart(t *testing.T) {
	for _, source := range []string{"startup", "clear"} {
		w := newWorld(t)
		transcript := filepath.Join(w.home, "t.jsonl")
		w.fire("SessionStart", input(transcript, `,"source":"`+source+`"`))
		if !w.session().FromStart || !strings.Contains(w.file(), `"from_start":true`) {
			t.Fatalf("SessionStart with the source %s: %s", source, w.file())
		}
		// Every later hook and command leaves it.
		in := input(transcript, "")
		w.fire("UserPromptSubmit", in)
		appendTo(t, transcript, call("msg_1"))
		w.ok("on", "346")
		w.fire("SubagentStop", in)
		w.fire("Stop", in)
		w.fire("SessionStart", input(transcript, `,"source":"compact"`))
		w.fire("SessionEnd", in)
		w.fire("SessionStart", input(transcript, `,"source":"resume"`))
		w.ok("off")
		w.ok("report")
		if !w.session().FromStart || strings.Count(w.file(), `"from_start":true`) != 1 {
			t.Fatalf("after every later hook, with the source %s: %s", source, w.file())
		}
	}
	for _, source := range []string{"resume", "fork", "compact", "", "STARTUP", "startup "} {
		w := newWorld(t)
		w.fire("SessionStart", input(filepath.Join(w.home, "t.jsonl"), `,"source":"`+source+`"`))
		if w.session().FromStart || strings.Contains(w.file(), "from_start") {
			t.Fatalf("SessionStart with the source %q: %s", source, w.file())
		}
	}
	for _, event := range []string{"UserPromptSubmit", "Stop", "SubagentStop", "SessionEnd"} {
		w := newWorld(t)
		transcript := filepath.Join(w.home, "t.jsonl")
		// The input of another hook can have a member `source` too.
		w.fire(event, input(transcript, `,"source":"startup"`))
		if strings.Contains(w.file(), "from_start") {
			t.Fatalf("a file that %s made: %s", event, w.file())
		}
		// A SessionStart that finds the file does not give it the member.
		w.fire("SessionStart", input(transcript, `,"source":"startup"`))
		if strings.Contains(w.file(), "from_start") {
			t.Fatalf("a file that %s made, after a SessionStart: %s", event, w.file())
		}
	}
	w := newWorld(t)
	w.ok("on", "346")
	w.fire("SessionStart", input(filepath.Join(w.home, "t.jsonl"), `,"source":"startup"`))
	if strings.Contains(w.file(), "from_start") {
		t.Fatalf("a file that a command made, after a SessionStart: %s", w.file())
	}
}

// The reading of SessionEnd, in a file from the start, with a record on
// the transcript's last line: the file has the four counts of each model
// and the cost of the whole session, and no cost of a model and no duration
// anywhere. cacheCreationInputTokens alone is
// the cache write.
func TestSessionEndKeepsTheTotal(t *testing.T) {
	w, transcript, in := started(t)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_1")+costState("s-1", `{"`+fable+`":`+modelUsed(24, 1082, 483229, 14469)+`,"`+haiku+`":`+modelUsed(1170, 14, 0, 0)+`}`))
	w.at(30)
	if stderr := w.fire("SessionEnd", in); stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	want := map[string]reader.Total{fable: {Input: 24, Output: 1082, CacheRead: 483229, CacheWrite: 14469}, haiku: {Input: 1170, Output: 14}}
	if got := w.kept(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the file keeps %+v, want %+v", got, want)
	}
	file := w.file()
	if part := `"claude_code":{"models":{"` + fable + `":{"input":24,"output":1082,"cache_read":483229,"cache_write":14469},"` + haiku + `":{"input":1170,"output":14,"cache_read":0,"cache_write":0}},"cost_usd":0.5}`; !strings.Contains(file, part) {
		t.Fatalf("the file has no %s:\n%s", part, file)
	}
	for _, word := range []string{"costUSD", "Cost", "uration", "phemeral", "thinking", "Lines", "startTime"} {
		if strings.Contains(strings.Replace(file, `"claude_code"`, "", 1), word) {
			t.Errorf("the file holds %q:\n%s", word, file)
		}
	}
	// The record is no call: the one call of the turn is counted, as before.
	if s := w.session(); s.Sums[state.NoWorkItem].Models[fable].Calls != 1 || len(s.Sums[state.NoWorkItem].Models) != 1 {
		t.Fatalf("the counts: %+v", s.Sums[state.NoWorkItem])
	}
	// `tally` and a report in groups print nothing of it.
	for _, args := range [][]string{{}, {"--json"}, {"report", "--by", "model"}, {"report", "--by", "model", "--json"}} {
		if out := w.ok(args...); strings.Contains(out, "1082") || strings.Contains(out, "1,082") || strings.Contains(out, "claude_code") || strings.Contains(out, "own total") {
			t.Errorf("tally %v prints the total:\n%s", args, out)
		}
	}
}

// Two records in one reading: the later one is kept. A record, then a
// later reading with a newer record: the newer one is kept.
func TestTheNewerRecordIsKept(t *testing.T) {
	w, transcript, in := started(t)
	appendTo(t, transcript, theRecord(4)+`{"type":"file-history-snapshot"}`+"\n"+theRecord(8))
	w.fire("SessionEnd", in)
	if got := w.kept(); !reflect.DeepEqual(got, theTotal(8)) {
		t.Fatalf("of two records in one reading: %+v", got)
	}
	// The session is resumed for one turn, and ends again.
	w.fire("SessionStart", input(transcript, `,"source":"resume"`))
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_2")+theRecord(12))
	w.fire("SessionEnd", in)
	if got := w.kept(); !reflect.DeepEqual(got, theTotal(12)) {
		t.Fatalf("after the resumed turn: %+v", got)
	}
}

// Passed over, each one: a record with another sessionId, a record in a
// subagent's file, a record with no modelUsage, and a record in which one
// count of one model is negative, is 1.5, is a text or is not there. After
// each the file has no claude_code, and the counting of the reading is as
// it was.
func TestHookPassesARecordOver(t *testing.T) {
	good := modelUsed(24, 1082, 483229, 14469)
	cases := map[string]string{
		"another sessionId":                     costState("s-2", `{"`+fable+`":`+good+`}`),
		"no modelUsage":                         strings.Replace(costState("s-1", `0`), `"modelUsage":0,`, "", 1),
		"a modelUsage of no kind":               costState("s-1", `"none"`),
		"a count is negative":                   costState("s-1", `{"`+fable+`":`+strings.Replace(good, `"outputTokens":1082`, `"outputTokens":-1`, 1)+`}`),
		"a count is 1.5":                        costState("s-1", `{"`+fable+`":`+strings.Replace(good, `"inputTokens":24`, `"inputTokens":1.5`, 1)+`}`),
		"a count is a text":                     costState("s-1", `{"`+fable+`":`+strings.Replace(good, `"cacheReadInputTokens":483229`, `"cacheReadInputTokens":"483229"`, 1)+`}`),
		"a count is not there":                  costState("s-1", `{"`+fable+`":`+strings.Replace(good, `"cacheCreationInputTokens":14469,`, "", 1)+`}`),
		"the second model's count is not there": costState("s-1", `{"`+fable+`":`+good+`,"`+haiku+`":`+strings.Replace(good, `"inputTokens":24,`, "", 1)+`}`),
	}
	for name, record := range cases {
		w, transcript, in := started(t)
		w.fire("UserPromptSubmit", in)
		appendTo(t, transcript, call("msg_1")+record)
		if stderr := w.fire("SessionEnd", in); stderr != "" {
			t.Fatalf("%s: stderr %q", name, stderr)
		}
		s := w.session()
		if s.ClaudeCode != nil || strings.Contains(w.file(), "claude_code") {
			t.Errorf("%s: the file keeps a total: %s", name, w.file())
		}
		fi, _ := os.Stat(transcript)
		if want := (reader.Counts{Calls: 1, Input: 1000, Output: 1}); s.Sums[state.NoWorkItem].Models[fable] != want || len(s.Sums) != 1 || s.Files[transcript].Offset != fi.Size() {
			t.Errorf("%s: the counting: %+v, offset %d of %d", name, s.Sums[state.NoWorkItem], s.Files[transcript].Offset, fi.Size())
		}
	}
	// A record in a subagent's file, with the session's own id.
	w, transcript, in := started(t)
	w.fire("UserPromptSubmit", in)
	sub := filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	appendTo(t, transcript, call("msg_1"))
	appendTo(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub")+theRecord(1082))
	w.fire("SessionEnd", in)
	if s := w.session(); s.ClaudeCode != nil || s.Sums[state.NoWorkItem].Models[fable].Calls != 2 {
		t.Fatalf("a record in a subagent's file: %+v, the counts %+v", s.ClaudeCode, s.Sums[state.NoWorkItem])
	}
}

// A file that is not from the start: a record is met, and nothing is kept.
func TestRecordInAFileThatIsNotFromTheStart(t *testing.T) {
	for _, first := range []string{"SessionStart resume", "SessionStart fork", "SessionStart compact", "UserPromptSubmit", "a command"} {
		w := newWorld(t)
		transcript := filepath.Join(w.home, "t.jsonl")
		in := input(transcript, "")
		switch event, source, _ := strings.Cut(first, " "); {
		case first == "a command":
			w.ok("on", "346")
			w.fire("UserPromptSubmit", in)
		case event == "SessionStart":
			w.fire(event, input(transcript, `,"source":"`+source+`"`))
		default:
			w.fire(event, in)
		}
		appendTo(t, transcript, call("msg_1")+theRecord(1082))
		w.fire("SessionEnd", in)
		if s := w.session(); s.ClaudeCode != nil || s.FromStart || strings.Contains(w.file(), "claude_code") {
			t.Errorf("a file that %s made keeps a total: %s", first, w.file())
		}
	}
}

// When the kept total goes. A record, and after it in the same reading a
// counted call of the transcript: nothing is kept. A kept total, then a
// reading that counts a call of a subagent's file: the total is gone. A
// kept total, then a reading that counts no call: it stays.
func TestKeptTotalGoesWhenTheSessionGoesOn(t *testing.T) {
	w, transcript, in := started(t)
	appendTo(t, transcript, theRecord(8)+call("msg_1"))
	w.fire("SessionEnd", in)
	if w.kept() != nil {
		t.Fatalf("a record with a counted call after it: %+v", w.kept())
	}

	w, transcript, in = started(t)
	appendTo(t, transcript, call("msg_1")+theRecord(8))
	w.fire("SessionEnd", in)
	if w.kept() == nil {
		t.Fatal("no total is kept")
	}
	// Readings that count no call: hooks with nothing new, a command, and a
	// transcript that got only a record that is no call.
	w.fire("Stop", in)
	w.fire("SubagentStop", in)
	w.ok("on", "346")
	appendTo(t, transcript, `{"type":"user","timestamp":"2026-11-27T12:00:09.000Z","message":{"role":"user"}}`+"\n")
	w.fire("UserPromptSubmit", in)
	if got := w.kept(); !reflect.DeepEqual(got, theTotal(8)) {
		t.Fatalf("after readings that counted no call: %+v", got)
	}
	// A call of a subagent's file.
	sub := filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	appendTo(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub"))
	w.fire("SubagentStop", in)
	if w.kept() != nil || strings.Contains(w.file(), "claude_code") {
		t.Fatalf("after a reading that counted a subagent's call: %s", w.file())
	}

	// A kept total, then a command's reading that counts a call of the transcript.
	w, transcript, in = started(t)
	appendTo(t, transcript, theRecord(8))
	w.fire("SessionEnd", in)
	appendTo(t, transcript, call("msg_2"))
	w.ok("on", "346")
	if w.kept() != nil {
		t.Fatalf("after a command's reading that counted a call: %+v", w.kept())
	}
}

// SessionEnd sets `ended_at` to now, in whole seconds. SessionStart takes
// it away, and so does UserPromptSubmit. No other hook and no command
// changes it.
func TestEndedAt(t *testing.T) {
	w, transcript, in := started(t)
	if !w.session().EndedAt.IsZero() || strings.Contains(w.file(), "ended_at") {
		t.Fatalf("a session that did not end: %s", w.file())
	}
	end := func(seconds int) {
		t.Helper()
		w.now = t0.Add(time.Duration(seconds)*time.Second + 700*time.Millisecond)
		w.fire("SessionEnd", in)
		if got := w.session().EndedAt; !got.Equal(t0.Add(time.Duration(seconds) * time.Second)) {
			t.Fatalf("ended_at is %v, want %d seconds after the start", got, seconds)
		}
	}
	end(40)
	if !strings.Contains(w.file(), `"ended_at":"2026-11-27T12:00:40Z"`) {
		t.Fatalf("the file: %s", w.file())
	}
	// These leave it, also at a later time.
	w.at(45)
	w.fire("Stop", in)
	w.fire("SubagentStop", in)
	w.ok("on", "346")
	w.ok("off")
	w.ok("report")
	if got := w.session().EndedAt; !got.Equal(t0.Add(40 * time.Second)) {
		t.Fatalf("after hooks and commands that leave it: %v", got)
	}
	// These take it away.
	for i, source := range []string{"startup", "resume", "clear", "compact", "fork", ""} {
		w.fire("SessionStart", input(transcript, `,"source":"`+source+`"`))
		if !w.session().EndedAt.IsZero() || strings.Contains(w.file(), "ended_at") {
			t.Fatalf("after SessionStart with the source %q: %s", source, w.file())
		}
		end(50 + i)
	}
	w.fire("UserPromptSubmit", in)
	if !w.session().EndedAt.IsZero() || strings.Contains(w.file(), "ended_at") {
		t.Fatalf("after UserPromptSubmit: %s", w.file())
	}
}

// A SessionStart that cannot make the baseline, because the subagents
// folder cannot be listed, makes a file with the unread mark and no
// `from_start`: a later hook makes the baseline, and what the session
// spent before that hook is not counted. Such a file keeps no total.
func TestFileWithNoBaselineIsNotFromTheStart(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists a folder of mode 000")
	}
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	sub := filepath.Join(w.home, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })
	w.fire("SessionStart", input(transcript, `,"source":"startup"`))
	if s := w.session(); !s.Unread || s.FromStart || strings.Contains(w.file(), "from_start") {
		t.Fatalf("a file with no baseline: %s", w.file())
	}
	appendTo(t, transcript, call("msg_not_counted"))
	if err := os.Chmod(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	in := input(transcript, "")
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_1")+theRecord(1082))
	w.fire("SessionEnd", in)
	if s := w.session(); s.Unread || s.FromStart || s.ClaudeCode != nil || s.Sums[state.NoWorkItem].Models[fable].Calls != 1 {
		t.Fatalf("after the baseline of a later hook: %s", w.file())
	}
}

// ended is a session from the start that ended after one turn with 346 on,
// and whose transcript then got more lines: at `/clear` Claude Code
// appends its record after the session's last hook.
func ended(t *testing.T, late string) (w *world, transcript string) {
	w, transcript, in := started(t)
	w.ok("on", "346")
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_1"))
	w.at(30)
	w.fire("SessionEnd", in)
	if w.kept() != nil || w.session().EndedAt.IsZero() {
		t.Fatalf("after the session's end: %s", w.file())
	}
	appendTo(t, transcript, late)
	return w, transcript
}

// The late reading. A session with `ended_at` whose transcript got a
// record after its last hook: `tally report` keeps the total, and the
// offset is the file's size. A second report does not open the session's
// lock file again.
func TestReportReadsAnEndedSessionOnceMore(t *testing.T) {
	for _, args := range [][]string{{"report"}, {"report", "--json"}, {"report", "346"}, {"report", "999", "--json"}, {"report", "--by", "model"}, {"report", "--by", "roadmap"}, {"report", "--by", "tag", "--json"}} {
		w, transcript := ended(t, theRecord(1082))
		before := w.session()
		w.at(500)
		if code, _, stderr := w.tally(args...); code != 0 || (stderr != "" && stderr != noBoardLine+"\n") {
			t.Fatalf("tally %v: exit %d, stderr %q", args, code, stderr)
		}
		s := w.session()
		fi, _ := os.Stat(transcript)
		if !reflect.DeepEqual(w.kept(), theTotal(1082)) || s.Files[transcript].Offset != fi.Size() {
			t.Fatalf("after tally %v: the total %+v, the offset %d of %d", args, w.kept(), s.Files[transcript].Offset, fi.Size())
		}
		// No turn rule: the seconds, the set and the end are as they were.
		if s.Sums["346"].Seconds != before.Sums["346"].Seconds || !s.EndedAt.Equal(before.EndedAt) || s.Turn != nil || !reflect.DeepEqual(s.On, before.On) {
			t.Fatalf("after tally %v, the late reading changed more: %s", args, w.file())
		}
		// A second report reads nothing, and does not open the lock file.
		file := w.file()
		if err := os.Remove(w.lockFile()); err != nil {
			t.Fatal(err)
		}
		w.ok(args...)
		if _, err := os.Lstat(w.lockFile()); err == nil || w.file() != file {
			t.Fatalf("a second tally %v opened the lock file again, or changed the file", args)
		}
	}
	// `tally`, with no report, does no late reading.
	w, _ := ended(t, theRecord(1082))
	file := w.file()
	w.ok()
	w.ok("--json")
	if w.file() != file {
		t.Fatalf("tally read the ended session:\n%s", w.file())
	}
}

// What the late reading counts goes to the work items the session was on:
// a transcript that got one model call and a record after the last hook
// gives that call to the `on` of the file, and keeps the total. The same
// report prints the call.
func TestLateReadingCountsForTheWorkItemsThatWereOn(t *testing.T) {
	w, _ := ended(t, call("msg_late")+theRecord(1082))
	out := w.ok("report")
	// The made call has more input than the made record: the test's numbers,
	// and no session's.
	if want := "346: 0 min\n  " + fable + ": 2 calls, input 2,000, output 2, cache read 0, cache write 0\n" +
		"Claude Code's own total, of 1 session:\n  " + fable + ": input 24, output 1,082, cache read 483,229, cache write 14,469\n" +
		"counted in their transcripts:\n  " + fable + ": input 2,000, output 2, cache read 0, cache write 0\n" +
		"not in the transcripts, on no work item:\n  " + fable + ": input -1,976, output 1,080, cache read 483,229, cache write 14,469\n" +
		lastLine + "\n"; out != want {
		t.Fatalf("report printed:\n%s\nwant:\n%s", out, want)
	}
	if s := w.session(); s.Sums["346"].Models[fable].Calls != 2 || len(s.Sums) != 1 || !reflect.DeepEqual(w.kept(), theTotal(1082)) {
		t.Fatalf("after the late reading: %s", w.file())
	}
	// A call after the record: the session went on with no hook. Its call
	// is counted, and no total is kept.
	w, _ = ended(t, theRecord(1082)+call("msg_late"))
	w.ok("report")
	if s := w.session(); s.Sums["346"].Models[fable].Calls != 2 || w.kept() != nil {
		t.Fatalf("with a call after the record: %s", w.file())
	}
}

// The late reading is for every ended session, also one that Tally did not
// count from its start: its call is counted, and no total is kept.
func TestLateReadingOfASessionThatIsNotFromTheStart(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	in := input(transcript, "")
	w.fire("SessionStart", input(transcript, `,"source":"resume"`))
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_1"))
	w.fire("SessionEnd", in)
	appendTo(t, transcript, call("msg_late")+theRecord(1082))
	w.ok("report", "--by", "model")
	fi, _ := os.Stat(transcript)
	if s := w.session(); s.Sums[state.NoWorkItem].Models[fable].Calls != 2 || s.ClaudeCode != nil || s.FromStart || s.Files[transcript].Offset != fi.Size() {
		t.Fatalf("after the late reading: %s", w.file())
	}
}

// A transcript whose last line has no newline: the reading leaves that
// line for later, as every reading does. A report then writes the
// session's file one time, for the whole lines, and not again.
func TestLateReadingWithALastLineThatIsNotWhole(t *testing.T) {
	half := strings.TrimSuffix(theRecord(1082), "}\n")
	w, transcript := ended(t, call("msg_late")+half)
	w.ok("report")
	s := w.session()
	fi, _ := os.Stat(transcript)
	if s.Sums["346"].Models[fable].Calls != 2 || s.ClaudeCode != nil || s.Files[transcript].Offset != fi.Size()-int64(len(half)) {
		t.Fatalf("after the first report: %s", w.file())
	}
	path := filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json")
	written, _ := os.Stat(path)
	for i := 0; i < 3; i++ {
		w.ok("report")
	}
	if again, _ := os.Stat(path); !os.SameFile(written, again) {
		t.Fatal("a report that read nothing new wrote the session's file again")
	}
	// The line is made whole: the next report keeps the total.
	appendTo(t, transcript, "}\n")
	w.ok("report")
	if !reflect.DeepEqual(w.kept(), theTotal(1082)) {
		t.Fatalf("after the line was whole: %s", w.file())
	}
}

// The late reading looks at a session's file again when it has the lock.
// A hook of the session can have run since the report listed the files:
// then the session is no longer an ended one, or its transcript is read.
// A session's file that is gone is not made again.
func TestLateReadingLooksAgainUnderTheLock(t *testing.T) {
	w, transcript := ended(t, call("msg_late")+theRecord(1082))
	a := app{env: func(name string) string { return w.env[name] }, now: func() time.Time { return w.now }}
	stale, _, err := w.dir().All()
	if err != nil || len(stale) != 1 || stale[0].EndedAt.IsZero() {
		t.Fatalf("the files: %+v, %v", stale, err)
	}
	// The session goes on: its own hook reads the transcript, and the
	// session is no ended one.
	w.fire("UserPromptSubmit", input(transcript, ""))
	appendTo(t, transcript, call("msg_of_the_new_turn"))
	file := w.file()
	if done := a.readEnded(w.dir(), stale); done || w.file() != file {
		t.Fatalf("the late reading changed the file of a session that went on: done %v\n%s", done, w.file())
	}
	// The file is gone.
	gone, _ := ended(t, theRecord(1082))
	stale, _, _ = gone.dir().All()
	path := filepath.Join(gone.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	b := app{env: func(name string) string { return gone.env[name] }, now: func() time.Time { return gone.now }}
	if done := b.readEnded(gone.dir(), stale); done {
		t.Fatal("the late reading says that it wrote a file that is gone")
	}
	if _, err := os.Lstat(path); err == nil {
		t.Fatal("the late reading made the file again")
	}
}

// What a report leaves as it is, with no line: a session with no
// `ended_at` whose transcript grew; a session whose transcript is gone, or
// is no regular file; and a session whose lock another process holds.
func TestWhatTheLateReadingLeaves(t *testing.T) {
	// No ended_at: the session still runs, and its own hooks read it.
	w, transcript, in := started(t)
	w.fire("UserPromptSubmit", in)
	appendTo(t, transcript, call("msg_1")+theRecord(1082))
	file := w.file()
	if code, _, stderr := w.tally("report"); code != 0 || stderr != "" || w.file() != file {
		t.Fatalf("a session with no ended_at: exit %d, stderr %q, the file:\n%s", code, stderr, w.file())
	}

	// The transcript is gone, is a directory, or is a symbolic link.
	for name, replace := range map[string]func(path string) error{
		"gone":            func(string) error { return nil },
		"a directory":     func(path string) error { return os.Mkdir(path, 0o700) },
		"a symbolic link": func(path string) error { return os.Symlink(path+".kept", path) },
	} {
		w, transcript := ended(t, theRecord(1082))
		if err := os.Rename(transcript, transcript+".kept"); err != nil {
			t.Fatal(err)
		}
		if err := replace(transcript); err != nil {
			t.Fatal(err)
		}
		file := w.file()
		if code, _, stderr := w.tally("report"); code != 0 || stderr != "" || w.file() != file {
			t.Errorf("a transcript that is %s: exit %d, stderr %q, the file:\n%s", name, code, stderr, w.file())
		}
	}

	// The lock is held. The report does not wait for it: it ends in under
	// one second, exits 0 and leaves the file. The second is the limit of
	// the step's own line. TestUpdateNowDoesNotWait of the package state
	// holds the same rule with no clock.
	w, _ = ended(t, theRecord(1082))
	file = w.file()
	held, err := os.OpenFile(w.lockFile(), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	code, stdout, stderr := w.tally("report")
	if took := time.Since(start); took >= time.Second {
		t.Fatalf("the report took %v with the lock held: the step's limit is one second", took)
	}
	if want := "346: 0 min\n  " + fable + ": 1 calls, input 1,000, output 1, cache read 0, cache write 0\n" + noTotal(1) + lastLine + "\n"; code != 0 || stderr != "" || stdout != want || w.file() != file {
		t.Fatalf("with the lock held: exit %d, stderr %q, stdout:\n%s\nthe file:\n%s", code, stderr, stdout, w.file())
	}
	// With the lock free, the next report does the reading.
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	w.ok("report")
	if !reflect.DeepEqual(w.kept(), theTotal(1082)) {
		t.Fatalf("after the lock was free: %s", w.file())
	}
}
