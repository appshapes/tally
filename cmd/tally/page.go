package main

// `tally report --page`: the usage page, one HTML file in Tally's directory.
// It has the numbers of `tally report`, Claude Code's own cost, the limits
// of the member's subscription, and the tokens by hour and by day. It has no
// script and loads nothing.
//
// The plan (.context/plans/tally-plan.md, section 4, points 48 and 49) has
// the rules, and docs/decisions/0013 and 0014 have why.

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"strconv"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// The page shows the last 24 hours and the last 30 days. No option changes
// it.
const (
	pageHours = 24
	pageDays  = 30
)

//go:embed page.html
var pageHTML string

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{"n": thousands}).Parse(pageHTML))

// pageData is what the page shows.
type pageData struct {
	Made   string
	Calls  int64
	Tokens reader.Total
	Models []pageModel
	// Cost is Claude Code's own cost, added over the sessions that have one.
	// It and WithCost are empty when none has.
	Cost        string
	WithCost    string
	WithoutCost string
	Limits      []pageLimit
	Hours, Days pageLines
	// NoHour is how many tokens of the totals are in no hour.
	NoHour   int64
	LastLine string
}

type pageModel struct {
	Name   string
	Calls  int64
	Tokens reader.Total
	Share  string
}

// pageLimit is one limit of the member's subscription. Used is empty when
// the limit has started again since it was read.
type pageLimit struct {
	Name, Used, Resets, Read string
	Bar                      float64
}

// pageLines is a table with one line for each hour or for each day.
type pageLines struct {
	ID, Unit string
	Lines    []pageLine
}

type pageLine struct {
	Name   string
	Tokens reader.Total
	// All is the four kinds added, and Bar its part of the table's largest
	// line, in percent.
	All int64
	Bar float64
}

// allTokens adds the four kinds.
func allTokens(t reader.Total) int64 {
	return plus(plus(t.Input, t.Output), plus(t.CacheRead, t.CacheWrite))
}

// percent gives a part of a whole, and 0 when the whole is 0.
func percent(part, whole int64) float64 {
	if whole == 0 {
		return 0
	}
	return 100 * float64(part) / float64(whole)
}

// page is `tally report --page`. It writes the page and prints its path.
func (a app) page() int {
	sessions, code, ok := a.sessions()
	if !ok {
		return code
	}
	dir, err := state.In(a.env("HOME"))
	if err != nil {
		return a.fail(err)
	}
	var page bytes.Buffer
	if err := pageTemplate.Execute(&page, newPage(sessions, dir.Limits(), a.now())); err != nil {
		return a.fail(err)
	}
	path, err := dir.WritePage(page.Bytes())
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(a.stdout, path)
	return exitOK
}

// newPage works out the page from the session files and the kept limits.
// Hours, days and times are of the time zone of now.
func newPage(sessions []*state.Session, limits map[string]state.Limit, now time.Time) pageData {
	const minute = "2006-01-02 15:04 MST"
	p := pageData{Made: now.Format(minute), LastLine: lastLine}

	// The names are those of Claude Code's own /usage screen.
	for _, kind := range [][2]string{{state.FiveHours, "Current session (5 hours)"}, {state.Week, "Current week (all models)"}} {
		l, ok := limits[kind[0]]
		if !ok {
			continue
		}
		line := pageLimit{Name: kind[1], Resets: l.ResetsAt.In(now.Location()).Format(minute), Read: l.ReadAt.In(now.Location()).Format(minute)}
		if now.Before(l.ResetsAt) {
			line.Used, line.Bar = strconv.FormatFloat(l.PercentUsed, 'f', -1, 64)+"%", l.PercentUsed
		}
		p.Limits = append(p.Limits, line)
	}

	counts := modelsOf(state.Rows(sessions))
	models := make([]string, 0, len(counts))
	for model, c := range counts {
		models = append(models, model)
		p.Calls = plus(p.Calls, c.Calls)
		p.Tokens.Add(c.Tokens())
	}
	sortModels(models)
	for _, model := range models {
		c := counts[model]
		p.Models = append(p.Models, pageModel{Name: modelName(model), Calls: c.Calls, Tokens: c.Tokens(),
			Share: fmt.Sprintf("%.1f%%", percent(allTokens(c.Tokens()), allTokens(p.Tokens)))})
	}

	cost, with, without := 0.0, 0, 0
	byHour, byDay := map[string]reader.Total{}, map[string]reader.Total{}
	var inHours reader.Total
	const day = "2006-01-02"
	for _, s := range sessions {
		if s.ClaudeCode != nil && s.ClaudeCode.CostUSD != nil {
			cost += *s.ClaudeCode.CostUSD
			with++
		} else {
			without++
		}
		for hour, tokens := range s.Hours {
			inHours.Add(tokens)
			addTotal(byHour, hour, tokens)
			// A key of a session file that was read is an hour.
			at, _ := time.Parse(reader.HourLayout, hour)
			addTotal(byDay, at.In(now.Location()).Format(day), tokens)
		}
	}
	if with > 0 {
		p.Cost = fmt.Sprintf("$%.2f", cost)
		p.WithCost = count(with, "session", "sessions")
	}
	p.WithoutCost = count(without, "session has", "sessions have")
	p.NoHour = allTokens(p.Tokens) - allTokens(inHours)

	p.Hours = pageLines{ID: "hours", Unit: "hour from"}
	for i := range pageHours {
		at := now.UTC().Truncate(time.Hour).Add(-time.Duration(i) * time.Hour)
		p.Hours.add(at.In(now.Location()).Format(minute), byHour[at.Format(reader.HourLayout)])
	}
	p.Days = pageLines{ID: "days", Unit: "day"}
	for i := range pageDays {
		// Noon is on each calendar day, also on one with a change of the clock.
		name := time.Date(now.Year(), now.Month(), now.Day()-i, 12, 0, 0, 0, now.Location()).Format(day)
		p.Days.add(name, byDay[name])
	}
	p.Hours.scale()
	p.Days.scale()
	return p
}

func (l *pageLines) add(name string, tokens reader.Total) {
	l.Lines = append(l.Lines, pageLine{Name: name, Tokens: tokens, All: allTokens(tokens)})
}

// scale sets each bar by the table's largest line.
func (l *pageLines) scale() {
	var largest int64
	for _, line := range l.Lines {
		largest = max(largest, line.All)
	}
	for i := range l.Lines {
		l.Lines[i].Bar = percent(l.Lines[i].All, largest)
	}
}
