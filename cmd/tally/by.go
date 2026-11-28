package main

// `tally report --by roadmap|tag|model`: the rows of `tally report` in
// groups. The counting and the session files do not change. The groups of
// a roadmap item and of a tag come from the board that Brigade's command
// line gives the session that runs the command: the board of the
// session's team. Outside a session there is no board.
//
// The plan (.context/plans/tally-plan.md, section 4, point 34) has the
// rules, and docs/decisions/0004 has why Tally reads the board for this.

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// The first lines of the three reports, and the lines that say what is
// missing.
const (
	byRoadmapLine   = "by roadmap item, on the board of this session's team"
	byTagLine       = "by tag, on the board of this session's team"
	byModelLine     = "by model"
	severalTagsLine = "a work item with several tags is in several blocks: the tag blocks do not add up"
	noBoardLine     = "tally: brigade gave no board; the groups are missing"
)

// The most characters of a roadmap item's title and of a tag's name that
// are printed.
const (
	maxTitle = 80
	maxTag   = 40
)

// The keys of the groups that are no roadmap item's and no tag's.
const (
	keyNone         = "none"
	keyRoadmapItems = "roadmap_items"
	keyNotOnBoard   = "not_on_board"
)

// boardWorkItem is what Tally reads of a work item in a listing of
// brigade, and nothing else: never its title.
type boardWorkItem struct {
	Number int64    `json:"number"`
	ID     string   `json:"id"`
	Tags   []string `json:"tags"`
	// Roadmap is the number of the roadmap item the work item is under,
	// and nil when it is under none.
	Roadmap *int64 `json:"roadmap"`
}

// boardRoadmapItem is what Tally reads of a roadmap item.
type boardRoadmapItem struct {
	Number int64  `json:"number"`
	ID     string `json:"id"`
	Title  string `json:"title"`
}

// board is the board of the team of the session that runs the command.
type board struct {
	work []boardWorkItem
	// roadmap has the roadmap items in the roadmap's order.
	roadmap []boardRoadmapItem
}

// board asks brigade for the board, one call after the other: the open
// work items, the closed ones and the roadmap. ok is false when there is
// no board: no brigade on PATH, a call that does not end in time, or an
// answer that is not JSON with `"ok": true` and its list.
func (a app) board() (b board, ok bool) {
	for _, args := range [][]string{{"work-item", "list", "--all", "--json"}, {"work-item", "list", "--closed", "--json"}} {
		var answer struct {
			OK     *bool `json:"ok"`
			Result struct {
				Items *[]boardWorkItem `json:"items"`
			} `json:"result"`
		}
		out, found, inTime := a.brigade(args...)
		if !found || !inTime || json.Unmarshal(out, &answer) != nil || answer.OK == nil || !*answer.OK || answer.Result.Items == nil {
			return board{}, false
		}
		b.work = append(b.work, *answer.Result.Items...)
	}
	var answer struct {
		OK     *bool `json:"ok"`
		Result struct {
			Roadmap *[]boardRoadmapItem `json:"roadmap"`
		} `json:"result"`
	}
	out, found, inTime := a.brigade("roadmap", "--json")
	if !found || !inTime || json.Unmarshal(out, &answer) != nil || answer.OK == nil || !*answer.OK || answer.Result.Roadmap == nil {
		return board{}, false
	}
	b.roadmap = *answer.Result.Roadmap
	return b, true
}

// place is where a row is on the board.
type place struct {
	// onBoard is false for a row that no work item and no roadmap item of
	// the board answers to.
	onBoard bool
	// roadmapItem is true for the row of a roadmap item itself.
	roadmapItem bool
	// roadmap is the number of the roadmap item the row belongs to: its
	// own for a roadmap item, the one a work item is under, and 0 for a
	// work item under none.
	roadmap int64
	// tags has the work item's tags as they are printed, each one time.
	tags []string
}

// places gives each row's place. A row with an id is of this board when a
// work item or a roadmap item has that id. A row with no id is of this
// board when one of them has its number. "No work item" has no place.
func (b board) places(rows []state.Row) []place {
	byID, byNumber := map[string]place{}, map[int64]place{}
	keep := func(id string, number int64, p place) {
		if _, taken := byID[id]; !taken && id != "" {
			byID[id] = p
		}
		if _, taken := byNumber[number]; !taken && number > 0 {
			byNumber[number] = p
		}
	}
	for _, item := range b.roadmap {
		keep(item.ID, item.Number, place{onBoard: true, roadmapItem: true, roadmap: item.Number})
	}
	for _, item := range b.work {
		p := place{onBoard: true}
		if item.Roadmap != nil {
			p.roadmap = *item.Roadmap
		}
		seen := map[string]bool{}
		for _, tag := range item.Tags {
			if tag = clean(tag, maxTag); tag != "" && !seen[tag] {
				seen[tag] = true
				p.tags = append(p.tags, tag)
			}
		}
		keep(item.ID, item.Number, p)
	}
	places := make([]place, len(rows))
	for i, row := range rows {
		switch {
		case row.Number == nil:
		case row.ID != "":
			places[i] = byID[row.ID]
		default:
			places[i] = byNumber[*row.Number]
		}
	}
	return places
}

// clean makes a teammate's words safe to print, because a model reads the
// report. Every run of white space becomes one space, a line feed, a
// carriage return and a tab being white space; every other character of
// the Unicode classes Cc and Cf (control and format characters) is taken
// out; the white space at the two ends goes; a `"` becomes `'`; and what
// is over max characters is cut and ends in `...`.
func clean(text string, max int) string {
	var out []rune
	space := false
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			space = true
			continue
		case unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r):
			continue
		}
		if space && len(out) > 0 {
			out = append(out, ' ')
		}
		space = false
		if r == '"' {
			r = '\''
		}
		out = append(out, r)
	}
	if len(out) > max {
		return string(out[:max]) + "..."
	}
	return string(out)
}

// group is one block of the report: a roadmap item's rows, a tag's rows,
// or one of the blocks for the rest.
type group struct {
	// Kind is `roadmap`, `tag` or `other`.
	Kind string `json:"kind"`
	// Key is the roadmap item's number as a text, the tag's printed name,
	// or one of `none`, `roadmap_items` and `not_on_board`.
	Key string `json:"key"`
	// Title is the roadmap item's printed title, or empty.
	Title   string                   `json:"title"`
	Seconds int64                    `json:"seconds"`
	Models  map[string]reader.Counts `json:"models"`
	Rows    []state.Row              `json:"rows"`

	// names has the printed name of each row.
	names []string
}

func newGroup(kind, key, title string) *group {
	return &group{Kind: kind, Key: key, Title: title, Models: map[string]reader.Counts{}, Rows: []state.Row{}}
}

// add adds a row to the group. As a count does, the seconds stop at the
// largest number and never wrap.
func (g *group) add(row state.Row, name string) {
	g.Rows, g.names = append(g.Rows, row), append(g.names, name)
	if g.Seconds += row.Seconds; g.Seconds < 0 {
		g.Seconds = math.MaxInt64
	}
	for model, counts := range row.Models {
		part := g.Models[model]
		part.Add(counts)
		g.Models[model] = part
	}
}

// header is the text before the colon of a block's first line.
func (g *group) header() string {
	switch {
	case g.Kind == "roadmap" && g.Title != "":
		return "roadmap " + g.Key + ` "` + g.Title + `"`
	case g.Kind == "roadmap":
		return "roadmap " + g.Key
	case g.Kind == "tag":
		return "tag " + g.Key
	case g.Key == keyRoadmapItems:
		return "roadmap items"
	case g.Key == keyNotOnBoard:
		return "not on this board"
	}
	return ""
}

// byRoadmap puts the rows in the blocks of the report by roadmap item, in
// the order they are printed: one for each roadmap item that has a row, in
// the roadmap's order; then, by number, one for each roadmap number that a
// work item names and the roadmap does not have; then the rows under no
// roadmap item, and the rows that are not on this board.
func byRoadmap(b board, rows []state.Row, names []string) []*group {
	listed := map[int64]*group{}
	var groups []*group
	for _, item := range b.roadmap {
		if listed[item.Number] == nil {
			listed[item.Number] = newGroup("roadmap", strconv.FormatInt(item.Number, 10), clean(item.Title, maxTitle))
			groups = append(groups, listed[item.Number])
		}
	}
	notListed := map[int64]*group{}
	none, notOnBoard := newGroup("other", keyNone, ""), newGroup("other", keyNotOnBoard, "")
	for i, p := range b.places(rows) {
		switch {
		case rows[i].Number == nil:
		case !p.onBoard:
			notOnBoard.add(rows[i], names[i])
		case p.roadmap == 0:
			none.add(rows[i], names[i])
		case listed[p.roadmap] != nil:
			listed[p.roadmap].add(rows[i], names[i])
		default:
			if notListed[p.roadmap] == nil {
				notListed[p.roadmap] = newGroup("roadmap", strconv.FormatInt(p.roadmap, 10), "")
			}
			notListed[p.roadmap].add(rows[i], names[i])
		}
	}
	numbers := make([]int64, 0, len(notListed))
	for number := range notListed {
		numbers = append(numbers, number)
	}
	sort.Slice(numbers, func(i, j int) bool { return numbers[i] < numbers[j] })
	for _, number := range numbers {
		groups = append(groups, notListed[number])
	}
	return withRows(append(groups, none, notOnBoard))
}

// byTag puts the rows in the blocks of the report by tag, in the order
// they are printed: one for each tag that has a row, in the order of the
// tags' names; then the work items of this board with no tag, the roadmap
// items, and the rows that are not on this board. several says that a row
// is in two or more blocks.
func byTag(b board, rows []state.Row, names []string) (groups []*group, several bool) {
	tags := map[string]*group{}
	none, roadmapItems, notOnBoard := newGroup("other", keyNone, ""), newGroup("other", keyRoadmapItems, ""), newGroup("other", keyNotOnBoard, "")
	for i, p := range b.places(rows) {
		switch {
		case rows[i].Number == nil:
		case !p.onBoard:
			notOnBoard.add(rows[i], names[i])
		case p.roadmapItem:
			roadmapItems.add(rows[i], names[i])
		case len(p.tags) == 0:
			none.add(rows[i], names[i])
		default:
			several = several || len(p.tags) > 1
			for _, tag := range p.tags {
				if tags[tag] == nil {
					tags[tag] = newGroup("tag", tag, "")
				}
				tags[tag].add(rows[i], names[i])
			}
		}
	}
	keys := make([]string, 0, len(tags))
	for key := range tags {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		groups = append(groups, tags[key])
	}
	return withRows(append(groups, none, roadmapItems, notOnBoard)), several
}

// withRows leaves out the groups that have no row.
func withRows(groups []*group) []*group {
	kept := []*group{}
	for _, g := range groups {
		if len(g.Rows) > 0 {
			kept = append(kept, g)
		}
	}
	return kept
}

// reportBy is `tally report --by <word>`.
func (a app) reportBy(by string, asJSON bool) int {
	rows, code, ok := a.rows()
	if !ok {
		return code
	}
	if by == "model" {
		return a.reportByModel(rows, asJSON)
	}
	b, found := a.board()
	if !found {
		// With no board the command prints what `tally report` prints.
		fmt.Fprintln(a.stderr, noBoardLine)
		if asJSON {
			return a.printJSON(struct {
				By     string      `json:"by"`
				Board  bool        `json:"board"`
				Groups *[]*group   `json:"groups"`
				Rows   []state.Row `json:"rows"`
			}{By: by, Rows: rows})
		}
		return a.printRows(rows)
	}
	names := rowNames(rows)
	firstLine, several := byRoadmapLine, false
	var groups []*group
	if by == "tag" {
		firstLine = byTagLine
		groups, several = byTag(b, rows, names)
	} else {
		groups = byRoadmap(b, rows, names)
	}
	if asJSON {
		return a.printJSON(struct {
			By     string      `json:"by"`
			Board  bool        `json:"board"`
			Groups []*group    `json:"groups"`
			Rows   []state.Row `json:"rows"`
		}{by, true, groups, rows})
	}
	fmt.Fprintln(a.stdout, firstLine)
	for _, g := range groups {
		header := g.header()
		switch {
		case header != "":
		case by == "tag":
			header = "no tag"
		default:
			header = "under no roadmap item"
		}
		count := strconv.Itoa(len(g.Rows)) + " work items"
		if len(g.Rows) == 1 {
			count = "1 work item"
		}
		fmt.Fprintf(a.stdout, "%s: %s, %s\n", header, count, duration(g.Seconds))
		a.printModels(g.Models)
		for i, row := range g.Rows {
			fmt.Fprintf(a.stdout, "  %s: %s\n", g.names[i], duration(row.Seconds))
		}
	}
	for i, row := range rows {
		if row.Number == nil {
			a.printEntry(names[i], row.Seconds, row.Models)
		}
	}
	if several {
		fmt.Fprintln(a.stdout, severalTagsLine)
	}
	fmt.Fprintln(a.stdout, lastLine)
	return exitOK
}

// reportByModel prints one line for each model, with the counts of all
// rows added. It asks Brigade nothing, and it prints no time: seconds are
// kept for a work item, not for a model.
func (a app) reportByModel(rows []state.Row, asJSON bool) int {
	models := map[string]reader.Counts{}
	for _, row := range rows {
		for model, counts := range row.Models {
			part := models[model]
			part.Add(counts)
			models[model] = part
		}
	}
	if asJSON {
		return a.printJSON(struct {
			By     string                   `json:"by"`
			Models map[string]reader.Counts `json:"models"`
			Rows   []state.Row              `json:"rows"`
		}{"model", models, rows})
	}
	fmt.Fprintln(a.stdout, byModelLine)
	a.printModels(models)
	fmt.Fprintln(a.stdout, lastLine)
	return exitOK
}

// byWords are the words that `--by` takes.
var byWords = strings.Fields("roadmap tag model")
