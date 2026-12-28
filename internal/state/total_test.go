package state

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
)

// Step 9a. Claude Code's own total in a session's file.

func total(output int64) map[string]reader.Total {
	return map[string]reader.Total{fable: {Input: 24, Output: output, CacheRead: 483229, CacheWrite: 14469}}
}

// met is a reading that met a record and counted no call.
func met(output int64) reader.Result {
	return reader.Result{Models: map[string]reader.Counts{}, Total: total(output)}
}

// costState is a record of Claude Code's own total, as a line.
func costState(session string, output int64) string {
	return `{"type":"cost-state","sessionId":"` + session + `","modelUsage":{"` + fable +
		`":{"inputTokens":24,"outputTokens":` + strconv.FormatInt(output, 10) +
		`,"cacheReadInputTokens":483229,"cacheCreationInputTokens":14469,"cacheCreationEphemeral1hInputTokens":14469,"costUSD":0.25}},"totalCostUSD":0.25,"totalDuration":5000}` + "\n"
}

// A record is kept only in a file of a session that Tally counted from its
// start. A new record takes the place of the one kept.
func TestTotalIsKeptOnlyFromTheStart(t *testing.T) {
	s := &Session{FromStart: true}
	s.Add(met(8))
	if s.ClaudeCode == nil || !reflect.DeepEqual(s.ClaudeCode.Models, total(8)) {
		t.Fatalf("in a file from the start: %+v", s.ClaudeCode)
	}
	s.Add(met(12))
	if !reflect.DeepEqual(s.ClaudeCode.Models, total(12)) {
		t.Fatalf("the newer record: %+v", s.ClaudeCode)
	}
	// A reading that counted calls before the record, or calls of a
	// subagent's file: the record is kept.
	withCalls := met(16)
	withCalls.Models[fable] = reader.Counts{Calls: 3, Output: 9}
	s.Add(withCalls)
	if !reflect.DeepEqual(s.ClaudeCode.Models, total(16)) {
		t.Fatalf("a record after counted calls: %+v", s.ClaudeCode)
	}
	other := &Session{}
	other.Add(met(8))
	if other.ClaudeCode != nil {
		t.Fatalf("in a file that is not from the start: %+v", other.ClaudeCode)
	}
}

// When the kept total goes: a counted call of the transcript stands after
// the record; or a later reading counts a call, in any file. A reading
// that counts no call leaves it.
func TestWhenTheKeptTotalGoes(t *testing.T) {
	kept := func() *Session {
		s := &Session{FromStart: true}
		s.Add(met(8))
		if s.ClaudeCode == nil {
			t.Fatal("no total is kept")
		}
		return s
	}
	// A record, and after it in the same reading a counted call.
	s := &Session{FromStart: true}
	after := met(8)
	after.CallAfterTotal = true
	after.Models[fable] = reader.Counts{Calls: 1}
	s.Add(after)
	if s.ClaudeCode != nil {
		t.Fatalf("a record with a counted call after it is kept: %+v", s.ClaudeCode)
	}
	// The same takes a kept total away.
	s = kept()
	s.Add(after)
	if s.ClaudeCode != nil {
		t.Fatalf("a kept total, then a record with a call after it: %+v", s.ClaudeCode)
	}
	// A later reading that counts a call, of any file, with no record.
	s = kept()
	s.Add(reading(5))
	if s.ClaudeCode != nil {
		t.Fatalf("a kept total, then a reading that counts a call: %+v", s.ClaudeCode)
	}
	// A reading that counts no call leaves it: nothing read, a wait, a time.
	s = kept()
	s.Add(reader.Result{Models: map[string]reader.Counts{}})
	s.Add(reader.Result{Models: map[string]reader.Counts{}, Waited: time.Minute, LastRecord: at(5)})
	s.Add(reader.Result{})
	if s.ClaudeCode == nil || !reflect.DeepEqual(s.ClaudeCode.Models, total(8)) {
		t.Fatalf("after readings that counted no call: %+v", s.ClaudeCode)
	}
}

// Through the files: the reading of a session's transcript with a record
// on its last line keeps the four counts and the session's cost, and the
// file holds nothing else of the record. The members `from_start`, `ended_at` and `claude_code`
// are left out of a file that has none.
func TestTotalInTheFile(t *testing.T) {
	d, home := dirIn(t)
	transcript := filepath.Join(home, "t.jsonl")
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		s.Baseline(transcript, t0)
		s.FromStart = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	appendTo(t, transcript, call("msg_1")+costState("s-2", 99)+costState("s-1", 1082))
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		_, err := readAt(s, transcript)
		s.Ended(at(7).Add(300 * time.Millisecond))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(d.path("s-1"))
	if err != nil {
		t.Fatal(err)
	}
	file := string(data)
	for _, part := range []string{
		`"from_start":true`, `"ended_at":"2026-11-27T12:00:07Z"`,
		`"claude_code":{"models":{"` + fable + `":{"input":24,"output":1082,"cache_read":483229,"cache_write":14469}},"cost_usd":0.25}`,
	} {
		if !strings.Contains(file, part) {
			t.Errorf("the file has no %s:\n%s", part, file)
		}
	}
	for _, word := range []string{"costUSD", "Cost", "uration", "ephemeral", "Ephemeral"} {
		if strings.Contains(strings.Replace(file, `"claude_code"`, "", 1), word) {
			t.Errorf("the file holds %q:\n%s", word, file)
		}
	}
	s, err := d.Load("s-1")
	if err != nil || !s.FromStart || !s.EndedAt.Equal(at(7)) || !reflect.DeepEqual(s.ClaudeCode.Models, total(1082)) || input(s, NoWorkItem) != 1 {
		t.Fatalf("read back: %+v, %v", s, err)
	}
	// The session goes on: the three members are gone from the file, but
	// `from_start`, which a file keeps.
	appendTo(t, transcript, call("msg_2"))
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		_, err := readAt(s, transcript)
		s.GoesOn()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(d.path("s-1"))
	if file := string(data); strings.Contains(file, "claude_code") || strings.Contains(file, "ended_at") || !strings.Contains(file, `"from_start":true`) {
		t.Fatalf("after the session went on:\n%s", file)
	}
	// A file that is not from the start has none of the three.
	if err := d.Update("s-9", func(s *Session, _ bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(d.path("s-9"))
	if file := string(data); strings.Contains(file, "claude_code") || strings.Contains(file, "ended_at") || strings.Contains(file, "from_start") {
		t.Fatalf("a file with none of the three:\n%s", file)
	}
}

// A file with a negative count in Claude Code's total is no session file,
// as one with a negative sum.
func TestNegativeTotalIsNoSessionFile(t *testing.T) {
	d, _ := dirIn(t)
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		s.ClaudeCode = &ClaudeCode{Models: total(8)}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(d.path("s-1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{`"input":24`, `"output":8`, `"cache_read":483229`, `"cache_write":14469`} {
		if !strings.Contains(string(data), member) {
			t.Fatalf("the file has no %s: %s", member, data)
		}
		bad := strings.Replace(string(data), member, member[:strings.Index(member, ":")+1]+"-1", 1)
		if err := os.WriteFile(d.path("s-1"), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Load("s-1"); !errors.Is(err, ErrNotASession) {
			t.Errorf("with %s negative: %v", member, err)
		}
	}
}

// UpdateNow does not wait for the session's lock: with the lock held it
// gives ErrLocked and calls nothing. The wait of Update is an hour here,
// and so is the time between two tries. So a call that waited, for any
// time, would not come back: the minute is a hang catcher and no bound.
func TestUpdateNowDoesNotWait(t *testing.T) {
	wait, retry := lockWait, lockRetry
	lockWait, lockRetry = time.Hour, time.Hour
	defer func() { lockWait, lockRetry = wait, retry }()
	d, _ := dirIn(t)
	if err := d.Update("s-1", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.path("s-1"))
	held, err := os.OpenFile(filepath.Join(d.sessions(), Key("s-1")+".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	called := false
	go func() {
		result <- d.UpdateNow("s-1", func(s *Session, _ bool) error {
			called = true
			s.FromStart = true
			return nil
		})
	}()
	select {
	case err := <-result:
		if !errors.Is(err, ErrLocked) || called {
			t.Fatalf("with the lock held: %v, change called %v", err, called)
		}
	case <-time.After(time.Minute):
		t.Fatal("UpdateNow waits for the lock")
	}
	if after, _ := os.ReadFile(d.path("s-1")); string(after) != string(before) {
		t.Fatalf("the file changed:\n%s", after)
	}
	// With the lock free it is an Update.
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateNow("s-1", func(s *Session, _ bool) error {
		s.FromStart = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s, err := d.Load("s-1"); err != nil || !s.FromStart {
		t.Fatalf("with the lock free: %+v, %v", s, err)
	}
}
