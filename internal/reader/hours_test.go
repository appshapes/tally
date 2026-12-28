package reader

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Step 16. A reading also gives the tokens by the clock hour of the call's
// record, and the cost that Claude Code states for the session.

// dated is a call with one token of each kind, at a time of any form.
func dated(id, stamp string) string {
	return strings.Replace(call(id, fable), "2026-11-27T13:00:00.000Z", stamp, 1)
}

// hourOne is the tokens of n calls of dated, as a sum of an hour.
func hourOne(n int64) Total {
	c := one(n)
	return Total{Input: c.Input, Output: c.Output, CacheRead: c.CacheRead, CacheWrite: c.CacheWrite5m + c.CacheWrite1h + c.CacheWriteUnsplit}
}

// A call is in the UTC hour of its own record. A record with another
// offset goes into its UTC hour. A call with no time is counted, and is in
// no hour.
func TestCallIsInTheHourOfItsRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, dated("msg_1", "2026-12-28T21:59:59.999Z")+dated("msg_2", "2026-12-28T22:00:00Z")+
		dated("msg_3", "2026-12-29T03:30:00+05:30")+dated("msg_4", "no time"))
	res := read(t, path, nil)
	want := map[string]Total{"2026-12-28T21": hourOne(1), "2026-12-28T22": hourOne(2)}
	if !reflect.DeepEqual(res.Hours, want) {
		t.Fatalf("the hours: %+v, want %+v", res.Hours, want)
	}
	if res.Models[fable].Calls != 4 {
		t.Fatalf("the counts: %+v", res.Models)
	}
}

// The cache write of an hour is the three kinds of it added.
func TestCacheWriteOfAnHourIsTheThreeKinds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	line := func(id, usage string) string {
		return `{"type":"assistant","timestamp":"2026-12-28T21:00:00Z","message":{"id":"` + id + `","model":"m","usage":` + usage + `}}` + "\n"
	}
	write(t, path, line("a", `{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation":{"ephemeral_5m_input_tokens":10,"ephemeral_1h_input_tokens":200}}`)+
		line("b", `{"cache_creation_input_tokens":4000}`))
	if got, want := read(t, path, nil).Hours["2026-12-28T21"], (Total{Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4210}); got != want {
		t.Fatalf("the hour: %+v, want %+v", got, want)
	}
}

// A message is in one hour one time: when it has several records, also over
// the turn of an hour, and when a subagent's file repeats it.
func TestMessageIsInOneHourOneTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, dated("msg_1", "2026-12-28T21:59:59Z")+dated("msg_1", "2026-12-28T22:00:01Z"))
	folder := filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "agent-1.jsonl"), dated("msg_1", "2026-12-28T21:59:59Z")+dated("msg_2", "2026-12-28T23:00:00Z"))
	want := map[string]Total{"2026-12-28T21": hourOne(1), "2026-12-28T23": hourOne(1)}
	if got := read(t, path, nil).Hours; !reflect.DeepEqual(got, want) {
		t.Fatalf("the hours: %+v, want %+v", got, want)
	}
}

// The cost is the record's totalCostUSD, 0 too, and the later record's of
// two. A record whose cost is not stated whole keeps its tokens and has no
// cost.
func TestCostOfTheRecord(t *testing.T) {
	record := costState("s-1", `{"`+fable+`":`+modelUsed(1, 2, 3, 4)+`}`)
	with := func(old, new string) string {
		if !strings.Contains(record, old) {
			t.Fatalf("the record has no %s", old)
		}
		return strings.Replace(record, old, new, 1)
	}
	cost := func(usd float64) *float64 { return &usd }
	for name, test := range map[string]struct {
		lines string
		want  *float64
	}{
		"a cost":                      {record, cost(0.5)},
		"a cost of 0":                 {with(`"totalCostUSD":0.5`, `"totalCostUSD":0`), cost(0)},
		"a small cost":                {with(`"totalCostUSD":0.5`, `"totalCostUSD":1.5e-7`), cost(1.5e-7)},
		"no cost":                     {with(`"totalCostUSD":0.5,`, ``), nil},
		"a cost that is a text":       {with(`"totalCostUSD":0.5`, `"totalCostUSD":"0.5"`), nil},
		"a cost that is null":         {with(`"totalCostUSD":0.5`, `"totalCostUSD":null`), nil},
		"a cost below 0":              {with(`"totalCostUSD":0.5`, `"totalCostUSD":-0.5`), nil},
		"a cost that is no number":    {with(`"totalCostUSD":0.5`, `"totalCostUSD":1e999`), nil},
		"a model with no known price": {with(`"hasUnknownModelCost":false`, `"hasUnknownModelCost":true`), nil},
		"nothing said of the prices":  {with(`"hasUnknownModelCost":false,`, ``), cost(0.5)},
		"the later record's":          {record + with(`"totalCostUSD":0.5`, `"totalCostUSD":0.75`), cost(0.75)},
		"a later record with none":    {record + with(`"totalCostUSD":0.5,`, ``), nil},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "t.jsonl")
			write(t, path, test.lines)
			res := readSession(t, path, nil, "s-1")
			if !reflect.DeepEqual(res.Cost, test.want) {
				t.Errorf("the cost: %v, want %v", res.Cost, test.want)
			}
			if want := map[string]Total{fable: {Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}}; !reflect.DeepEqual(res.Total, want) {
				t.Errorf("the tokens: %+v, want %+v", res.Total, want)
			}
		})
	}
}
