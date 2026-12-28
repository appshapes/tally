package main

import (
	"encoding/json/v2"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// Step 16. The usage page: `tally report --page`.

// page runs the command and gives the page that it wrote.
func (w *world) page() string {
	w.t.Helper()
	path := filepath.Join(w.home, ".local", "state", "tally", "report.html")
	if out := w.ok("report", "--page"); out != path+"\n" {
		w.t.Fatalf("stdout is %q, want the path %s and a line feed", out, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

var (
	tableRE = regexp.MustCompile(`(?s)<table id="([a-z]+)">.*?</table>`)
	rowRE   = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellRE  = regexp.MustCompile(`(?s)<t[hd][^>]*>(.*?)</t[hd]>`)
	tagRE   = regexp.MustCompile(`<[^>]*>`)
)

// table gives the rows of one table of a page as text, its head first, with
// each cell trimmed and joined by `|`.
func table(t *testing.T, page, id string) []string {
	t.Helper()
	for _, found := range tableRE.FindAllStringSubmatch(page, -1) {
		if found[1] != id {
			continue
		}
		var rows []string
		for _, row := range rowRE.FindAllStringSubmatch(found[0], -1) {
			var cells []string
			for _, cell := range cellRE.FindAllStringSubmatch(row[1], -1) {
				cells = append(cells, strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(cell[1], ""))))
			}
			rows = append(rows, strings.Join(cells, "|"))
		}
		return rows
	}
	t.Fatalf("the page has no table %q:\n%s", id, page)
	return nil
}

// spent gives a session of the machine its counts on no work item, its
// hours and its cost.
func (w *world) spent(session string, models map[string]reader.Counts, hours map[string]reader.Total, usd *float64) *world {
	w.t.Helper()
	if err := w.dir().Update(session, func(s *state.Session, _ bool) error {
		s.Sums, s.Hours = map[string]*state.Sum{state.NoWorkItem: {Models: models}}, hours
		if usd != nil {
			s.ClaudeCode = &state.ClaudeCode{Models: map[string]reader.Total{}, CostUSD: usd}
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return w
}

func dollars(usd float64) *float64 { return &usd }

// The totals and the table by model are the numbers of `tally report
// --json`, and the shares are of all tokens.
func TestPageHasTheNumbersOfTheReport(t *testing.T) {
	w := example(t, true)
	page := w.page()
	var report struct {
		Rows []state.Row `json:"rows"`
	}
	if err := json.Unmarshal([]byte(w.ok("report", "--json")), &report); err != nil {
		t.Fatal(err)
	}
	var calls int64
	var all reader.Total
	for _, row := range report.Rows {
		for _, c := range row.Models {
			calls += c.Calls
			all.Add(reader.Total{Input: c.Input, Output: c.Output, CacheRead: c.CacheRead, CacheWrite: c.CacheWrite5m + c.CacheWrite1h + c.CacheWriteUnsplit})
		}
	}
	want := strings.Join([]string{thousands(calls), thousands(all.Input), thousands(all.Output), thousands(all.CacheRead), thousands(all.CacheWrite)}, "|")
	const kinds = "input|output|cache read|cache write"
	if rows := table(t, page, "totals"); len(rows) != 2 || rows[0] != "calls|"+kinds || rows[1] != want || want != "7|25|332|339,135|44,370" {
		t.Errorf("the totals: %q, want %q", rows, want)
	}
	if rows, want := table(t, page, "models"), []string{
		"model|calls|" + kinds + "|share",
		fable + "|1|1|0|0|0|0.0%",
		sonnet + "|6|24|332|339,135|44,370|100.0%",
	}; !slices.Equal(rows, want) {
		t.Errorf("the models: %q, want %q", rows, want)
	}
}

// A share has one decimal. Models with no token have a share of 0.0%.
func TestShareOfAModel(t *testing.T) {
	w := newWorld(t).spent("s-1", map[string]reader.Counts{"a": {Calls: 1, Input: 1}, "b": {Calls: 1, Output: 1, CacheWrite5m: 1}, "": {Calls: 1}}, nil, nil)
	if rows, want := table(t, w.page(), "models")[1:], []string{"a|1|1|0|0|0|33.3%", "b|1|0|1|0|1|66.7%", "model not given|1|0|0|0|0|0.0%"}; !slices.Equal(rows, want) {
		t.Errorf("the models: %q, want %q", rows, want)
	}
	w = newWorld(t).spent("s-1", map[string]reader.Counts{"a": {Calls: 1}}, nil, nil)
	if rows := table(t, w.page(), "models"); rows[1] != "a|1|0|0|0|0|0.0%" {
		t.Errorf("with no tokens: %q", rows)
	}
}

// hour is the key of an hour's sum, so many hours before a time.
func hour(from time.Time, before int) string {
	return from.Add(-time.Duration(before) * time.Hour).UTC().Format(reader.HourLayout)
}

// The tables of hours and of days, in the machine's time zone: the newest
// line first, 24 hours and 30 calendar days, and nothing older. The hours
// of all sessions are added. The 30 days have a change of the clock in
// them.
func TestHoursAndDays(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	w.now = time.Date(2026, 11, 20, 0, 30, 0, 0, zone)
	in := func(n int64) reader.Total { return reader.Total{Input: n} }
	w.spent("s-1", map[string]reader.Counts{"m": {Calls: 9, Input: 1000}}, map[string]reader.Total{
		hour(w.now, 0): in(8), hour(w.now, 1): {Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}, hour(w.now, 23): in(20), hour(w.now, 24): in(40),
		// The first and the last hour of the oldest day, and the hour before it.
		"2026-10-22T04": in(1), "2026-10-23T03": in(2), "2026-10-22T03": in(500),
		// The day on which the clock goes back has 25 hours.
		"2026-11-01T04": in(5), "2026-11-02T04": in(6),
	}, nil)
	w.spent("s-2", map[string]reader.Counts{"m": {Calls: 1, Input: 1}}, map[string]reader.Total{hour(w.now, 0): in(1)}, nil)
	page := w.page()
	if !strings.Contains(page, "2026-11-20 00:30 EST") {
		t.Errorf("the page does not say when it was made")
	}
	const kinds = "|all tokens|input|output|cache read|cache write"
	if rows := table(t, page, "hours"); rows[0] != "hour from"+kinds {
		t.Errorf("the head of the hours: %q", rows[0])
	}
	if rows := table(t, page, "days"); rows[0] != "day"+kinds {
		t.Errorf("the head of the days: %q", rows[0])
	}
	hours := table(t, page, "hours")[1:]
	if len(hours) != 24 || hours[0] != "2026-11-20 00:00 EST||9|0|0|0" || hours[1] != "2026-11-19 23:00 EST||1|2|3|4" || hours[23] != "2026-11-19 01:00 EST||20|0|0|0" {
		t.Errorf("%d hours: %q", len(hours), hours)
	}
	days := table(t, page, "days")[1:]
	if len(days) != 30 || days[0] != "2026-11-20||9|0|0|0" || days[1] != "2026-11-19||61|2|3|4" || days[29] != "2026-10-22||3|0|0|0" {
		t.Errorf("%d days: %q", len(days), days)
	}
	if !slices.Contains(days, "2026-11-01||11|0|0|0") {
		t.Errorf("the day of the clock's change: %q", days)
	}
	for i, day := range days {
		if want := time.Date(2026, 11, 20-i, 12, 0, 0, 0, zone).Format("2006-01-02"); !strings.HasPrefix(day, want+"|") {
			t.Errorf("line %d is %q, want the day %s", i, day, want)
		}
	}
}

// A bar is all tokens of its line, as a part of the table's largest line,
// and it says their number.
func TestBars(t *testing.T) {
	w := newWorld(t)
	w.spent("s-1", map[string]reader.Counts{"m": {Calls: 2, Input: 60, CacheRead: 240}}, map[string]reader.Total{
		hour(w.now, 0): {Input: 10, CacheRead: 190}, hour(w.now, 1): {Input: 50}, hour(w.now, 48): {CacheRead: 50}}, nil)
	page := w.page()
	for bar, want := range map[string]int{
		// The hours: 200 and 50 of 200. The days: 250 and 50 of 250.
		`aria-label="200"><rect width="100"`: 1, `aria-label="50"><rect width="25"`: 1,
		`aria-label="250"><rect width="100"`: 1, `aria-label="50"><rect width="20"`: 1,
		`aria-label="0"><rect width="0"`: 22 + 28,
	} {
		if n := strings.Count(page, bar); n != want {
			t.Errorf("%d bars have %s, want %d", n, bar, want)
		}
	}
}

// On the day on which the clock goes back, two hours have one time of the
// clock: the zone's name tells them apart.
func TestHourThatComesTwoTimes(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	w.now = time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC).In(zone)
	if rows := table(t, w.page(), "hours"); rows[1] != "2026-11-01 01:00 EST||0|0|0|0" || rows[2] != "2026-11-01 01:00 EDT||0|0|0|0" {
		t.Errorf("the hours: %q", rows[1:3])
	}
}

// Where the time zone is not whole hours from UTC, a line begins at the
// UTC hour's own minute.
func TestHoursInAHalfHourZone(t *testing.T) {
	w := newWorld(t)
	w.now = time.Date(2026, 12, 28, 21, 10, 0, 0, time.UTC).In(time.FixedZone("IST", 5*3600+1800))
	w.spent("s-1", map[string]reader.Counts{"m": {Calls: 1, Input: 7}}, map[string]reader.Total{"2026-12-28T21": {Input: 7}}, nil)
	page := w.page()
	if rows := table(t, page, "hours"); rows[1] != "2026-12-29 02:30 IST||7|0|0|0" {
		t.Errorf("the hours: %q", rows[:2])
	}
	if rows := table(t, page, "days"); rows[1] != "2026-12-29||7|0|0|0" {
		t.Errorf("the days: %q", rows[:2])
	}
}

// The page says how many tokens are in no hour. A sum that is older than
// the 30 days is in an hour.
func TestTokensInNoHour(t *testing.T) {
	const words = "in no hour"
	w := newWorld(t)
	old := hour(w.now, 31*24)
	w.spent("s-1", map[string]reader.Counts{"m": {Calls: 1, Input: 1000, Output: 500, CacheRead: 40, CacheWrite1h: 2}},
		map[string]reader.Total{old: {Input: 1000, Output: 200, CacheRead: 40}}, nil)
	if page := w.page(); !strings.Contains(page, "302 tokens are in the totals and in no hour") {
		t.Errorf("the page does not say 302 tokens in no hour:\n%s", page)
	}
	w.spent("s-1", map[string]reader.Counts{"m": {Calls: 1, Input: 1000}}, map[string]reader.Total{old: {Input: 1000}}, nil)
	if page := w.page(); strings.Contains(page, words) {
		t.Error("every token is in an hour, and the page has the line")
	}
}

// Claude Code's own cost: the kept costs added, with how many sessions
// have one and how many have none, and the three things the page says of it.
func TestCostOnThePage(t *testing.T) {
	models := map[string]reader.Counts{"m": {Calls: 1}}
	w := newWorld(t).spent("s-1", models, nil, dollars(1.25)).spent("s-2", models, nil, dollars(0.504)).spent("s-3", models, nil, nil)
	page := w.page()
	for _, part := range []string{"$1.75", "2 sessions", "1 session has no cost",
		"The figure is Claude Code's and not Tally's.", "It is for whole sessions and for no work item.", "It includes calls that Tally does not count."} {
		if !strings.Contains(html.UnescapeString(page), part) {
			t.Errorf("the page does not say %q", part)
		}
	}
	page = newWorld(t).spent("s-1", models, nil, nil).page()
	if strings.Contains(page, "$") || !strings.Contains(page, "No session has a cost.") {
		t.Errorf("with no cost:\n%s", page)
	}
	// A cost of 0 is a cost.
	if page = newWorld(t).spent("s-1", models, nil, dollars(0)).page(); !strings.Contains(page, "$0.00") {
		t.Error("a cost of 0 is not on the page")
	}
}

// The page needs no session, asks brigade nothing, and reads an ended
// session first. The call that it reads then is in the hour of its record.
func TestPageReadsAnEndedSessionAndAsksNoBoard(t *testing.T) {
	w, transcript, in := started(t)
	w.withBrigade()
	w.fire("SessionEnd", in)
	appendTo(t, transcript, stamped("msg_1", 3)+theRecord(8))
	w.at(3 * 3600)
	delete(w.env, sessionVariable)
	page := w.page()
	if rows := table(t, page, "totals"); rows[1] != "1|1,000|1|0|0" {
		t.Errorf("the totals: %q", rows)
	}
	if rows := table(t, page, "hours"); rows[1] != "2026-11-27 15:00 UTC||0|0|0|0" || rows[4] != "2026-11-27 12:00 UTC||1,000|1|0|0" {
		t.Errorf("the hours: %q", rows)
	}
	if !strings.Contains(page, "$0.50") {
		t.Error("the page has no cost of the late record")
	}
	for _, name := range []string{"brigade-env", "brigade-calls"} {
		if _, err := os.Stat(filepath.Join(w.home, name)); err == nil {
			t.Errorf("brigade was called: %s", name)
		}
	}
}

// On a machine with nothing counted the command makes Tally's directory
// and a page of zeros.
func TestPageWithNothingCounted(t *testing.T) {
	page := newWorld(t).page()
	if rows := table(t, page, "totals"); rows[1] != "0|0|0|0|0" {
		t.Errorf("the totals: %q", rows)
	}
	if n := len(table(t, page, "hours")); n != 25 {
		t.Errorf("%d rows of hours", n)
	}
	if !strings.Contains(html.UnescapeString(page), lastLine) {
		t.Error("the page has no last line of the report")
	}
}

// A model's name is a transcript's: it is text on the page, with no control
// character. The page has no script and loads nothing.
func TestPageIsSafeToOpen(t *testing.T) {
	const name = "<script>alert(1)</script>"
	page := newWorld(t).spent("s-1", map[string]reader.Counts{name + "\x1b\u202e": {Calls: 1, Input: 1}}, nil, dollars(1)).page()
	if rows := table(t, page, "models"); !strings.HasPrefix(rows[1], name+"|") {
		t.Errorf("the models: %q", rows)
	}
	if strings.ContainsAny(page, "\x1b\u202e") {
		t.Error("the page has a control character")
	}
	for _, part := range []string{"<script", "href=", "src=", "url(", "@import", "style=", "http:", "https:"} {
		if strings.Contains(strings.ToLower(page), part) {
			t.Errorf("the page has %s", part)
		}
	}
	if !strings.Contains(html.UnescapeString(page), `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">`) {
		t.Error("the page has no policy")
	}
}

// `--page` goes with `report` alone.
func TestPageIsAnOptionOfReportAlone(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{{"--page"}, {"report", "346", "--page"}, {"report", "--page", "--json"}, {"report", "--by", "model", "--page"}, {"off", "--page"}} {
		if code, stdout, stderr := w.tally(args...); code != exitUsage || stdout != "" || stderr != usage {
			t.Errorf("tally %v: exit %d, %q, %q", args, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(w.home, ".local")); err == nil {
		t.Error("a refused command wrote a file")
	}
}

// What the other commands print does not change with the two members.
func TestOtherFormsPrintNothingOfHoursAndCost(t *testing.T) {
	forms := [][]string{{}, {"--json"}, {"report"}, {"report", "--json"}, {"report", "346"}, {"report", "346", "--json"}}
	for _, by := range byWords {
		forms = append(forms, []string{"report", "--by", by}, []string{"report", "--by", by, "--json"})
	}
	w := example(t, true)
	print := func() (all string) {
		for _, args := range forms {
			code, stdout, stderr := w.tally(args...)
			all += fmt.Sprintf("%v: %d\n%s%s", args, code, stdout, stderr)
		}
		return all
	}
	before := print()
	for _, id := range []string{"s-1", "s-2"} {
		if err := w.dir().Update(id, func(s *state.Session, _ bool) error {
			s.Hours, s.ClaudeCode.CostUSD = map[string]reader.Total{"2026-11-27T12": {Input: 5}}, dollars(3)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if after := print(); after != before {
		t.Errorf("before:\n%s\nafter:\n%s", before, after)
	}
}

// The program has no network code.
func TestNoNetworkPackage(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out)) {
		if name == "net" || name == "net/http" {
			t.Errorf("the program has the package %s", name)
		}
	}
}
