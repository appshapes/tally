package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/appshapes/tally/internal/reader"
)

// Step 16. The sums by hour and Claude Code's own cost in a session's file,
// and the file of the usage page.

const hourA, hourB = "2026-12-28T21", "2026-12-28T22"

// The hours of a reading are added to the session's, one time, whatever
// number of work items it is on: the hours added are the sums added.
func TestHoursAreTheSessions(t *testing.T) {
	s := &Session{On: on(346, 349)}
	res := func() reader.Result {
		return reader.Result{Models: map[string]reader.Counts{fable: {Calls: 3, Input: 7, Output: 5, CacheRead: 9, CacheWrite5m: 1, CacheWrite1h: 1, CacheWriteUnsplit: 1}},
			Hours: map[string]reader.Total{hourA: {Input: 3, Output: 5}, hourB: {Input: 4, CacheRead: 9, CacheWrite: 3}}}
	}
	s.Add(res())
	s.Add(res())
	want := map[string]reader.Total{hourA: {Input: 6, Output: 10}, hourB: {Input: 8, CacheRead: 18, CacheWrite: 6}}
	if !reflect.DeepEqual(s.Hours, want) {
		t.Fatalf("the hours: %+v, want %+v", s.Hours, want)
	}
	var hours, sums reader.Total
	for _, tokens := range s.Hours {
		hours.Add(tokens)
	}
	for _, sum := range s.Sums {
		sums.Add(sum.Models[fable].Tokens())
	}
	if len(s.Sums) != 2 || hours != sums {
		t.Fatalf("the hours added %+v, the sums of %d work items added %+v", hours, len(s.Sums), sums)
	}
}

// The cost is kept with the total and goes with it.
func TestCostIsKeptWithTheTotal(t *testing.T) {
	usd := 0.5
	withCost := func() reader.Result {
		res := met(8)
		res.Cost = &usd
		return res
	}
	s := &Session{FromStart: true}
	s.Add(withCost())
	if s.ClaudeCode == nil || s.ClaudeCode.CostUSD == nil || *s.ClaudeCode.CostUSD != usd {
		t.Fatalf("the cost is not kept: %+v", s.ClaudeCode)
	}
	s.Add(met(12))
	if s.ClaudeCode == nil || s.ClaudeCode.CostUSD != nil {
		t.Fatalf("a newer record with no cost keeps the older one's: %+v", s.ClaudeCode)
	}
	s.Add(withCost())
	s.Add(reading(5))
	if s.ClaudeCode != nil {
		t.Fatalf("the cost stays after a call: %+v", s.ClaudeCode)
	}
	other := &Session{}
	other.Add(withCost())
	if other.ClaudeCode != nil {
		t.Fatalf("a session that is not from the start: %+v", other.ClaudeCode)
	}
}

// A session file with the two members is read back whole, and one with a
// wrong one is no session file. A file from before has neither.
func TestHoursAndCostInTheFile(t *testing.T) {
	d, _ := dirIn(t)
	usd := 0.0
	if err := d.Update("s-1", func(s *Session, _ bool) error {
		s.Hours = map[string]reader.Total{hourA: {Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}}
		s.ClaudeCode = &ClaudeCode{Models: map[string]reader.Total{}, CostUSD: &usd}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(d.path("s-1"))
	if err != nil {
		t.Fatal(err)
	}
	file := string(data)
	const hours, cost = `"hours":{"2026-12-28T21":{"input":1,"output":2,"cache_read":3,"cache_write":4}}`, `"cost_usd":0`
	if !strings.Contains(file, hours) || !strings.Contains(file, cost) {
		t.Fatalf("the file: %s", file)
	}
	s, err := d.Load("s-1")
	if err != nil || s.Hours[hourA].CacheWrite != 4 || s.ClaudeCode.CostUSD == nil {
		t.Fatalf("read back: %+v, %v", s, err)
	}
	for name, change := range map[string][2]string{
		"a negative count": {`"output":2`, `"output":-2`},
		"no hour":          {hourA, "2026-12-28"},
		"an hour over 23":  {hourA, "2026-12-28T24"},
		"an empty key":     {hourA, ""},
		"another form":     {hourA, "2026-12-28T21:00"},
		"a negative cost":  {cost, `"cost_usd":-0.5`},
	} {
		if err := os.WriteFile(d.path("s-1"), []byte(strings.Replace(file, change[0], change[1], 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Load("s-1"); err != ErrNotASession {
			t.Errorf("%s: %v, want ErrNotASession", name, err)
		}
	}
	if err := d.Update("s-2", func(*Session, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(d.path("s-2")); strings.Contains(string(data), "hours") {
		t.Errorf("a session with no hours: %s", data)
	}
}

// The page is a private file in Tally's directory. It takes the place of
// the one before, and of a symbolic link, whose target stays as it is.
func TestWritePage(t *testing.T) {
	d, home := dirIn(t)
	path, err := d.WritePage([]byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "state", "tally", "report.html"); path != want {
		t.Fatalf("the path is %s, want %s", path, want)
	}
	holds := func(want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		fi, lerr := os.Lstat(path)
		if err != nil || lerr != nil || string(data) != want || fi.Mode() != 0o600 {
			t.Fatalf("the page: %q, %v, %v, %v", data, err, lerr, fi)
		}
		if fi, err := os.Stat(filepath.Dir(path)); err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("the directory: %v, %v", fi, err)
		}
	}
	holds("one")
	target := filepath.Join(home, "target")
	if err := os.WriteFile(target, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WritePage([]byte("two")); err != nil {
		t.Fatal(err)
	}
	holds("two")
	if data, _ := os.ReadFile(target); string(data) != "theirs" {
		t.Fatalf("the link's target: %q", data)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*tmp*")); len(left) != 0 {
		t.Fatalf("temporary files stay: %v", left)
	}
}
