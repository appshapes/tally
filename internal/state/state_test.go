package state

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
)

const fable = "claude-fable-5-2"

var t0 = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func at(seconds int) time.Time { return t0.Add(time.Duration(seconds) * time.Second) }

// call is one assistant record, as a line: input 1, output 1.
func call(id string) string {
	return `{"type":"assistant","timestamp":"2026-11-27T12:00:00.000Z","message":{"id":"` + id + `","model":"` + fable +
		`","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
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

// readAt is a reading at t0, as the tests before step 3b had it: the
// files left out, and the error.
func readAt(s *Session, transcript string) ([]string, error) {
	return s.Read(transcript, t0)
}

func on(numbers ...int64) []WorkItem {
	items := make([]WorkItem, len(numbers))
	for i, n := range numbers {
		items[i] = WorkItem{Number: n}
	}
	return items
}

func reading(input int64) reader.Result {
	return reader.Result{Models: map[string]reader.Counts{fable: {Calls: 1, Input: input}}}
}

func input(s *Session, key string) int64 { return s.Sums[key].Models[fable].Input }

func dirIn(t *testing.T) (Dir, string) {
	t.Helper()
	home := t.TempDir()
	d, err := In(home)
	if err != nil {
		t.Fatal(err)
	}
	return d, home
}

// 240 seconds and 1,000,001 input tokens over two work items give 120
// seconds each, and 500,001 and 500,000 tokens. One call over two work
// items is 1 and 0.
func TestSharesOverTwoWorkItems(t *testing.T) {
	s := &Session{On: on(346, 349)}
	s.Prompt(t0)
	s.Add(reading(1_000_001))
	s.Stop(at(240), nil, false)
	if s.Turn != nil {
		t.Fatal("the turn is still open")
	}
	if a, b := s.Sums["346"].Seconds, s.Sums["349"].Seconds; a != 120 || b != 120 {
		t.Fatalf("seconds %d and %d, want 120 and 120", a, b)
	}
	if a, b := input(s, "346"), input(s, "349"); a != 500_001 || b != 500_000 {
		t.Fatalf("input %d and %d, want 500,001 and 500,000", a, b)
	}
	if a, b := s.Sums["346"].Models[fable].Calls, s.Sums["349"].Models[fable].Calls; a != 1 || b != 0 {
		t.Fatalf("calls %d and %d, want 1 and 0", a, b)
	}
	// 241 seconds over two: the first has the one that is left.
	s.Prompt(at(300))
	s.Stop(at(541), nil, false)
	if a, b := s.Sums["346"].Seconds, s.Sums["349"].Seconds; a != 241 || b != 240 {
		t.Fatalf("seconds %d and %d, want 241 and 240", a, b)
	}
}

// With nothing on, a turn's counts go to "".
func TestNothingOnGoesToNoWorkItem(t *testing.T) {
	s := &Session{}
	s.Prompt(t0)
	s.Add(reading(7))
	s.Stop(at(90), nil, false)
	if got := s.Sums[NoWorkItem]; got == nil || got.Seconds != 90 || input(s, NoWorkItem) != 7 || len(s.Sums) != 1 {
		t.Fatalf("sums %+v", s.Sums)
	}
}

// Counts that are read with no turn open are added all the same.
func TestCountsWithNoTurnOpenAreAdded(t *testing.T) {
	s := &Session{On: on(346)}
	s.Add(reading(5))
	if s.Turn != nil || input(s, "346") != 5 || s.Sums["346"].Seconds != 0 {
		t.Fatalf("turn %+v, sums %+v", s.Turn, s.Sums["346"])
	}
}

// A Stop with a running task of type subagent leaves the turn open. The
// prompt that follows closes it at last_record_at and opens a new one,
// and the next Stop with none running closes that one at now.
func TestStopWithARunningSubagentLeavesTheTurnOpen(t *testing.T) {
	s := &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(60), []Task{{Type: "shell", Status: "running"}, {Type: "subagent", Status: "running"}}, false)
	if s.Turn == nil || !s.Turn.StartedAt.Equal(t0) || s.Sums["346"] != nil {
		t.Fatalf("turn %+v, sums %+v", s.Turn, s.Sums)
	}
	// The subagent's last record is read at second 74. Claude Code then
	// starts a turn by itself at second 75.
	r := reading(1)
	r.LastRecord = at(74)
	s.Add(r)
	s.Prompt(at(75))
	if s.Sums["346"].Seconds != 74 || s.Turn == nil || !s.Turn.StartedAt.Equal(at(75)) {
		t.Fatalf("after the prompt: %d seconds, turn %+v; want 74 and a turn from second 75", s.Sums["346"].Seconds, s.Turn)
	}
	s.Stop(at(80), []Task{{Type: "subagent", Status: "completed"}}, false)
	if s.Turn != nil || s.Sums["346"].Seconds != 79 {
		t.Fatalf("turn %+v, seconds %d, want none and 79", s.Turn, s.Sums["346"].Seconds)
	}
}

// A Stop with a running task of type shell alone closes the turn.
func TestStopWithARunningShellTaskClosesTheTurn(t *testing.T) {
	s := &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(30), []Task{{Type: "shell", Status: "running"}}, false)
	if s.Turn != nil || s.Sums["346"].Seconds != 30 {
		t.Fatalf("turn %+v, sums %+v", s.Turn, s.Sums["346"])
	}
	// A Stop with no turn open changes nothing.
	s.Stop(at(900), nil, false)
	if s.Sums["346"].Seconds != 30 {
		t.Fatalf("seconds %d", s.Sums["346"].Seconds)
	}
}

// A prompt that arrives with a turn open closes that turn at
// last_record_at, never at now, and opens a new one. With last_record_at
// before the turn's start, the turn adds 0 seconds.
func TestPromptClosesAnOpenTurnAtTheLastRecord(t *testing.T) {
	s := &Session{On: on(346)}
	s.Prompt(t0)
	r := reading(1)
	r.LastRecord = at(45).Add(700 * time.Millisecond)
	s.Add(r)
	// No Stop came. The next prompt is an hour later.
	s.Prompt(at(3600))
	if s.Sums["346"].Seconds != 45 {
		t.Fatalf("seconds %d, want 45", s.Sums["346"].Seconds)
	}
	if s.Turn == nil || !s.Turn.StartedAt.Equal(at(3600)) {
		t.Fatalf("turn %+v", s.Turn)
	}
	// The newest record is from before this turn's start: it adds none.
	s.Prompt(at(7200))
	if s.Sums["346"].Seconds != 45 {
		t.Fatalf("seconds %d, want 45", s.Sums["346"].Seconds)
	}
	// The end of the session closes an open turn at the last record too:
	// the Esc key in a turn, an hour of nothing, then the session's end,
	// and the hour is not added.
	r = reading(1)
	r.LastRecord = at(7205)
	s.Add(r)
	s.End(at(7200 + 3600))
	if s.Turn != nil || s.Sums["346"].Seconds != 50 {
		t.Fatalf("turn %+v, seconds %d, want none and 50", s.Turn, s.Sums["346"].Seconds)
	}
}

// A session's start with a turn open closes it at last_record_at: a turn
// left open a day ago adds no day.
func TestStartClosesAnOpenTurnAtTheLastRecord(t *testing.T) {
	s := &Session{On: on(346)}
	s.Start(at(5))
	if s.Turn != nil || len(s.Sums) != 0 {
		t.Fatalf("with no turn open: %+v, %+v", s.Turn, s.Sums)
	}
	s.Prompt(t0)
	r := reading(1)
	r.LastRecord = at(100)
	s.Add(r)
	// The process is killed. The session is resumed a day later.
	s.Start(at(86400))
	if s.Turn != nil || s.Sums["346"].Seconds != 100 {
		t.Fatalf("turn %+v, seconds %d, want none and 100", s.Turn, s.Sums["346"].Seconds)
	}
	// A record dated after now, by a clock that was wrong, adds no more
	// than the time up to now: at a start and at a prompt.
	for _, close := range []func(){func() { s.Start(at(200060)) }, func() { s.Prompt(at(200060)) }} {
		s.Turn = &Turn{StartedAt: at(200000)}
		s.LastRecordAt = at(900000)
		close()
	}
	if s.Sums["346"].Seconds != 220 {
		t.Fatalf("with a record dated after now: %d seconds, want 220", s.Sums["346"].Seconds)
	}
}

// Cut is what on and off do: the open turn is cut at the newest record
// read, never after now and never before its start, and it starts again
// at the cut.
func TestCutAtTheLastRecord(t *testing.T) {
	s := &Session{On: on(346)}
	s.Cut(at(10))
	if s.Turn != nil || len(s.Sums) != 0 {
		t.Fatalf("with no turn open: %+v %+v", s.Turn, s.Sums)
	}
	s.Prompt(t0)
	// No record since the turn's start: the cut is the start.
	s.Cut(at(50))
	if s.Sums["346"].Seconds != 0 || !s.Turn.StartedAt.Equal(t0) {
		t.Fatalf("a cut with no record: %+v, turn %+v", s.Sums["346"], s.Turn)
	}
	// A call of the turn waited 20 seconds for a person: the old set has
	// the seconds before the cut less that wait, and the turn after the
	// cut has no wait of its own.
	r := reading(1)
	r.LastRecord = at(170)
	r.Waited = 20 * time.Second
	s.Add(r)
	s.Cut(at(180))
	s.SetOff([]int64{346})
	s.SetOn(on(349))
	if s.Sums["346"].Seconds != 150 || s.Turn == nil || !s.Turn.StartedAt.Equal(at(170)) || s.Turn.WaitedMS != 0 {
		t.Fatalf("sums %+v, turn %+v", s.Sums["346"], s.Turn)
	}
	s.Stop(at(240), nil, false)
	if s.Sums["346"].Seconds != 150 || s.Sums["349"].Seconds != 70 {
		t.Fatalf("346 has %d and 349 has %d, want 150 and 70", s.Sums["346"].Seconds, s.Sums["349"].Seconds)
	}
	// A record dated after now cuts at now.
	s.Prompt(at(300))
	r = reading(1)
	r.LastRecord = at(99999)
	s.Add(r)
	s.Cut(at(330))
	if s.Sums["349"].Seconds != 100 || !s.Turn.StartedAt.Equal(at(330)) {
		t.Fatalf("a cut with a record after now: %d seconds, turn %+v", s.Sums["349"].Seconds, s.Turn)
	}
}

// SetOn keeps the order and each number one time; SetOff with no number
// empties the set.
func TestSetOnAndSetOff(t *testing.T) {
	s := &Session{}
	s.SetOn(on(346, 349))
	s.SetOn([]WorkItem{{Number: 349, ID: "id-349"}, {Number: 12}})
	if want := []WorkItem{{Number: 346}, {Number: 349, ID: "id-349"}, {Number: 12}}; !reflect.DeepEqual(s.On, want) {
		t.Fatalf("on %+v, want %+v", s.On, want)
	}
	s.SetOff([]int64{346, 999})
	if want := []WorkItem{{Number: 349, ID: "id-349"}, {Number: 12}}; !reflect.DeepEqual(s.On, want) {
		t.Fatalf("on %+v, want %+v", s.On, want)
	}
	s.SetOff(nil)
	if len(s.On) != 0 {
		t.Fatalf("on %+v, want nothing", s.On)
	}
}

// A file that a command made is marked unread; the first hook rule that
// sees it sets the offsets to the files' sizes and removes the mark, and
// nothing of the transcript before that is counted.
func TestFirstReadingOfAnUnreadFileCountsNothingBefore(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "t.jsonl")
	appendTo(t, transcript, call("msg_before_1")+call("msg_before_2"))
	s := &Session{Unread: true, On: on(346)}

	if _, err := readAt(s, transcript); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(transcript)
	if err != nil {
		t.Fatal(err)
	}
	if s.Unread || s.TranscriptPath != transcript || s.Files[transcript].Offset != fi.Size() || len(s.Sums) != 0 {
		t.Fatalf("after the first reading: unread %v, path %q, files %+v, sums %+v", s.Unread, s.TranscriptPath, s.Files, s.Sums)
	}
	// The mark is removed from the file, not written as false.
	d, _ := dirIn(t)
	if err := d.Update("s-1", func(w *Session, _ bool) error { w.Unread = s.Unread; return nil }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(d.path("s-1")); string(data) != `{"v":1,"session_id":"s-1","files":{},"on":[],"sums":{}}`+"\n" {
		t.Fatalf("the file of a session with no mark, no path and no turn: %s", data)
	}

	appendTo(t, transcript, call("msg_after"))
	if _, err := readAt(s, transcript); err != nil {
		t.Fatal(err)
	}
	if got := s.Sums["346"].Models[fable]; got.Calls != 1 || got.Input != 1 {
		t.Fatalf("after the second reading: %+v, want one call", got)
	}
	want := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	if !s.LastRecordAt.Equal(want) {
		t.Fatalf("last record at %v, want %v", s.LastRecordAt, want)
	}

	// A file of an earlier build, with the member "waiting" in its turn, is
	// read, and the member is passed over.
	if err := os.WriteFile(d.path("s-1"), []byte(`{"v":1,"session_id":"s-1","turn":{"started_at":"2026-11-27T12:00:00Z","waiting":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if old, err := d.Load("s-1"); err != nil || old.Turn == nil || !old.Turn.StartedAt.Equal(t0) {
		t.Fatalf("a file with waiting: %+v, %v", old, err)
	}

	// A reading saves the path it was given, also when it is another one.
	moved := filepath.Join(t.TempDir(), "moved.jsonl")
	if _, err := readAt(s, moved); err != nil || s.TranscriptPath != moved {
		t.Fatalf("a reading of another path: %v, path %q", err, s.TranscriptPath)
	}
	if _, err := readAt(s, transcript); err != nil || s.TranscriptPath != transcript {
		t.Fatalf("a reading of the first path again: %v, path %q", err, s.TranscriptPath)
	}

	// A reading that fails leaves the session as it was.
	before := *s
	if _, err := readAt(s, filepath.Dir(transcript)); err == nil {
		t.Fatal("a directory was read")
	}
	if s.TranscriptPath != before.TranscriptPath || !reflect.DeepEqual(s.Files, before.Files) {
		t.Fatalf("a failed reading changed the session: %+v", s)
	}
}

// The session file has mode 0600 and its directory 0700; a symlink in its
// place is refused. A parent that Tally makes is 0700, one that is there
// is left as it is, and a directory of Tally's with another mode is set
// to 0700.
func TestFilesArePrivateAndNoSymlinkIsFollowed(t *testing.T) {
	d, home := dirIn(t)
	if err := os.Mkdir(filepath.Join(home, ".local"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-1", func(s *Session, isNew bool) error {
		if !isNew {
			t.Fatal("a session with no file is not new")
		}
		s.SetOn(on(346))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		filepath.Join(home, ".local"):          0o755,
		filepath.Join(home, ".local", "state"): 0o700,
		d.root:                                 0o700,
		d.sessions():                           0o700,
		d.path("s-1"):                          0o600,
	} {
		fi, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Fatalf("%s has mode %o, want %o", path, got, want)
		}
	}
	// The file's name is the first 32 hex digits of the SHA-256 of the id.
	if got := filepath.Base(d.path("s-1")); got != "6a840baf5d8c3ff241688aeb14546e65.json" {
		t.Fatalf("the file's name is %s", got)
	}

	// A directory of Tally's with another mode is set to 0700.
	if err := os.Chmod(d.sessions(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(d.sessions()); fi.Mode().Perm() != 0o700 {
		t.Fatalf("sessions has mode %o", fi.Mode().Perm())
	}

	// A symlink in the place of the session file is refused, and what it
	// names is not written.
	elsewhere := filepath.Join(home, "elsewhere.json")
	if err := os.WriteFile(elsewhere, []byte(`{"v":1,"session_id":"s-2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, d.path("s-2")); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-2", func(*Session, bool) error { return nil }); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the file: %v", err)
	}
	if _, err := d.Load("s-2"); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the file, read: %v", err)
	}
	if data, _ := os.ReadFile(elsewhere); string(data) != `{"v":1,"session_id":"s-2"}` {
		t.Fatalf("the file behind the symlink was written: %s", data)
	}

	// A symlink in the place of one of the directories is refused.
	d2, home2 := dirIn(t)
	if err := os.MkdirAll(filepath.Join(home2, ".local", "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), d2.root); err != nil {
		t.Fatal(err)
	}
	if err := d2.Update("s-1", func(*Session, bool) error { return nil }); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the directory: %v", err)
	}
	if _, err := d2.Load("s-1"); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the directory, read: %v", err)
	}
	if _, _, err := d2.All(); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the directory, all read: %v", err)
	}

	// The same for a symlink in the place of sessions, which leads to a
	// folder with a session file in it, and for one in the place of the
	// lock file.
	d3, _ := dirIn(t)
	if err := os.MkdirAll(d3.root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(d.sessions(), d3.sessions()); err != nil {
		t.Fatal(err)
	}
	if s, err := d3.Load("s-1"); !errors.Is(err, ErrNotPrivate) || s != nil {
		t.Fatalf("a symlink in the place of sessions, read: %+v, %v", s, err)
	}
	if sessions, _, err := d3.All(); !errors.Is(err, ErrNotPrivate) || sessions != nil {
		t.Fatalf("a symlink in the place of sessions, all read: %v, %v", sessions, err)
	}
	if err := d3.Update("s-1", func(*Session, bool) error { return nil }); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of sessions: %v", err)
	}
	lockTarget := filepath.Join(home, "lock-target")
	if err := os.Symlink(lockTarget, filepath.Join(d.sessions(), Key("s-7")+".lock")); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-7", func(*Session, bool) error { return nil }); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("a symlink in the place of the lock file: %v", err)
	}
	if _, err := os.Lstat(lockTarget); !os.IsNotExist(err) {
		t.Fatalf("the file behind the lock's symlink was made: %v", err)
	}
	if _, err := In(""); !errors.Is(err, ErrNoHome) {
		t.Fatalf("no HOME: %v", err)
	}
}

// Two writers at once lose nothing.
func TestWritersAtOnceLoseNothing(t *testing.T) {
	d, _ := dirIn(t)
	const writers, each = 8, 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if err := d.Update("s-1", func(s *Session, _ bool) error {
					s.Add(reading(1))
					return nil
				}); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	s, err := d.Load("s-1")
	if err != nil || s == nil {
		t.Fatalf("load: %v, %v", s, err)
	}
	if got := input(s, NoWorkItem); got != writers*each {
		t.Fatalf("%d of %d writes are in the file", got, writers*each)
	}
}

// The lock is given up on after five seconds, with an error.
func TestLockIsGivenUpOn(t *testing.T) {
	if LockWait != 5*time.Second {
		t.Fatalf("the wait is %v, want five seconds", LockWait)
	}
	d, _ := dirIn(t)
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(filepath.Join(d.sessions(), Key("s-1")+".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("the lock file does not stay: %v", err)
	}
	defer func() { _ = held.Close() }()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	lockWait = 150 * time.Millisecond
	defer func() { lockWait = LockWait }()

	start := time.Now()
	called := false
	err = d.Update("s-1", func(*Session, bool) error { called = true; return nil })
	if !errors.Is(err, ErrLocked) || called {
		t.Fatalf("with the lock held: %v, change called %v", err, called)
	}
	if waited := time.Since(start); waited < lockWait || waited > 3*time.Second {
		t.Fatalf("waited %v for a lock with a wait of %v", waited, lockWait)
	}
	// When the lock is given back, the next writer has it.
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// A session file of another "v" is never written over. The same holds for
// a file that is no JSON and for one of another session than its name. A
// change that fails writes nothing.
func TestFileThatIsNoSessionFileIsNeverWrittenOver(t *testing.T) {
	d, _ := dirIn(t)
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"another v":        `{"v":2,"session_id":"s-1","on":[{"number":346,"id":""}]}`,
		"no JSON":          `not JSON`,
		"another session":  `{"v":1,"session_id":"s-9"}`,
		"negative seconds": `{"v":1,"session_id":"s-1","sums":{"346":{"seconds":-1,"models":{}}}}`,
		"a negative count": `{"v":1,"session_id":"s-1","sums":{"346":{"seconds":1,"models":{"m":{"calls":1,"output":-5}}}}}`,
		"negative calls":   `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"calls":-1}}}}}`,
		"negative input":   `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"input":-1}}}}}`,
		"negative read":    `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"cache_read":-1}}}}}`,
		"negative 5m":      `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"cache_write_5m":-1}}}}}`,
		"negative 1h":      `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"cache_write_1h":-1}}}}}`,
		"negative unsplit": `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"cache_write_unsplit":-1}}}}}`,
		"negative fast":    `{"v":1,"session_id":"s-1","sums":{"":{"seconds":1,"models":{"m":{"fast_calls":-1}}}}}`,
	} {
		if err := os.WriteFile(d.path("s-1"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		called := false
		err := d.Update("s-1", func(*Session, bool) error { called = true; return nil })
		if !errors.Is(err, ErrNotASession) || called {
			t.Fatalf("%s: %v, change called %v", name, err, called)
		}
		if data, _ := os.ReadFile(d.path("s-1")); string(data) != body {
			t.Fatalf("%s: the file was written over: %s", name, data)
		}
	}

	if err := os.Remove(d.path("s-1")); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("the change failed")
	if err := d.Update("s-1", func(s *Session, _ bool) error { s.SetOn(on(346)); return failed }); !errors.Is(err, failed) {
		t.Fatalf("a change that fails: %v", err)
	}
	if s, err := d.Load("s-1"); s != nil || err != nil {
		t.Fatalf("a change that failed wrote a file: %+v, %v", s, err)
	}
}

// A session is the same after it is written and read, and All leaves out
// what is no session file, by its name.
func TestWriteThenReadAndAll(t *testing.T) {
	d, _ := dirIn(t)
	if sessions, leftOut, err := d.All(); sessions != nil || leftOut != nil || err != nil {
		t.Fatalf("with no directory: %v %v %v", sessions, leftOut, err)
	}
	want := Session{}
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		s.Unread = true
		s.TranscriptPath = "/a/t.jsonl"
		s.Files = map[string]reader.FileState{"/a/t.jsonl": {Offset: 9, LastIDs: []string{"msg_1"}}}
		s.SetOn([]WorkItem{{Number: 346, ID: "id-346"}})
		s.Prompt(t0.Add(300 * time.Millisecond))
		r := reading(3)
		r.LastRecord = at(5)
		s.Add(r)
		want = *s
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := d.Load("s-1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("read\n %+v\nwant\n %+v", *got, want)
	}
	if !got.Turn.StartedAt.Equal(t0) {
		t.Fatalf("the turn's start is not in whole seconds: %v", got.Turn.StartedAt)
	}
	data, _ := os.ReadFile(d.path("s-1"))
	if want := `{"v":1,"session_id":"s-1","unread":true,"transcript_path":"/a/t.jsonl","files":{"/a/t.jsonl":{"offset":9,"last_ids":["msg_1"]}},` +
		`"on":[{"number":346,"id":"id-346"}],"turn":{"started_at":"2026-11-27T12:00:00Z"},"last_record_at":"2026-11-27T12:00:05Z",` +
		`"sums":{"346":{"seconds":0,"models":{"claude-fable-5-2":{"calls":1,"input":3,"output":0,"cache_read":0,"cache_write_5m":0,"cache_write_1h":0,"cache_write_unsplit":0,"fast_calls":0}}}}}` + "\n"; string(data) != want {
		t.Fatalf("the file:\n%s\nwant:\n%s", data, want)
	}

	for name, body := range map[string]string{
		Key("s-2") + ".json": `{"v":2,"session_id":"s-2"}`,
		"0123.json":          `{"v":1,"session_id":"s-3"}`,
		"notes.txt":          `not a session`,
	} {
		if err := os.WriteFile(filepath.Join(d.sessions(), name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sessions, leftOut, err := d.All()
	if err != nil || len(sessions) != 1 || sessions[0].SessionID != "s-1" {
		t.Fatalf("all: %v, %v", sessions, err)
	}
	if want := []string{"0123.json", Key("s-2") + ".json"}; !reflect.DeepEqual(leftOut, want) {
		t.Fatalf("left out %v, want %v", leftOut, want)
	}
	total := Total([]*Session{got, got})
	if total["346"].Models[fable].Input != 6 || !reflect.DeepEqual(Keys(map[string]*Sum{"": nil, "1000": nil, "346": nil, "99": nil}), []string{"99", "346", "1000", ""}) {
		t.Fatalf("total %+v", total["346"])
	}
}

// The baseline needs the listing: when the subagents folder cannot be
// listed, the unread mark stays, nothing is counted, and the next hook
// tries again.
func TestBaselineWaitsForTheListing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists a folder of mode 000")
	}
	dir := t.TempDir()
	transcript := filepath.Join(dir, "t.jsonl")
	appendTo(t, transcript, call("msg_before"))
	sub := filepath.Join(dir, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	appendTo(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub_before"))
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })

	// A session with no file, at its first hook.
	s := &Session{On: on(346)}
	if leftOut := s.Baseline(transcript, t0); !reflect.DeepEqual(leftOut, []string{sub}) || !s.Unread || len(s.Files) != 0 || !s.CountedFrom.IsZero() {
		t.Fatalf("a baseline with no listing: left out %v, unread %v, files %v", leftOut, s.Unread, s.Files)
	}
	// The next hook tries again, and counts nothing.
	appendTo(t, transcript, call("msg_between"))
	if leftOut, err := readAt(s, transcript); err != nil || !reflect.DeepEqual(leftOut, []string{sub}) || !s.Unread || len(s.Sums) != 0 {
		t.Fatalf("a reading with no listing: %v, left out %v, unread %v, sums %v", err, leftOut, s.Unread, s.Sums)
	}
	// With the listing, the baseline is taken; only what comes after counts.
	if err := os.Chmod(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Read(transcript, at(-7).Add(900*time.Millisecond)); err != nil || r != nil || !s.CountedFrom.Equal(at(-7)) {
		t.Fatalf("the baseline's counted_from: %v, %+v, %v; want 7 seconds before t0, in whole seconds", err, r, s.CountedFrom)
	}
	if leftOut, err := readAt(s, transcript); err != nil || leftOut != nil || s.Unread || len(s.Files) != 2 || len(s.Sums) != 0 {
		t.Fatalf("a reading with the listing: %v, left out %v, unread %v, files %v, sums %v", err, leftOut, s.Unread, s.Files, s.Sums)
	}
	appendTo(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub_after"))
	if _, err := readAt(s, transcript); err != nil || s.Sums["346"].Models[fable].Calls != 1 {
		t.Fatalf("after the baseline: %v, %+v", err, s.Sums["346"])
	}
	// A path that is no valid UTF-8 is an error of the reading.
	if _, err := readAt(s, filepath.Join(dir, "t\xff.jsonl")); !errors.Is(err, reader.ErrPath) {
		t.Fatalf("a path that is no valid UTF-8: %v", err)
	}
}

// A person's answer 90 seconds after its call, in a turn of 92 seconds:
// the turn adds 2 seconds. A wait that is longer than the turn so far
// gives 0 seconds, never less. A wait that is read with no turn open
// changes nothing.
func TestWaitIsTakenOutOfTheTurn(t *testing.T) {
	waited := func(d time.Duration) reader.Result {
		r := reading(1)
		r.Waited = d
		return r
	}
	s := &Session{On: on(346)}
	s.Prompt(t0)
	s.Add(waited(90 * time.Second))
	s.Add(waited(500 * time.Millisecond))
	if s.Turn.WaitedMS != 90500 {
		t.Fatalf("waited_ms %d, want 90500", s.Turn.WaitedMS)
	}
	s.Stop(at(92), nil, false)
	if s.Sums["346"].Seconds != 1 {
		t.Fatalf("a turn of 92 s with 90.5 s of waiting: %d seconds, want 1", s.Sums["346"].Seconds)
	}
	s.Prompt(at(100))
	s.Add(waited(90 * time.Second))
	s.Stop(at(192), nil, false)
	if s.Sums["346"].Seconds != 3 {
		t.Fatalf("a turn of 92 s with 90 s of waiting: %d seconds in all, want 3", s.Sums["346"].Seconds)
	}

	// Longer than the turn so far: 0, never less.
	s.Prompt(at(200))
	s.Add(waited(time.Hour))
	s.Stop(at(210), nil, false)
	if s.Sums["346"].Seconds != 3 {
		t.Fatalf("a wait longer than the turn: %d seconds in all, want 3", s.Sums["346"].Seconds)
	}
	// With no turn open the wait is dropped: the next turn is whole.
	s.Add(waited(time.Hour))
	if s.Turn != nil {
		t.Fatal("a wait opened a turn")
	}
	s.Prompt(at(300))
	if s.Turn.WaitedMS != 0 {
		t.Fatalf("a wait read with no turn open is in the next turn: %d", s.Turn.WaitedMS)
	}
	s.Stop(at(310), nil, false)
	if s.Sums["346"].Seconds != 13 {
		t.Fatalf("after a wait with no turn open: %d seconds in all, want 13", s.Sums["346"].Seconds)
	}
	// A prompt, a start, an end and a cut take the wait out too.
	for name, close := range map[string]func(){
		"a prompt": func() { s.Prompt(at(5000)) },
		"a start":  func() { s.Start(at(5000)) },
		"an end":   func() { s.End(at(5000)) },
		"a cut":    func() { s.Cut(at(5000)) },
	} {
		before := s.Sums["346"].Seconds
		s.Turn = &Turn{StartedAt: at(1000)}
		r := waited(40 * time.Second)
		r.LastRecord = at(1050)
		s.Add(r)
		close()
		if got := s.Sums["346"].Seconds - before; got != 10 {
			t.Fatalf("%s: %d seconds, want 10", name, got)
		}
	}
}

// A Stop that closes a turn keeps its time; a Stop that another hook
// turned back adds the seconds since then. A reading's wait between the
// two moves the kept time forward.
func TestStopThatWasTurnedBack(t *testing.T) {
	waited := func(d time.Duration) reader.Result {
		r := reading(1)
		r.Waited = d
		return r
	}
	// A Stop with stop_hook_active true, no turn and no stopped_at: adds
	// nothing; a second one ten seconds later adds 10 seconds. A session
	// that Tally first sees in the middle of such a loop starts there.
	s := &Session{On: on(346)}
	s.Stop(at(5), nil, true)
	if len(s.Sums) != 0 || !s.StoppedAt.Equal(at(5)) {
		t.Fatalf("a turned-back Stop with no Stop before: %+v, stopped_at %v", s.Sums, s.StoppedAt)
	}
	s.Stop(at(15), nil, true)
	if s.Sums["346"].Seconds != 10 {
		t.Fatalf("the second one: %d seconds, want 10", s.Sums["346"].Seconds)
	}
	s = &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(1), nil, false)
	s.Stop(at(11), nil, true)
	if s.Sums["346"].Seconds != 11 || !s.StoppedAt.Equal(at(11)) {
		t.Fatalf("after the turned-back Stop: %d seconds, stopped_at %v", s.Sums["346"].Seconds, s.StoppedAt)
	}

	// A Stop that closes a turn at second 1, a call at 2, its person's
	// answer at 3602, a SubagentStop at 3604, a Stop with stop_hook_active
	// true at 3611: 11 seconds in all, not 3611.
	s = &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(1), nil, false)
	s.Add(waited(3600 * time.Second)) // the reading of the SubagentStop
	if !s.StoppedAt.Equal(at(3601)) || s.Turn != nil {
		t.Fatalf("after the reading between: stopped_at %v, turn %+v", s.StoppedAt, s.Turn)
	}
	s.Stop(at(3611), nil, true)
	if s.Sums["346"].Seconds != 11 {
		t.Fatalf("with an hour's wait between the two Stops: %d seconds, want 11", s.Sums["346"].Seconds)
	}
	// A wait of a part of a second is kept, and a wait longer than the
	// time since the Stop gives 0 seconds, never less.
	s.Add(waited(1500 * time.Millisecond))
	s.Stop(at(3621), nil, true)
	if s.Sums["346"].Seconds != 19 {
		t.Fatalf("with a wait of 1.5 s: %d seconds, want 19", s.Sums["346"].Seconds)
	}
	s.Add(waited(time.Hour))
	s.Stop(at(3631), nil, true)
	if s.Sums["346"].Seconds != 19 || !s.StoppedAt.Equal(at(3631)) {
		t.Fatalf("with a wait longer than the time: %d seconds, stopped_at %v", s.Sums["346"].Seconds, s.StoppedAt)
	}

	// A Stop that closes a turn at second 1, a Stop at 3600 that finds no
	// turn and has stop_hook_active false, a Stop at 3610 with
	// stop_hook_active true: the last adds 10 seconds, not 3609.
	s = &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(1), nil, false)
	s.Stop(at(3600), nil, false)
	if s.Sums["346"].Seconds != 1 || !s.StoppedAt.Equal(at(3600)) {
		t.Fatalf("a Stop with no turn, not turned back: %d seconds, stopped_at %v", s.Sums["346"].Seconds, s.StoppedAt)
	}
	s.Stop(at(3610), nil, true)
	if s.Sums["346"].Seconds != 11 {
		t.Fatalf("after it, a turned-back Stop: %d seconds, want 11", s.Sums["346"].Seconds)
	}

	// A Stop that leaves the turn open for a subagent keeps no time.
	s.Prompt(at(4000))
	if !s.StoppedAt.IsZero() {
		t.Fatal("a prompt left stopped_at")
	}
	s.Stop(at(4010), []Task{{Type: "subagent", Status: "running"}}, false)
	if !s.StoppedAt.IsZero() || s.Turn == nil {
		t.Fatalf("a Stop with a running subagent: stopped_at %v, turn %+v", s.StoppedAt, s.Turn)
	}
	// With a turn open, a wait goes to the turn and not to the kept time.
	s.StoppedAt = at(4005)
	s.Add(waited(3 * time.Second))
	if !s.StoppedAt.Equal(at(4005)) || s.Turn.WaitedMS != 3000 {
		t.Fatalf("a wait with a turn open: stopped_at %v, waited_ms %d", s.StoppedAt, s.Turn.WaitedMS)
	}
	// A start and an end remove it.
	for name, remove := range map[string]func(){"a start": func() { s.Start(at(5000)) }, "an end": func() { s.End(at(5000)) }} {
		s.Turn, s.StoppedAt = nil, at(4200)
		remove()
		if !s.StoppedAt.IsZero() {
			t.Fatalf("%s left stopped_at", name)
		}
	}
}

// A session file of the build before, with none of the four new members,
// is read, used and written. The new members are left out when they are
// empty.
func TestFileOfTheBuildBefore(t *testing.T) {
	d, home := dirIn(t)
	transcript := filepath.Join(home, "t.jsonl")
	appendTo(t, transcript, call("msg_a"))
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	old := `{"v":1,"session_id":"s-1","transcript_path":"` + transcript + `","files":{"` + transcript + `":{"offset":0,"last_ids":[]}},` +
		`"on":[{"number":346,"id":""}],"turn":{"started_at":"2026-11-27T12:00:00Z"},"sums":{"346":{"seconds":5,"models":{}}}}`
	if err := os.WriteFile(d.path("s-1"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Update("s-1", func(s *Session, isNew bool) error {
		if isNew || !s.CountedFrom.IsZero() || !s.StoppedAt.IsZero() || s.Turn.WaitedMS != 0 {
			t.Fatalf("the old file as read: %+v", s)
		}
		if _, err := s.Read(transcript, at(10)); err != nil {
			return err
		}
		s.End(at(10))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s, err := d.Load("s-1")
	if err != nil || s.Sums["346"].Models[fable].Calls != 1 || s.Turn != nil {
		t.Fatalf("after its use: %+v, %v", s, err)
	}
	data, _ := os.ReadFile(d.path("s-1"))
	for _, member := range []string{"counted_from", "stopped_at", "waited_ms", "unread", "turn"} {
		if strings.Contains(string(data), `"`+member+`"`) {
			t.Fatalf("the file has an empty %s: %s", member, data)
		}
	}
	if !strings.Contains(string(data), `"call_at":"2026-11-27T12:00:00Z"`) {
		t.Fatalf("the file has no call_at: %s", data)
	}
}
