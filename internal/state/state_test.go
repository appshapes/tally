package state

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	s.Stop(at(240), nil)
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
	s.Stop(at(541), nil)
	if a, b := s.Sums["346"].Seconds, s.Sums["349"].Seconds; a != 241 || b != 240 {
		t.Fatalf("seconds %d and %d, want 241 and 240", a, b)
	}
}

// With nothing on, a turn's counts go to "".
func TestNothingOnGoesToNoWorkItem(t *testing.T) {
	s := &Session{}
	s.Prompt(t0)
	s.Add(reading(7))
	s.Stop(at(90), nil)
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

// A Stop with a running task of type subagent leaves the turn open; the
// next Stop with none closes it, and the seconds run from the first prompt
// to that second Stop. The prompt that Claude Code makes by itself between
// the two does not start the turn again.
func TestStopWithARunningSubagentLeavesTheTurnOpen(t *testing.T) {
	s := &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(60), []Task{{Type: "shell", Status: "running"}, {Type: "subagent", Status: "running"}})
	if s.Turn == nil || !s.Turn.Waiting || s.Sums["346"] != nil {
		t.Fatalf("turn %+v, sums %+v", s.Turn, s.Sums)
	}
	s.Prompt(at(75))
	if s.Turn == nil || !s.Turn.StartedAt.Equal(t0) {
		t.Fatalf("the turn started again: %+v", s.Turn)
	}
	s.Stop(at(80), []Task{{Type: "subagent", Status: "completed"}})
	if s.Turn != nil || s.Sums["346"].Seconds != 80 {
		t.Fatalf("turn %+v, seconds %d, want none and 80", s.Turn, s.Sums["346"].Seconds)
	}
}

// A Stop with a running task of type shell alone closes the turn.
func TestStopWithARunningShellTaskClosesTheTurn(t *testing.T) {
	s := &Session{On: on(346)}
	s.Prompt(t0)
	s.Stop(at(30), []Task{{Type: "shell", Status: "running"}})
	if s.Turn != nil || s.Sums["346"].Seconds != 30 {
		t.Fatalf("turn %+v, sums %+v", s.Turn, s.Sums["346"])
	}
	// A Stop with no turn open changes nothing.
	s.Stop(at(900), nil)
	if s.Sums["346"].Seconds != 30 {
		t.Fatalf("seconds %d", s.Sums["346"].Seconds)
	}
}

// A prompt that arrives with a turn open and waiting false closes that
// turn at the time of the last record read, and opens a new one.
func TestPromptClosesAnInterruptedTurnAtTheLastRecord(t *testing.T) {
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
	if s.Turn == nil || !s.Turn.StartedAt.Equal(at(3600)) || s.Turn.Waiting {
		t.Fatalf("turn %+v", s.Turn)
	}
	// A turn with no record read since it started adds no second, and
	// never less than none.
	s.Prompt(at(7200))
	if s.Sums["346"].Seconds != 45 {
		t.Fatalf("seconds %d, want 45", s.Sums["346"].Seconds)
	}
	// The end of the session closes an open turn at now.
	s.End(at(7230))
	if s.Turn != nil || s.Sums["346"].Seconds != 75 {
		t.Fatalf("turn %+v, seconds %d, want none and 75", s.Turn, s.Sums["346"].Seconds)
	}
}

// Settle gives the seconds of an open turn so far to the old set and
// starts the turn again; whether it waits is not changed.
func TestSettleAddsTheSecondsSoFar(t *testing.T) {
	s := &Session{On: on(346)}
	s.Settle(at(10))
	if s.Turn != nil || len(s.Sums) != 0 {
		t.Fatalf("with no turn open: %+v %+v", s.Turn, s.Sums)
	}
	s.Prompt(t0)
	s.Stop(at(20), []Task{{Type: "subagent", Status: "running"}})
	s.Settle(at(180))
	s.SetOff([]int64{346})
	s.SetOn(on(349))
	if s.Sums["346"].Seconds != 180 || s.Turn == nil || !s.Turn.Waiting || !s.Turn.StartedAt.Equal(at(180)) {
		t.Fatalf("sums %+v, turn %+v", s.Sums["346"], s.Turn)
	}
	s.Stop(at(240), nil)
	if s.Sums["346"].Seconds != 180 || s.Sums["349"].Seconds != 60 {
		t.Fatalf("346 has %d and 349 has %d, want 180 and 60", s.Sums["346"].Seconds, s.Sums["349"].Seconds)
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

	if _, err := s.Read(transcript); err != nil {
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
	if _, err := s.Read(transcript); err != nil {
		t.Fatal(err)
	}
	if got := s.Sums["346"].Models[fable]; got.Calls != 1 || got.Input != 1 {
		t.Fatalf("after the second reading: %+v, want one call", got)
	}
	want := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	if !s.LastRecordAt.Equal(want) {
		t.Fatalf("last record at %v, want %v", s.LastRecordAt, want)
	}

	// A reading saves the path it was given, also when it is another one.
	moved := filepath.Join(t.TempDir(), "moved.jsonl")
	if _, err := s.Read(moved); err != nil || s.TranscriptPath != moved {
		t.Fatalf("a reading of another path: %v, path %q", err, s.TranscriptPath)
	}
	if _, err := s.Read(transcript); err != nil || s.TranscriptPath != transcript {
		t.Fatalf("a reading of the first path again: %v, path %q", err, s.TranscriptPath)
	}

	// A reading that fails leaves the session as it was.
	before := *s
	if _, err := s.Read(filepath.Dir(transcript)); err == nil {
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
		"another v":       `{"v":2,"session_id":"s-1","on":[{"number":346,"id":""}]}`,
		"no JSON":         `not JSON`,
		"another session": `{"v":1,"session_id":"s-9"}`,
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
		`"on":[{"number":346,"id":"id-346"}],"turn":{"started_at":"2026-11-27T12:00:00Z","waiting":false},"last_record_at":"2026-11-27T12:00:05Z",` +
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
