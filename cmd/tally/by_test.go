package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// Step 12. `tally report --by roadmap|tag|model`.

const haiku = "claude-haiku-5-5"

func itemsAnswer(items ...string) string {
	return `{"ok":true,"protocol_version":"1","result":{"verb":"list","items":[` + strings.Join(items, ",") + `],"note":"never read"}}`
}

func roadmapAnswer(items ...string) string {
	return `{"ok":true,"protocol_version":"1","result":{"verb":"show","roadmap":[` + strings.Join(items, ",") + `],"unplaced":[]}}`
}

// board gives the stand-in for brigade its three answers. An empty text
// leaves the file out: that call exits 1 with no output.
func (w *world) board(open, closed, roadmap string) *world {
	w.t.Helper()
	dir := filepath.Join(w.home, "board")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}
	for name, body := range map[string]string{"open.json": open, "closed.json": closed, "roadmap.json": roadmap} {
		_ = os.Remove(filepath.Join(dir, name))
		if body == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
	return w
}

// sums gives a session of the machine its sums.
func (w *world) sums(session string, sums map[string]*state.Sum) *world {
	w.t.Helper()
	if err := w.dir().Update(session, func(s *state.Session, _ bool) error {
		s.Sums = sums
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return w
}

// calls gives the calls that the stand-in for brigade wrote down.
func (w *world) calls() string {
	data, _ := os.ReadFile(filepath.Join(w.home, "brigade-calls"))
	return string(data)
}

// The board of the step's text: roadmap items 520 "Later" and 344 "Usage",
// in that order; the open work items 346 (under 344, tag brigade), 349
// (under 344, tags brigade and server) and 501 (under none, no tag); the
// closed work item 300 (under 520, tag cavalry). A work item's title is in
// the answers and is never printed.
const (
	open346 = `{"id":"w346","number":346,"title":"never printed","list":"doing","tags":["brigade"],"closed":false,"roadmap":344}`
	open349 = `{"id":"w349","number":349,"title":"never printed","tags":["brigade","server"],"closed":false,"roadmap":344}`
	open501 = `{"id":"w501","number":501,"title":"never printed","closed":false}`
	closed  = `{"id":"w300","number":300,"title":"never printed","tags":["cavalry"],"closed":true,"roadmap":520}`
	later   = `{"place":1,"id":"r520","number":520,"title":"Later","total":1,"finished":1,"open":[]}`
	usageRI = `{"place":2,"id":"r344","number":344,"title":"Usage","total":2,"finished":0,"open":[346,349]}`
)

// theBoard is that board, with these rows: 300, 344, 346, 349, 501, 777
// and "no work item".
func theBoard(t *testing.T) *world {
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(open346, open349, open501), itemsAnswer(closed), roadmapAnswer(later, usageRI))
	return theSums(w)
}

// theSums gives the machine the rows 300, 344, 346, 349, 501, 777 and "no
// work item".
func theSums(w *world) *world {
	return w.sums("s-1", map[string]*state.Sum{
		"300":            {Seconds: 600, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 10}}},
		"344":            {Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, Input: 1}}},
		"346":            {ID: "w346", Seconds: 3900, Models: map[string]reader.Counts{fable: {Calls: 3, Input: 100, Output: 5}}},
		"349":            {Seconds: 18420, Models: map[string]reader.Counts{fable: {Calls: 2, Input: 20}, haiku: {Calls: 1, Output: 7}}},
		"501":            {Seconds: 120},
		"777":            {Seconds: 59},
		state.NoWorkItem: {Seconds: 300, Models: map[string]reader.Counts{haiku: {Calls: 1, Output: 7}}},
	})
}

// counts is the line of a block that has the board's counts.
func counts(workItems string, open, closed, created int) string {
	return fmt.Sprintf("  on the board: %s, %d open, %d closed, %d created in the last 30 days\n", workItems, open, closed, created)
}

const noWorkItemLines = "no work item: 5 min\n" +
	"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n"

// By roadmap item, line for line.
func TestReportByRoadmapItem(t *testing.T) {
	w := theBoard(t)
	want := "by roadmap item, on the board of this session's team\n" + onBoardLine + "\n" +
		"roadmap 520 \"Later\": 1 work item, 10 min\n" + counts("1 work item", 0, 1, 0) +
		"  claude-fable-5-2: 1 calls, input 10, output 0, cache read 0, cache write 0\n" +
		"  300: 10 min\n" +
		"roadmap 344 \"Usage\": 3 work items, 6 h 13 min\n" + counts("2 work items", 2, 0, 0) +
		"  claude-fable-5-2: 6 calls, input 121, output 5, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  344: 1 min\n" +
		"  346: 1 h 5 min\n" +
		"  349: 5 h 7 min\n" +
		"under no roadmap item: 1 work item, 2 min\n" + counts("1 work item", 1, 0, 0) +
		"  501: 2 min\n" +
		"not on this board: 1 work item, 0 min\n" +
		"  777: 0 min\n" +
		noWorkItemLines + lastLine + "\n"
	code, stdout, stderr := w.tally("report", "--by", "roadmap")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
	// The three calls, one after the other, each with the four variables
	// that Tally passes on and no other.
	w.env["CLAUDE_CONFIG_DIR"] = filepath.Join(w.home, "config")
	_ = os.Remove(filepath.Join(w.home, "brigade-calls"))
	w.ok("--json", "report", "--by", "roadmap")
	names := " | CLAUDE_CONFIG_DIR CLAUDE_PID HOME PATH\n"
	if got, want := w.calls(), "work-item list --all --json"+names+"work-item list --closed --json"+names+"roadmap --json"+names; got != want {
		t.Fatalf("the calls to brigade:\n%s\nwant:\n%s", got, want)
	}
}

// By tag, line for line. The line about several tags is printed only when
// a row is in two or more blocks.
func TestReportByTag(t *testing.T) {
	w := theBoard(t)
	server := "tag \"server\": 1 work item, 5 h 7 min\n" + counts("1 work item", 1, 0, 0) +
		"  claude-fable-5-2: 2 calls, input 20, output 0, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  349: 5 h 7 min\n"
	rest := "no tag: 1 work item, 2 min\n" + counts("1 work item", 1, 0, 0) +
		"  501: 2 min\n" +
		"roadmap items: 1 work item, 1 min\n" +
		"  claude-fable-5-2: 1 calls, input 1, output 0, cache read 0, cache write 0\n" +
		"  344: 1 min\n" +
		"not on this board: 1 work item, 0 min\n" +
		"  777: 0 min\n" +
		noWorkItemLines
	want := "by tag, on the board of this session's team\n" + onBoardLine + "\n" +
		"tag \"brigade\": 2 work items, 6 h 12 min\n" + counts("2 work items", 2, 0, 0) +
		"  claude-fable-5-2: 5 calls, input 120, output 5, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  346: 1 h 5 min\n" +
		"  349: 5 h 7 min\n" +
		"tag \"cavalry\": 1 work item, 10 min\n" + counts("1 work item", 0, 1, 0) +
		"  claude-fable-5-2: 1 calls, input 10, output 0, cache read 0, cache write 0\n" +
		"  300: 10 min\n" +
		server + rest +
		"a work item with several tags is in several blocks: the tag blocks do not add up\n" +
		lastLine + "\n"
	code, stdout, stderr := w.tally("report", "--by", "tag")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	// 349 under one tag only: no line about several tags. A tag that is
	// there two times, and one that is empty when it is cleaned, count for
	// nothing.
	one := strings.Replace(open349, `["brigade","server"]`, `["server","server","\u0007"," "]`, 1)
	w.board(itemsAnswer(open346, one, open501), itemsAnswer(closed), roadmapAnswer(later, usageRI))
	want = "by tag, on the board of this session's team\n" + onBoardLine + "\n" +
		"tag \"brigade\": 1 work item, 1 h 5 min\n" + counts("1 work item", 1, 0, 0) +
		"  claude-fable-5-2: 3 calls, input 100, output 5, cache read 0, cache write 0\n" +
		"  346: 1 h 5 min\n" +
		"tag \"cavalry\": 1 work item, 10 min\n" + counts("1 work item", 0, 1, 0) +
		"  claude-fable-5-2: 1 calls, input 10, output 0, cache read 0, cache write 0\n" +
		"  300: 10 min\n" +
		server + rest + lastLine + "\n"
	if got := w.ok("report", "--by", "tag"); got != want {
		t.Fatalf("with 349 under one tag:\n%s\nwant:\n%s", got, want)
	}
	// A work item whose tags are all empty when they are cleaned has no tag.
	w.board(itemsAnswer(strings.Replace(open346, `["brigade"]`, `["\u0007","  "]`, 1)), itemsAnswer(), roadmapAnswer())
	if got := w.ok("report", "--by", "tag"); !strings.Contains(got, "no tag: 1 work item, 1 h 5 min\n"+counts("1 work item", 1, 0, 0)) || strings.Contains(got, "\ntag ") {
		t.Fatalf("with tags that are empty:\n%s", got)
	}
}

// A work item under a roadmap number that the roadmap's answer does not
// have: its block has no title, and comes after the roadmap's own blocks,
// by number.
func TestRoadmapNumberThatTheRoadmapDoesNotHave(t *testing.T) {
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(open346, `{"id":"w600","number":600,"roadmap":999}`, `{"id":"w601","number":601,"roadmap":1000}`, `{"id":"w602","number":602,"roadmap":999}`),
		itemsAnswer(), roadmapAnswer(usageRI, `{"id":"r700","number":700}`, `{"id":"r701","number":701,"title":"\u0007 "}`))
	w.sums("s-1", map[string]*state.Sum{"346": {Seconds: 60}, "600": {Seconds: 120}, "601": {Seconds: 180}, "602": {Seconds: 240}, "700": {Seconds: 300}, "701": {Seconds: 360}})
	want := "by roadmap item, on the board of this session's team\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": 1 work item, 1 min\n" + counts("1 work item", 1, 0, 0) + "  346: 1 min\n" +
		// A roadmap item with no title, and one whose title is empty when it is cleaned.
		"roadmap 700: 1 work item, 5 min\n" + counts("0 work items", 0, 0, 0) + "  700: 5 min\n" +
		"roadmap 701: 1 work item, 6 min\n" + counts("0 work items", 0, 0, 0) + "  701: 6 min\n" +
		// By number, not by text: 999 comes before 1000.
		"roadmap 999: 2 work items, 6 min\n" + counts("2 work items", 2, 0, 0) + "  600: 2 min\n  602: 4 min\n" +
		"roadmap 1000: 1 work item, 3 min\n" + counts("1 work item", 1, 0, 0) + "  601: 3 min\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
}

// endedAnswer is the roadmap's answer of a Brigade that also names the
// roadmap items that ended.
func endedAnswer(roadmap []string, ended ...string) string {
	return strings.Replace(roadmapAnswer(roadmap...), `"unplaced":[]`, `"unplaced":[],"ended":[`+strings.Join(ended, ",")+`]`, 1)
}

// under gives the stand-in for brigade its answer on a roadmap item: the
// work items under it.
func (w *world) under(number int64, answer string) *world {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.home, "board", fmt.Sprintf("show-%d.json", number)), []byte(answer), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return w
}

func carriesAnswer(items ...string) string {
	return `{"ok":true,"protocol_version":"1","result":{"verb":"show","item":{"id":"never read"},"carries":[` + strings.Join(items, ",") + `]}}`
}

// A roadmap item that ended is not in the roadmap's order. It has its block
// after the roadmap's own blocks, by number, with its title, its row and
// the work items under it, also when the listings do not name it.
func TestRoadmapItemThatEnded(t *testing.T) {
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(open346, `{"id":"w600","number":600,"roadmap":999}`,
		// A later Brigade could put one that ended in a listing: it is not counted.
		`{"id":"r999","number":999,"roadmap":344}`),
		itemsAnswer(`{"id":"w601","number":601,"tags":["brigade"]}`, `{"id":"w602","number":602}`),
		endedAnswer([]string{usageRI},
			`{"id":"r1000","number":1000,"title":"Shipped","stands":"done"}`,
			`{"id":"r999","number":999,"title":"The \"first\"\nrelease","stands":"done"}`,
			`{"id":"r1001","number":1001,"title":"Nothing under it","stands":"dropped"}`,
			// In both lists: it has one block, the roadmap's.
			`{"id":"r344","number":344,"title":"never printed"}`,
			`{"id":"r0","number":0,"title":"never printed"}`))
	w.under(999, carriesAnswer(`{"id":"w600","number":600}`))
	// The listing puts 346 under 344, and the listing holds.
	w.under(1000, carriesAnswer(`{"id":"w601","number":601,"title":"never printed"}`, `{"id":"w346","number":346}`))
	w.under(1001, `{"ok":true,"result":{"verb":"show"}}`)
	w.under(344, carriesAnswer())
	w.sums("s-1", map[string]*state.Sum{"346": {Seconds: 60}, "600": {Seconds: 120}, "601": {Seconds: 180}, "602": {Seconds: 300}, "1000": {ID: "r1000", Seconds: 240}})
	want := byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": 1 work item, 1 min\n" + counts("1 work item", 1, 0, 0) + "  346: 1 min\n" +
		"roadmap 999 \"The 'first' release\": 1 work item, 2 min\n" + counts("1 work item", 1, 0, 0) + "  600: 2 min\n" +
		"roadmap 1000 \"Shipped\": 2 work items, 7 min\n" + counts("1 work item", 0, 1, 0) + "  601: 3 min\n  1000: 4 min\n" +
		"roadmap 1001 \"Nothing under it\": nothing counted\n" + counts("0 work items", 0, 0, 0) +
		"under no roadmap item: 1 work item, 5 min\n" + counts("1 work item", 0, 1, 0) + "  602: 5 min\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	// One call more for each ended roadmap item.
	var asked []string
	for _, line := range strings.Split(strings.TrimSpace(w.calls()), "\n") {
		call, _, _ := strings.Cut(line, " | ")
		asked = append(asked, call)
	}
	if got, want := strings.Join(asked, "; "), "work-item list --all --json; work-item list --closed --json; roadmap --json; "+
		"work-item show 1000 --json; work-item show 999 --json; work-item show 1001 --json; work-item show 344 --json"; got != want {
		t.Fatalf("the calls to brigade: %s\nwant: %s", got, want)
	}
	// By tag the roadmap item of a work item is not asked for.
	_ = os.Remove(filepath.Join(w.home, "brigade-calls"))
	want = byTagLine + "\n" + onBoardLine + "\n" +
		"tag \"brigade\": 2 work items, 4 min\n" + counts("2 work items", 1, 1, 0) + "  346: 1 min\n  601: 3 min\n" +
		"no tag: 2 work items, 7 min\n" + counts("2 work items", 1, 1, 0) + "  600: 2 min\n  602: 5 min\n" +
		"roadmap items: 1 work item, 4 min\n  1000: 4 min\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "tag"); got != want {
		t.Fatalf("report --by tag printed:\n%s\nwant:\n%s", got, want)
	}
	if got := strings.Count(w.calls(), "\n"); got != 3 {
		t.Fatalf("report --by tag made %d calls to brigade, want 3", got)
	}
	// With no answer on one of them there is no board by roadmap item.
	for name, answer := range map[string]string{"ok false": `{"ok":false,"error":{"code":"config"}}`, "no JSON": "no JSON", "no ok": `{"result":{}}`} {
		w.under(1001, answer)
		if code, stdout, stderr := w.tally("report", "--by", "roadmap"); code != 0 || strings.Contains(stdout, "roadmap") || stderr != noBoardLine+"\n" {
			t.Errorf("%s: exit %d, stderr %q, stdout:\n%s", name, code, stderr, stdout)
		}
	}
	// The first call that does not come back is the last one.
	wait := brigadeWait
	defer func() { brigadeWait = wait }()
	brigadeWait = 300 * time.Millisecond
	w.under(1000, "HANG\n"+carriesAnswer())
	_ = os.Remove(filepath.Join(w.home, "brigade-calls"))
	if _, _, stderr := w.tally("report", "--by", "roadmap"); stderr != noBoardLine+"\n" || strings.Contains(w.calls(), "show 999") {
		t.Errorf("a call that does not come back: stderr %q, the calls:\n%s", stderr, w.calls())
	}
}

// byJSON is the JSON of a report in groups.
type byJSON struct {
	By     string                   `json:"by"`
	Board  *bool                    `json:"board"`
	Models map[string]reader.Counts `json:"models"`
	Groups *[]struct {
		Kind    string                   `json:"kind"`
		Key     string                   `json:"key"`
		Title   string                   `json:"title"`
		Seconds int64                    `json:"seconds"`
		Models  map[string]reader.Counts `json:"models"`
		Rows    []state.Row              `json:"rows"`
	} `json:"groups"`
	Rows []state.Row `json:"rows"`
}

func (w *world) byJSON(word string) (byJSON, string) {
	w.t.Helper()
	out := w.ok("report", "--by", word, "--json")
	var doc byJSON
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		w.t.Fatalf("report --by %s --json: %v: %s", word, err, out)
	}
	return doc, out
}

func addCounts(to map[string]reader.Counts, from map[string]reader.Counts) {
	for model, c := range from {
		part := to[model]
		part.Add(c)
		to[model] = part
	}
}

// A block's time is its rows' seconds added, and each count of its model
// lines is its rows' counts added. By roadmap item every row is in one
// block: the blocks and "no work item" add up to what `tally report`
// prints in all. The groups of the JSON are in the order of the printed
// blocks.
func TestBlocksAddUp(t *testing.T) {
	w := theBoard(t)
	for word, wantKeys := range map[string]string{
		"roadmap": "roadmap:520 roadmap:344 other:none other:not_on_board",
		"tag":     "tag:brigade tag:cavalry tag:server other:none other:roadmap_items other:not_on_board",
	} {
		doc, out := w.byJSON(word)
		if doc.By != word || doc.Board == nil || !*doc.Board || doc.Groups == nil || len(doc.Rows) != 7 {
			t.Fatalf("report --by %s --json: %s", word, out)
		}
		var keys []string
		var seconds int64
		models, in := map[string]reader.Counts{}, map[string]int{}
		for _, g := range *doc.Groups {
			keys = append(keys, g.Kind+":"+g.Key)
			var rowSeconds int64
			rowModels := map[string]reader.Counts{}
			for _, row := range g.Rows {
				rowSeconds += row.Seconds
				addCounts(rowModels, row.Models)
				in[fmt.Sprint(*row.Number, row.ID)]++
			}
			if g.Seconds != rowSeconds || fmt.Sprint(g.Models) != fmt.Sprint(rowModels) {
				t.Errorf("by %s, the block %s: %d seconds and %v, its rows add up to %d and %v", word, g.Key, g.Seconds, g.Models, rowSeconds, rowModels)
			}
			seconds += g.Seconds
			addCounts(models, g.Models)
		}
		if got := strings.Join(keys, " "); got != wantKeys {
			t.Errorf("by %s, the groups are %q, want %q", word, got, wantKeys)
		}
		if word != "roadmap" {
			continue
		}
		var allSeconds int64
		all := map[string]reader.Counts{}
		for _, row := range doc.Rows {
			allSeconds += row.Seconds
			addCounts(all, row.Models)
			if row.Number == nil {
				seconds += row.Seconds
				addCounts(models, row.Models)
			} else if in[fmt.Sprint(*row.Number, row.ID)] != 1 {
				t.Errorf("by roadmap, the row %d is in %d blocks", *row.Number, in[fmt.Sprint(*row.Number, row.ID)])
			}
		}
		if seconds != allSeconds || fmt.Sprint(models) != fmt.Sprint(all) || allSeconds != 600+60+3900+18420+120+59+300 {
			t.Errorf("by roadmap, the blocks and no work item add up to %d seconds and %v; the rows to %d and %v", seconds, models, allSeconds, all)
		}
	}
	// The roadmap item's group has its printed title, and the others none.
	doc, _ := w.byJSON("roadmap")
	if g := (*doc.Groups)[1]; g.Title != "Usage" || (*doc.Groups)[2].Title != "" {
		t.Errorf("the titles: %q and %q", g.Title, (*doc.Groups)[2].Title)
	}
}

// By id. A row with an id is of this board when a work item or a roadmap
// item has that id; a row with no id when one of them has its number.
func TestRowsAreMatchedByID(t *testing.T) {
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(open346, open349), itemsAnswer(), roadmapAnswer(usageRI))
	// Two rows of 346: one with the board's id, one with another board's.
	// The row of 349 has the id of the roadmap item 344. The row of 344 has
	// an id that the board does not have.
	w.sums("s-1", map[string]*state.Sum{"346": {ID: "w346", Seconds: 60}, "349": {ID: "r344", Seconds: 180}, "344": {ID: "other", Seconds: 240}})
	w.sums("s-2", map[string]*state.Sum{"346": {ID: "zzzz", Seconds: 120}})
	want := "by roadmap item, on the board of this session's team\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": 2 work items, 4 min\n" + counts("2 work items", 2, 0, 0) + "  346 (id w346): 1 min\n  349: 3 min\n" +
		"not on this board: 2 work items, 6 min\n  344: 4 min\n  346 (id zzzz): 2 min\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	want = "by tag, on the board of this session's team\n" + onBoardLine + "\n" +
		"tag \"brigade\": 1 work item, 1 min\n" + counts("2 work items", 2, 0, 0) + "  346 (id w346): 1 min\n" +
		// The tag of 349 has no row: the row of 349 has a roadmap item's id.
		"tag \"server\": nothing counted\n" + counts("1 work item", 1, 0, 0) +
		"roadmap items: 1 work item, 3 min\n  349: 3 min\n" +
		"not on this board: 2 work items, 6 min\n  344: 4 min\n  346 (id zzzz): 2 min\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "tag"); got != want {
		t.Fatalf("report --by tag printed:\n%s\nwant:\n%s", got, want)
	}

	// A row of 346 with no id, and a board that has 346: it is in 346's block.
	n := newWorld(t).withBrigade()
	n.board(itemsAnswer(open346), itemsAnswer(), roadmapAnswer(usageRI))
	n.sums("s-1", map[string]*state.Sum{"346": {Seconds: 60}})
	if got := n.ok("report", "--by", "roadmap"); !strings.Contains(got, "roadmap 344 \"Usage\": 1 work item, 1 min\n"+counts("1 work item", 1, 0, 0)+"  346: 1 min\n") {
		t.Fatalf("a row with no id:\n%s", got)
	}
}

// A title and a tag are a teammate's words, and a model reads the report:
// they are cleaned and cut.
func TestTitleAndTagAreCleaned(t *testing.T) {
	title := "A\nB \x1bC\u202eD \"q\"  \t" + strings.Repeat("x", 100)
	tag := strings.Repeat("t", 30) + "\a" + strings.Repeat("u", 30)
	quoted := func(text string) string {
		data, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(`{"id":"w346","number":346,"roadmap":344,"tags":[`+quoted(tag)+`]}`), itemsAnswer(),
		roadmapAnswer(`{"id":"r344","number":344,"title":`+quoted(title)+`}`))
	w.sums("s-1", map[string]*state.Sum{"346": {Seconds: 60}})
	// A space where the line feed was, the escape character and the
	// right-to-left override gone, `'` for the `"`, and cut at 80.
	wantTitle := "A B CD 'q' " + strings.Repeat("x", 69) + "..."
	if got, want := w.ok("report", "--by", "roadmap"), byRoadmapLine+"\n"+onBoardLine+"\nroadmap 344 \""+wantTitle+"\": 1 work item, 1 min\n"+counts("1 work item", 1, 0, 0)+"  346: 1 min\n"+lastLine+"\n"; got != want {
		t.Fatalf("report --by roadmap printed:\n%q\nwant:\n%q", got, want)
	}
	wantTag := strings.Repeat("t", 30) + strings.Repeat("u", 10) + "..."
	if got, want := w.ok("report", "--by", "tag"), byTagLine+"\n"+onBoardLine+"\ntag \""+wantTag+"\": 1 work item, 1 min\n"+counts("1 work item", 1, 0, 0)+"  346: 1 min\n"+lastLine+"\n"; got != want {
		t.Fatalf("report --by tag printed:\n%q\nwant:\n%q", got, want)
	}
	doc, _ := w.byJSON("roadmap")
	if g := (*doc.Groups)[0]; g.Title != wantTitle || g.Key != "344" {
		t.Fatalf("the group of the JSON: %+v", g)
	}
	if doc, _ = w.byJSON("tag"); (*doc.Groups)[0].Key != wantTag {
		t.Fatalf("the tag of the JSON: %q", (*doc.Groups)[0].Key)
	}
	// ` brigade` and `brigade` are one block, and a title prints without
	// the white space at its two ends.
	w.board(itemsAnswer(`{"id":"w346","number":346,"roadmap":344,"tags":[" brigade"]}`, `{"id":"w349","number":349,"roadmap":344,"tags":["brigade\t"]}`), itemsAnswer(),
		roadmapAnswer(`{"id":"r344","number":344,"title":"  Usage\n"}`))
	w.sums("s-1", map[string]*state.Sum{"346": {Seconds: 60}, "349": {Seconds: 120}})
	if got, want := w.ok("report", "--by", "tag"), byTagLine+"\n"+onBoardLine+"\ntag \"brigade\": 2 work items, 3 min\n"+counts("2 work items", 2, 0, 0)+"  346: 1 min\n  349: 2 min\n"+lastLine+"\n"; got != want {
		t.Fatalf("report --by tag printed:\n%q\nwant:\n%q", got, want)
	}
	if got := w.ok("report", "--by", "roadmap"); !strings.HasPrefix(got, byRoadmapLine+"\n"+onBoardLine+"\nroadmap 344 \"Usage\": 2 work items, 3 min\n") {
		t.Fatalf("report --by roadmap printed:\n%q", got)
	}
	for text, want := range map[string]string{
		"":                       "",
		"  \t\n ":                "",
		" a  b\u00a0\u2028c ":    "a b c",
		"a\u200bb\u00adc\ufeffd": "abcd",      // format characters: a zero-width space, a soft hyphen, a byte order mark
		"\u202egnp.exe":          "gnp.exe",   // a right-to-left override
		"a\x00b\x7fc\x1bd":       "abcd",      // control characters
		"a\vb\fc\u0085d\te":      "a b c d e", // the control characters that are white space
		strings.Repeat("é", 80):  strings.Repeat("é", 80),
		strings.Repeat("é", 81):  strings.Repeat("é", 80) + "...",
		`say "hi"`:               `say 'hi'`,
		"line one\r\nline two":   "line one line two",
		"\n  Usage \t":           "Usage", // the white space at the two ends goes
		"a \u200b b":             "a b",   // a format character between two spaces leaves one space
	} {
		if got := clean(text, maxTitle); got != want {
			t.Errorf("clean(%q) is %q, want %q", text, got, want)
		}
	}
}

// With no board the command prints the rows of `tally report` and the
// last line, byte for byte, and one line on stderr, and exits 0. It prints
// nothing of Claude Code's own total.
func TestNoBoard(t *testing.T) {
	good := [3]string{itemsAnswer(open346), itemsAnswer(closed), roadmapAnswer(usageRI)}
	notOK := `{"ok":false,"protocol_version":"1","error":{"code":"config","message":"this project has no team"}}`
	long := `{"ok":true,"result":{"items":[` + strings.Repeat(" ", maxAnswerBytes) + `]}}`
	wait := brigadeWait
	defer func() { brigadeWait = wait }()
	cases := map[string]*[3]string{
		"no brigade on PATH":                    nil,
		"brigade exits 1 with no output":        {"", "", ""},
		"the first call exits 1":                {"", good[1], good[2]},
		"the second call answers ok false":      {good[0], notOK, good[2]},
		"the third call answers ok false":       {good[0], good[1], notOK},
		"an answer is no JSON":                  {good[0], good[1], "this is no JSON"},
		"an answer is JSON and then more":       {good[0] + "{}", good[1], good[2]},
		"an answer has no result.items":         {`{"ok":true,"result":{}}`, good[1], good[2]},
		"an answer's items are null":            {good[0], `{"ok":true,"result":{"items":null}}`, good[2]},
		"an answer's items are no list":         {`{"ok":true,"result":{"items":{}}}`, good[1], good[2]},
		"an answer has no ok":                   {`{"result":{"items":[]}}`, good[1], good[2]},
		"an answer has its list and ok false":   {`{"ok":false,"result":{"items":[]}}`, good[1], good[2]},
		"the roadmap has its list and ok false": {good[0], good[1], `{"ok":false,"result":{"roadmap":[]}}`},
		"the roadmap's list is null":            {good[0], good[1], `{"ok":true,"result":{"roadmap":null}}`},
		"the roadmap's answer has no roadmap":   {good[0], good[1], itemsAnswer()},
		"a work item's number is a text":        {itemsAnswer(`{"id":"w1","number":"346"}`), good[1], good[2]},
		"an answer is cut at the cap":           {long, good[1], good[2]},
		"one call does not come back":           {good[0], "HANG", good[2]},
		// It prints a whole answer first: a call that is ended gives no board.
		"one call prints its answer and does not come back": {good[0], good[1], "HANG\n" + good[2]},
		"the first call prints and does not come back":      {"HANG\n" + good[0], good[1], good[2]},
	}
	names := []string{}
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		board := cases[name]
		w := newWorld(t)
		w.sums("s-1", map[string]*state.Sum{"346": {ID: "w346", Seconds: 3900, Models: map[string]reader.Counts{fable: {Calls: 3}}}, state.NoWorkItem: {Seconds: 30}})
		if board != nil {
			w.withBrigade().board(board[0], board[1], board[2])
		}
		if strings.Contains(name, "does not come back") {
			brigadeWait = 100 * time.Millisecond
		}
		// What `tally report` prints of its rows: a report in groups has
		// nothing of Claude Code's own total, with a board or with none.
		plain := strings.Replace(w.ok("report"), noTotal(1), "", 1)
		plainJSON, _, _ := strings.Cut(strings.TrimPrefix(w.ok("report", "--json"), "{"), `,"claude_code":`)
		// By roadmap item and by tag, each as text and as JSON.
		start := time.Now()
		for _, word := range []string{"roadmap", "tag"} {
			for _, asJSON := range []bool{false, true} {
				if !asJSON {
					code, stdout, stderr := w.tally("report", "--by", word)
					if code != 0 || stdout != plain || stderr != noBoardLine+"\n" {
						t.Errorf("%s, by %s: exit %d, stderr %q, stdout:\n%s", name, word, code, stderr, stdout)
					}
					continue
				}
				code, stdout, stderr := w.tally("report", "--by", word, "--json")
				if want := `{"by":"` + word + `","board":false,"groups":null,` + plainJSON + "}\n"; code != 0 || stdout != want || stderr != noBoardLine+"\n" {
					t.Errorf("%s, by %s --json: exit %d, stderr %q, stdout %s, want %s", name, word, code, stderr, stdout, want)
				}
			}
		}
		brigadeWait = wait
		// The stand-in sleeps thirty seconds: the wait ended the call.
		if took := time.Since(start); strings.Contains(name, "does not come back") && took > 10*time.Second {
			t.Errorf("%s: the four commands took %v", name, took)
		}
	}
}

// gone says that a process is no longer there, and waits two seconds for
// that.
func gone(pid int) bool {
	for i := 0; i < 100; i++ {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// A call that does not come back is ended, and no process of it is left:
// not brigade, and not a process that brigade started.
func TestCallThatDoesNotComeBackLeavesNoProcess(t *testing.T) {
	wait := brigadeWait
	defer func() { brigadeWait = wait }()
	// The stand-in needs time to start its child, most of all under the race
	// detector on a busy machine: when it was ended before that, the test
	// runs again with a longer wait.
	for _, brigadeWait = range []time.Duration{2 * time.Second, 6 * time.Second, 18 * time.Second} {
		w := newWorld(t).withBrigade().board("HANG", "", "")
		start := time.Now()
		code, stdout, stderr := w.tally("report", "--by", "tag")
		if code != 0 || stdout != lastLine+"\n" || stderr != noBoardLine+"\n" {
			t.Fatalf("exit %d, stderr %q, stdout %q", code, stderr, stdout)
		}
		if took := time.Since(start); took > brigadeWait+10*time.Second {
			t.Fatalf("the command took %v with a wait of %v", took, brigadeWait)
		}
		data, _ := os.ReadFile(filepath.Join(w.home, "brigade-pid"))
		pids := strings.Fields(string(data))
		if len(pids) < 2 {
			continue
		}
		for _, text := range pids {
			pid, _ := strconv.Atoi(text)
			if pid <= 1 {
				t.Fatalf("the stand-in's process ids: %q", data)
			}
			if !gone(pid) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the process %d of the call that did not come back is still there", pid)
			}
		}
		return
	}
	t.Fatal("the stand-in never started its child")
}

// By model: brigade is not called; one model line for each model, with the
// counts of all rows added; no time.
func TestReportByModel(t *testing.T) {
	w := theBoard(t)
	w.sums("s-2", map[string]*state.Sum{"346": {ID: "zzzz", Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, CacheRead: 4000}, "": {Calls: 2, FastCalls: 1}}}})
	want := "by model\n" +
		"  claude-fable-5-2: 8 calls, input 131, output 5, cache read 4,000, cache write 0\n" +
		"  claude-haiku-5-5: 2 calls, input 0, output 14, cache read 0, cache write 0\n" +
		"  model not given: 2 calls, fast calls 1, input 0, output 0, cache read 0, cache write 0\n" +
		lastLine + "\n"
	code, stdout, stderr := w.tally("report", "--by", "model")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
	doc, out := w.byJSON("model")
	if !strings.HasPrefix(out, `{"by":"model","models":{"":{"calls":2,`) || strings.Contains(out, `"board"`) || strings.Contains(out, `"groups"`) {
		t.Fatalf("report --by model --json printed %s", out)
	}
	if doc.Models[fable].Calls != 8 || doc.Models[haiku].Output != 14 || len(doc.Models) != 3 || len(doc.Rows) != 8 {
		t.Fatalf("report --by model --json: %+v", doc)
	}
	if calls := w.calls(); calls != "" {
		t.Fatalf("brigade was called: %s", calls)
	}
	// With nothing counted.
	empty := newWorld(t)
	if got := empty.ok("report", "--by", "model"); got != "by model\n"+lastLine+"\n" {
		t.Fatalf("with nothing counted: %q", got)
	}
	if got := empty.ok("report", "--by", "model", "--json"); got != `{"by":"model","models":{},"rows":[]}`+"\n" {
		t.Fatalf("with nothing counted, --json: %q", got)
	}
}

// The JSON of the reports by roadmap item and by tag, whole.
func TestReportByAsJSON(t *testing.T) {
	w := newWorld(t).withBrigade()
	// A tag that is named `none` is told from the block `no tag` by its kind.
	w.board(itemsAnswer(strings.Replace(open346, `["brigade"]`, `["none"]`, 1), open501), itemsAnswer(), roadmapAnswer(usageRI))
	w.sums("s-1", map[string]*state.Sum{
		"346":            {ID: "w346", Seconds: 60, Models: map[string]reader.Counts{fable: {Calls: 1, Output: 9}}},
		"501":            {Seconds: 5},
		state.NoWorkItem: {Seconds: 30},
	})
	counts := `{"` + fable + `":{"calls":1,"input":0,"output":9,"cache_read":0,"cache_write_5m":0,"cache_write_1h":0,"cache_write_unsplit":0,"fast_calls":0}}`
	row346 := `{"number":346,"id":"w346","seconds":60,"models":` + counts + `}`
	row501 := `{"number":501,"id":"","seconds":5,"models":{}}`
	rows := `"rows":[` + row346 + `,` + row501 + `,{"number":null,"id":"","seconds":30,"models":{}}]`
	// Each of the four groups has one open work item of the board.
	one := `"on_board":{"work_items":1,"open":1,"closed":0,"created_last_30_days":0},`
	want := `{"by":"roadmap","board":true,"groups":[` +
		`{"kind":"roadmap","key":"344","title":"Usage",` + one + `"seconds":60,"models":` + counts + `,"rows":[` + row346 + `]},` +
		`{"kind":"other","key":"none","title":"",` + one + `"seconds":5,"models":{},"rows":[` + row501 + `]}],` + rows + "}\n"
	if got := w.ok("report", "--by", "roadmap", "--json"); got != want {
		t.Fatalf("report --by roadmap --json printed:\n%s\nwant:\n%s", got, want)
	}
	want = `{"by":"tag","board":true,"groups":[` +
		`{"kind":"tag","key":"none","title":"",` + one + `"seconds":60,"models":` + counts + `,"rows":[` + row346 + `]},` +
		`{"kind":"other","key":"none","title":"",` + one + `"seconds":5,"models":{},"rows":[` + row501 + `]}],` + rows + "}\n"
	if got := w.ok("report", "--by", "tag", "--json"); got != want {
		t.Fatalf("report --by tag --json printed:\n%s\nwant:\n%s", got, want)
	}
	// A board with nothing counted on it: each block has the board's counts
	// and nothing of this machine.
	empty := newWorld(t).withBrigade().board(itemsAnswer(open346), itemsAnswer(), roadmapAnswer(usageRI))
	if got := empty.ok("report", "--by", "tag", "--json"); got != `{"by":"tag","board":true,"groups":[{"kind":"tag","key":"brigade","title":"",`+one+`"seconds":0,"models":{},"rows":[]}],"rows":[]}`+"\n" {
		t.Fatalf("with nothing counted: %s", got)
	}
	if got, want := empty.ok("report", "--by", "roadmap"), byRoadmapLine+"\n"+onBoardLine+"\nroadmap 344 \"Usage\": nothing counted\n  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n"+lastLine+"\n"; got != want {
		t.Fatalf("with nothing counted: %q, want %q", got, want)
	}
}

// A block's seconds stop at the largest number, as a row's do: they never
// wrap to a negative one.
func TestBlockSecondsDoNotWrap(t *testing.T) {
	w := newWorld(t).withBrigade().board(itemsAnswer(open346, open349), itemsAnswer(), roadmapAnswer(usageRI))
	w.sums("s-1", map[string]*state.Sum{"346": {Seconds: 1<<63 - 6}, "349": {Seconds: 60}})
	doc, out := w.byJSON("roadmap")
	if g := (*doc.Groups)[0]; g.Seconds != 1<<63-1 {
		t.Fatalf("the block has %d seconds: %s", g.Seconds, out)
	}
}
