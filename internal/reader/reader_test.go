package reader

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const (
	fable = "claude-fable-5-2"
	haiku = "claude-haiku-5-5"
)

// call is one assistant record, as a line. Its counts are input 1, output
// 1, cache read 1 and a 1-hour cache write of 1.
func call(id, model string) string {
	return `{"type":"assistant","timestamp":"2026-11-27T13:00:00.000Z","message":{"id":"` + id + `","model":"` + model +
		`","usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":1,"cache_creation_input_tokens":1,` +
		`"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":1}}}}` + "\n"
}

// one is the counts of n lines that call wrote.
func one(n int64) Counts {
	return Counts{Calls: n, Input: n, Output: n, CacheRead: n, CacheWrite1h: n}
}

// fixture copies a file of testdata into a new directory and gives the
// copy's path, so that a test can append to it.
func fixture(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	write(t, path, string(body))
	return path
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, path string, body []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string, saved map[string]FileState) Result {
	t.Helper()
	res, err := Read(path, saved, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func wantModels(t *testing.T, res Result, want map[string]Counts) {
	t.Helper()
	if !reflect.DeepEqual(res.Models, want) {
		t.Fatalf("models:\n got %+v\nwant %+v", res.Models, want)
	}
}

func size(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// A message written as three records with one id counts once.
func TestMessageOfThreeRecordsCountsOnce(t *testing.T) {
	path := filepath.Join("testdata", "three-records.jsonl")
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{
		fable: {Calls: 2, Input: 11, Output: 202, CacheRead: 4003, CacheWrite1h: 50},
	})
	if got, want := res.Files[path].LastIDs, []string{"msg_01", "msg_02"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("last ids %v, want %v", got, want)
	}
	if want := time.Date(2026, 11, 27, 12, 0, 3, 0, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
}

// A transcript with a subagents folder gives the calls of both.
func TestSubagentFilesAreCounted(t *testing.T) {
	path := filepath.Join("testdata", "with-subagents.jsonl")
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{
		// Two calls of the transcript and one of agent-b2.
		fable: {Calls: 3, Input: 16, Output: 26, CacheRead: 36, CacheWrite1h: 46},
		// One call of agent-a1, written as two records.
		haiku: {Calls: 1, Input: 100, Output: 200, CacheRead: 300, CacheWrite5m: 400},
	})
	dir := filepath.Join("testdata", "with-subagents", "subagents")
	for _, p := range []string{path, filepath.Join(dir, "agent-a1.jsonl"), filepath.Join(dir, "agent-b2.jsonl")} {
		if st, ok := res.Files[p]; !ok || st.Offset != size(t, p) {
			t.Fatalf("%s: state %+v (present %v), want the offset %d", p, st, ok, size(t, p))
		}
	}
	// notes.jsonl is in the folder, but it is no subagent's file.
	if len(res.Files) != 3 {
		t.Fatalf("%d files in the state, want 3: %v", len(res.Files), res.Files)
	}
	// The newest record is agent-a1's: later than the transcript's last,
	// and later than agent-b2's, which is read after it.
	if want := time.Date(2026, 11, 27, 12, 0, 11, 500e6, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
}

// Two models in one turn give two sums.
func TestTwoModelsGiveTwoSums(t *testing.T) {
	res := read(t, filepath.Join("testdata", "two-models.jsonl"), nil)
	wantModels(t, res, map[string]Counts{
		fable: {Calls: 2, Input: 110, Output: 220, CacheRead: 330},
		haiku: {Calls: 1, Input: 1, Output: 2, CacheRead: 3, FastCalls: 1},
	})
}

// A 5-minute and a 1-hour cache write land in their own counts.
func TestCacheWritesLandInTheirOwnCounts(t *testing.T) {
	res := read(t, filepath.Join("testdata", "cache-writes.jsonl"), nil)
	wantModels(t, res, map[string]Counts{
		fable: {Calls: 3, Input: 3, Output: 3, CacheRead: 3, CacheWrite5m: 720, CacheWrite1h: 9300},
	})
}

// A <synthetic> record, a line that is not JSON and a line over the cap
// are skipped and the rest is counted. The fixture also holds a record
// with no id, records with a count that is negative, a fraction or a
// text, records with no usage, and one whose message is no object.
func TestBadLinesAreSkippedAndTheRestIsCounted(t *testing.T) {
	path := fixture(t, "skipped.jsonl")
	// A record that would count, but for its length: one byte over the cap.
	head := `{"type":"assistant","message":{"id":"msg_long","model":"` + fable + `","usage":{"input_tokens":5000,` +
		`"output_tokens":5000,"cache_read_input_tokens":5000,"cache_creation_input_tokens":0},"content":"`
	tail := `"}}`
	long := append([]byte(head), bytes.Repeat([]byte("x"), MaxLineBytes+1-len(head)-len(tail))...)
	long = append(long, tail...)
	if len(long) != MaxLineBytes+1 {
		t.Fatalf("the long line has %d bytes", len(long))
	}
	appendTo(t, path, append(long, '\n'))
	appendTo(t, path, []byte(call("msg_after", fable)))

	res := read(t, path, nil)
	// msg_g1 (1, 2, 3, 1-hour 4), msg_g2 (10, 20, 30, 1-hour 40) and msg_after.
	wantModels(t, res, map[string]Counts{
		fable: {Calls: 3, Input: 12, Output: 23, CacheRead: 34, CacheWrite1h: 45},
	})
	if st := res.Files[path]; st.Offset != size(t, path) {
		t.Fatalf("offset %d, want the file's size %d", st.Offset, size(t, path))
	}
}

// A line of the cap's length exactly is counted: the cap leaves out only a
// longer line.
func TestLineOfTheCapsLengthIsCounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	line := []byte(call("msg_cap", fable))
	line = line[:len(line)-1] // without the newline
	pad := bytes.Repeat([]byte(" "), MaxLineBytes-len(line))
	write(t, path, "")
	appendTo(t, path, append(append(pad, line...), '\n'))
	wantModels(t, read(t, path, nil), map[string]Counts{fable: one(1)})
}

// A second read from the saved offsets returns nothing; after one more
// line is appended it returns that call.
func TestSecondReadReturnsNothingThenTheAppendedCall(t *testing.T) {
	path := fixture(t, "three-records.jsonl")
	first := read(t, path, nil)
	if first.Files[path].Offset != size(t, path) {
		t.Fatalf("offset %d, want %d", first.Files[path].Offset, size(t, path))
	}

	second := read(t, path, first.Files)
	wantModels(t, second, map[string]Counts{})
	if !second.LastRecord.IsZero() {
		t.Fatalf("last record %v, want none", second.LastRecord)
	}
	if !reflect.DeepEqual(second.Files, first.Files) {
		t.Fatalf("the state changed with nothing new: %+v, was %+v", second.Files, first.Files)
	}

	// One more record of a message that is counted, then a new call.
	appendTo(t, path, []byte(call("msg_02", fable)+call("msg_03", fable)))
	third := read(t, path, second.Files)
	wantModels(t, third, map[string]Counts{fable: one(1)})
	if got, want := third.Files[path].LastIDs, []string{"msg_01", "msg_02", "msg_03"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("last ids %v, want %v", got, want)
	}
}

// Two reads from one saved state do not change it, or each other's result.
func TestReadsFromOneStateAreApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	body := call("msg_a", fable) + call("msg_b", fable) + call("msg_c", fable)
	write(t, path, body)
	saved := read(t, path, nil).Files

	write(t, path, body+call("msg_d", fable))
	withD := read(t, path, saved)
	write(t, path, body+call("msg_e", fable))
	withE := read(t, path, saved)

	if got, want := saved[path].LastIDs, []string{"msg_a", "msg_b", "msg_c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the saved state: %v, want %v", got, want)
	}
	if got, want := withD.Files[path].LastIDs, []string{"msg_a", "msg_b", "msg_c", "msg_d"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the first result: %v, want %v", got, want)
	}
	if got, want := withE.Files[path].LastIDs, []string{"msg_a", "msg_b", "msg_c", "msg_e"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the second result: %v, want %v", got, want)
	}
}

// A file shorter than its offset is read from the start.
func TestShorterFileIsReadFromTheStart(t *testing.T) {
	path := fixture(t, "three-records.jsonl")
	first := read(t, path, nil)

	// Another, shorter file takes its place. One of its ids is the same as
	// an id of the old file; it is counted, because the ids start over too.
	body := call("msg_02", haiku) + call("msg_new", haiku)
	write(t, path, body)
	if size(t, path) >= first.Files[path].Offset {
		t.Fatal("the new file is not shorter than the saved offset")
	}
	res := read(t, path, first.Files)
	wantModels(t, res, map[string]Counts{haiku: one(2)})
	if got, want := res.Files[path], (FileState{Offset: int64(len(body)), LastIDs: []string{"msg_02", "msg_new"}, CallAt: time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC)}); !reflect.DeepEqual(got, want) {
		t.Fatalf("state %+v, want %+v", got, want)
	}
}

// A last line with no newline is not counted until its newline arrives.
func TestLastLineWithoutNewlineWaits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	whole := call("msg_a", fable)
	last := call("msg_b", fable)
	write(t, path, whole+last[:len(last)-1])

	first := read(t, path, nil)
	wantModels(t, first, map[string]Counts{fable: one(1)})
	if first.Files[path].Offset != int64(len(whole)) {
		t.Fatalf("offset %d, want the start of the last line, %d", first.Files[path].Offset, len(whole))
	}

	// Still no newline: nothing more.
	wantModels(t, read(t, path, first.Files), map[string]Counts{})

	appendTo(t, path, []byte("\n"))
	second := read(t, path, first.Files)
	wantModels(t, second, map[string]Counts{fable: one(1)})
	if second.Files[path].Offset != int64(len(whole)+len(last)) {
		t.Fatalf("offset %d, want %d", second.Files[path].Offset, len(whole)+len(last))
	}
}

// A line over the cap with no newline yet is held in no state: the offset
// stays at its start, and the line is skipped when its newline is there.
func TestLongLineWithoutNewlineWaits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	whole := call("msg_a", fable)
	write(t, path, whole)
	appendTo(t, path, bytes.Repeat([]byte("x"), MaxLineBytes+2*readBufferBytes))

	first := read(t, path, nil)
	wantModels(t, first, map[string]Counts{fable: one(1)})
	if first.Files[path].Offset != int64(len(whole)) {
		t.Fatalf("offset %d, want the start of the long line, %d", first.Files[path].Offset, len(whole))
	}

	appendTo(t, path, []byte("\n"+call("msg_b", fable)))
	second := read(t, path, first.Files)
	wantModels(t, second, map[string]Counts{fable: one(1)})
	if second.Files[path].Offset != size(t, path) {
		t.Fatalf("offset %d, want the file's size %d", second.Files[path].Offset, size(t, path))
	}
}

// Only the newest ids of a file are remembered.
func TestOnlyTheNewestIDsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	body := ""
	for i := 0; i < MaxLastIDs+6; i++ {
		body += call("msg_"+string(rune('A'+i/26))+string(rune('a'+i%26)), fable)
	}
	write(t, path, body)
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{fable: one(MaxLastIDs + 6)})
	ids := res.Files[path].LastIDs
	// 14 ids were written, msg_Aa to msg_An: the last 8 are kept.
	if len(ids) != MaxLastIDs || ids[0] != "msg_Ag" || ids[MaxLastIDs-1] != "msg_An" {
		t.Fatalf("%d ids, from %s to %s", len(ids), ids[0], ids[len(ids)-1])
	}
}

// A usage with no cache_creation object puts its cache write in
// cache_write_unsplit. So does one whose object is no split. A split is
// used as it is, and a count that is absent or null is 0.
func TestCacheWriteWithNoSplitIsUnsplit(t *testing.T) {
	res := read(t, filepath.Join("testdata", "unsplit.jsonl"), nil)
	wantModels(t, res, map[string]Counts{
		// The last record has null for its input, for its total and for one
		// kind of its split: each is 0, and a split with a null is no split.
		fable: {Calls: 7, Input: 9, Output: 12, CacheRead: 12, CacheWrite5m: 12, CacheWrite1h: 13, CacheWriteUnsplit: 105},
	})
}

// A record with no model is counted under "", and a call whose speed is
// fast adds to fast_calls.
func TestNoModelAndFastCalls(t *testing.T) {
	res := read(t, filepath.Join("testdata", "no-model.jsonl"), nil)
	wantModels(t, res, map[string]Counts{
		"":    {Calls: 2, Input: 11, Output: 22, CacheRead: 33, FastCalls: 1},
		fable: {Calls: 2, Input: 200, Output: 400, CacheRead: 600, FastCalls: 1},
	})
}

// A transcript that does not exist gives an empty reading and no error;
// one that is a directory gives an error, and so does a symlink.
func TestTranscriptThatIsNotThereOrNoFile(t *testing.T) {
	dir := t.TempDir()
	saved := map[string]FileState{"another file": {Offset: 7, LastIDs: []string{"msg_x"}}}

	res, err := Read(filepath.Join(dir, "none.jsonl"), saved, time.Time{})
	if err != nil {
		t.Fatalf("a transcript that does not exist: %v", err)
	}
	wantModels(t, res, map[string]Counts{})
	if !reflect.DeepEqual(res.Files, saved) || !res.LastRecord.IsZero() {
		t.Fatalf("a transcript that does not exist: %+v", res)
	}

	// Its subagent files are not read while it is not there.
	sub := filepath.Join(dir, "none", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_s", haiku))
	wantModels(t, read(t, filepath.Join(dir, "none.jsonl"), saved), map[string]Counts{})

	if res, err := Read(dir, saved, time.Time{}); !errors.Is(err, ErrNotRegular) || res.Files != nil || res.Models != nil {
		t.Fatalf("a directory: %v, %+v", err, res)
	}
	target := filepath.Join(dir, "target.jsonl")
	write(t, target, call("msg_a", fable))
	link := filepath.Join(dir, "link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(link, saved, time.Time{}); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("a symlink: %v", err)
	}
}

// The time returned is the newest timestamp read of a record of the
// model's work, also when that record is not the last line: a record of
// type assistant, counted or not, and a record of type user that has a
// sourceToolAssistantUUID. No other record moves it, and a timestamp that
// does not parse changes nothing.
func TestTimeIsTheNewestTimestampOfTheModelsWork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, callAt("msg_a", "12:00:10.000")+
		rec("system", "12:03:20.000", `,"subtype":"away_summary"`)+
		rec("user", "12:05:00.000", `,"message":{"role":"user","content":"a prompt"}`)+
		rec("user", "12:05:01.000", `,"sourceToolAssistantUUID":""`)+
		rec("user", "12:05:02.000", `,"sourceToolAssistantUUID":7`)+
		rec("attachment", "12:05:10.000", ""))
	res := read(t, path, nil)
	if want := time.Date(2026, 11, 27, 12, 0, 10, 0, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
	// A tool's result at second 20 moves it to 20; it is not the last line.
	appendTo(t, path, []byte(rec("user", "12:00:20.250", `,"sourceToolAssistantUUID":"a-1"`)+rec("user", "12:00:15.000", `,"sourceToolAssistantUUID":"a-1"`)+
		rec("system", "12:09:00.000", "")+rec("user", "not a time", `,"sourceToolAssistantUUID":"a-1"`)))
	res = read(t, path, res.Files)
	if want := time.Date(2026, 11, 27, 12, 0, 20, 250e6, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
	// An assistant record that is not counted gives its time too.
	appendTo(t, path, []byte(rec("assistant", "12:00:30.000", `,"message":{"id":"msg_refused","model":"`+fable+`","usage":{"input_tokens":-1}}`)))
	res = read(t, path, res.Files)
	if want := time.Date(2026, 11, 27, 12, 0, 30, 0, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
	wantModels(t, res, map[string]Counts{})
	// With nothing of the model's work read, there is no time.
	other := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, other, rec("user", "12:00:05.000", "")+rec("system", "12:00:06.000", ""))
	if res := read(t, other, nil); !res.LastRecord.IsZero() {
		t.Fatalf("with no record of the model's work: %v", res.LastRecord)
	}
}

// A member of the wrong type does not lose the rest of its record: the
// call is counted with a timestamp that is no text, and a model that is no
// text is a model not given.
func TestOneBadMemberDoesNotLoseTheRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	usage := `"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":1,"cache_creation_input_tokens":1}`
	write(t, path, `{"type":"assistant","timestamp":12345,"message":{"id":"msg_a","model":"`+fable+`",`+usage+`}}`+"\n"+
		`{"type":"assistant","timestamp":"2026-11-27T12:00:07.000Z","message":{"id":"msg_b","model":7,`+usage+`}}`+"\n"+
		`{"type":"assistant","timestamp":"2026-11-27T12:00:09.000Z","message":{"id":8,"model":"`+fable+`",`+usage+`}}`+"\n")
	res := read(t, path, nil)
	unsplit := Counts{Calls: 1, Input: 1, Output: 1, CacheRead: 1, CacheWriteUnsplit: 1}
	wantModels(t, res, map[string]Counts{fable: unsplit, "": unsplit})
	// The third record has no id that is a text: it is not counted, and
	// its time is read.
	if want := time.Date(2026, 11, 27, 12, 0, 9, 0, time.UTC); !res.LastRecord.Equal(want) {
		t.Fatalf("last record %v, want %v", res.LastRecord, want)
	}
}

// A member that the reader keeps is taken as absent when it is over the
// member cap: here an id, so the record is not counted.
func TestMemberOverItsCapIsAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	longID := string(bytes.Repeat([]byte("i"), maxMemberBytes))
	write(t, path, `{"type":"assistant","message":{"id":"`+longID+`","model":"`+fable+
		`","usage":{"input_tokens":5,"output_tokens":5,"cache_read_input_tokens":5}}}`+"\n"+call("msg_a", fable))
	wantModels(t, read(t, path, nil), map[string]Counts{fable: one(1)})
}

// A line that is longer than the read buffer and within the cap is read
// whole, and the lines after it too.
func TestLineLongerThanTheBufferIsCounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	long := `{"type":"assistant","message":{"content":"` + string(bytes.Repeat([]byte("x"), 3*readBufferBytes)) +
		`","id":"msg_long","model":"` + fable + `","usage":{"input_tokens":5,"output_tokens":5,"cache_read_input_tokens":5}}}` + "\n"
	write(t, path, call("msg_a", fable)+long+call("msg_b", fable))
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{fable: {Calls: 3, Input: 7, Output: 7, CacheRead: 7, CacheWrite1h: 2}})
	if res.Files[path].Offset != size(t, path) {
		t.Fatalf("offset %d, want %d", res.Files[path].Offset, size(t, path))
	}
}

// A file that is no transcript of Claude Code (its name has no .jsonl) is
// read, and has no subagents folder.
func TestTranscriptWithAnotherName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain")
	write(t, path, call("msg_a", fable))
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{fable: one(1)})
	if len(res.Files) != 1 {
		t.Fatalf("%d files in the state, want 1", len(res.Files))
	}
}

// A symbolic link in the place of the folder that holds the subagents
// folder is not followed.
func TestSubagentsBehindASymlinkAreLeftOut(t *testing.T) {
	dir := t.TempDir()
	elsewhere := filepath.Join(dir, "elsewhere", "subagents")
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(elsewhere, "agent-x.jsonl"), call("msg_x", haiku))
	path := filepath.Join(dir, "t.jsonl")
	write(t, path, call("msg_a", fable))
	if err := os.Symlink(filepath.Join(dir, "elsewhere"), filepath.Join(dir, "t")); err != nil {
		t.Fatal(err)
	}
	wantModels(t, read(t, path, nil), map[string]Counts{fable: one(1)})

	// The same for a link in the place of the subagents folder itself.
	path = filepath.Join(dir, "u.jsonl")
	write(t, path, call("msg_a", fable))
	if err := os.Mkdir(filepath.Join(dir, "u"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "u", "subagents")); err != nil {
		t.Fatal(err)
	}
	wantModels(t, read(t, path, nil), map[string]Counts{fable: one(1)})
}

// A subagent file that is a symbolic link is left out, and so is one that
// is no regular file and one that cannot be read. The rest is counted, the
// result names each file left out, and the saved state of each is kept.
func TestSubagentFileThatCannotBeUsedIsLeftOut(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target.jsonl")
	write(t, target, call("msg_target", fable))

	path := filepath.Join(dir, "t.jsonl")
	write(t, path, call("msg_a", fable))
	sub := filepath.Join(dir, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(sub, "agent-1-link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(sub, "agent-2-folder.jsonl")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(sub, "agent-3-locked.jsonl")
	write(t, locked, call("msg_locked_1", haiku))
	real := filepath.Join(sub, "agent-4-real.jsonl")
	write(t, real, call("msg_s", haiku))

	// A first read, with every file readable, gives the locked file a state.
	first := read(t, path, map[string]FileState{"another file": {Offset: 7, LastIDs: []string{"msg_x"}}})
	wantModels(t, first, map[string]Counts{fable: one(1), haiku: one(2)})
	if want := []string{link, folder}; !reflect.DeepEqual(first.LeftOut, want) {
		t.Fatalf("left out %v, want %v", first.LeftOut, want)
	}

	// Each file gets one more call, and then the locked one cannot be read.
	appendTo(t, path, []byte(call("msg_b", fable)))
	appendTo(t, locked, []byte(call("msg_locked_2", haiku)))
	appendTo(t, real, []byte(call("msg_s2", haiku)))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	second := read(t, path, first.Files)
	wantModels(t, second, map[string]Counts{fable: one(1), haiku: one(1)})
	if want := []string{link, folder, locked}; !reflect.DeepEqual(second.LeftOut, want) {
		t.Fatalf("left out %v, want %v", second.LeftOut, want)
	}
	if !reflect.DeepEqual(second.Files[locked], first.Files[locked]) {
		t.Fatalf("the state of the file that cannot be read: %+v, was %+v", second.Files[locked], first.Files[locked])
	}
	// The files that were never read have no state, and the state of a
	// file that the reader did not meet is kept as it was.
	if _, ok := second.Files[link]; ok {
		t.Fatal("the symbolic link has a state")
	}
	if got := second.Files["another file"]; !reflect.DeepEqual(got, FileState{Offset: 7, LastIDs: []string{"msg_x"}}) {
		t.Fatalf("the state of another file: %+v", got)
	}
	if len(second.Files) != 4 {
		t.Fatalf("%d files in the state, want 4: %v", len(second.Files), second.Files)
	}

	// When it can be read again, its call is counted.
	if err := os.Chmod(locked, 0o600); err != nil {
		t.Fatal(err)
	}
	third := read(t, path, second.Files)
	wantModels(t, third, map[string]Counts{haiku: one(1)})
	if want := []string{link, folder}; !reflect.DeepEqual(third.LeftOut, want) {
		t.Fatalf("left out %v, want %v", third.LeftOut, want)
	}
}

// A subagents folder that cannot be listed is left out and named, and the
// transcript is counted. Its files are read when the folder can be listed.
func TestSubagentsFolderThatCannotBeListedIsLeftOut(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists a folder of mode 000")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "t.jsonl")
	write(t, path, call("msg_a", fable))
	sub := filepath.Join(dir, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sub, "agent-a.jsonl"), call("msg_s", haiku))
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })

	first := read(t, path, nil)
	wantModels(t, first, map[string]Counts{fable: one(1)})
	if want := []string{sub}; !reflect.DeepEqual(first.LeftOut, want) {
		t.Fatalf("left out %v, want %v", first.LeftOut, want)
	}

	if err := os.Chmod(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	second := read(t, path, first.Files)
	wantModels(t, second, map[string]Counts{haiku: one(1)})
	if second.LeftOut != nil {
		t.Fatalf("left out %v, want none", second.LeftOut)
	}
}

// Ends gives each file's size as its offset, and no id. It needs the
// listing of the subagents folder.
func TestEndsIsEachFilesSize(t *testing.T) {
	path := filepath.Join("testdata", "with-subagents.jsonl")
	dir := filepath.Join("testdata", "with-subagents", "subagents")
	ends, _, ok := Ends(path)
	if !ok {
		t.Fatal("the folder was not listed")
	}
	for _, p := range []string{path, filepath.Join(dir, "agent-a1.jsonl"), filepath.Join(dir, "agent-b2.jsonl")} {
		if got, want := ends[p], (FileState{Offset: size(t, p)}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v, want %+v", p, got, want)
		}
	}
	if len(ends) != 3 {
		t.Fatalf("%d files, want 3: %v", len(ends), ends)
	}
	// A read from the ends counts nothing.
	wantModels(t, read(t, path, ends), map[string]Counts{})
	if got, _, ok := Ends(filepath.Join(t.TempDir(), "none.jsonl")); !ok || len(got) != 0 {
		t.Fatalf("a transcript that is not there: %v, %v", got, ok)
	}

	// A folder that cannot be listed: no ends, and the folder's path.
	if os.Geteuid() == 0 {
		return
	}
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(tmp, "t.jsonl"), call("msg_a", fable))
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })
	if got, folder, ok := Ends(filepath.Join(tmp, "t.jsonl")); ok || got != nil || folder != sub {
		t.Fatalf("a folder that cannot be listed: %v, %q, %v", got, folder, ok)
	}
}

// A subagent file whose name is no valid UTF-8 is left out and named, and
// a transcript with such a path is an error of the reading.
func TestPathThatIsNoValidUTF8(t *testing.T) {
	dir := t.TempDir()
	if _, err := Read(filepath.Join(dir, "t\xff.jsonl"), nil, time.Time{}); !errors.Is(err, ErrPath) {
		t.Fatalf("a transcript with such a path: %v", err)
	}
	path := filepath.Join(dir, "t.jsonl")
	write(t, path, call("msg_a", fable))
	sub := filepath.Join(dir, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(sub, "agent-\xff.jsonl")
	if err := os.WriteFile(bad, []byte(call("msg_s", haiku)), 0o600); err != nil {
		t.Skip("this file system takes no name that is no valid UTF-8")
	}
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{fable: one(1)})
	if want := []string{bad}; !reflect.DeepEqual(res.LeftOut, want) || len(res.Files) != 1 {
		t.Fatalf("left out %q, files %v", res.LeftOut, res.Files)
	}
	if ends, _, ok := Ends(path); !ok || len(ends) != 1 {
		t.Fatalf("ends %v, %v", ends, ok)
	}
}

// rec is one record, as a line: an assistant record with a call of input
// 1 when id is set, else a record of the given type with the given rest.
func rec(kind, stamp, rest string) string {
	return `{"type":"` + kind + `","timestamp":"2026-11-27T` + stamp + `Z"` + rest + `}` + "\n"
}

func callAt(id, stamp string) string {
	return rec("assistant", stamp, `,"message":{"id":"`+id+`","model":"`+fable+`","usage":{"input_tokens":1}}`)
}

const (
	byUser   = `,"permissionDecision":{"decision":"accept","source":"user_temporary"}`
	byRule   = `,"permissionDecision":{"decision":"accept","source":"config"}`
	denied   = `,"toolDenialBeforeRun":true`
	noAnswer = ``
)

// The time from a call to a person's answer is the wait. A result with
// toolDenialBeforeRun is a person's answer too. A result whose source is
// config is a rule's, and takes nothing out; so does a result with neither
// member.
func TestWaitForAPersonsAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		want   time.Duration
	}{
		"a person allowed it":  {byUser, 90 * time.Second},
		"a person denied it":   {denied, 90 * time.Second},
		"a rule allowed it":    {byRule, 0},
		"a plain result":       {noAnswer, 0},
		"a source of a number": {`,"permissionDecision":{"source":7}`, 0},
		"a decision of a text": {`,"permissionDecision":"user"`, 0},
		"a denial of a text":   {`,"toolDenialBeforeRun":"true"`, 0},
	} {
		path := filepath.Join(t.TempDir(), "t.jsonl")
		write(t, path, rec("user", "12:00:00.000", "")+callAt("msg_a", "12:00:01.500")+rec("user", "12:01:31.500", c.answer))
		res := read(t, path, nil)
		if res.Waited != c.want {
			t.Fatalf("%s: waited %v, want %v", name, res.Waited, c.want)
		}
		wantModels(t, res, map[string]Counts{fable: {Calls: 1, Input: 1}})
	}
}

// Two person's answers to one message, 60 and 120 seconds after the call:
// 120 seconds are taken out, not 180. An answer dated before the call
// takes nothing out.
func TestTwoAnswersToOneMessage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, callAt("msg_a", "12:00:00.000")+rec("user", "12:01:00.000", byUser)+rec("user", "12:02:00.000", byUser))
	res := read(t, path, nil)
	if res.Waited != 120*time.Second {
		t.Fatalf("waited %v, want 120 s", res.Waited)
	}
	if want := time.Date(2026, 11, 27, 12, 2, 0, 0, time.UTC); !res.Files[path].CallAt.Equal(want) {
		t.Fatalf("call_at %v, want %v", res.Files[path].CallAt, want)
	}
	// The call's time is the newest assistant record's: one that is dated
	// before a record already read does not move it back. And a record
	// that is not counted (an id read before, an error text) still is a
	// call's record.
	order := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, order, callAt("msg_a", "12:00:00.000")+rec("user", "12:01:00.000", byUser)+callAt("msg_b", "12:00:10.000")+rec("user", "12:02:00.000", byUser))
	if res := read(t, order, nil); res.Waited != 120*time.Second {
		t.Fatalf("an assistant record dated before the answer: waited %v, want 120 s", res.Waited)
	}
	again := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, again, callAt("msg_a", "12:00:00.000")+callAt("msg_a", "12:00:30.000")+rec("user", "12:01:00.000", byUser)+
		rec("assistant", "12:01:10.000", `,"message":{"id":"msg_error","model":"<synthetic>","usage":{"input_tokens":0}}`)+rec("user", "12:01:15.000", denied))
	if res := read(t, again, nil); res.Waited != 35*time.Second {
		t.Fatalf("records that are not counted: waited %v, want 35 s", res.Waited)
	}
	early := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, early, rec("user", "11:00:00.000", byUser)+callAt("msg_a", "12:00:00.000")+rec("user", "11:59:00.000", byUser))
	if res := read(t, early, nil); res.Waited != 0 {
		t.Fatalf("an answer dated before the call: waited %v", res.Waited)
	}
}

// A call that is read in one reading and its answer in the next: the wait
// is taken out. The call's time is saved with the record's own precision.
func TestAnswerInALaterReadingThanItsCall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, callAt("msg_a", "12:00:01.250"))
	first := read(t, path, nil)
	if want := time.Date(2026, 11, 27, 12, 0, 1, 250e6, time.UTC); first.Waited != 0 || !first.Files[path].CallAt.Equal(want) {
		t.Fatalf("after the call: waited %v, call_at %v", first.Waited, first.Files[path].CallAt)
	}
	appendTo(t, path, []byte(rec("user", "13:00:01.750", byUser)))
	second := read(t, path, first.Files)
	if want := time.Hour + 500*time.Millisecond; second.Waited != want {
		t.Fatalf("waited %v, want %v", second.Waited, want)
	}
	wantModels(t, second, map[string]Counts{})
}

// A subagent file that begins with a copy of a message the transcript
// holds: the call is counted once. Also when the copy is read one reading
// later than the message.
func TestCopyOfAMessageInASubagentFileIsCountedOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.jsonl")
	sub := filepath.Join(dir, "t", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	fork := filepath.Join(sub, "agent-fork.jsonl")
	// In one reading: twelve calls in the transcript, so that the copied
	// message is no more among its newest ids, then the fork's file.
	body := callAt("msg_parent", "12:00:00.000")
	for i := 0; i < 12; i++ {
		body += callAt("msg_later_"+string(rune('a'+i)), "12:00:01.000")
	}
	write(t, path, body)
	write(t, fork, `{"type":"fork-context-ref"}`+"\n"+callAt("msg_parent", "12:00:00.000")+callAt("msg_fork_own", "12:00:05.000"))
	res := read(t, path, nil)
	wantModels(t, res, map[string]Counts{fable: {Calls: 14, Input: 14}})
	if got, want := res.Files[fork].LastIDs, []string{"msg_parent", "msg_fork_own"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the fork's ids %v, want %v", got, want)
	}

	// One reading later: the message is among the transcript's saved ids.
	second := filepath.Join(sub, "agent-fork-2.jsonl")
	write(t, second, callAt("msg_later_l", "12:00:01.000")+callAt("msg_fork_2_own", "12:00:09.000"))
	res2 := read(t, path, res.Files)
	wantModels(t, res2, map[string]Counts{fable: {Calls: 1, Input: 1}})
	// A message that only this file holds twice is counted once, as before.
	appendTo(t, second, []byte(callAt("msg_fork_2_own", "12:00:09.100")))
	wantModels(t, read(t, path, res2.Files), map[string]Counts{})
}

// A transcript that turns up with four calls older than counted_from and
// one newer: one call is counted, and the old records move no time and
// take no wait out. A record with no timestamp is read as before.
func TestRecordsOlderThanCountedFromArePassedOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, path, callAt("msg_old_1", "09:00:00.000")+rec("user", "09:30:00.000", byUser)+
		callAt("msg_old_2", "09:31:00.000")+callAt("msg_old_3", "09:32:00.000")+callAt("msg_old_4", "11:59:59.999")+
		rec("user", "12:00:00.000", byUser)+
		callAt("msg_new", "12:00:05.000")+rec("user", "12:00:25.000", byUser)+
		`{"type":"assistant","message":{"id":"msg_undated","model":"`+fable+`","usage":{"input_tokens":1}}}`+"\n")
	from := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	res, err := Read(path, nil, from)
	if err != nil {
		t.Fatal(err)
	}
	wantModels(t, res, map[string]Counts{fable: {Calls: 2, Input: 2}})
	// The answer at 12:00:00 has no call to count from: the old call is
	// passed over. The answer at 12:00:25 takes its 20 seconds out.
	if res.Waited != 20*time.Second {
		t.Fatalf("waited %v, want 20 s", res.Waited)
	}
	if got, want := res.Files[path].LastIDs, []string{"msg_new", "msg_undated"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids %v, want %v", got, want)
	}
	// With no limit all six are counted, and the old wait too.
	all := read(t, path, nil)
	wantModels(t, all, map[string]Counts{fable: {Calls: 6, Input: 6}})
	if all.Waited != 30*time.Minute+time.Millisecond+20*time.Second {
		t.Fatalf("with no limit: waited %v", all.Waited)
	}
	// Only old records: no time is read.
	old := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, old, callAt("msg_old", "09:00:00.000"))
	if res, _ := Read(old, nil, from); !res.LastRecord.IsZero() || len(res.Models) != 0 || !res.Files[old].CallAt.IsZero() {
		t.Fatalf("only old records: %+v", res)
	}
}
