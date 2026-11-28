package main

// Claude Code's own total in `tally report`. A session's file keeps the
// total that Claude Code wrote for the session, when Tally counted the
// session from its start. The report prints the totals of those sessions,
// what Tally counted in the same sessions, and the difference. The numbers
// of the first block are Claude Code's and not Tally's.
//
// The plan (.context/plans/tally-plan.md, section 4, point 46) has the
// rules, and docs/decisions/0006 has why.

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// ownTotal is what `tally report` says of Claude Code's own totals.
type ownTotal struct {
	// Sessions is how many session files have a kept total, and
	// SessionsWithout how many have none.
	Sessions        int `json:"sessions"`
	SessionsWithout int `json:"sessions_without"`
	// Models has the kept totals added, by model.
	Models map[string]reader.Total `json:"models"`
	// Counted has what Tally counted in the sessions that have a total, on
	// all their work items and on "no work item", by model.
	Counted map[string]reader.Total `json:"counted"`
	// NotInTranscripts is Models less Counted, for each model of either. A
	// number below 0 says that Tally counted more than Claude Code did.
	NotInTranscripts map[string]reader.Total `json:"not_in_transcripts"`
}

// plus adds two counts. A sum that would overflow stays at the largest
// number.
func plus(a, b int64) int64 {
	if s := a + b; s >= a {
		return s
	}
	return math.MaxInt64
}

func addTotal(to map[string]reader.Total, model string, t reader.Total) {
	sum := to[model]
	to[model] = reader.Total{Input: plus(sum.Input, t.Input), Output: plus(sum.Output, t.Output),
		CacheRead: plus(sum.CacheRead, t.CacheRead), CacheWrite: plus(sum.CacheWrite, t.CacheWrite)}
}

// ownTotals adds up Claude Code's own totals over the session files, and
// what Tally counted in the sessions that have one.
func ownTotals(sessions []*state.Session) ownTotal {
	t := ownTotal{Models: map[string]reader.Total{}, Counted: map[string]reader.Total{}, NotInTranscripts: map[string]reader.Total{}}
	for _, s := range sessions {
		if s.ClaudeCode == nil {
			t.SessionsWithout++
			continue
		}
		t.Sessions++
		for model, total := range s.ClaudeCode.Models {
			addTotal(t.Models, model, total)
		}
		for _, sum := range s.Sums {
			if sum == nil {
				continue
			}
			for model, c := range sum.Models {
				// The cache write is the three kinds of it added.
				addTotal(t.Counted, model, reader.Total{Input: c.Input, Output: c.Output, CacheRead: c.CacheRead,
					CacheWrite: plus(plus(c.CacheWrite5m, c.CacheWrite1h), c.CacheWriteUnsplit)})
			}
		}
	}
	// A model that one of the two does not have counts as 0 there.
	for _, models := range []map[string]reader.Total{t.Models, t.Counted} {
		for model := range models {
			own, counted := t.Models[model], t.Counted[model]
			t.NotInTranscripts[model] = reader.Total{Input: own.Input - counted.Input, Output: own.Output - counted.Output,
				CacheRead: own.CacheRead - counted.CacheRead, CacheWrite: own.CacheWrite - counted.CacheWrite}
		}
	}
	return t
}

// printOwnTotal prints the three blocks, when one session or more has a
// kept total, and then one line for the sessions that have none.
func (a app) printOwnTotal(t ownTotal) {
	if t.Sessions > 0 {
		fmt.Fprintf(a.stdout, "Claude Code's own total, of %s:\n", count(t.Sessions, "session", "sessions"))
		a.printTotals(t.Models)
		fmt.Fprintln(a.stdout, "counted in their transcripts:")
		a.printTotals(t.Counted)
		fmt.Fprintln(a.stdout, "not in the transcripts, on no work item:")
		a.printTotals(t.NotInTranscripts)
	}
	switch {
	case t.SessionsWithout == 1:
		fmt.Fprintln(a.stdout, "1 session has no total of Claude Code's")
	case t.SessionsWithout > 1:
		fmt.Fprintf(a.stdout, "%d sessions have no total of Claude Code's\n", t.SessionsWithout)
	}
}

// count is a number of things as it is printed.
func count(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + more
}

// printTotals prints one line for each model, in the order of `tally
// report`. A number below 0 has its sign in front.
func (a app) printTotals(totals map[string]reader.Total) {
	models := make([]string, 0, len(totals))
	for model := range totals {
		models = append(models, model)
	}
	sortModels(models)
	for _, model := range models {
		t := totals[model]
		fmt.Fprintf(a.stdout, "  %s: input %s, output %s, cache read %s, cache write %s\n", modelName(model),
			thousands(t.Input), thousands(t.Output), thousands(t.CacheRead), thousands(t.CacheWrite))
	}
}

// sortModels puts models in the order of the report: by the clean name,
// and a model with no clean name last.
func sortModels(models []string) {
	sort.Slice(models, func(i, j int) bool {
		a, b := cleanName(models[i]), cleanName(models[j])
		switch {
		case (a == "") != (b == ""):
			return b == ""
		case a != b:
			return a < b
		}
		return models[i] < models[j]
	})
}

// cleanName is a model's name with its control and format characters (the
// Unicode classes Cc and Cf) taken out. A transcript and a record are not
// Tally's, and a model reads the report.
func cleanName(model string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, model)
}

// modelName is a model's name as it is printed: its clean name, and `model
// not given` when that is empty.
func modelName(model string) string {
	if name := cleanName(model); name != "" {
		return name
	}
	return "model not given"
}
