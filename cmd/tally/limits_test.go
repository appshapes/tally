package main

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/state"
)

// Step 17. The limits of the member's subscription: `tally hook Limits`,
// the block on the page, and the plugin's hooks module.

// reported is an entry of the module's list.
func reported(kind, percent, resets string) string {
	return `{"kind":"` + kind + `","percentUsed":` + percent + `,"resetsAt":"` + resets + `"}`
}

func (w *world) limits() map[string]state.Limit {
	w.t.Helper()
	return w.dir().Limits()
}

// The hook keeps the newest value of each limit, with when it was read. It
// needs no session.
func TestHookLimits(t *testing.T) {
	w := newWorld(t)
	delete(w.env, sessionVariable)
	resets := t0.Add(time.Hour)
	at := resets.Format(time.RFC3339)
	w.at(0)
	if stderr := w.fire("Limits", "["+reported("five_hour", "42.5", at)+","+reported("seven_day", "7", at)+"]"); stderr != "" {
		t.Fatalf("stderr: %q", stderr)
	}
	w.at(60)
	w.fire("Limits", "["+reported("five_hour", "43", at)+"]")
	want := map[string]state.Limit{
		state.FiveHours: {PercentUsed: 43, ResetsAt: resets, ReadAt: w.now},
		state.Week:      {PercentUsed: 7, ResetsAt: resets, ReadAt: t0},
	}
	if got := w.limits(); !reflect.DeepEqual(got, want) {
		t.Fatalf("kept: %+v, want %+v", got, want)
	}
	if entries, _ := os.ReadDir(filepath.Join(w.home, ".local", "state", "tally", "sessions")); len(entries) != 0 {
		t.Fatalf("the hook made a file of a session: %v", entries)
	}
}

// Beside a good entry, one that Tally does not take is passed over.
func TestHookLimitsTakesOnlyWhatItKnows(t *testing.T) {
	at := t0.Add(time.Hour).Format(time.RFC3339)
	for name, bad := range map[string]string{
		"another kind":  reported("spend_limit", "5", at),
		"below 0":       reported("five_hour", "-1", at),
		"over 100":      reported("five_hour", "100.1", at),
		"no number":     reported("five_hour", `"5"`, at),
		"no percentage": `{"kind":"five_hour","resetsAt":"` + at + `"}`,
		"no time":       reported("five_hour", "5", "soon"),
		"no reset time": `{"kind":"five_hour","percentUsed":5}`,
		"a null":        `{"kind":"five_hour","percentUsed":null,"resetsAt":null}`,
		"another shape": `7`,
	} {
		w := newWorld(t)
		if stderr := w.fire("Limits", "["+bad+","+reported("seven_day", "7", at)+"]"); stderr != "" {
			t.Errorf("%s: stderr %q", name, stderr)
		}
		if got := w.limits(); len(got) != 1 || got[state.Week].PercentUsed != 7 {
			t.Errorf("%s: kept %+v, want the week alone", name, got)
		}
		if w.fire("Limits", "["+bad+"]"); len(w.limits()) != 1 {
			t.Errorf("%s, alone: kept %+v", name, w.limits())
		}
	}
	w := newWorld(t)
	w.fire("Limits", "["+reported("spend_limit", "5", at)+"]")
	if entries, _ := os.ReadDir(w.home); len(entries) != 0 {
		t.Errorf("with no entry that counts the hook wrote: %v", entries)
	}
	w.fire("Limits", "["+reported("seven_day", "7", at)+"]")
	for name, bad := range map[string][2]string{
		"no list":      {reported("seven_day", "8", at), "the input is no list"},
		"no JSON":      {`[`, "the input is no list"},
		"over the cap": {"[" + reported("seven_day", "8", at) + "]" + strings.Repeat(" ", maxHookInputBytes), "the input is over its cap"},
	} {
		if stderr := w.fire("Limits", bad[0]); stderr != "tally: hook Limits: "+bad[1]+"\n" {
			t.Errorf("%s: stderr %q", name, stderr)
		}
		if got := w.limits(); got[state.Week].PercentUsed != 7 {
			t.Errorf("%s: kept %+v", name, got)
		}
	}
}

const (
	missingLimits = "Claude Code gives a plugin neither the week for one model nor the monthly spend: its /usage screen shows them. The limits of other harnesses are not here, because Tally does not count them."
	noLimits      = "No limit was reported yet. One comes after a turn of a session that is signed in to a subscription, on a Claude Code that loads hooks modules."
)

// The page has a line for each kept limit. One that has started again since
// shows no percentage.
func TestPageLimits(t *testing.T) {
	w := newWorld(t)
	page := w.page()
	if !strings.Contains(page, noLimits) || !strings.Contains(page, missingLimits) || strings.Contains(page, `id="limits"`) {
		t.Fatalf("with no limit:\n%s", page)
	}
	form := func(at time.Time) string { return at.In(w.now.Location()).Format("2006-01-02 15:04 MST") }
	five, week := t0.Add(time.Hour), t0.Add(90*time.Hour)
	w.at(0)
	w.fire("Limits", "["+reported("five_hour", "42.5", five.Format(time.RFC3339))+","+reported("seven_day", "7", week.Format(time.RFC3339))+"]")
	const head = "limit|used||starts again|read"
	w.at(60)
	page = w.page()
	if rows, want := table(t, page, "limits"), []string{head,
		"Current session (5 hours)|42.5%||" + form(five) + "|" + form(t0),
		"Current week (all models)|7%||" + form(week) + "|" + form(t0),
	}; !slices.Equal(rows, want) {
		t.Fatalf("the limits: %q, want %q", rows, want)
	}
	if !strings.Contains(page, `<rect width="42.5" height="10"/>`) || !strings.Contains(page, `aria-label="42.5%"`) {
		t.Fatalf("no bar of 42.5:\n%s", page)
	}
	if !strings.Contains(page, missingLimits) || strings.Contains(page, noLimits) || !strings.Contains(page, "The figures are Claude Code's and not Tally's, each for the account of the session that reported it last.") {
		t.Fatalf("the words with the limits:\n%s", page)
	}
	// At the reset time itself the limit has started again.
	w.at(3600)
	page = w.page()
	if rows, want := table(t, page, "limits")[1:], []string{
		"Current session (5 hours)||has started again since it was read|" + form(five) + "|" + form(t0),
		"Current week (all models)|7%||" + form(week) + "|" + form(t0),
	}; !slices.Equal(rows, want) || strings.Contains(page, "42.5") {
		t.Fatalf("after the reset: %q, want %q", rows, want)
	}
	// A file that is no limits file is as none.
	if err := os.WriteFile(filepath.Join(w.home, ".local", "state", "tally", "limits.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if page := w.page(); !strings.Contains(page, noLimits) {
		t.Fatalf("with a file that is no limits file:\n%s", page)
	}
}

// moduleRun is a stand-in for Claude Code's interface: it registers the
// module, raises each list of argv[3] as an event and prints what the
// module did. Any call but the two that the module may use throws.
const moduleRun = `
import { pathToFileURL } from "node:url"
const { register } = await import(pathToFileURL(process.argv[2]))
const hooks = [], out = { events: [], calls: [], passed: 0 }
const only = (name, has) => new Proxy(has, { get: (o, k) => { if (k in o) return o[k]; out.events.push(name + "." + String(k)); throw new Error(name + "." + String(k)) } })
register((event, ...rest) => { out.events.push(event); hooks.push(rest.at(-1)) })
let fail = false
const $ = only("$", {
  plugin: only("plugin", { root: "/the plugin" }),
  process: only("process", { run: async (argv, init) => { out.calls.push({ argv, init }); if (fail) throw new Error("no start") } }),
})
for (const step of JSON.parse(process.argv[3])) {
  fail = step.fail === true
  const e = Object.freeze({ changed: ["context"], rateLimits: Object.freeze(step.limits) })
  const before = out.calls.length
  const result = await hooks[0]($, e, async given => { if (given === e) out.passed++; return "the result" })
  if (result !== "the result") throw new Error("the event's result is lost")
  out.calls[before] ??= null
}
console.log(JSON.stringify(out))
`

// The module hears one event and hands on a limit that is new or changed,
// and nothing else. It passes the event on each time.
func TestLimitsModule(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("no node on the PATH: CI has to run this test")
		}
		t.Skip("no node on the PATH")
	}
	// Outside the plugin, a file's ending tells node that it is a module.
	dir := t.TempDir()
	source, err := os.ReadFile(filepath.Join("..", "..", "plugin", "hooks", "limits.js"))
	if err != nil {
		t.Fatal(err)
	}
	module, harness := filepath.Join(dir, "limits.mjs"), filepath.Join(dir, "run.mjs")
	for path, data := range map[string][]byte{module: source, harness: []byte(moduleRun)} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const at, later = "2026-12-28T22:00:00.000Z", "2026-12-29T03:00:00.000Z"
	five, more, week, next := reported("five_hour", "42", at), reported("five_hour", "43", at), reported("seven_day", "7", at), reported("five_hour", "43", later)
	steps := []struct{ limits, handed, fail string }{
		{"", "", "false"}, // no limit yet
		{five + "," + week, five + "," + week, "false"}, // both are new
		{five + "," + week, "", "false"},                // nothing changed
		{more + "," + week, more, "true"},               // the percentage, and the start fails
		{next + "," + week, next, "false"},              // the reset time
		{week, "", "false"},                             // one left the list
	}
	var events, want []string
	for _, s := range steps {
		events = append(events, `{"limits":[`+s.limits+`],"fail":`+s.fail+`}`)
		if s.handed == "" {
			want = append(want, "")
		} else {
			want = append(want, "["+s.handed+"]")
		}
	}
	data, err := exec.Command(node, harness, module, "["+strings.Join(events, ",")+"]").Output()
	if err != nil {
		t.Fatalf("the module: %v, %s", err, data)
	}
	var did struct {
		Events []string `json:"events"`
		Passed int      `json:"passed"`
		Calls  []*struct {
			Argv []string       `json:"argv"`
			Init map[string]any `json:"init"`
		} `json:"calls"`
	}
	if err := json.Unmarshal(data, &did); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(did.Events, []string{"session.measure"}) || did.Passed != len(steps) || len(did.Calls) != len(steps) {
		t.Fatalf("the module: %s", data)
	}
	for i, call := range did.Calls {
		if call == nil {
			if want[i] != "" {
				t.Errorf("event %d: no start, want %s", i, want[i])
			}
			continue
		}
		if !slices.Equal(call.Argv, []string{"/the plugin/bin/tally", "hook", "Limits"}) || len(call.Init) != 2 || call.Init["stdin"] != want[i] || call.Init["timeoutMs"] != 10000.0 {
			t.Errorf("event %d: %+v, want %s", i, call, want[i])
		}
	}
}
