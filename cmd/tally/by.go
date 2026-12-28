package main

// `tally report --by roadmap|tag|model`: the rows of `tally report` in
// groups. The counting and the session files do not change. The groups of
// a roadmap item and of a tag come from the board that Brigade's command
// line gives the session that runs the command: the board of the
// session's team. Outside a session there is no board.
//
// The reports by roadmap item and by tag also show the board's own counts:
// how many work items a roadmap item and a tag have, for all members. They
// are marked as the board's and are never added to this machine's numbers.
//
// The plan (.context/plans/tally-plan.md, section 4, points 34 and 43) has
// the rules. docs/decisions/0004 has why Tally reads the board for this,
// and docs/decisions/0005 why a report shows the board's counts.

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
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
	onBoardLine     = `time and tokens are this machine's; the lines "on the board" count the board's work items, for all members`
	severalTagsLine = "a work item with several tags is in several blocks: the tag blocks do not add up"
	noBoardLine     = "tally: brigade gave no board; the groups are missing"
)

// The most characters of a roadmap item's title and of a tag's name that
// are printed.
const (
	maxTitle = 80
	maxTag   = 40
)

// createdDays is the number of days of "created in the last 30 days". It
// is fixed: no option changes it.
const createdDays = 30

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
	// and nil when it is under none. A listing leaves the member out when
	// that roadmap item is closed: by roadmap item, board fills it in.
	Roadmap *int64 `json:"roadmap"`
	// CreatedAt is a time as RFC 3339 text. It is kept as it came, so that
	// one that is no text does not lose the board.
	CreatedAt jsontext.Value `json:"created_at"`

	// open is true for a work item of the first answer, the open ones.
	open bool
}

// under gives the number of the roadmap item the work item is under, and
// 0 when it is under none.
func (item boardWorkItem) under() int64 {
	if item.Roadmap == nil {
		return 0
	}
	return *item.Roadmap
}

// tags gives the work item's tags as they are printed, each one time. A
// tag that is empty when it is cleaned is passed over.
func (item boardWorkItem) tags() []string {
	var tags []string
	seen := map[string]bool{}
	for _, tag := range item.Tags {
		if tag = clean(tag, maxTag); tag != "" && !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

// createdSince says that the work item's created_at is a time, and not
// before the time given.
func (item boardWorkItem) createdSince(since time.Time) bool {
	var text string
	if len(item.CreatedAt) == 0 || json.Unmarshal(item.CreatedAt, &text) != nil {
		return false
	}
	at, err := time.Parse(time.RFC3339, text)
	return err == nil && !at.Before(since)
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
	// ended has the roadmap items that ended, which are off the roadmap.
	ended []boardRoadmapItem
}

// roadmapItems gives every roadmap item of the board, the ended ones last.
func (b board) roadmapItems() []boardRoadmapItem {
	return append(append([]boardRoadmapItem{}, b.roadmap...), b.ended...)
}

// board asks brigade for the board, one call after the other: the open
// work items, the closed ones and the roadmap. With underEnded it also asks
// which work items are under each ended roadmap item, one call for each.
// ok is false when there is no board: no brigade on PATH, a call that does
// not end in time, or an answer that is not JSON with `"ok": true` and its
// list.
func (a app) board(underEnded bool) (b board, ok bool) {
	for i, args := range [][]string{{"work-item", "list", "--all", "--json"}, {"work-item", "list", "--closed", "--json"}} {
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
		for _, item := range *answer.Result.Items {
			item.open = i == 0
			b.work = append(b.work, item)
		}
	}
	var answer struct {
		OK     *bool `json:"ok"`
		Result struct {
			Roadmap *[]boardRoadmapItem `json:"roadmap"`
			// Ended is not there when no roadmap item ended.
			Ended []boardRoadmapItem `json:"ended"`
		} `json:"result"`
	}
	out, found, inTime := a.brigade("roadmap", "--json")
	if !found || !inTime || json.Unmarshal(out, &answer) != nil || answer.OK == nil || !*answer.OK || answer.Result.Roadmap == nil {
		return board{}, false
	}
	b.roadmap, b.ended = *answer.Result.Roadmap, answer.Result.Ended
	if underEnded && !a.nameEnded(b) {
		return board{}, false
	}
	return b, true
}

// nameEnded gives each work item under a closed roadmap item the number of
// that roadmap item, which the listings leave out. It is false when a call
// gives no answer: the work would then stand under no roadmap item, and
// nothing would say that this is wrong.
func (a app) nameEnded(b board) bool {
	under := map[string]int64{}
	for _, item := range b.ended {
		if item.Number <= 0 {
			continue
		}
		var answer struct {
			OK     *bool `json:"ok"`
			Result struct {
				// Carries is not there when no work item is under it.
				Carries []struct {
					ID string `json:"id"`
				} `json:"carries"`
			} `json:"result"`
		}
		out, found, inTime := a.brigade("work-item", "show", strconv.FormatInt(item.Number, 10), "--json")
		if !found || !inTime || json.Unmarshal(out, &answer) != nil || answer.OK == nil || !*answer.OK {
			return false
		}
		for _, work := range answer.Result.Carries {
			under[work.ID] = item.Number
		}
	}
	for i := range b.work {
		if number, ok := under[b.work[i].ID]; ok && b.work[i].ID != "" && b.work[i].Roadmap == nil {
			b.work[i].Roadmap = &number
		}
	}
	return true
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
	for _, item := range b.roadmapItems() {
		keep(item.ID, item.Number, place{onBoard: true, roadmapItem: true, roadmap: item.Number})
	}
	for _, item := range b.work {
		keep(item.ID, item.Number, place{onBoard: true, roadmap: item.under(), tags: item.tags()})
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

// counted gives the work items that the board's counts are of: every entry
// of the two listings. A roadmap item is never counted as a work item. So
// an entry that has the id or the number of a roadmap item is left out.
// Brigade puts no roadmap item in a listing.
func (b board) counted() []boardWorkItem {
	ids, numbers := map[string]bool{}, map[int64]bool{}
	for _, item := range b.roadmapItems() {
		ids[item.ID], numbers[item.Number] = item.ID != "", item.Number > 0
	}
	var work []boardWorkItem
	for _, item := range b.work {
		if !ids[item.ID] && !numbers[item.Number] {
			work = append(work, item)
		}
	}
	return work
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
	Title string `json:"title"`
	// OnBoard has the board's own counts for the group, and is nil for a
	// group that has none.
	OnBoard *onBoard                 `json:"on_board,omitzero"`
	Seconds int64                    `json:"seconds"`
	Models  map[string]reader.Counts `json:"models"`
	Rows    []state.Row              `json:"rows"`

	// names has the printed name of each row.
	names []string
}

// onBoard is what the board says about a set of its work items, for all
// members. These numbers are not this machine's.
type onBoard struct {
	WorkItems int `json:"work_items"`
	Open      int `json:"open"`
	Closed    int `json:"closed"`
	Created   int `json:"created_last_30_days"`
}

func newGroup(kind, key, title string) *group {
	return &group{Kind: kind, Key: key, Title: title, Models: map[string]reader.Counts{}, Rows: []state.Row{}}
}

// newCounted is a group that has the board's counts.
func newCounted(kind, key, title string) *group {
	g := newGroup(kind, key, title)
	g.OnBoard = &onBoard{}
	return g
}

// count adds a work item of the board to the group's counts. since is the
// time 30 days before the command's clock.
func (g *group) count(item boardWorkItem, since time.Time) {
	g.OnBoard.WorkItems++
	if item.open {
		g.OnBoard.Open++
	} else {
		g.OnBoard.Closed++
	}
	if item.createdSince(since) {
		g.OnBoard.Created++
	}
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
		return `tag "` + g.Key + `"`
	case g.Key == keyRoadmapItems:
		return "roadmap items"
	case g.Key == keyNotOnBoard:
		return "not on this board"
	}
	return ""
}

// byRoadmap makes the blocks of the report by roadmap item, in the order
// they are printed: one for each roadmap item, in the roadmap's order;
// then, by number, one for each ended roadmap item and for each roadmap
// number that a work item names and the board does not have; then the work
// items under no roadmap item, and the rows that are not on this board.
// Each block but the last has the board's counts of the work items under
// it, and never of the roadmap item itself. A number of the board is over
// 0: a roadmap item with another number has no block.
func byRoadmap(b board, rows []state.Row, names []string, since time.Time) []*group {
	listed := map[int64]*group{}
	var groups []*group
	for _, item := range b.roadmap {
		if item.Number > 0 && listed[item.Number] == nil {
			listed[item.Number] = newCounted("roadmap", strconv.FormatInt(item.Number, 10), clean(item.Title, maxTitle))
			groups = append(groups, listed[item.Number])
		}
	}
	notListed := map[int64]*group{}
	for _, item := range b.ended {
		if item.Number > 0 && listed[item.Number] == nil && notListed[item.Number] == nil {
			notListed[item.Number] = newCounted("roadmap", strconv.FormatInt(item.Number, 10), clean(item.Title, maxTitle))
		}
	}
	none, notOnBoard := newCounted("other", keyNone, ""), newGroup("other", keyNotOnBoard, "")
	under := func(roadmap int64) *group {
		switch {
		case roadmap == 0:
			return none
		case listed[roadmap] != nil:
			return listed[roadmap]
		case notListed[roadmap] == nil:
			notListed[roadmap] = newCounted("roadmap", strconv.FormatInt(roadmap, 10), "")
		}
		return notListed[roadmap]
	}
	for _, item := range b.counted() {
		under(item.under()).count(item, since)
	}
	for i, p := range b.places(rows) {
		switch {
		case rows[i].Number == nil:
		case !p.onBoard:
			notOnBoard.add(rows[i], names[i])
		default:
			under(p.roadmap).add(rows[i], names[i])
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
	return printed(append(groups, none, notOnBoard))
}

// byTag makes the blocks of the report by tag, in the order they are
// printed: one for each tag of the board, in the order of the tags' names;
// then the work items of this board with no tag, the roadmap items, and
// the rows that are not on this board. The first two kinds have the
// board's counts. several says that a row is in two or more blocks.
func byTag(b board, rows []state.Row, names []string, since time.Time) (groups []*group, several bool) {
	tags := map[string]*group{}
	none, roadmapItems, notOnBoard := newCounted("other", keyNone, ""), newGroup("other", keyRoadmapItems, ""), newGroup("other", keyNotOnBoard, "")
	of := func(tag string) *group {
		if tags[tag] == nil {
			tags[tag] = newCounted("tag", tag, "")
		}
		return tags[tag]
	}
	for _, item := range b.counted() {
		own := item.tags()
		if len(own) == 0 {
			none.count(item, since)
		}
		for _, tag := range own {
			of(tag).count(item, since)
		}
	}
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
				of(tag).add(rows[i], names[i])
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
	return printed(append(groups, none, roadmapItems, notOnBoard)), several
}

// printed leaves out the groups that are not printed. A roadmap item's
// group and a tag's are always printed. Each of the others is printed when
// it has a row, or when the board has a work item for it.
func printed(groups []*group) []*group {
	kept := []*group{}
	for _, g := range groups {
		if g.Kind != "other" || len(g.Rows) > 0 || g.OnBoard != nil && g.OnBoard.WorkItems > 0 {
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
	b, found := a.board(by == "roadmap")
	if !found {
		// With no board the command prints the rows of `tally report` and
		// the last line. It prints nothing of Claude Code's own total.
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
	since := a.now().Add(-createdDays * 24 * time.Hour)
	var groups []*group
	if by == "tag" {
		firstLine = byTagLine
		groups, several = byTag(b, rows, names, since)
	} else {
		groups = byRoadmap(b, rows, names, since)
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
	fmt.Fprintln(a.stdout, onBoardLine)
	for _, g := range groups {
		header := g.header()
		switch {
		case header != "":
		case by == "tag":
			header = "no tag"
		default:
			header = "under no roadmap item"
		}
		if len(g.Rows) == 0 {
			fmt.Fprintf(a.stdout, "%s: nothing counted\n", header)
		} else {
			fmt.Fprintf(a.stdout, "%s: %s, %s\n", header, workItems(len(g.Rows)), duration(g.Seconds))
		}
		if c := g.OnBoard; c != nil {
			fmt.Fprintf(a.stdout, "  on the board: %s, %d open, %d closed, %d created in the last %d days\n", workItems(c.WorkItems), c.Open, c.Closed, c.Created, createdDays)
		}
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

// workItems is a count of work items as it is printed.
func workItems(n int) string {
	if n == 1 {
		return "1 work item"
	}
	return strconv.Itoa(n) + " work items"
}

// reportByModel prints one line for each model, with the counts of all
// rows added. It asks Brigade nothing, and it prints no time: seconds are
// kept for a work item, not for a model.
func (a app) reportByModel(rows []state.Row, asJSON bool) int {
	models := modelsOf(rows)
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

// modelsOf adds the counts of the rows by model.
func modelsOf(rows []state.Row) map[string]reader.Counts {
	models := map[string]reader.Counts{}
	for _, row := range rows {
		for model, counts := range row.Models {
			part := models[model]
			part.Add(counts)
			models[model] = part
		}
	}
	return models
}

// byWords are the words that `--by` takes.
var byWords = strings.Fields("roadmap tag model")
