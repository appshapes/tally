package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// Step 17. The limits of the member's subscription.

var limitsAt = time.Date(2026, 12, 28, 21, 0, 0, 0, time.UTC)

// A limit takes the place of the kept one of its kind, and the other stays
// with its own time. The file is private.
func TestSetLimits(t *testing.T) {
	d, home := dirIn(t)
	if kept := d.Limits(); len(kept) != 0 {
		t.Fatalf("with no file: %v", kept)
	}
	five := Limit{PercentUsed: 42.5, ResetsAt: limitsAt.Add(time.Hour), ReadAt: limitsAt}
	week := Limit{PercentUsed: 7, ResetsAt: limitsAt.Add(90 * time.Hour), ReadAt: limitsAt}
	if err := d.SetLimits(map[string]Limit{FiveHours: five, Week: week}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".local", "state", "tally", "limits.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"v":1,"limits":{"five_hour":{"percent_used":42.5,"resets_at":"2026-12-28T22:00:00Z","read_at":"2026-12-28T21:00:00Z"},` +
		`"seven_day":{"percent_used":7,"resets_at":"2027-01-01T15:00:00Z","read_at":"2026-12-28T21:00:00Z"}}}` + "\n"
	if string(data) != want {
		t.Fatalf("the file: %s, want %s", data, want)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode() != 0o600 {
		t.Fatalf("the file: %v, %v", fi, err)
	}
	five.PercentUsed, five.ReadAt = 43, limitsAt.Add(time.Minute)
	if err := d.SetLimits(map[string]Limit{FiveHours: five}); err != nil {
		t.Fatal(err)
	}
	if kept := d.Limits(); !reflect.DeepEqual(kept, map[string]Limit{FiveHours: five, Week: week}) {
		t.Fatalf("after the second: %+v", kept)
	}
}

// Two calls at once, one for each limit, leave both.
func TestSetLimitsAtOnce(t *testing.T) {
	for range 20 {
		d, _ := dirIn(t)
		var both sync.WaitGroup
		for _, kind := range []string{FiveHours, Week} {
			both.Go(func() {
				if err := d.SetLimits(map[string]Limit{kind: {PercentUsed: 1, ResetsAt: limitsAt, ReadAt: limitsAt}}); err != nil {
					t.Error(err)
				}
			})
		}
		both.Wait()
		if kept := d.Limits(); len(kept) != 2 {
			t.Fatalf("kept: %+v", kept)
		}
	}
}

// A file that is no limits file counts as none, and is written new.
func TestLimitsOfAnotherFile(t *testing.T) {
	good := Limit{PercentUsed: 1, ResetsAt: limitsAt, ReadAt: limitsAt}
	entry := func(percent, resets string) string {
		return `{"v":1,"limits":{"five_hour":{"percent_used":` + percent + `,"resets_at":"` + resets + `","read_at":"2026-12-28T21:00:00Z"}}}`
	}
	const at = "2026-12-28T22:00:00Z"
	for name, file := range map[string]string{
		"no JSON":         "{",
		"another v":       strings.Replace(entry("1", at), `"v":1`, `"v":2`, 1),
		"another shape":   `{"v":1,"limits":[]}`,
		"below 0":         entry("-1", at),
		"over 100":        entry("101", at),
		"no time":         entry("1", "soon"),
		"no reset time":   `{"v":1,"limits":{"five_hour":{"percent_used":1,"read_at":"` + at + `"}}}`,
		"over the cap":    entry("1", at) + strings.Repeat(" ", MaxFileBytes),
		"a symbolic link": "link",
		"a directory":     "a directory",
	} {
		d, home := dirIn(t)
		if err := d.ensure(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(home, ".local", "state", "tally", "limits.json")
		target := filepath.Join(home, "target")
		if file == "link" {
			if err := os.WriteFile(target, []byte(entry("1", at)), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		} else if file == "a directory" {
			// A file that cannot be read, also for root.
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if kept := d.Limits(); len(kept) != 0 {
				t.Errorf("%s: %+v, want none", name, kept)
			}
			continue
		} else if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		if kept := d.Limits(); len(kept) != 0 {
			t.Errorf("%s: %+v, want none", name, kept)
		}
		if err := d.SetLimits(map[string]Limit{Week: good}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if kept := d.Limits(); !reflect.DeepEqual(kept, map[string]Limit{Week: good}) {
			t.Errorf("%s, written new: %+v", name, kept)
		}
		if data, _ := os.ReadFile(target); file == "link" && string(data) != entry("1", at) {
			t.Errorf("the link's target was written: %s", data)
		}
	}
}
