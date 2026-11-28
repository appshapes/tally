package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// Step 9b. `tally report` shows Claude Code's own total beside what Tally
// counted.

const sonnet = "claude-sonnet-5-5"

// noTotal is the line for the sessions that have no total of Claude
// Code's.
func noTotal(n int) string {
	if n == 1 {
		return "1 session has no total of Claude Code's\n"
	}
	return fmt.Sprintf("%d sessions have no total of Claude Code's\n", n)
}

// keeps gives a session its sums and, when total is not nil, a kept total.
func (w *world) keeps(session string, sums map[string]*state.Sum, total map[string]reader.Total) *world {
	w.t.Helper()
	if err := w.dir().Update(session, func(s *state.Session, _ bool) error {
		s.Sums, s.ClaudeCode = sums, nil
		if total != nil {
			s.FromStart, s.ClaudeCode = true, &state.ClaudeCode{Models: total}
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return w
}

// example is the plan's example: two sessions with kept totals and one
// with none. The totals of the two add up to the example's first block,
// and what the two counted to its second.
func example(t *testing.T, withTotals bool) *world {
	w := newWorld(t)
	first := map[string]reader.Total{haiku: {Input: 1170, Output: 14}, sonnet: {Input: 20, Output: 1000, CacheRead: 456277, CacheWrite: 23730}}
	second := map[string]reader.Total{sonnet: {Input: 4, Output: 82, CacheRead: 26952, CacheWrite: 20677}}
	if !withTotals {
		first, second = nil, nil
	}
	w.keeps("s-1", map[string]*state.Sum{"346": {ID: "w346", Seconds: 600, Models: map[string]reader.Counts{
		sonnet: {Calls: 5, Input: 20, Output: 328, CacheRead: 312183, CacheWrite1h: 23693}}}}, first)
	// The cache write of a count is its three kinds added.
	w.keeps("s-2", map[string]*state.Sum{state.NoWorkItem: {Seconds: 60, Models: map[string]reader.Counts{
		sonnet: {Calls: 1, Input: 4, Output: 4, CacheRead: 26952, CacheWrite5m: 20000, CacheWrite1h: 600, CacheWriteUnsplit: 77}}}}, second)
	// A session with no total: what it counted is in no block.
	return w.keeps("s-3", map[string]*state.Sum{"99": {Seconds: 120, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 1}}}}, nil)
}

const exampleRows = "99: 2 min\n" +
	"  claude-fable-5-2: 1 calls, input 1, output 0, cache read 0, cache write 0\n" +
	"346: 10 min\n" +
	"  claude-sonnet-5-5: 5 calls, input 20, output 328, cache read 312,183, cache write 23,693\n" +
	"no work item: 1 min\n" +
	"  claude-sonnet-5-5: 1 calls, input 4, output 4, cache read 26,952, cache write 20,677\n"

// Two sessions with kept totals and one with none: the rows, the three
// blocks of the plan's example, the line for the session with none, and
// the last line.
func TestReportShowsClaudeCodesOwnTotal(t *testing.T) {
	w := example(t, true)
	want := exampleRows +
		"Claude Code's own total, of 2 sessions:\n" +
		"  claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0\n" +
		"  claude-sonnet-5-5: input 24, output 1,082, cache read 483,229, cache write 44,407\n" +
		"counted in their transcripts:\n" +
		"  claude-sonnet-5-5: input 24, output 332, cache read 339,135, cache write 44,370\n" +
		"not in the transcripts, on no work item:\n" +
		"  claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0\n" +
		"  claude-sonnet-5-5: input 0, output 750, cache read 144,094, cache write 37\n" +
		"1 session has no total of Claude Code's\n" +
		lastLine + "\n"
	code, stdout, stderr := w.tally("report")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	// One session with a total, and no session with none: `1 session`, and
	// no line for sessions with none.
	one := newWorld(t).keeps("s-1", map[string]*state.Sum{state.NoWorkItem: {Seconds: 60, Models: map[string]reader.Counts{sonnet: {Calls: 1, Output: 4}}}},
		map[string]reader.Total{sonnet: {Output: 4}})
	want = "no work item: 1 min\n" +
		"  claude-sonnet-5-5: 1 calls, input 0, output 4, cache read 0, cache write 0\n" +
		"Claude Code's own total, of 1 session:\n" +
		"  claude-sonnet-5-5: input 0, output 4, cache read 0, cache write 0\n" +
		"counted in their transcripts:\n" +
		"  claude-sonnet-5-5: input 0, output 4, cache read 0, cache write 0\n" +
		"not in the transcripts, on no work item:\n" +
		"  claude-sonnet-5-5: input 0, output 0, cache read 0, cache write 0\n" +
		lastLine + "\n"
	if got := one.ok("report"); got != want {
		t.Fatalf("with one session:\n%s\nwant:\n%s", got, want)
	}
}

// No session has a total, and three have none: the rows, one line, the
// last line. With no session file at all the report is the last line
// alone, as before.
func TestReportWithNoTotal(t *testing.T) {
	w := example(t, false)
	if got, want := w.ok("report"), exampleRows+"3 sessions have no total of Claude Code's\n"+lastLine+"\n"; got != want {
		t.Fatalf("report printed:\n%s\nwant:\n%s", got, want)
	}
	empty := newWorld(t)
	if code, stdout, stderr := empty.tally("report"); code != 0 || stdout != lastLine+"\n" || stderr != "" {
		t.Fatalf("with no session file: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// A model that only the record has, and a model that only the counts
// have: each is in the third block, the second with numbers below 0,
// printed with their sign. A model with no name is `model not given`, and
// comes last.
func TestModelOfOneSideOnly(t *testing.T) {
	w := newWorld(t).keeps("s-1",
		map[string]*state.Sum{
			"346":            {Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 2, Input: 1234, Output: 5, CacheRead: 1000000, CacheWrite1h: 7}}},
			state.NoWorkItem: {Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 1}, "": {Calls: 1, Output: 2}}},
		},
		map[string]reader.Total{haiku: {Input: 1170, Output: 14}, "": {Output: 9}})
	want := "Claude Code's own total, of 1 session:\n" +
		"  claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0\n" +
		"  model not given: input 0, output 9, cache read 0, cache write 0\n" +
		"counted in their transcripts:\n" +
		"  claude-fable-5-2: input 1,235, output 5, cache read 1,000,000, cache write 7\n" +
		"  model not given: input 0, output 2, cache read 0, cache write 0\n" +
		"not in the transcripts, on no work item:\n" +
		// Only the counts have it: Tally counted more than Claude Code did.
		"  claude-fable-5-2: input -1,235, output -5, cache read -1,000,000, cache write -7\n" +
		// Only the record has it.
		"  claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0\n" +
		"  model not given: input 0, output 7, cache read 0, cache write 0\n" +
		lastLine + "\n"
	got := w.ok("report")
	if _, blocks, _ := strings.Cut(got, "Claude Code's own total"); "Claude Code's own total"+blocks != want {
		t.Fatalf("report printed:\n%s\nwant at its end:\n%s", got, want)
	}
	for n, text := range map[int64]string{0: "0", -1: "-1", -999: "-999", -1000: "-1,000", -1234567: "-1,234,567", 1000: "1,000",
		math.MaxInt64: "9,223,372,036,854,775,807", math.MinInt64: "-9,223,372,036,854,775,808", -100: "-100", -12: "-12"} {
		if got := thousands(n); got != text {
			t.Errorf("thousands(%d) is %q, want %q", n, got, text)
		}
	}
}

// `tally report --json` has `claude_code`, always: how many sessions have
// a total and how many have none, and the three blocks by model with the
// four counts.
func TestReportJSONHasClaudeCode(t *testing.T) {
	w := example(t, true)
	four := func(input, output, cacheRead, cacheWrite int64) string {
		return fmt.Sprintf(`{"input":%d,"output":%d,"cache_read":%d,"cache_write":%d}`, input, output, cacheRead, cacheWrite)
	}
	want := `"claude_code":{"sessions":2,"sessions_without":1,` +
		`"models":{"` + haiku + `":` + four(1170, 14, 0, 0) + `,"` + sonnet + `":` + four(24, 1082, 483229, 44407) + `},` +
		`"counted":{"` + sonnet + `":` + four(24, 332, 339135, 44370) + `},` +
		`"not_in_transcripts":{"` + haiku + `":` + four(1170, 14, 0, 0) + `,"` + sonnet + `":` + four(0, 750, 144094, 37) + `}}}` + "\n"
	got := w.ok("report", "--json")
	if rows, own, _ := strings.Cut(got, `,"claude_code":`); !strings.HasPrefix(rows, `{"rows":[{"number":99,`) || `"claude_code":`+own != want {
		t.Fatalf("report --json printed:\n%s\nwant at its end:\n%s", got, want)
	}
	// With no kept total: the three are `{}` and `sessions` is 0.
	none := example(t, false)
	if got, want := none.ok("report", "--json"), `,"claude_code":{"sessions":0,"sessions_without":3,"models":{},"counted":{},"not_in_transcripts":{}}}`+"\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("with no kept total, report --json printed:\n%s", got)
	}
	// A number below 0 is in the JSON as it is.
	more := newWorld(t).keeps("s-1", map[string]*state.Sum{"346": {Models: map[string]reader.Counts{fable: {Calls: 1, Output: 5}}}}, map[string]reader.Total{})
	if got, want := more.ok("report", "--json"), `"not_in_transcripts":{"`+fable+`":`+four(0, -5, 0, 0)+`}}}`+"\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("with a count that the record does not have, report --json printed:\n%s", got)
	}
}

// `tally report 346`, a report in groups and `tally`, each also with
// `--json`, print nothing of the total. For the same sums, they print the
// same bytes with kept totals and with none.
func TestOtherFormsPrintNothingOfTheTotal(t *testing.T) {
	with, without := example(t, true).withBrigade(), example(t, false).withBrigade()
	for _, w := range []*world{with, without} {
		w.board(itemsAnswer(open346), itemsAnswer(), roadmapAnswer(usageRI))
	}
	forms := [][]string{{"report", "346"}, {"report", "99"}, {"report", "777"}, {"report", "--by", "roadmap"}, {"report", "--by", "tag"}, {"report", "--by", "model"}, {}}
	for _, form := range forms {
		for _, more := range [][]string{nil, {"--json"}} {
			args := append(append([]string{}, form...), more...)
			got, want := with.ok(args...), without.ok(args...)
			if got != want || strings.Contains(got, "own total") || strings.Contains(got, "claude_code") || strings.Contains(got, "no total") || strings.Contains(got, "not in the transcripts") {
				t.Errorf("tally %v with kept totals printed:\n%s\nwith none:\n%s", args, got, want)
			}
		}
	}
	// The plain report is the one that differs.
	if with.ok("report") == without.ok("report") || with.ok("report", "--json") == without.ok("report", "--json") {
		t.Fatal("the plain report is the same with kept totals and with none")
	}
	// With no board, a report in groups prints the rows and the last line,
	// as before: nothing of the total.
	none, noTotals := example(t, true), example(t, false)
	for _, word := range []string{"roadmap", "tag"} {
		if code, stdout, stderr := none.tally("report", "--by", word); code != 0 || stdout != exampleRows+lastLine+"\n" || stderr != noBoardLine+"\n" {
			t.Fatalf("with no board, by %s: exit %d, stderr %q, stdout:\n%s", word, code, stderr, stdout)
		}
		if got, want := none.ok("report", "--by", word, "--json"), noTotals.ok("report", "--by", word, "--json"); got != want || strings.Contains(got, "claude_code") || !strings.Contains(got, `"board":false,"groups":null,"rows":[{"number":99,`) {
			t.Fatalf("with no board, by %s --json printed:\n%s\nwith no kept total:\n%s", word, got, want)
		}
	}
}

// A model's name is a transcript's or a record's, and a model reads the
// report. So every line that names a model prints the name with no control
// character and no format character. The JSON has the name as it is.
func TestModelNameIsPrintedClean(t *testing.T) {
	const odd = "claude-\x1b[31mred‮-5​\n"
	const clean = "claude-[31mred-5"
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(open346), itemsAnswer(), roadmapAnswer(usageRI))
	w.ok("on", "346")
	w.keeps("s-1",
		map[string]*state.Sum{"346": {ID: "w346", Seconds: 60, Models: map[string]reader.Counts{odd: {Calls: 1, Output: 4}, "\x1b‮": {Calls: 2}}}},
		map[string]reader.Total{odd: {Output: 9}})
	for _, args := range [][]string{{}, {"report"}, {"report", "346"}, {"report", "--by", "model"}, {"report", "--by", "roadmap"}, {"report", "--by", "tag"}} {
		out := w.ok(args...)
		if strings.ContainsAny(out, "\x1b‮​") || !strings.Contains(out, "  "+clean+": 1 calls, input 0, output 4,") {
			t.Errorf("tally %v printed a name as it came, or not the clean name:\n%q", args, out)
		}
		// A name of only such characters is a model that is not given.
		if !strings.Contains(out, "  model not given: 2 calls,") {
			t.Errorf("tally %v printed no `model not given`:\n%q", args, out)
		}
		// No line feed of a name makes a line: each line of a model has two spaces in front.
		for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if strings.HasPrefix(line, "-5") || line == "" {
				t.Errorf("tally %v printed a line that a name made:\n%q", args, out)
			}
		}
	}
	report := w.ok("report")
	for _, line := range []string{
		"Claude Code's own total, of 1 session:\n  " + clean + ": input 0, output 9, cache read 0, cache write 0\n",
		"counted in their transcripts:\n  " + clean + ": input 0, output 4, cache read 0, cache write 0\n  model not given: input 0, output 0, cache read 0, cache write 0\n",
		"not in the transcripts, on no work item:\n  " + clean + ": input 0, output 5, cache read 0, cache write 0\n  model not given: input 0, output 0, cache read 0, cache write 0\n",
	} {
		if !strings.Contains(report, line) {
			t.Errorf("the report has no:\n%s\nit printed:\n%q", line, report)
		}
	}
	// The JSON keeps the name. Its encoder writes a control character as an
	// escape, so the output has no escape character and is one line.
	if out := w.ok("report", "--json"); !strings.Contains(out, `"claude-\u001b[31mred`) || strings.Contains(out, "\x1b") || strings.Count(out, "\n") != 1 {
		t.Errorf("report --json printed:\n%q", out)
	}
}

// The totals of many sessions never wrap: a sum that would overflow stays
// at the largest number. That holds for the kept totals, for what Tally
// counted, and for the three kinds of a cache write added.
func TestOwnTotalsDoNotWrap(t *testing.T) {
	big := map[string]reader.Total{sonnet: {Input: math.MaxInt64 - 1, Output: 5}}
	w := newWorld(t).keeps("s-1", nil, big).keeps("s-2", nil, big)
	if got, want := w.ok("report"), "  claude-sonnet-5-5: input 9,223,372,036,854,775,807, output 10, cache read 0, cache write 0\n"; strings.Count(got, want) != 2 {
		t.Fatalf("report printed:\n%s", got)
	}
	const most = "9,223,372,036,854,775,807"
	counted := func(c reader.Counts) map[string]*state.Sum {
		return map[string]*state.Sum{"346": {Models: map[string]reader.Counts{sonnet: c}}}
	}
	// One count whose kinds of cache write add up to more than the largest
	// number, and two sessions whose counts do.
	w = newWorld(t).keeps("s-1", counted(reader.Counts{Calls: 1, CacheWrite5m: math.MaxInt64, CacheWrite1h: math.MaxInt64, CacheWriteUnsplit: math.MaxInt64}), map[string]reader.Total{})
	w.keeps("s-2", counted(reader.Counts{Calls: 1, Input: math.MaxInt64 - 1, CacheRead: 3}), map[string]reader.Total{})
	w.keeps("s-3", counted(reader.Counts{Calls: 1, Input: math.MaxInt64 - 1, CacheRead: 4}), map[string]reader.Total{})
	want := "346: 0 min\n" +
		"  claude-sonnet-5-5: 3 calls, input " + most + ", output 0, cache read 7, cache write " + most + "\n" +
		"Claude Code's own total, of 3 sessions:\n" +
		"counted in their transcripts:\n" +
		"  claude-sonnet-5-5: input " + most + ", output 0, cache read 7, cache write " + most + "\n" +
		"not in the transcripts, on no work item:\n" +
		"  claude-sonnet-5-5: input -" + most + ", output 0, cache read -7, cache write -" + most + "\n" +
		lastLine + "\n"
	if got := w.ok("report"); got != want {
		t.Fatalf("report printed:\n%s\nwant:\n%s", got, want)
	}
}
