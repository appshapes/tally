package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// Step 13. The board's counts in `tally report --by roadmap` and `--by
// tag`: how many work items a roadmap item and a tag have, for all
// members.

const day = 24 * time.Hour

// createdAt gives a work item of an answer its created_at.
func createdAt(item string, at time.Time) string {
	return strings.TrimSuffix(item, "}") + `,"created_at":"` + at.Format(time.RFC3339) + `"}`
}

const (
	open601 = `{"id":"w601","number":601,"title":"never printed","closed":false,"roadmap":600}`
	emptyRI = `{"place":3,"id":"r600","number":600,"title":"Empty","total":1,"finished":0,"open":[601]}`
)

// countsBoard is the board of step 12 and one roadmap item more: 600
// "Empty", third in the roadmap. The open work item 601 is under it and
// has no row. 346 was created ten days before the clock. 349, 501 and 300
// were created forty days before it, and 601 on the clock's day. The rows
// are those of step 12.
func countsBoard(t *testing.T) *world {
	w := newWorld(t).withBrigade()
	w.board(
		itemsAnswer(createdAt(open346, t0.Add(-10*day)), createdAt(open349, t0.Add(-40*day)), createdAt(open501, t0.Add(-40*day)), createdAt(open601, t0.Add(-time.Hour))),
		itemsAnswer(createdAt(closed, t0.Add(-40*day))),
		roadmapAnswer(later, usageRI, emptyRI))
	return theSums(w)
}

// By roadmap item, line for line: the second line, and the board's counts
// right after the header of each block that has them.
func TestBoardCountsByRoadmapItem(t *testing.T) {
	w := countsBoard(t)
	want := "by roadmap item, on the board of this session's team\n" +
		"time and tokens are this machine's; the lines \"on the board\" count the board's work items, for all members\n" +
		"roadmap 520 \"Later\": 1 work item, 10 min\n" +
		"  on the board: 1 work item, 0 open, 1 closed, 0 created in the last 30 days\n" +
		"  claude-fable-5-2: 1 calls, input 10, output 0, cache read 0, cache write 0\n" +
		"  300: 10 min\n" +
		"roadmap 344 \"Usage\": 3 work items, 6 h 13 min\n" +
		"  on the board: 2 work items, 2 open, 0 closed, 1 created in the last 30 days\n" +
		"  claude-fable-5-2: 6 calls, input 121, output 5, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  344: 1 min\n" +
		"  346: 1 h 5 min\n" +
		"  349: 5 h 7 min\n" +
		// A roadmap item with no row: its counts, and nothing under them.
		"roadmap 600 \"Empty\": nothing counted\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 1 created in the last 30 days\n" +
		"under no roadmap item: 1 work item, 2 min\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"  501: 2 min\n" +
		// No line of counts.
		"not on this board: 1 work item, 0 min\n" +
		"  777: 0 min\n" +
		noWorkItemLines + lastLine + "\n"
	code, stdout, stderr := w.tally("report", "--by", "roadmap")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
	// The counts need no call more than the three of step 12.
	if got := strings.Count(w.calls(), "\n"); got != 3 {
		t.Fatalf("%d calls to brigade:\n%s", got, w.calls())
	}
}

// By tag, line for line. A tag's name stands in double quotes.
func TestBoardCountsByTag(t *testing.T) {
	w := countsBoard(t)
	want := "by tag, on the board of this session's team\n" +
		"time and tokens are this machine's; the lines \"on the board\" count the board's work items, for all members\n" +
		"tag \"brigade\": 2 work items, 6 h 12 min\n" +
		"  on the board: 2 work items, 2 open, 0 closed, 1 created in the last 30 days\n" +
		"  claude-fable-5-2: 5 calls, input 120, output 5, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  346: 1 h 5 min\n" +
		"  349: 5 h 7 min\n" +
		"tag \"cavalry\": 1 work item, 10 min\n" +
		"  on the board: 1 work item, 0 open, 1 closed, 0 created in the last 30 days\n" +
		"  claude-fable-5-2: 1 calls, input 10, output 0, cache read 0, cache write 0\n" +
		"  300: 10 min\n" +
		"tag \"server\": 1 work item, 5 h 7 min\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"  claude-fable-5-2: 2 calls, input 20, output 0, cache read 0, cache write 0\n" +
		"  claude-haiku-5-5: 1 calls, input 0, output 7, cache read 0, cache write 0\n" +
		"  349: 5 h 7 min\n" +
		// 501 and 601 have no tag.
		"no tag: 1 work item, 2 min\n" +
		"  on the board: 2 work items, 2 open, 0 closed, 1 created in the last 30 days\n" +
		"  501: 2 min\n" +
		// No line of counts: the answers give no tags for a roadmap item.
		"roadmap items: 1 work item, 1 min\n" +
		"  claude-fable-5-2: 1 calls, input 1, output 0, cache read 0, cache write 0\n" +
		"  344: 1 min\n" +
		"not on this board: 1 work item, 0 min\n" +
		"  777: 0 min\n" +
		noWorkItemLines +
		"a work item with several tags is in several blocks: the tag blocks do not add up\n" +
		lastLine + "\n"
	code, stdout, stderr := w.tally("report", "--by", "tag")
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
}

// A tag that only a work item with no row has: its block says that
// nothing is counted, and has the board's counts. So have `no tag` and
// `under no roadmap item`, when the board has such a work item and no row
// is in the block. A tag's name stands in double quotes with a row and
// with none: a tag that is named like the end of a header cannot be read
// as a count.
func TestBlockWithNoRow(t *testing.T) {
	const likeAHeader = "x: 99 work items, 9 h 0 min"
	w := newWorld(t).withBrigade()
	w.board(
		itemsAnswer(open346, `{"id":"w602","number":602,"tags":["docs"]}`, `{"id":"w603","number":603,"tags":["`+likeAHeader+`"]}`, `{"id":"w604","number":604}`),
		itemsAnswer(`{"id":"w605","number":605,"tags":["docs"]}`), roadmapAnswer(usageRI))
	w.sums("s-1", map[string]*state.Sum{"346": {ID: "w346", Seconds: 60}})
	want := byTagLine + "\n" + onBoardLine + "\n" +
		"tag \"brigade\": 1 work item, 1 min\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"  346: 1 min\n" +
		"tag \"docs\": nothing counted\n" +
		"  on the board: 2 work items, 1 open, 1 closed, 0 created in the last 30 days\n" +
		"tag \"" + likeAHeader + "\": nothing counted\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"no tag: nothing counted\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "tag"); got != want {
		t.Fatalf("report --by tag printed:\n%s\nwant:\n%s", got, want)
	}
	want = byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": 1 work item, 1 min\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"  346: 1 min\n" +
		"under no roadmap item: nothing counted\n" +
		"  on the board: 4 work items, 3 open, 1 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	// With a row, the tag that is named like the end of a header: in quotes.
	w.sums("s-1", map[string]*state.Sum{"603": {Seconds: 120}})
	if got, want := w.ok("report", "--by", "tag"), "tag \""+likeAHeader+"\": 1 work item, 2 min\n  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n  603: 2 min\n"; !strings.Contains(got, want) {
		t.Fatalf("report --by tag printed:\n%s\nwant in it:\n%s", got, want)
	}
	// A work item that names a roadmap number that the roadmap does not
	// have, with no row: its block is there, after the roadmap's own.
	w.board(itemsAnswer(`{"id":"w606","number":606,"roadmap":999}`), itemsAnswer(), roadmapAnswer(usageRI))
	w.sums("s-1", map[string]*state.Sum{})
	want = byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": nothing counted\n" +
		"  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		"roadmap 999: nothing counted\n" +
		"  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
}

// A work item created exactly 30 times 24 hours before the clock counts as
// created in the last 30 days. One second earlier it does not. A
// created_at that is no time, or is not there, never loses the board: the
// work item counts in all and as open or closed, and not as created.
func TestCreatedInTheLast30Days(t *testing.T) {
	item := func(number int, createdAt string) string {
		return fmt.Sprintf(`{"id":"w%d","number":%d,"tags":["t"]%s}`, number, number, createdAt)
	}
	at := func(when time.Time, layout string) string {
		return `,"created_at":"` + when.Format(layout) + `"`
	}
	for name, c := range map[string]struct {
		createdAt string
		created   int
	}{
		"exactly 30 times 24 hours before the clock": {at(t0.Add(-30*day), time.RFC3339), 1},
		"one second earlier":                         {at(t0.Add(-30*day-time.Second), time.RFC3339), 0},
		"one second later":                           {at(t0.Add(-30*day+time.Second), time.RFC3339), 1},
		"at the clock's time":                        {at(t0, time.RFC3339), 1},
		"with parts of a second":                     {at(t0.Add(-day), time.RFC3339Nano), 1},
		"the same moment in another zone":            {at(t0.Add(-30*day).In(time.FixedZone("", 9*3600)), time.RFC3339), 1},
		"one second earlier, in another zone":        {at(t0.Add(-30*day-time.Second).In(time.FixedZone("", -7*3600)), time.RFC3339), 0},
		"after the clock: another machine's clock":   {at(t0.Add(time.Hour), time.RFC3339), 1},
		"not there":                              {"", 0},
		"null":                                   {`,"created_at":null`, 0},
		"an empty text":                          {`,"created_at":""`, 0},
		"a text that is no time":                 {`,"created_at":"yesterday"`, 0},
		"a date with no time":                    {`,"created_at":"2026-11-27"`, 0},
		"a number":                               {`,"created_at":1795780800`, 0},
		"a list":                                 {`,"created_at":["2026-11-27T12:00:00Z"]`, 0},
		"an object":                              {`,"created_at":{"at":"2026-11-27T12:00:00Z"}`, 0},
		"a time that no calendar has":            {`,"created_at":"2026-13-45T12:00:00Z"`, 0},
		"a time with no zone":                    {`,"created_at":"2026-11-27T12:00:00"`, 0},
		"a time and more text":                   {`,"created_at":"2026-11-27T12:00:00Z and more"`, 0},
		"a time of another form than RFC 3339's": {at(t0, time.RFC1123), 0},
		"the first second of the calendar":       {`,"created_at":"0001-01-01T00:00:00Z"`, 0},
		"the last second of the year 9999":       {`,"created_at":"9999-12-31T23:59:59Z"`, 1},
	} {
		w := newWorld(t).withBrigade()
		// An open and a closed work item with the same created_at.
		w.board(itemsAnswer(item(1, c.createdAt)), itemsAnswer(item(2, c.createdAt)), roadmapAnswer())
		want := byTagLine + "\n" + onBoardLine + "\n" +
			"tag \"t\": nothing counted\n" +
			fmt.Sprintf("  on the board: 2 work items, 1 open, 1 closed, %d created in the last 30 days\n", 2*c.created) +
			lastLine + "\n"
		code, stdout, stderr := w.tally("report", "--by", "tag")
		if code != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: exit %d, stderr %q, stdout:\n%s\nwant:\n%s", name, code, stderr, stdout, want)
		}
	}
	// The clock is the command's: a day later, the work item of exactly 30
	// days is no longer one of the last 30 days.
	w := newWorld(t).withBrigade()
	w.board(itemsAnswer(item(1, at(t0.Add(-30*day), time.RFC3339))), itemsAnswer(), roadmapAnswer())
	w.now = t0.Add(day)
	if got := w.ok("report", "--by", "tag"); !strings.Contains(got, "1 work item, 1 open, 0 closed, 0 created in the last 30 days\n") {
		t.Fatalf("a day later:\n%s", got)
	}
}

// A roadmap item is never counted as a work item: a roadmap with 18 items
// and no work item under any of them gives 18 blocks with no work item.
func TestRoadmapItemIsNeverCounted(t *testing.T) {
	var items []string
	want := byRoadmapLine + "\n" + onBoardLine + "\n"
	for n := 701; n <= 718; n++ {
		items = append(items, fmt.Sprintf(`{"id":"r%d","number":%d,"title":"Goal %d","total":0,"finished":0,"open":[]}`, n, n, n))
		want += fmt.Sprintf("roadmap %d \"Goal %d\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n", n, n)
	}
	w := newWorld(t).withBrigade().board(itemsAnswer(), itemsAnswer(), roadmapAnswer(items...))
	if got := w.ok("report", "--by", "roadmap"); got != want+lastLine+"\n" {
		t.Fatalf("report --by roadmap printed:\n%s\nwant:\n%s", got, want+lastLine+"\n")
	}
	// By tag such a board has no block: a roadmap item has no tag.
	if got := w.ok("report", "--by", "tag"); got != byTagLine+"\n"+onBoardLine+"\n"+lastLine+"\n" {
		t.Fatalf("report --by tag printed:\n%s", got)
	}
	// A roadmap item that is two times in the roadmap's answer has one block.
	twice := newWorld(t).withBrigade().board(itemsAnswer(open346), itemsAnswer(), roadmapAnswer(usageRI, later, usageRI))
	want = byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": nothing counted\n  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		"roadmap 520 \"Later\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := twice.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("with a roadmap item two times, report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	// The JSON of a roadmap item with no work item under it: four counts of 0.
	if got, want := twice.ok("report", "--by", "roadmap", "--json"), `{"kind":"roadmap","key":"520","title":"Later","on_board":{"work_items":0,"open":0,"closed":0,"created_last_30_days":0},"seconds":0,"models":{},"rows":[]}],"rows":[]}`+"\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("report --by roadmap --json printed:\n%s\nwant at its end:\n%s", got, want)
	}
	// A roadmap item with no id and no number has no block, and it takes no
	// work item out of the counts: not one with no id, and not one with no
	// number.
	odd := newWorld(t).withBrigade().board(itemsAnswer(`{"number":801}`, `{"id":"w802"}`), itemsAnswer(), roadmapAnswer(`{"title":"No number"}`, usageRI))
	want = byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 344 \"Usage\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		"under no roadmap item: nothing counted\n  on the board: 2 work items, 2 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := odd.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("with a roadmap item that has no id and no number, report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	// A board with no work item and no roadmap item: no block.
	nothing := newWorld(t).withBrigade().board(itemsAnswer(), itemsAnswer(), roadmapAnswer())
	if got := nothing.ok("report", "--by", "tag", "--json"); got != `{"by":"tag","board":true,"groups":[],"rows":[]}`+"\n" {
		t.Fatalf("with an empty board: %s", got)
	}
	if got := nothing.ok("report", "--by", "roadmap"); got != byRoadmapLine+"\n"+onBoardLine+"\n"+lastLine+"\n" {
		t.Fatalf("with an empty board: %q", got)
	}
	// Brigade puts no roadmap item in a listing. If a listing had one, by
	// its id or by its number, it is still not counted: not under a roadmap
	// item, not under none, and not for a tag.
	w.board(itemsAnswer(`{"id":"r701","number":9001,"tags":["goal"]}`, `{"id":"another","number":702,"roadmap":701,"tags":["goal"]}`, open346),
		itemsAnswer(`{"id":"r703","number":703}`), roadmapAnswer(items[:3]...))
	want = byRoadmapLine + "\n" + onBoardLine + "\n" +
		"roadmap 701 \"Goal 701\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		"roadmap 702 \"Goal 702\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		"roadmap 703 \"Goal 703\": nothing counted\n  on the board: 0 work items, 0 open, 0 closed, 0 created in the last 30 days\n" +
		"roadmap 344: nothing counted\n  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "roadmap"); got != want {
		t.Fatalf("with roadmap items in the listings, report --by roadmap printed:\n%s\nwant:\n%s", got, want)
	}
	want = byTagLine + "\n" + onBoardLine + "\n" +
		"tag \"brigade\": nothing counted\n  on the board: 1 work item, 1 open, 0 closed, 0 created in the last 30 days\n" +
		lastLine + "\n"
	if got := w.ok("report", "--by", "tag"); got != want {
		t.Fatalf("with roadmap items in the listings, report --by tag printed:\n%s\nwant:\n%s", got, want)
	}
}

// The JSON: `on_board` in the groups that have counts and in no other. A
// group with no row has no seconds, no models and no rows.
func TestBoardCountsAsJSON(t *testing.T) {
	w := countsBoard(t)
	w.sums("s-1", map[string]*state.Sum{
		"344": {Seconds: 60},
		"346": {ID: "w346", Seconds: 3900, Models: map[string]reader.Counts{fable: {Calls: 3}}},
		"777": {Seconds: 59},
	})
	onBoard := func(workItems, open, closed, created int) string {
		return fmt.Sprintf(`"on_board":{"work_items":%d,"open":%d,"closed":%d,"created_last_30_days":%d},`, workItems, open, closed, created)
	}
	models := `{"` + fable + `":{"calls":3,"input":0,"output":0,"cache_read":0,"cache_write_5m":0,"cache_write_1h":0,"cache_write_unsplit":0,"fast_calls":0}}`
	row344 := `{"number":344,"id":"","seconds":60,"models":{}}`
	row346 := `{"number":346,"id":"w346","seconds":3900,"models":` + models + `}`
	row777 := `{"number":777,"id":"","seconds":59,"models":{}}`
	rows := `"rows":[` + row344 + `,` + row346 + `,` + row777 + `]`
	noRow := `"seconds":0,"models":{},"rows":[]}`
	want := `{"by":"roadmap","board":true,"groups":[` +
		`{"kind":"roadmap","key":"520","title":"Later",` + onBoard(1, 0, 1, 0) + noRow + `,` +
		`{"kind":"roadmap","key":"344","title":"Usage",` + onBoard(2, 2, 0, 1) + `"seconds":3960,"models":` + models + `,"rows":[` + row344 + `,` + row346 + `]},` +
		`{"kind":"roadmap","key":"600","title":"Empty",` + onBoard(1, 1, 0, 1) + noRow + `,` +
		`{"kind":"other","key":"none","title":"",` + onBoard(1, 1, 0, 0) + noRow + `,` +
		`{"kind":"other","key":"not_on_board","title":"","seconds":59,"models":{},"rows":[` + row777 + `]}],` + rows + "}\n"
	if got := w.ok("report", "--by", "roadmap", "--json"); got != want {
		t.Fatalf("report --by roadmap --json printed:\n%s\nwant:\n%s", got, want)
	}
	want = `{"by":"tag","board":true,"groups":[` +
		`{"kind":"tag","key":"brigade","title":"",` + onBoard(2, 2, 0, 1) + `"seconds":3900,"models":` + models + `,"rows":[` + row346 + `]},` +
		`{"kind":"tag","key":"cavalry","title":"",` + onBoard(1, 0, 1, 0) + noRow + `,` +
		`{"kind":"tag","key":"server","title":"",` + onBoard(1, 1, 0, 0) + noRow + `,` +
		`{"kind":"other","key":"none","title":"",` + onBoard(2, 2, 0, 1) + noRow + `,` +
		`{"kind":"other","key":"roadmap_items","title":"","seconds":60,"models":{},"rows":[` + row344 + `]},` +
		`{"kind":"other","key":"not_on_board","title":"","seconds":59,"models":{},"rows":[` + row777 + `]}],` + rows + "}\n"
	if got := w.ok("report", "--by", "tag", "--json"); got != want {
		t.Fatalf("report --by tag --json printed:\n%s\nwant:\n%s", got, want)
	}
}

// `tally report` and `tally report --by model` have no line of the board:
// they print what they printed before the board's counts, and `--by model`
// asks Brigade nothing.
func TestReportsWithNoBoardCounts(t *testing.T) {
	w := countsBoard(t)
	for _, args := range [][]string{{"report"}, {"report", "--json"}, {"report", "--by", "model"}, {"report", "--by", "model", "--json"}, {"report", "346"}} {
		got := w.ok(args...)
		if strings.Contains(got, "on the board") || strings.Contains(got, "on_board") || strings.Contains(got, "this machine's") {
			t.Errorf("tally %v printed a line of the board:\n%s", args, got)
		}
	}
	if calls := w.calls(); calls != "" {
		t.Fatalf("brigade was called: %s", calls)
	}
}
