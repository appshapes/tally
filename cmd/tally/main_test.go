package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

const fable = "claude-fable-5-2"

var t0 = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

// TestMain makes the test program stand in for brigade: a test puts a
// link to it named `brigade` on its PATH. As brigade it answers
// `work-item show <number> --json` by the number:
//
//	404  the board has no such work item (exit 6, as brigade 0.61.0)
//	500  an answer that is no JSON
//	503  an error that is not "not_found"
//	900  no answer for thirty seconds
//	601  the work item, with an id of 65 characters
//	602  the work item, with an id that has a space
//	603  the work item, with an id that has a control character
//	604  the work item, with an id of 64 characters
//	605  the work item, with an empty id
//	606  the work item, with an id that has a space, and an error's code too
//	else the work item, with the id `id-<number>`, or with the id in
//	     $HOME/brigade-id when that file is there: another board
//
// It writes the names of its environment variables to $HOME/brigade-env.
//
// It answers `work-item list --all --json`, `work-item list --closed
// --json` and `roadmap --json` from the files `open.json`, `closed.json`
// and `roadmap.json` of $HOME/board: a file that is not there is an exit 1
// with no output, and a file that begins with `HANG` is a call that does
// not come back for thirty seconds, with a child process of its own that
// also lives thirty seconds; what follows the first line is printed first.
// `work-item show <number> --json` is answered the same way from the file
// `show-<number>.json` there, when there is one.
// For each of these calls it adds one line to $HOME/brigade-calls, the
// arguments and the names of its environment variables, and writes its
// process id, and its child's, to $HOME/brigade-pid.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) != "brigade" {
		os.Exit(m.Run())
	}
	var names []string
	for _, kv := range os.Environ() {
		names = append(names, strings.SplitN(kv, "=", 2)[0])
	}
	sort.Strings(names)
	_ = os.WriteFile(filepath.Join(os.Getenv("HOME"), "brigade-env"), []byte(strings.Join(names, " ")), 0o600)
	file, ok := map[string]string{
		"work-item list --all --json": "open.json", "work-item list --closed --json": "closed.json", "roadmap --json": "roadmap.json",
	}[strings.Join(os.Args[1:], " ")]
	home := os.Getenv("HOME")
	if !ok && len(os.Args) == 5 && os.Args[2] == "show" {
		file = "show-" + os.Args[3] + ".json"
		_, err := os.Stat(filepath.Join(home, "board", file))
		ok = err == nil
	}
	if ok || len(os.Args) == 5 {
		if calls, err := os.OpenFile(filepath.Join(home, "brigade-calls"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600); err == nil {
			_, _ = fmt.Fprintf(calls, "%s | %s\n", strings.Join(os.Args[1:], " "), strings.Join(names, " "))
			_ = calls.Close()
		}
	}
	if ok {
		_ = os.WriteFile(filepath.Join(home, "brigade-pid"), []byte(fmt.Sprint(os.Getpid())), 0o600)
		answer, err := os.ReadFile(filepath.Join(home, "board", file))
		switch {
		case err != nil:
			os.Exit(1)
		case strings.HasPrefix(string(answer), "HANG"):
			child := exec.Command("/bin/sleep", "30")
			if err := child.Start(); err == nil {
				_ = os.WriteFile(filepath.Join(home, "brigade-pid"), []byte(fmt.Sprint(os.Getpid(), " ", child.Process.Pid)), 0o600)
			}
			_, _ = os.Stdout.WriteString(strings.TrimPrefix(strings.TrimPrefix(string(answer), "HANG"), "\n"))
			time.Sleep(30 * time.Second)
		default:
			_, _ = os.Stdout.Write(answer)
		}
		// Not os.Exit: under the race detector an exit with code 0 waits one
		// second, and a report in groups starts three or more of these.
		syscall.Exit(0)
	}
	if len(os.Args) != 5 || os.Args[1] != "work-item" || os.Args[2] != "show" || os.Args[4] != "--json" {
		fmt.Println("the stand-in was called with", os.Args[1:])
		os.Exit(3)
	}
	switch number := os.Args[3]; number {
	case "404":
		fmt.Println(`{"ok":false,"protocol_version":"1","error":{"code":"not_found","message":"the board has no work item 404"}}`)
		os.Exit(6)
	case "500":
		fmt.Println("this is no JSON")
	case "503":
		fmt.Println(`{"ok":false,"protocol_version":"1","error":{"code":"config","message":"brigade work-item needs a Brigade session"}}`)
		os.Exit(4)
	case "900":
		time.Sleep(30 * time.Second)
	case "606":
		fmt.Println(`{"ok":true,"protocol_version":"1","result":{"verb":"show","item":{"id":"id 606","number":606}},"error":{"code":"not_found"}}`)
	default:
		id := "id-" + number
		if other, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "brigade-id")); err == nil {
			id = string(other)
		}
		switch number {
		case "601":
			id = strings.Repeat("a", 65)
		case "602":
			id = "id 602"
		case "603":
			id = `id\u0007603`
		case "604":
			id = strings.Repeat("a", 64)
		case "605":
			id = ""
		}
		fmt.Printf(`{"ok":true,"protocol_version":"1","result":{"verb":"show","item":{"id":"%s","number":%s,"closed":true}}}`+"\n", id, number)
	}
	os.Exit(0)
}

// world is one machine for a test: a home, a session and a clock.
type world struct {
	t    *testing.T
	home string
	env  map[string]string
	now  time.Time
	// stdin is what the next command reads: a hook's input.
	stdin string
	// said is the text the last SessionStart hook handed the model.
	said string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	home := t.TempDir()
	return &world{t: t, home: home, now: t0, env: map[string]string{
		"HOME": home, "PATH": filepath.Join(home, "empty"), sessionVariable: "s-1",
		"CLAUDE_PID": "4242", "SECRET_TOKEN": "never passed on",
	}}
}

// withBrigade puts the stand-in for brigade on the world's PATH.
func (w *world) withBrigade() *world {
	w.t.Helper()
	self, err := os.Executable()
	if err != nil {
		w.t.Fatal(err)
	}
	bin := filepath.Join(w.home, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(bin, "brigade")); err != nil {
		w.t.Fatal(err)
	}
	w.env["PATH"] = bin
	return w
}

// tally runs the command and gives its exit code and what it printed.
func (w *world) tally(args ...string) (code int, stdout, stderr string) {
	w.t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, func(name string) string { return w.env[name] }, strings.NewReader(w.stdin), &out, &errOut, func() time.Time { return w.now })
	return code, out.String(), errOut.String()
}

// ok runs the command, which must exit 0, and gives its stdout.
func (w *world) ok(args ...string) string {
	w.t.Helper()
	code, stdout, stderr := w.tally(args...)
	if code != 0 {
		w.t.Fatalf("tally %v: exit %d, stderr %q", args, code, stderr)
	}
	return stdout
}

func (w *world) dir() state.Dir {
	w.t.Helper()
	d, err := state.In(w.home)
	if err != nil {
		w.t.Fatal(err)
	}
	return d
}

func (w *world) session() *state.Session {
	w.t.Helper()
	s, err := w.dir().Load("s-1")
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

// hook stands in for a hook of step 3: it reads, then applies a turn rule.
func (w *world) hook(transcript string, rule func(*state.Session)) {
	w.t.Helper()
	if err := w.dir().Update("s-1", func(s *state.Session, isNew bool) error {
		if isNew {
			s.Baseline(transcript, w.now)
		} else if _, err := s.Read(transcript, w.now); err != nil {
			return err
		}
		rule(s)
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
}

func call(id string) string {
	return `{"type":"assistant","timestamp":"2026-11-27T12:00:00.000Z","message":{"id":"` + id + `","model":"` + fable +
		`","usage":{"input_tokens":1000,"output_tokens":1}}}` + "\n"
}

// stamped is a call like call's, dated so many seconds after t0.
func stamped(id string, seconds int) string {
	return strings.Replace(call(id), "2026-11-27T12:00:00.000Z", t0.Add(time.Duration(seconds)*time.Second).Format("2006-01-02T15:04:05.000Z"), 1)
}

func appendTo(t *testing.T, path, body string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(body); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// `on 346 349`, then `off 346`, leaves 349. With no brigade on PATH a
// number is taken, with no id and no line on stderr.
func TestOnThenOffLeavesTheRest(t *testing.T) {
	w := newWorld(t)
	code, stdout, stderr := w.tally("on", "346", "349")
	if code != 0 || stdout != "on: 346, 349\n" || stderr != "" {
		t.Fatalf("on: exit %d, %q, %q", code, stdout, stderr)
	}
	if got := w.ok("off", "346"); got != "on: 349\n" {
		t.Fatalf("off 346 printed %q", got)
	}
	s := w.session()
	if len(s.On) != 1 || s.On[0] != (state.WorkItem{Number: 349}) {
		t.Fatalf("on %+v", s.On)
	}
	// A number that is on stays one time; off with no number empties the set.
	if got := w.ok("on", "349", "12", "12"); got != "on: 349, 12\n" {
		t.Fatalf("on 349 12 12 printed %q", got)
	}
	if got := w.ok("off"); got != "on: nothing\n" {
		t.Fatalf("off printed %q", got)
	}
}

// A number that brigade does not know is refused with exit 2. An unknown
// number among several refuses the whole command.
func TestNumberThatBrigadeDoesNotKnowIsRefused(t *testing.T) {
	w := newWorld(t).withBrigade()
	if got := w.ok("on", "346"); got != "on: 346\n" {
		t.Fatalf("on 346 printed %q", got)
	}
	code, stdout, stderr := w.tally("on", "349", "404", "350")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "the board has no work item 404") {
		t.Fatalf("exit %d, %q, %q", code, stdout, stderr)
	}
	s := w.session()
	if len(s.On) != 1 || s.On[0] != (state.WorkItem{Number: 346, ID: "id-346"}) {
		t.Fatalf("on %+v, want 346 alone, with its id", s.On)
	}
	// A brigade in a PATH entry that is no absolute path is not run: the
	// number is taken as with no brigade.
	relative := newWorld(t)
	relative.env["PATH"] = "bin"
	if err := os.Mkdir(filepath.Join(relative.home, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	if err := os.Symlink(self, filepath.Join(relative.home, "bin", "brigade")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(relative.home)
	if code, stdout, stderr := relative.tally("on", "404"); code != 0 || stdout != "on: 404\n" || stderr != "" {
		t.Fatalf("with brigade in a relative PATH entry: exit %d, %q, %q", code, stdout, stderr)
	}
	// The child got the four variables Tally passes on, of those that are set.
	env, err := os.ReadFile(filepath.Join(w.home, "brigade-env"))
	if err != nil || string(env) != "CLAUDE_PID HOME PATH" {
		t.Fatalf("brigade's environment: %q, %v", env, err)
	}
}

// A brigade that times out, or answers no JSON, lets the number in with
// an empty id and a line on stderr. So does one that fails another way.
func TestBrigadeThatGivesNoAnswerLetsTheNumberIn(t *testing.T) {
	if brigadeWait != 10*time.Second {
		t.Fatalf("the wait for brigade is %v, want ten seconds", brigadeWait)
	}
	// The stand-in for 900 lives ten times longer than the wait and than the
	// bound below, so the test fails when the wait does not end it.
	brigadeWait = 2 * time.Second
	defer func() { brigadeWait = 10 * time.Second }()
	w := newWorld(t).withBrigade()
	start := time.Now()
	code, stdout, stderr := w.tally("on", "500", "900", "503", "7")
	if code != 0 || stdout != "on: 500, 900, 503, 7\n" {
		t.Fatalf("exit %d, %q, %q", code, stdout, stderr)
	}
	if time.Since(start) > 12*time.Second {
		t.Fatalf("the command waited %v for a brigade that does not answer", time.Since(start))
	}
	for _, n := range []string{"500", "900", "503"} {
		if !strings.Contains(stderr, "brigade gave no answer for work item "+n+";") {
			t.Fatalf("no line for %s in %q", n, stderr)
		}
	}
	if strings.Count(stderr, "\n") != 3 {
		t.Fatalf("stderr has other lines: %q", stderr)
	}
	want := []state.WorkItem{{Number: 500}, {Number: 900}, {Number: 503}, {Number: 7, ID: "id-7"}}
	if s := w.session(); fmt.Sprint(s.On) != fmt.Sprint(want) {
		t.Fatalf("on %+v, want %+v", s.On, want)
	}
}

// `tally` outside a session prints `tally: not inside a session` and
// exits 2. `tally report` needs no session.
func TestOutsideASession(t *testing.T) {
	w := newWorld(t)
	delete(w.env, sessionVariable)
	for _, args := range [][]string{{}, {"--json"}, {"on", "346"}, {"off"}} {
		code, stdout, stderr := w.tally(args...)
		if code != 2 || stdout != "" || stderr != "tally: not inside a session\n" {
			t.Fatalf("tally %v: exit %d, %q, %q", args, code, stdout, stderr)
		}
	}
	if got := w.ok("report"); got != lastLine+"\n" {
		t.Fatalf("report printed %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.home, ".local")); !os.IsNotExist(err) {
		t.Fatalf("a command that changes nothing made a directory: %v", err)
	}
	delete(w.env, "HOME")
	if code, _, stderr := w.tally("report"); code != 1 || stderr != "tally: HOME is not set\n" {
		t.Fatalf("with no HOME: exit %d, %q", code, stderr)
	}
}

// A file that a command made is marked unread; the first hook rule that
// sees it sets the offsets to the files' sizes and removes the mark, and
// nothing of the transcript before that is counted.
func TestFileThatACommandMadeIsUnread(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	appendTo(t, transcript, call("msg_before"))
	w.ok("on", "346")
	if s := w.session(); !s.Unread || s.TranscriptPath != "" || len(s.Files) != 0 {
		t.Fatalf("after on: %+v", s)
	}
	// A second command settles nothing: there is no path, and the mark stays.
	w.ok("on", "349")
	if s := w.session(); !s.Unread || len(s.Sums) != 0 {
		t.Fatalf("after a second on: %+v", s)
	}

	w.hook(transcript, func(s *state.Session) { s.Prompt(w.now) })
	fi, _ := os.Stat(transcript)
	if s := w.session(); s.Unread || s.TranscriptPath != transcript || s.Files[transcript].Offset != fi.Size() || len(s.Sums) != 0 {
		t.Fatalf("after the first hook: %+v", s)
	}
	appendTo(t, transcript, call("msg_after"))
	w.now = t0.Add(60 * time.Second)
	w.hook(transcript, func(s *state.Session) { s.Stop(w.now, nil, false) })
	s := w.session()
	if got := s.Sums["346"].Models[fable]; got.Calls != 1 || got.Input != 500 || s.Sums["346"].Seconds != 30 {
		t.Fatalf("346 has %+v and %d seconds, want one call, input 500, 30 seconds", got, s.Sums["346"].Seconds)
	}
}

// `off 346` and `on 349` in the third minute of an open turn: 346 has the
// seconds and the tokens up to the command, 349 what comes after. The
// turn is cut at the newest record read, not at now.
func TestOnAndOffSettleFirst(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	w.hook(transcript, func(s *state.Session) { s.SetOn([]state.WorkItem{{Number: 346}}); s.Prompt(w.now) })

	appendTo(t, transcript, stamped("msg_for_346", 170))
	w.now = t0.Add(180 * time.Second)
	if got := w.ok("off", "346"); got != "on: nothing\n" {
		t.Fatalf("off 346 printed %q", got)
	}
	if got := w.ok("on", "349"); got != "on: 349\n" {
		t.Fatalf("on 349 printed %q", got)
	}
	s := w.session()
	if got := s.Sums["346"]; got.Seconds != 170 || got.Models[fable].Input != 1000 || got.Models[fable].Calls != 1 {
		t.Fatalf("346 after the commands: %+v", got)
	}
	if s.Turn == nil || !s.Turn.StartedAt.Equal(t0.Add(170*time.Second)) {
		t.Fatalf("the turn: %+v", s.Turn)
	}

	appendTo(t, transcript, stamped("msg_for_349_a", 200)+stamped("msg_for_349_b", 230))
	w.now = t0.Add(240 * time.Second)
	w.hook(transcript, func(s *state.Session) { s.Stop(w.now, nil, false) })
	s = w.session()
	if got := s.Sums["346"]; got.Seconds != 170 || got.Models[fable].Input != 1000 {
		t.Fatalf("346 at the end: %+v", got)
	}
	if got := s.Sums["349"]; got.Seconds != 70 || got.Models[fable].Input != 2000 || got.Models[fable].Calls != 2 {
		t.Fatalf("349 at the end: %+v", got)
	}
	// Nothing went to "no work item" between the two commands.
	if got := s.Sums[state.NoWorkItem]; got != nil && (got.Seconds != 0 || len(got.Models) != 0) {
		t.Fatalf("no work item: %+v", got)
	}

	// A command whose reading fails changes nothing, and exits 1.
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(transcript, 0o700); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := w.tally("off"); code != 1 || stdout != "" || !strings.HasPrefix(stderr, "tally: ") {
		t.Fatalf("off with a transcript that is a directory: exit %d, %q, %q", code, stdout, stderr)
	}
	if s := w.session(); len(s.On) != 1 {
		t.Fatalf("on %+v after a command that failed", s.On)
	}
}

// A session file of another "v" is never written over, and `tally report`
// leaves it out with exit 0.
func TestFileOfAnotherVersion(t *testing.T) {
	w := newWorld(t)
	w.ok("on", "346")
	other := *w
	other.env = map[string]string{"HOME": w.home, "PATH": w.env["PATH"], sessionVariable: "s-2"}
	other.ok("on", "349")
	path := filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-2")+".json")
	body := `{"v":2,"session_id":"s-2","sums":{"349":{"seconds":6000,"models":{}}}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"on", "350"}, {"off"}, {}} {
		if code, stdout, stderr := other.tally(args...); code != 1 || stdout != "" || stderr != "tally: not a session file of this version\n" {
			t.Fatalf("tally %v: exit %d, %q, %q", args, code, stdout, stderr)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != body {
		t.Fatalf("the file was written over: %s", data)
	}
	// The file that is left out is no session of the report: the one line
	// is for the session s-1, which has no total of Claude Code's.
	code, stdout, stderr := w.tally("report")
	if code != 0 || stdout != noTotal(1)+lastLine+"\n" {
		t.Fatalf("report: exit %d, %q", code, stdout)
	}
	if want := "tally: left out " + state.Key("s-2") + ".json: it is no session file of this version\n"; stderr != want {
		t.Fatalf("report's stderr %q, want %q", stderr, want)
	}
}

// What `tally` and `tally report` print, as text and as JSON.
func TestWhatTheCommandsPrint(t *testing.T) {
	w := newWorld(t)
	if got := w.ok(); got != "on: nothing\n"+lastLine+"\n" {
		t.Fatalf("tally with no file printed %q", got)
	}
	if got := w.ok("--json"); got != `{"session_id":"s-1","on":[],"sums":{}}`+"\n" {
		t.Fatalf("tally --json with no file printed %q", got)
	}
	if err := w.dir().Update("s-1", func(s *state.Session, _ bool) error {
		s.SetOn([]state.WorkItem{{Number: 346, ID: "id-346"}})
		s.Sums = map[string]*state.Sum{
			"346": {Seconds: 3900, Models: map[string]reader.Counts{
				fable: {Calls: 3, Input: 10, Output: 200, CacheRead: 4000, CacheWrite5m: 20, CacheWrite1h: 25, CacheWriteUnsplit: 5},
				"":    {Calls: 1234, FastCalls: 2, Input: 1234567},
			}},
			"99":             {Seconds: 59, Models: map[string]reader.Counts{}},
			state.NoWorkItem: {Seconds: 300, Models: map[string]reader.Counts{"claude-haiku-5-5": {Calls: 1, Output: 7}}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	text := "99: 0 min\n" +
		"346 (on): 1 h 5 min\n" +
		"  claude-fable-5-2: 3 calls, input 10, output 200, cache read 4,000, cache write 50\n" +
		"  model not given: 1,234 calls, fast calls 2, input 1,234,567, output 0, cache read 0, cache write 0\n" +
		"no work item: 5 min\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		lastLine + "\n"
	if got := w.ok(); got != "on: 346\n"+text {
		t.Fatalf("tally printed:\n%s\nwant:\non: 346\n%s", got, text)
	}
	if got := w.ok("report"); got != strings.Replace(strings.Replace(text, " (on)", "", 1), lastLine, noTotal(1)+lastLine, 1) {
		t.Fatalf("report printed:\n%s", got)
	}
	if got := w.ok("report", "99"); got != "99: 0 min\n"+lastLine+"\n" {
		t.Fatalf("report 99 printed %q", got)
	}
	if got := w.ok("report", "7"); got != "7: nothing counted\n"+lastLine+"\n" {
		t.Fatalf("report 7 printed %q", got)
	}

	var status struct {
		SessionID string                `json:"session_id"`
		On        []state.WorkItem      `json:"on"`
		Sums      map[string]*state.Sum `json:"sums"`
	}
	out := w.ok("--json")
	if err := json.Unmarshal([]byte(out), &status); err != nil || strings.Contains(out, "counted from") {
		t.Fatalf("tally --json: %v, %q", err, out)
	}
	if status.SessionID != "s-1" || len(status.On) != 1 || status.On[0].ID != "id-346" || status.Sums["346"].Models[fable].CacheWrite1h != 25 || len(status.Sums) != 3 {
		t.Fatalf("tally --json: %+v", status)
	}
	if got := w.ok("report", "99", "--json"); got != `{"rows":[{"number":99,"id":"","seconds":59,"models":{}}]}`+"\n" {
		t.Fatalf("report 99 --json printed %q", got)
	}
	if got := w.ok("report", "--json", "7"); got != `{"rows":[]}`+"\n" {
		t.Fatalf("report 7 --json printed %q", got)
	}

	// A second session of this machine adds to the report, and not to tally.
	other := *w
	other.env = map[string]string{"HOME": w.home, "PATH": w.env["PATH"], sessionVariable: "s-2"}
	if err := other.dir().Update("s-2", func(s *state.Session, _ bool) error {
		s.Sums = map[string]*state.Sum{"99": {Seconds: 61, Models: map[string]reader.Counts{fable: {Calls: 1}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.ok("report", "99"); got != "99: 2 min\n  claude-fable-5-2: 1 calls, input 0, output 0, cache read 0, cache write 0\n"+lastLine+"\n" {
		t.Fatalf("report 99 with two sessions printed %q", got)
	}
}

// A command that is not one of Tally's is a usage error: exit 2, the
// usage on stderr, nothing on stdout, nothing changed.
func TestUsageErrors(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{
		{"on"}, {"on", "abc"}, {"on", "0"}, {"on", "-3"}, {"on", "+3"}, {"on", "3.5"}, {"on", "346", "--json"},
		{"off", "abc"}, {"off", "--json"}, {"report", "1", "2"}, {"report", "abc"}, {"status"},
		{"--help"}, {"346"},
		// `--by`: no word; another word; `--by=<word>`; twice; with a number;
		// with a command other than `report`.
		{"report", "--by"}, {"report", "--json", "--by"}, {"report", "--by", "week"}, {"report", "--by", "--json"},
		{"report", "--by=tag"}, {"report", "--by", "tag", "--by", "model"}, {"report", "--by", "tag", "--by", "tag"},
		{"report", "346", "--by", "tag"}, {"report", "--by", "model", "346"},
		{"--by", "tag"}, {"on", "346", "--by", "tag"}, {"off", "--by", "tag"}, {"status", "--by", "tag"},
	} {
		code, stdout, stderr := w.tally(args...)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "usage:") {
			t.Fatalf("tally %v: exit %d, %q, %q", args, code, stdout, stderr)
		}
		if !strings.Contains(stderr, "  tally report --by roadmap|tag|model [--json]   the same, in groups\n") {
			t.Fatalf("the usage text has no line for --by: %q", stderr)
		}
	}
	if s := w.session(); s != nil {
		t.Fatalf("a usage error made a session file: %+v", s)
	}
}

// `tally off 346` that waited an hour at its own dialog: 346 has the
// seconds up to the call. The set after it has what comes after the
// answer, and the hour is on neither.
func TestCommandThatWaitedAtItsOwnDialog(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	w.hook(transcript, func(s *state.Session) { s.SetOn([]state.WorkItem{{Number: 346}}); s.Prompt(w.now) })
	// The model asks for the command at second 10. The dialog is open for
	// an hour. Then the command runs, before its result is written.
	appendTo(t, transcript, stamped("msg_asks_for_the_command", 10))
	w.now = t0.Add(3610 * time.Second)
	w.ok("off", "346")
	s := w.session()
	if s.Sums["346"].Seconds != 10 || !s.Turn.StartedAt.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("after the command: 346 has %d seconds, the turn starts at %v; want 10 and second 10", s.Sums["346"].Seconds, s.Turn.StartedAt)
	}
	// The result, with the person's answer, then one more call, then Stop.
	answer := `{"type":"user","timestamp":"` + t0.Add(3610*time.Second).Format("2006-01-02T15:04:05.000Z") + `","permissionDecision":{"decision":"accept","source":"user_temporary"}}` + "\n"
	appendTo(t, transcript, answer+stamped("msg_after", 3615))
	w.now = t0.Add(3620 * time.Second)
	w.hook(transcript, func(s *state.Session) { s.Stop(w.now, nil, false) })
	s = w.session()
	if s.Sums["346"].Seconds != 10 || s.Sums[state.NoWorkItem].Seconds != 10 {
		t.Fatalf("346 has %d seconds and no work item %d; want 10 and 10", s.Sums["346"].Seconds, s.Sums[state.NoWorkItem].Seconds)
	}
}

// Step 11. A sum keeps its work item's id, and `tally report` adds by
// number and by id.

// `tally on 346`, a call, and `tally off 346`, all inside one turn: the
// sum of 346 has the id. The settle of `off` gives it before the set
// changes.
func TestSumHasTheIDAfterOnAndOffInOneTurn(t *testing.T) {
	w := newWorld(t).withBrigade()
	transcript := filepath.Join(w.home, "t.jsonl")
	w.hook(transcript, func(s *state.Session) { s.Prompt(w.now) })
	w.ok("on", "346")
	appendTo(t, transcript, stamped("msg_for_346", 20))
	w.now = t0.Add(30 * time.Second)
	w.ok("off", "346")
	s := w.session()
	if got := s.Sums["346"]; len(s.On) != 0 || got == nil || got.ID != "id-346" || got.Seconds != 20 || got.Models[fable].Calls != 1 {
		t.Fatalf("on %+v, the sum of 346 %+v; want nothing on, and the id, 20 seconds and one call", s.On, got)
	}
	// `tally --json` shows a sum's id.
	if got := w.ok("--json"); !strings.Contains(got, `"346":{"id":"id-346","seconds":20,`) {
		t.Fatalf("tally --json printed %q", got)
	}
}

// A sum of 346 that was made with no id, because brigade gave none; then
// `tally on 346` gets the id: the entry of `on` and the sum both have it.
func TestSumTakesTheIDThatALaterOnGets(t *testing.T) {
	w := newWorld(t)
	transcript := filepath.Join(w.home, "t.jsonl")
	w.hook(transcript, func(s *state.Session) { s.Prompt(w.now) })
	w.ok("on", "346") // no brigade on PATH: no id
	appendTo(t, transcript, stamped("msg_1", 20))
	w.now = t0.Add(30 * time.Second)
	w.hook(transcript, func(s *state.Session) { s.Stop(w.now, nil, false) })
	if s := w.session(); s.On[0].ID != "" || s.Sums["346"].ID != "" || s.Sums["346"].Seconds != 30 {
		t.Fatalf("before brigade answers: on %+v, the sum %+v", s.On, s.Sums["346"])
	}
	w.withBrigade()
	w.ok("on", "346")
	if s := w.session(); len(s.On) != 1 || s.On[0].ID != "id-346" || s.Sums["346"].ID != "id-346" || s.Sums["346"].Seconds != 30 {
		t.Fatalf("after brigade answered: on %+v, the sum %+v", s.On, s.Sums["346"])
	}
}

// An id of 65 characters, an id with a space and an id with a control
// character are each taken as no id, whatever else the answer holds, with the one line on stderr, and the
// number is on. An id of 64 characters is an id. An answer with an empty
// id prints no line, and the number is on with no id.
func TestIDThatIsNoID(t *testing.T) {
	w := newWorld(t).withBrigade()
	code, stdout, stderr := w.tally("on", "601", "602", "603", "604", "605", "606")
	if code != 0 || stdout != "on: 601, 602, 603, 604, 605, 606\n" {
		t.Fatalf("exit %d, %q, %q", code, stdout, stderr)
	}
	want := ""
	for _, n := range []string{"601", "602", "603", "606"} {
		want += "tally: brigade gave no answer for work item " + n + "; it is taken without its id\n"
	}
	if stderr != want {
		t.Fatalf("stderr %q, want %q", stderr, want)
	}
	wantOn := []state.WorkItem{{Number: 601}, {Number: 602}, {Number: 603}, {Number: 604, ID: strings.Repeat("a", 64)}, {Number: 605}, {Number: 606}}
	if s := w.session(); fmt.Sprint(s.On) != fmt.Sprint(wantOn) {
		t.Fatalf("on %+v, want %+v", s.On, wantOn)
	}
}

// The rows of `tally report`: the sums of a machine's sessions by number
// and by id, as text and as JSON.
func TestReportAddsByNumberAndID(t *testing.T) {
	const idA, idB = "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"
	type sum struct {
		id             string
		seconds, input int64
	}
	line := func(name string, seconds, input int64) string {
		return fmt.Sprintf("%s: %d min\n  %s: 1 calls, input %d, output 0, cache read 0, cache write 0\n", name, seconds/60, fable, input)
	}
	for name, c := range map[string]struct {
		sums []sum
		want string
		ids  []string
	}{
		"a: the same id in both": {[]sum{{idA, 120, 5}, {idA, 60, 2}},
			strings.Replace(line("346", 180, 7), "1 calls", "2 calls", 1), []string{idA}},
		"b: two ids": {[]sum{{idB, 120, 5}, {idA, 60, 2}},
			line("346 (id aaaaaaaa)", 60, 2) + line("346 (id bbbbbbbb)", 120, 5), []string{idA, idB}},
		"c: one id and one sum with no id": {[]sum{{"", 120, 5}, {idA, 60, 2}},
			strings.Replace(line("346", 180, 7), "1 calls", "2 calls", 1), []string{idA}},
		"d: two ids and one sum with no id": {[]sum{{"", 120, 5}, {idB, 60, 2}, {idA, 180, 1}},
			line("346 (id aaaaaaaa)", 180, 1) + line("346 (id bbbbbbbb)", 60, 2) + line("346 (id not known)", 120, 5), []string{idA, idB, ""}},
		"e: two ids that begin with the same 8 characters": {[]sum{{"aaaaaaaa2", 120, 5}, {"aaaaaaaa1", 60, 2}, {idB, 180, 1}},
			line("346 (id aaaaaaaa1)", 60, 2) + line("346 (id aaaaaaaa2)", 120, 5) + line("346 (id bbbbbbbb)", 180, 1), []string{"aaaaaaaa1", "aaaaaaaa2", idB}},
	} {
		w := newWorld(t)
		var seconds, input int64
		for i, one := range c.sums {
			id := fmt.Sprintf("s-%d", i)
			if err := w.dir().Update(id, func(s *state.Session, _ bool) error {
				s.Sums = map[string]*state.Sum{
					"346":            {ID: one.id, Seconds: one.seconds, Models: map[string]reader.Counts{fable: {Calls: 1, Input: one.input}}},
					"99":             {Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 1}}},
					state.NoWorkItem: {Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 1}}},
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			seconds, input = seconds+one.seconds+120, input+one.input+2
		}
		n := int64(len(c.sums))
		others := func(name string) string {
			return strings.Replace(line(name, 60*n, n), "1 calls", fmt.Sprint(n, " calls"), 1)
		}
		if got, want := w.ok("report"), others("99")+c.want+others("no work item")+noTotal(len(c.sums))+lastLine+"\n"; got != want {
			t.Errorf("%s: report printed:\n%s\nwant:\n%s", name, got, want)
		}
		// `tally report 346` prints every row of 346.
		if got, want := w.ok("report", "346"), c.want+lastLine+"\n"; got != want {
			t.Errorf("%s: report 346 printed:\n%s\nwant:\n%s", name, got, want)
		}
		// The JSON has the rows in the order of the printed ones, and they add
		// up to what the session files hold.
		var all, of346 struct {
			Rows []struct {
				Number  *int64                   `json:"number"`
				ID      string                   `json:"id"`
				Seconds int64                    `json:"seconds"`
				Models  map[string]reader.Counts `json:"models"`
			} `json:"rows"`
		}
		if err := json.Unmarshal([]byte(w.ok("report", "--json")), &all); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(w.ok("report", "346", "--json")), &of346); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range of346.Rows {
			ids = append(ids, row.ID)
		}
		if fmt.Sprint(ids) != fmt.Sprint(c.ids) {
			t.Errorf("%s: report 346 --json has the ids %q, want %q", name, ids, c.ids)
		}
		var gotSeconds, gotInput, gotCalls int64
		for i, row := range all.Rows {
			gotSeconds, gotInput, gotCalls = gotSeconds+row.Seconds, gotInput+row.Models[fable].Input, gotCalls+row.Models[fable].Calls
			switch {
			case i == 0 && (row.Number == nil || *row.Number != 99):
				t.Errorf("%s: the first row is %+v, want 99", name, row)
			case i > 0 && i < len(all.Rows)-1 && (row.Number == nil || *row.Number != 346 || row.ID != c.ids[i-1]):
				t.Errorf("%s: row %d is %+v, want 346 with the id %q", name, i, row, c.ids[i-1])
			case i == len(all.Rows)-1 && (row.Number != nil || row.ID != ""):
				t.Errorf("%s: the last row is %+v, want no work item", name, row)
			}
		}
		if len(all.Rows) != len(c.ids)+2 || gotSeconds != seconds || gotInput != input || gotCalls != 3*n {
			t.Errorf("%s: %d rows add up to %d seconds, input %d, %d calls; the files hold %d, %d, %d", name, len(all.Rows), gotSeconds, gotInput, gotCalls, seconds, input, 3*n)
		}
	}
}

// `tally report --json` prints `{"rows": [...]}`; the entry of "no work
// item" has `"number": null`; with no session file it prints an empty list.
func TestReportAsJSON(t *testing.T) {
	w := newWorld(t)
	if got := w.ok("report", "--json"); got != `{"rows":[],"claude_code":{"sessions":0,"sessions_without":0,"models":{},"counted":{},"not_in_transcripts":{}}}`+"\n" {
		t.Fatalf("report --json with no session file printed %q", got)
	}
	if err := w.dir().Update("s-1", func(s *state.Session, _ bool) error {
		s.Sums = map[string]*state.Sum{
			"346":            {ID: "9f3c1a20e06c6189", Seconds: 3900, Models: map[string]reader.Counts{fable: {Calls: 2, Output: 9}}},
			"99":             {Seconds: 59},
			state.NoWorkItem: {Seconds: 300, Models: map[string]reader.Counts{}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	counts := `{"calls":2,"input":0,"output":9,"cache_read":0,"cache_write_5m":0,"cache_write_1h":0,"cache_write_unsplit":0,"fast_calls":0}`
	want := `{"rows":[{"number":99,"id":"","seconds":59,"models":{}},` +
		`{"number":346,"id":"9f3c1a20e06c6189","seconds":3900,"models":{"` + fable + `":` + counts + `}},` +
		`{"number":null,"id":"","seconds":300,"models":{}}],` +
		`"claude_code":{"sessions":0,"sessions_without":1,"models":{},"counted":{},"not_in_transcripts":{}}}` + "\n"
	if got := w.ok("report", "--json"); got != want {
		t.Fatalf("report --json printed:\n%s\nwant:\n%s", got, want)
	}
}

// On a machine that holds the boards of two teams, each with a work item
// 346: a session of each team adds to its own row.
func TestTwoBoardsWithOneNumber(t *testing.T) {
	w := newWorld(t).withBrigade()
	turn := func(w *world, session string) {
		t.Helper()
		transcript := filepath.Join(w.home, session+".jsonl")
		if err := w.dir().Update(session, func(s *state.Session, _ bool) error {
			s.Baseline(transcript, t0)
			s.Prompt(t0)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		w.ok("on", "346")
		appendTo(t, transcript, stamped("msg_"+session, 50))
		if err := w.dir().Update(session, func(s *state.Session, _ bool) error {
			if _, err := s.Read(transcript, t0.Add(60*time.Second)); err != nil {
				return err
			}
			s.Stop(t0.Add(60*time.Second), nil, false)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	turn(w, "s-1")
	other := *w
	other.env = map[string]string{"HOME": w.home, "PATH": w.env["PATH"], sessionVariable: "s-2"}
	if err := os.WriteFile(filepath.Join(w.home, "brigade-id"), []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	turn(&other, "s-2")
	want := "346 (id 01234567): 1 min\n  " + fable + ": 1 calls, input 1,000, output 1, cache read 0, cache write 0\n" +
		"346 (id id-346): 1 min\n  " + fable + ": 1 calls, input 1,000, output 1, cache read 0, cache write 0\n" + lastLine + "\n"
	if got := w.ok("report", "346"); got != want {
		t.Fatalf("report 346 printed:\n%s\nwant:\n%s", got, want)
	}
}

// Step 11b. A file with 777 in `on` with an id, and a sum of 777 with
// none, as the first version wrote it: `tally report 777 --json` gives the
// row that id, and after a hook of that session the file holds the id in
// the sum.
func TestReportGivesASumTheIDOfOn(t *testing.T) {
	w := newWorld(t)
	w.ok("on", "1") // makes Tally's directories
	path := filepath.Join(w.home, ".local", "state", "tally", "sessions", state.Key("s-1")+".json")
	body := `{"v":1,"session_id":"s-1","files":{},"on":[{"number":777,"id":"9f3c1a20e06c6189"}],"sums":{"777":{"seconds":120,"models":{}}}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := w.ok("report", "777", "--json"); got != `{"rows":[{"number":777,"id":"9f3c1a20e06c6189","seconds":120,"models":{}}]}`+"\n" {
		t.Fatalf("report 777 --json printed %q", got)
	}
	if data, _ := os.ReadFile(path); string(data) != body {
		t.Fatalf("the report wrote the file: %s", data)
	}
	// A hook that counts nothing: the session has no turn open.
	w.hook(filepath.Join(w.home, "t.jsonl"), func(*state.Session) {})
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"sums":{"777":{"id":"9f3c1a20e06c6189","seconds":120,`) {
		t.Fatalf("the file after a hook: %s, %v", data, err)
	}
}
