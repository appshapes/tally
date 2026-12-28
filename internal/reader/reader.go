// Package reader counts the model calls of one Claude Code session from the
// session's own records: the transcript a hook is handed, and the subagent
// files beside it (`<transcript without .jsonl>/subagents/agent-*.jsonl`).
//
// It reads only what was appended since the saved offsets, whole lines only,
// and counts each call once by its message id. It returns the counts by
// model, the new offsets and the time of the newest record it read. It keeps
// nothing between calls: the caller saves the offsets.
//
// A reading for a session (ReadSession) also gives the newest record of
// Claude Code's own total that it met in the transcript. It says if a call
// that it counted from the transcript stands after that record. It counts
// nothing in another way for it.
//
// Every reading also gives the tokens of the calls it counted by the clock
// hour of the call's record.
//
// In memory it holds one line, of at most MaxLineBytes, and of a record
// only the small members it reads: the decoder passes over the rest.
//
// The shape of a transcript is Claude Code's to change (seen on 2.1.332;
// the plan's section 3 has it). A line the reader does not understand is
// skipped, never a failure. The line reading with a saved offset and a cap,
// and the once-per-id count, come from Brigade's removed build
// (appshapes/brigade at 57b659c8, internal/harness/transcript).
package reader

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// MaxLineBytes caps one line, newline excluded. A longer line is skipped
// whole, and the reader never holds more than this much of one line.
const MaxLineBytes = 64 << 20

// MaxLastIDs is how many message ids are remembered for each file, the
// newest last. The records of one message are next to each other in a
// file (4,104 calls in 58 real files, measured on 2026-11-27), so a few
// are enough.
const MaxLastIDs = 8

// readBufferBytes is the buffer one ReadSlice fills. A longer line is
// measured first, and read whole only when it is within MaxLineBytes.
const readBufferBytes = 64 << 10

// maxMemberBytes caps a member of a record that the reader keeps as it is
// written: the type, the timestamp, the message's id and model, its usage.
// A real one is at most hundreds of bytes. A longer one is taken as absent.
const maxMemberBytes = 64 << 10

const (
	typeAssistant = "assistant"
	typeUser      = "user"
	// typeCostState is the type of the record that Claude Code appends at a
	// session's end, with its own total for the session.
	typeCostState = "cost-state"
	// syntheticModel is the model of a record that holds an error text and
	// no call.
	syntheticModel = "<synthetic>"
	speedFast      = "fast"
	subagentsDir   = "subagents"
	transcriptExt  = ".jsonl"
	subagentPrefix = "agent-"
)

// The errors Read returns. Their text is fixed: it names no path.
var (
	// ErrNotRegular: the transcript's path names a symlink, a directory, a
	// FIFO or a device. Nothing was read.
	ErrNotRegular = errors.New("transcript is not a regular file")
	// ErrUnreadable: a file or the subagents folder could not be read.
	ErrUnreadable = errors.New("a session file cannot be read")
	// ErrPath: the transcript's path is no valid UTF-8, so it cannot be
	// written into a session file and read back.
	ErrPath = errors.New("the transcript's path is no valid UTF-8")
)

// lenient is how a line is decoded: invalid UTF-8 and a lone surrogate
// escape become U+FFFD, and a duplicated member takes its last value, as
// the program that wrote the file reads it back.
var lenient = json.JoinOptions(jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))

// FileState is what the caller saves for one file between two reads.
type FileState struct {
	// Offset is the position of the first byte not yet read: the start of
	// a last line with no newline, or the end of the file.
	Offset int64 `json:"offset"`
	// LastIDs are the message ids counted last in this file, the newest
	// last, at most MaxLastIDs.
	LastIDs []string `json:"last_ids"`
	// CallAt is the timestamp of the newest record of type assistant read
	// in this file, or of the person's answer that last took a wait out.
	// A tool's result can be read in a later reading than its call, so it
	// is saved, with the record's own precision.
	CallAt time.Time `json:"call_at,omitzero"`
}

// Counts are the sums of the calls of one model.
type Counts struct {
	Calls        int64 `json:"calls"`
	Input        int64 `json:"input"`
	Output       int64 `json:"output"`
	CacheRead    int64 `json:"cache_read"`
	CacheWrite5m int64 `json:"cache_write_5m"`
	CacheWrite1h int64 `json:"cache_write_1h"`
	// CacheWriteUnsplit is the cache writes of a usage that does not say
	// their kind.
	CacheWriteUnsplit int64 `json:"cache_write_unsplit"`
	FastCalls         int64 `json:"fast_calls"`
}

// Add adds o to c. A sum that would overflow stays at the largest value.
func (c *Counts) Add(o Counts) {
	c.Calls = addSaturating(c.Calls, o.Calls)
	c.Input = addSaturating(c.Input, o.Input)
	c.Output = addSaturating(c.Output, o.Output)
	c.CacheRead = addSaturating(c.CacheRead, o.CacheRead)
	c.CacheWrite5m = addSaturating(c.CacheWrite5m, o.CacheWrite5m)
	c.CacheWrite1h = addSaturating(c.CacheWrite1h, o.CacheWrite1h)
	c.CacheWriteUnsplit = addSaturating(c.CacheWriteUnsplit, o.CacheWriteUnsplit)
	c.FastCalls = addSaturating(c.FastCalls, o.FastCalls)
}

func addSaturating(a, b int64) int64 {
	if s := a + b; s >= a {
		return s
	}
	return math.MaxInt64
}

// Total is a number of tokens of the four kinds: Claude Code's own count of
// one model for a session, or Tally's sum of an hour. From a record of the
// type cost-state, CacheWrite is cacheCreationInputTokens alone: its
// ephemeral members are parts of it.
type Total struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

// Add adds o to t. A sum that would overflow stays at the largest value.
func (t *Total) Add(o Total) {
	t.Input = addSaturating(t.Input, o.Input)
	t.Output = addSaturating(t.Output, o.Output)
	t.CacheRead = addSaturating(t.CacheRead, o.CacheRead)
	t.CacheWrite = addSaturating(t.CacheWrite, o.CacheWrite)
}

// Tokens gives the counts as four kinds of token: the cache write is its
// three kinds added.
func (c Counts) Tokens() Total {
	return Total{Input: c.Input, Output: c.Output, CacheRead: c.CacheRead,
		CacheWrite: addSaturating(addSaturating(c.CacheWrite5m, c.CacheWrite1h), c.CacheWriteUnsplit)}
}

// HourLayout is how the key of an hour's sum is written: a clock hour in
// UTC.
const HourLayout = "2006-01-02T15"

// Result is what one Read gives.
type Result struct {
	// Models has the counts of the calls read now, by model. It is empty,
	// never nil, when no call was read.
	Models map[string]Counts
	// Hours has the tokens of the same calls by the clock hour of the
	// record that each was counted from (HourLayout). A call whose record
	// has no time is in none.
	Hours map[string]Total
	// Files has the state to save: every entry of the saved state, with
	// the entries of the files read now replaced.
	Files map[string]FileState
	// LastRecord is the newest timestamp read now of a record of the
	// model's work: a record of type assistant, or a tool's result. It is
	// the zero time when no such record with a timestamp was read.
	LastRecord time.Time
	// LeftOut has the paths of the subagent files that could not be used
	// now: a symbolic link, no regular file, or one that could not be
	// opened or read. Nothing of such a file is in the result, and its
	// saved state is as it was. A subagents folder that could not be
	// listed is in it too, as the folder's path.
	LeftOut []string
	// Waited is the time that tool calls waited for a person: at a
	// permission dialog, or at a question the session asked. It is the time
	// from a call's record to the record of the person's answer.
	Waited time.Duration
	// Total is the newest record of Claude Code's own total that this
	// reading met in the transcript, by model. It is nil when the reading
	// met none, and always nil for Read, which names no session.
	Total map[string]Total
	// Cost is the cost in US dollars that the same record states for the
	// whole session. It is nil when the record states none, and when it
	// says that it does not know the price of a model.
	Cost *float64
	// CallAfterTotal says that a call which this reading counted from the
	// transcript stands on a line after that record's. The session then
	// went on, and the total is older than the counts.
	CallAfterTotal bool

	// countedFrom is the limit Read was given, and counted and saved are
	// what keeps a call from being counted from two files.
	countedFrom time.Time
	counted     map[string]string
	saved       map[string]FileState
	// transcript and session say which file can hold a record of Claude
	// Code's own total, and whose it has to be.
	transcript string
	session    string
}

// Read counts what was appended to the transcript and to the subagent
// files beside it since the saved state. The key of a file in the state is
// its path: the transcript's as given, a subagent file's as the subagents
// folder joined with its name.
//
// A transcript that does not exist is an empty reading and no error:
// Claude Code creates the file after a session's first prompt hook. A
// transcript that is no regular file, or that cannot be read, is an error.
// On an error Read returns no result, so the caller changes nothing and
// the next read counts what this one could not. A subagent file that
// cannot be used is left out and named in the result; the rest is counted.
//
// A record whose timestamp parses and is before countedFrom is passed over
// whole: it gives no count, no time and no wait. The zero time is no
// limit. A session that is forked or resumed gets a transcript that holds
// the records of the session before.
//
// A call is counted once in a session: the transcript is read first, then
// the subagent files in the order of their names, and a message id that
// this reading has counted from another file, or that is among the saved
// ids of another file, is not counted again. The file of a subagent of the
// type fork begins with a copy of its parent's message.
func Read(transcript string, saved map[string]FileState, countedFrom time.Time) (Result, error) {
	return ReadSession(transcript, saved, countedFrom, "")
}

// ReadSession is Read for the session with this id. It counts what Read
// counts, in the same way. It also gives the newest record of Claude Code's
// own total that it met. Such a record is a line of the transcript itself,
// never of a subagent's file. Its type is `cost-state`, its `sessionId` is
// this session's id, and its `modelUsage` is an object. Each model has four
// counts. A record in which one of them is not there, or is no whole
// number of 0 or more, is passed over whole. Of two records the later line
// wins. With an empty id no record is met.
func ReadSession(transcript string, saved map[string]FileState, countedFrom time.Time, session string) (Result, error) {
	if !utf8.ValidString(transcript) {
		return Result{}, ErrPath
	}
	res := Result{Models: map[string]Counts{}, Hours: map[string]Total{}, Files: make(map[string]FileState, len(saved)+1),
		countedFrom: countedFrom, counted: map[string]string{}, saved: saved, transcript: transcript, session: session}
	for path, st := range saved {
		res.Files[path] = FileState{Offset: st.Offset, LastIDs: append([]string(nil), st.LastIDs...), CallAt: st.CallAt}
	}
	switch err := res.readFile(transcript); {
	case errors.Is(err, fs.ErrNotExist):
		return res, nil
	case err != nil:
		return Result{}, err
	}
	subagents, folder, err := subagentFiles(transcript)
	if err != nil {
		// The folder cannot be listed: the subagents are left out, and the
		// transcript is counted.
		res.LeftOut = append(res.LeftOut, folder)
	}
	for _, path := range subagents {
		// A name that is no valid UTF-8 cannot be written into a session
		// file and read back: such a file is left out.
		if !utf8.ValidString(path) {
			res.LeftOut = append(res.LeftOut, path)
		} else if err := res.readFile(path); err != nil {
			res.LeftOut = append(res.LeftOut, path)
		}
	}
	return res, nil
}

// Ends gives a state at the end of the transcript and of each subagent
// file beside it: what a later Read counts is only what is written after
// now. A file that is not there, and one that Read would leave out, has
// no state.
//
// It needs the listing of the subagents folder. When the folder cannot be
// listed, ok is false and folder is its path: with no end for its files, a
// later Read would count them from their start.
func Ends(transcript string) (files map[string]FileState, folder string, ok bool) {
	subagents, folder, err := subagentFiles(transcript)
	if err != nil {
		return nil, folder, false
	}
	files = map[string]FileState{}
	for _, path := range append([]string{transcript}, subagents...) {
		if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() && utf8.ValidString(path) {
			files[path] = FileState{Offset: fi.Size()}
		}
	}
	return files, "", true
}

// subagentFiles lists the subagent files of a transcript by their names,
// in order, whatever each one is: readFile refuses what is no regular
// file. A folder that does not exist gives none, and so does a symlink in
// the place of the folder or of the folder it is in. A folder that cannot
// be listed gives ErrUnreadable, with the folder's path.
func subagentFiles(transcript string) (paths []string, folder string, err error) {
	// A transcript whose name has no .jsonl is its own stem, and no folder.
	stem := strings.TrimSuffix(transcript, transcriptExt)
	dir := filepath.Join(stem, subagentsDir)
	for _, d := range []string{stem, dir} {
		fi, err := os.Lstat(d)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, dir, nil
		case err != nil:
			return nil, dir, ErrUnreadable
		case !fi.IsDir():
			return nil, dir, nil
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, dir, ErrUnreadable
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, subagentPrefix) || !strings.HasSuffix(name, transcriptExt) {
			continue
		}
		paths = append(paths, filepath.Join(dir, name))
	}
	sort.Strings(paths)
	return paths, dir, nil
}

// readFile reads one file from its saved offset and folds what it holds
// into the result. It gives fs.ErrNotExist for a file that is gone,
// ErrNotRegular for a symlink and for what is no regular file, and
// ErrUnreadable for a file that cannot be opened or read. On an error
// nothing of the file is in the result, not a part of it, and its state is
// as it was.
func (res *Result) readFile(path string) error {
	// O_NOFOLLOW refuses a symlink in the file's place. O_NONBLOCK makes
	// the open of a FIFO return at once; it changes nothing for a regular
	// file.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fs.ErrNotExist
	case errors.Is(err, syscall.ELOOP):
		return ErrNotRegular
	case err != nil:
		return ErrUnreadable
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return ErrUnreadable
	}
	if !fi.Mode().IsRegular() {
		return ErrNotRegular
	}
	st := res.Files[path]
	if st.Offset < 0 || fi.Size() < st.Offset {
		// The file was cut or replaced: it is read from its start.
		st = FileState{}
	}
	if fi.Size() == st.Offset {
		res.Files[path] = st
		return nil
	}
	if _, err := f.Seek(st.Offset, io.SeekStart); err != nil {
		return ErrUnreadable
	}
	// The file is read into counts of its own, and they are added to the
	// result only when the whole read went well.
	fr := fileReader{models: map[string]Counts{}, hours: map[string]Total{}, st: st, path: path, res: res}
	if path == res.transcript {
		fr.session = res.session
	}
	if err := fr.consume(f); err != nil {
		return ErrUnreadable
	}
	if fr.total != nil {
		res.Total, res.Cost, res.CallAfterTotal = fr.total, fr.cost, fr.callAfterTotal
	}
	for _, id := range fr.countedIDs {
		res.counted[id] = path
	}
	res.Waited += fr.waited
	for model, counts := range fr.models {
		sum := res.Models[model]
		sum.Add(counts)
		res.Models[model] = sum
	}
	for hour, tokens := range fr.hours {
		sum := res.Hours[hour]
		sum.Add(tokens)
		res.Hours[hour] = sum
	}
	if fr.lastRecord.After(res.LastRecord) {
		res.LastRecord = fr.lastRecord
	}
	res.Files[path] = fr.st
	return nil
}

// fileReader reads the lines of one file. It holds what the file gave so
// far: the counts by model, the file's new state and the newest timestamp.
type fileReader struct {
	models     map[string]Counts
	hours      map[string]Total
	st         FileState
	lastRecord time.Time
	waited     time.Duration
	countedIDs []string
	// path and res tell what another file has counted; res is only read.
	path string
	res  *Result
	// session is the session's id when the file is the transcript and the
	// reading is for a session, and empty for every other file. total is
	// the newest record of Claude Code's own total read so far, cost is
	// what it states, and callAfterTotal says that a call was counted after
	// it.
	session        string
	total          map[string]Total
	cost           *float64
	callAfterTotal bool
}

// countedElsewhere says whether a message id was counted from another
// file: in this reading, or among that file's saved ids.
func (fr *fileReader) countedElsewhere(id string) bool {
	if path, ok := fr.res.counted[id]; ok && path != fr.path {
		return true
	}
	for path, st := range fr.res.saved {
		if path == fr.path {
			continue
		}
		for _, seen := range st.LastIDs {
			if seen == id {
				return true
			}
		}
	}
	return false
}

// consume applies every whole line from the offset to the end of the file
// and moves the offset past each. The file's position is at the offset.
//
// A last line with no newline is left for the next read: the offset stays
// at its start. A line that is longer than the buffer is measured first,
// with none of it kept. Within MaxLineBytes it is then read whole, into a
// buffer of its own length; over MaxLineBytes it is skipped.
func (fr *fileReader) consume(f *os.File) error {
	br := bufio.NewReaderSize(f, readBufferBytes)
	for {
		chunk, err := br.ReadSlice('\n')
		switch {
		case err == nil:
			// A whole line in the buffer: chunk ends with the newline.
			fr.apply(chunk)
			fr.st.Offset += int64(len(chunk))
		case errors.Is(err, bufio.ErrBufferFull):
			// The line goes on past the buffer: find its end.
			n := int64(len(chunk))
			for err != nil {
				chunk, err = br.ReadSlice('\n')
				n += int64(len(chunk))
				switch {
				case errors.Is(err, io.EOF):
					return nil
				case err != nil && !errors.Is(err, bufio.ErrBufferFull):
					return err
				}
			}
			if n-1 <= MaxLineBytes {
				// ReadAt does not move the position the buffer reads from.
				line := make([]byte, n)
				if _, err := f.ReadAt(line, fr.st.Offset); err != nil {
					return err
				}
				fr.apply(line)
			}
			fr.st.Offset += n
		case errors.Is(err, io.EOF):
			return nil
		default:
			return err
		}
	}
}

// member is one member of a record, kept as it is written. One over
// maxMemberBytes is taken as absent. A member of any JSON type decodes
// with no error, so that one bad member does not lose the others.
type member struct{ v jsontext.Value }

// UnmarshalJSONFrom keeps the next value when it is small.
func (m *member) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	m.v = nil
	if len(v) <= maxMemberBytes {
		m.v = v.Clone()
	}
	return nil
}

// text gives the member when it is a JSON string, and "" when it is absent
// or of another type.
func (m member) text() string {
	var s string
	if len(m.v) == 0 || m.v.Kind() != '"' || json.Unmarshal(m.v, &s, lenient) != nil {
		return ""
	}
	return s
}

// count gives the member as a count. A member that is absent or null is
// 0, and present is then false. ok is false for a member that is there and
// is no whole number that is not negative: a text, a fraction.
func (m member) count() (n int64, present, ok bool) {
	if len(m.v) == 0 || m.v.Kind() == 'n' {
		return 0, false, true
	}
	if m.v.Kind() != '0' || json.Unmarshal(m.v, &n, lenient) != nil || n < 0 {
		return 0, true, false
	}
	return n, true, true
}

// record is what the reader decodes of one line. The decoder passes over
// every other member, and over the message's content. A line whose message
// is no object is no record: it is skipped whole.
type record struct {
	Type      member `json:"type"`
	Timestamp member `json:"timestamp"`
	// The members of a record of Claude Code's own total.
	SessionID           member `json:"sessionId"`
	ModelUsage          member `json:"modelUsage"`
	TotalCostUSD        member `json:"totalCostUSD"`
	HasUnknownModelCost member `json:"hasUnknownModelCost"`
	// The two members of a tool's result that say a person answered.
	PermissionDecision  member `json:"permissionDecision"`
	ToolDenialBeforeRun member `json:"toolDenialBeforeRun"`
	// The mark of a tool's result among the records of type user.
	SourceToolAssistantUUID member `json:"sourceToolAssistantUUID"`
	Message                 *struct {
		ID    member `json:"id"`
		Model member `json:"model"`
		Usage member `json:"usage"`
	} `json:"message"`
}

// usage is a call's usage.
type usage struct {
	InputTokens              member `json:"input_tokens"`
	OutputTokens             member `json:"output_tokens"`
	CacheReadInputTokens     member `json:"cache_read_input_tokens"`
	CacheCreationInputTokens member `json:"cache_creation_input_tokens"`
	CacheCreation            member `json:"cache_creation"`
	Speed                    member `json:"speed"`
}

// cacheCreation is the member of a usage that splits its cache write.
type cacheCreation struct {
	Ephemeral5m member `json:"ephemeral_5m_input_tokens"`
	Ephemeral1h member `json:"ephemeral_1h_input_tokens"`
}

// apply folds one whole line into the result. A line that is not JSON of
// the expected shape is skipped.
func (fr *fileReader) apply(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	var rec record
	if err := json.Unmarshal(line, &rec, lenient); err != nil {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, rec.Timestamp.text())
	dated := err == nil
	if dated && at.Before(fr.res.countedFrom) {
		// Older than the session's first reading: the record of a session
		// before this one. It is passed over whole.
		return
	}
	// Only the model's work moves the time: a record of type assistant, and
	// a tool's result. Claude Code writes dated records while nobody works:
	// a summary when the member is away, a local command, a queued prompt.
	kind := rec.Type.text()
	worked := kind == typeAssistant || (kind == typeUser && rec.SourceToolAssistantUUID.text() != "")
	if dated && worked && at.After(fr.lastRecord) {
		fr.lastRecord = at
	}
	switch kind {
	case typeAssistant:
		// The newest one: a record that is dated before one already read
		// does not move the call's time back.
		if dated && at.After(fr.st.CallAt) {
			fr.st.CallAt = at
		}
	case typeUser:
		// The time from a call to a person's answer is a wait, not work.
		// The answer becomes the new call time, so two answers to one
		// message never take the same seconds out twice.
		if dated && rec.personAnswered() && !fr.st.CallAt.IsZero() && !fr.st.CallAt.After(at) {
			fr.waited += at.Sub(fr.st.CallAt)
			fr.st.CallAt = at
		}
		return
	case typeCostState:
		// Claude Code's own total. Only the session's own record counts, and
		// one that is not whole is passed over: the one before it stays.
		if fr.session == "" || rec.SessionID.text() != fr.session {
			return
		}
		if total, ok := modelTotals(rec.ModelUsage); ok {
			fr.total, fr.cost, fr.callAfterTotal = total, rec.cost(), false
		}
		return
	default:
		return
	}
	if rec.Message == nil {
		return
	}
	// A record with no model is counted under the model "".
	id, model := rec.Message.ID.text(), rec.Message.Model.text()
	if id == "" || model == syntheticModel {
		return
	}
	call, ok := callCounts(rec.Message.Usage)
	if !ok {
		return
	}
	for _, seen := range fr.st.LastIDs {
		if seen == id {
			return
		}
	}
	fr.st.LastIDs = append(fr.st.LastIDs, id)
	if n := len(fr.st.LastIDs); n > MaxLastIDs {
		fr.st.LastIDs = append([]string(nil), fr.st.LastIDs[n-MaxLastIDs:]...)
	}
	if fr.countedElsewhere(id) {
		// A copy of a message that another file holds: it is remembered,
		// and not counted a second time.
		return
	}
	fr.countedIDs = append(fr.countedIDs, id)
	fr.callAfterTotal = fr.total != nil
	sum := fr.models[model]
	sum.Add(call)
	fr.models[model] = sum
	if dated {
		key := at.UTC().Format(HourLayout)
		hour := fr.hours[key]
		hour.Add(call.Tokens())
		fr.hours[key] = hour
	}
}

// cost gives the cost that a record of Claude Code's own total states: a
// number of 0 or more. A record that does not know the price of a model
// states a cost that is too low, so it gives none.
func (rec *record) cost() *float64 {
	var usd float64
	v := rec.TotalCostUSD.v
	if len(v) == 0 || v.Kind() != '0' || json.Unmarshal(v, &usd) != nil || usd < 0 || string(rec.HasUnknownModelCost.v) == "true" {
		return nil
	}
	return &usd
}

// modelTotals gives the totals of a record's modelUsage, by model. ok is
// false when the member is no object, and when a model's entry is no
// object. It is also false when one of a model's four counts is not there
// or is no whole number of 0 or more.
func modelTotals(raw member) (totals map[string]Total, ok bool) {
	var models map[string]jsontext.Value
	if len(raw.v) == 0 || raw.v.Kind() != '{' || json.Unmarshal(raw.v, &models, lenient) != nil {
		return nil, false
	}
	totals = make(map[string]Total, len(models))
	for model, entry := range models {
		var u struct {
			Input      member `json:"inputTokens"`
			Output     member `json:"outputTokens"`
			CacheRead  member `json:"cacheReadInputTokens"`
			CacheWrite member `json:"cacheCreationInputTokens"`
		}
		if entry.Kind() != '{' || json.Unmarshal(entry, &u, lenient) != nil {
			return nil, false
		}
		var t Total
		for _, m := range []struct {
			from member
			to   *int64
		}{{u.Input, &t.Input}, {u.Output, &t.Output}, {u.CacheRead, &t.CacheRead}, {u.CacheWrite, &t.CacheWrite}} {
			n, present, ok := m.from.count()
			if !present || !ok {
				return nil, false
			}
			*m.to = n
		}
		totals[model] = t
	}
	return totals, true
}

// personAnswered says whether a tool's result is a person's answer: its
// permissionDecision is an object whose source is a text that begins with
// "user", or its toolDenialBeforeRun is true. A source of "config" is a
// rule's.
func (rec *record) personAnswered() bool {
	if string(rec.ToolDenialBeforeRun.v) == "true" {
		return true
	}
	var decision struct {
		Source member `json:"source"`
	}
	v := rec.PermissionDecision.v
	if len(v) == 0 || v.Kind() != '{' || json.Unmarshal(v, &decision, lenient) != nil {
		return false
	}
	return strings.HasPrefix(decision.Source.text(), "user")
}

// callCounts gives the counts of one call from its usage. A count that is
// absent or null is 0. It refuses a record with no usage object, and a
// usage with a count that is negative, a text or no whole number.
//
// The cache write: with a cache_creation object whose two members are
// whole numbers that are not negative, they are the two kinds, and
// cache_creation_input_tokens is not used. Without such an object,
// cache_creation_input_tokens is a write of a kind that is not known.
func callCounts(raw member) (Counts, bool) {
	var u usage
	if len(raw.v) == 0 || raw.v.Kind() != '{' || json.Unmarshal(raw.v, &u, lenient) != nil {
		return Counts{}, false
	}
	c := Counts{Calls: 1}
	for _, m := range []struct {
		from member
		to   *int64
	}{{u.InputTokens, &c.Input}, {u.OutputTokens, &c.Output}, {u.CacheReadInputTokens, &c.CacheRead}} {
		n, _, ok := m.from.count()
		if !ok {
			return Counts{}, false
		}
		*m.to = n
	}
	if w5m, w1h, ok := split(u.CacheCreation); ok {
		c.CacheWrite5m, c.CacheWrite1h = w5m, w1h
	} else {
		n, _, ok := u.CacheCreationInputTokens.count()
		if !ok {
			return Counts{}, false
		}
		c.CacheWriteUnsplit = n
	}
	if u.Speed.text() == speedFast {
		c.FastCalls = 1
	}
	return c, true
}

// split gives the two kinds of a cache write. ok is false when the member
// is no object with both kinds, each a whole number that is not negative.
func split(raw member) (w5m, w1h int64, ok bool) {
	var cc cacheCreation
	if len(raw.v) == 0 || raw.v.Kind() != '{' || json.Unmarshal(raw.v, &cc, lenient) != nil {
		return 0, 0, false
	}
	w5m, there5m, ok5m := cc.Ephemeral5m.count()
	w1h, there1h, ok1h := cc.Ephemeral1h.count()
	if !there5m || !there1h || !ok5m || !ok1h {
		return 0, 0, false
	}
	return w5m, w1h, true
}
