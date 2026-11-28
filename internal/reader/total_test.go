package reader

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Step 9a. Claude Code's own total: the record of the type cost-state that
// Claude Code appends to a session's transcript at its end.

// modelUsed is one model's entry of a record's modelUsage, with the
// members that a record of Claude Code 2.1.332 has (experiment E4). The
// cache write is in cacheCreationInputTokens and again in an ephemeral
// member.
func modelUsed(input, output, cacheRead, cacheWrite int64) string {
	return fmt.Sprintf(`{"inputTokens":%d,"outputTokens":%d,"cacheReadInputTokens":%d,"cacheCreationInputTokens":%d,`+
		`"cacheCreationEphemeral5mInputTokens":0,"cacheCreationEphemeral1hInputTokens":%d,"thinkingTokens":3,"webSearchRequests":0,"costUSD":0.25}`,
		input, output, cacheRead, cacheWrite, cacheWrite)
}

// costState is a record of Claude Code's own total, as a line. It has no
// timestamp, as the real one.
func costState(session, modelUsage string) string {
	return `{"type":"cost-state","sessionId":"` + session + `","startTime":1795780800000,"modelUsage":` + modelUsage +
		`,"totalCostUSD":0.5,"hasUnknownModelCost":false,"totalAPIDuration":1200,"totalAPIDurationWithoutRetries":1100,` +
		`"totalToolDuration":10,"totalDuration":5000,"totalLinesAdded":4,"totalLinesRemoved":2}` + "\n"
}

func readSession(t *testing.T, path string, saved map[string]FileState, session string) Result {
	t.Helper()
	res, err := ReadSession(path, saved, time.Time{}, session)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A reading for a session gives the record's four counts of each model,
// and nothing else of it. cacheCreationInputTokens alone is the cache
// write. The record counts as no call.
func TestTotalIsTheRecordsFourCountsOfEachModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, call("msg_1", fable)+
		costState("s-1", `{"`+fable+`":`+modelUsed(24, 1082, 483229, 14469)+`,"`+haiku+`":`+modelUsed(1170, 14, 0, 0)+`}`))
	res := readSession(t, path, nil, "s-1")
	want := map[string]Total{fable: {Input: 24, Output: 1082, CacheRead: 483229, CacheWrite: 14469}, haiku: {Input: 1170, Output: 14}}
	if !reflect.DeepEqual(res.Total, want) || res.CallAfterTotal {
		t.Fatalf("the total: %+v, a call after it %v; want %+v", res.Total, res.CallAfterTotal, want)
	}
	wantModels(t, res, map[string]Counts{fable: one(1)})
	if res.Files[path].Offset != size(t, path) {
		t.Fatalf("the offset is %d, the file's size %d", res.Files[path].Offset, size(t, path))
	}
	// The cache write is cacheCreationInputTokens, whatever its two parts are.
	parts := strings.Replace(modelUsed(1, 2, 3, 14469), `"cacheCreationEphemeral5mInputTokens":0,"cacheCreationEphemeral1hInputTokens":14469`,
		`"cacheCreationEphemeral5mInputTokens":469,"cacheCreationEphemeral1hInputTokens":14000`, 1)
	write(t, path, costState("s-1", `{"`+fable+`":`+parts+`}`))
	if res := readSession(t, path, nil, "s-1"); !strings.Contains(parts, `"cacheCreationEphemeral1hInputTokens":14000`) || res.Total[fable].CacheWrite != 14469 {
		t.Fatalf("a cache write in two parts: %+v", res.Total)
	}
	// A modelUsage with no model is a total with no model.
	write(t, path, costState("s-1", `{}`))
	if res := readSession(t, path, nil, "s-1"); res.Total == nil || len(res.Total) != 0 {
		t.Fatalf("a record with no model: %+v", res.Total)
	}
	// A record is no call, also when it has a message with a usage: a line
	// of this type was never counted. That holds for the session's own
	// record, for one that is passed over and for Read.
	with := `,"message":{"id":"msg_r","model":"` + fable + `","usage":{"input_tokens":7,"output_tokens":7}}}`
	own := strings.TrimSuffix(costState("s-1", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`), "}\n") + with + "\n"
	write(t, path, own+strings.Replace(own, `"sessionId":"s-1"`, `"sessionId":"s-2"`, 1)+strings.Replace(own, `"inputTokens":1,`, "", 1))
	for name, res := range map[string]Result{"a reading for the session": readSession(t, path, nil, "s-1"), "Read": read(t, path, nil)} {
		if len(res.Models) != 0 || res.CallAfterTotal || !res.LastRecord.IsZero() {
			t.Fatalf("%s counted a record as a call: %+v", name, res.Models)
		}
	}
	// Read names no session: it meets no record.
	write(t, path, costState("", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`)+costState("s-1", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`))
	if res := read(t, path, nil); res.Total != nil || res.CallAfterTotal {
		t.Fatalf("Read met a record: %+v", res.Total)
	}
	if res := readSession(t, path, nil, ""); res.Total != nil {
		t.Fatalf("a reading for no session met a record: %+v", res.Total)
	}
}

// Of two records the later line wins, in one reading and from one reading
// to the next. A reading that meets no record gives none.
func TestTheLaterRecordWins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	first, second := costState("s-1", `{"`+fable+`":`+modelUsed(1, 4, 11836, 9)+`}`), costState("s-1", `{"`+fable+`":`+modelUsed(2, 8, 38141, 9)+`}`)
	// As at `/exit` in a terminal: two records, and a record of another type between them.
	write(t, path, first+`{"type":"file-history-snapshot","messageId":"m"}`+"\n"+second)
	res := readSession(t, path, nil, "s-1")
	if want := (map[string]Total{fable: {Input: 2, Output: 8, CacheRead: 38141, CacheWrite: 9}}); !reflect.DeepEqual(res.Total, want) {
		t.Fatalf("of two records: %+v, want %+v", res.Total, want)
	}
	// Nothing new: no record.
	if again := readSession(t, path, res.Files, "s-1"); again.Total != nil || again.CallAfterTotal {
		t.Fatalf("a reading of nothing new: %+v", again.Total)
	}
	// A newer record in a later reading.
	appendTo(t, path, []byte(call("msg_2", fable)+costState("s-1", `{"`+fable+`":`+modelUsed(3, 12, 64462, 9)+`}`)))
	later := readSession(t, path, res.Files, "s-1")
	if want := (map[string]Total{fable: {Input: 3, Output: 12, CacheRead: 64462, CacheWrite: 9}}); !reflect.DeepEqual(later.Total, want) || later.CallAfterTotal {
		t.Fatalf("the newer record: %+v, a call after it %v", later.Total, later.CallAfterTotal)
	}
	wantModels(t, later, map[string]Counts{fable: one(1)})
}

// A reading says when a call that it counted from the transcript stands
// after the record. A call that is not counted, and a call of a subagent's
// file, do not say so.
func TestCallAfterTheRecord(t *testing.T) {
	record := costState("s-1", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`)
	for name, c := range map[string]struct {
		body  string
		after bool
	}{
		"a call before the record":                                         {call("msg_1", fable) + record, false},
		"a call after the record":                                          {record + call("msg_1", fable), true},
		"a call before and a call after":                                   {call("msg_1", fable) + record + call("msg_2", fable), true},
		"a call after the first record and before the second":              {record + call("msg_1", fable) + record, false},
		"after the record, the second record of a message that is counted": {call("msg_1", fable) + record + call("msg_1", fable), false},
		"after the record, a record that is no call":                       {record + `{"type":"assistant","timestamp":"2026-11-27T13:00:00.000Z","message":{"id":"msg_e","model":"<synthetic>","usage":{"input_tokens":0}}}` + "\n", false},
		"after the record, a person's prompt":                              {record + `{"type":"user","timestamp":"2026-11-27T13:00:00.000Z","message":{"role":"user"}}` + "\n", false},
	} {
		path := filepath.Join(t.TempDir(), "t.jsonl")
		write(t, path, c.body)
		if res := readSession(t, path, nil, "s-1"); res.Total == nil || res.CallAfterTotal != c.after {
			t.Errorf("%s: the total %+v, a call after it %v, want %v", name, res.Total, res.CallAfterTotal, c.after)
		}
	}
	// A call of a subagent's file is not a call of the transcript.
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, record)
	sub := filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub", haiku))
	res := readSession(t, path, nil, "s-1")
	if res.Total == nil || res.CallAfterTotal {
		t.Fatalf("with a call of a subagent's file: the total %+v, a call after it %v", res.Total, res.CallAfterTotal)
	}
	wantModels(t, res, map[string]Counts{haiku: one(1)})
}

// Passed over whole: a record of another session, a record in a subagent's
// file, a record with no modelUsage that is an object, and a record in
// which one count of one model is not there or is no whole number of 0 or
// more. The reading counts what it counted with no such line, and a record
// before it stays.
func TestRecordThatIsPassedOver(t *testing.T) {
	good := modelUsed(1, 2, 3, 4)
	with := func(member, value string) string {
		return strings.Replace(good, `"`+member+`":`+map[string]string{"inputTokens": "1", "outputTokens": "2", "cacheReadInputTokens": "3", "cacheCreationInputTokens": "4"}[member], `"`+member+`":`+value, 1)
	}
	without := func(member string) string {
		return strings.Replace(with(member, "0"), `"`+member+`":0,`, "", 1)
	}
	cases := map[string]string{
		"another session's record":      costState("s-2", `{"`+fable+`":`+good+`}`),
		"no sessionId":                  strings.Replace(costState("s-1", `{"`+fable+`":`+good+`}`), `"sessionId":"s-1",`, "", 1),
		"a sessionId that is no text":   strings.Replace(costState("s-1", `{"`+fable+`":`+good+`}`), `"sessionId":"s-1"`, `"sessionId":["s-1"]`, 1),
		"no modelUsage":                 strings.Replace(costState("s-1", `0`), `"modelUsage":0,`, "", 1),
		"a modelUsage that is null":     costState("s-1", `null`),
		"a modelUsage that is a list":   costState("s-1", `[`+good+`]`),
		"a modelUsage that is a text":   costState("s-1", `"none"`),
		"a model's entry is no object":  costState("s-1", `{"`+fable+`":`+good+`,"`+haiku+`":7}`),
		"a model's entry is null":       costState("s-1", `{"`+fable+`":null}`),
		"a record of another type":      strings.Replace(costState("s-1", `{"`+fable+`":`+good+`}`), `"type":"cost-state"`, `"type":"cost"`, 1),
		"a record with no type":         strings.Replace(costState("s-1", `{"`+fable+`":`+good+`}`), `"type":"cost-state",`, "", 1),
		"a line that is no JSON":        `{"type":"cost-state","sessionId":"s-1","modelUsage":{` + "\n",
		"a count of the second model":   costState("s-1", `{"`+fable+`":`+good+`,"`+haiku+`":`+with("outputTokens", "-1")+`}`),
		"a count over the largest":      costState("s-1", `{"`+fable+`":`+with("inputTokens", "9223372036854775808")+`}`),
		"a count that is true":          costState("s-1", `{"`+fable+`":`+with("cacheReadInputTokens", "true")+`}`),
		"a count that is an object":     costState("s-1", `{"`+fable+`":`+with("cacheReadInputTokens", `{"n":1}`)+`}`),
		"a count with an exponent":      costState("s-1", `{"`+fable+`":`+with("outputTokens", "1e2")+`}`),
		"a count of 1.0, no whole text": costState("s-1", `{"`+fable+`":`+with("outputTokens", "1.0")+`}`),
	}
	for _, member := range []string{"inputTokens", "outputTokens", "cacheReadInputTokens", "cacheCreationInputTokens"} {
		cases[member+" is negative"] = costState("s-1", `{"`+fable+`":`+with(member, "-1")+`}`)
		cases[member+" is 1.5"] = costState("s-1", `{"`+fable+`":`+with(member, "1.5")+`}`)
		cases[member+" is a text"] = costState("s-1", `{"`+fable+`":`+with(member, `"7"`)+`}`)
		cases[member+" is null"] = costState("s-1", `{"`+fable+`":`+with(member, "null")+`}`)
		cases[member+" is not there"] = costState("s-1", `{"`+fable+`":`+without(member)+`}`)
	}
	before := costState("s-1", `{"`+fable+`":`+modelUsed(9, 9, 9, 9)+`}`)
	for name, line := range cases {
		if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
			t.Fatalf("%s: the case is not one line: %q", name, line)
		}
		path := filepath.Join(t.TempDir(), "t.jsonl")
		write(t, path, call("msg_1", fable)+line+call("msg_2", haiku))
		res := readSession(t, path, nil, "s-1")
		if res.Total != nil || res.CallAfterTotal {
			t.Errorf("%s: the reading met a record: %+v", name, res.Total)
		}
		// The counting is what it is with no such line.
		wantModels(t, res, map[string]Counts{fable: one(1), haiku: one(1)})
		if res.Files[path].Offset != size(t, path) {
			t.Errorf("%s: the offset is %d, the file's size %d", name, res.Files[path].Offset, size(t, path))
		}
		// A whole record before it stays the newest one.
		write(t, path, before+line)
		if res := readSession(t, path, nil, "s-1"); !reflect.DeepEqual(res.Total, map[string]Total{fable: {Input: 9, Output: 9, CacheRead: 9, CacheWrite: 9}}) {
			t.Errorf("%s: the record before it: %+v", name, res.Total)
		}
	}
	// A record in a subagent's file, with the session's id: never taken.
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, call("msg_1", fable))
	sub := filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_sub", haiku)+before)
	res := readSession(t, path, nil, "s-1")
	if res.Total != nil {
		t.Fatalf("a record in a subagent's file was taken: %+v", res.Total)
	}
	wantModels(t, res, map[string]Counts{fable: one(1), haiku: one(1)})
}

// A reading for a session counts nothing in another way than Read: for
// each file of testdata, with a record of the session added at its end,
// the two give the same counts, states, time and wait.
func TestReadingForASessionCountsAsRead(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := fixture(t, e.Name())
		appendTo(t, path, []byte("\n"+costState("s-1", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`)))
		plain, forSession := read(t, path, nil), readSession(t, path, nil, "s-1")
		if !reflect.DeepEqual(plain.Models, forSession.Models) || !reflect.DeepEqual(plain.Files, forSession.Files) ||
			!plain.LastRecord.Equal(forSession.LastRecord) || plain.Waited != forSession.Waited || !reflect.DeepEqual(plain.LeftOut, forSession.LeftOut) {
			t.Errorf("%s: Read gives %+v, a reading for a session %+v", e.Name(), plain, forSession)
		}
		if forSession.Total == nil || plain.Total != nil {
			t.Errorf("%s: the totals: %+v and %+v", e.Name(), forSession.Total, plain.Total)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("testdata has no transcript")
	}
}
