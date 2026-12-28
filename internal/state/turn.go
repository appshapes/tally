package state

import (
	"math"
	"slices"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/appshapes/tally/internal/reader"
)

// NoWorkItem is the key of the sums for what a session spent with no work
// item on.
const NoWorkItem = ""

// second gives a time as the file keeps it: in UTC, in whole seconds.
func second(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

// Baseline is what a hook does for a session that has no reading yet: a
// session with no file, or one whose file a command made. It saves the
// transcript's path, sets each file's offset to the file's size, removes
// the unread mark, and keeps now as the time the session is counted from.
// What the session spent before is no work item's.
//
// The baseline needs the listing of the subagents folder. When the folder
// cannot be listed, the session is marked unread, so that the next hook
// tries again, and the folder's path is given.
func (s *Session) Baseline(transcript string, now time.Time) (leftOut []string) {
	s.TranscriptPath = transcript
	files, folder, ok := reader.Ends(transcript)
	if !ok {
		s.Unread = true
		return []string{folder}
	}
	s.Files = files
	s.Unread = false
	s.CountedFrom = second(now)
	return nil
}

// Read is the reading of a hook or of a command. It saves the
// transcript's path, reads what was written since the last reading, and
// adds the counts to the work items the session is on. For a file that a
// command made it is the baseline, and counts nothing. It gives the
// subagent files that were left out. On an error the session is as it was.
func (s *Session) Read(transcript string, now time.Time) (leftOut []string, err error) {
	if !utf8.ValidString(transcript) {
		return nil, reader.ErrPath
	}
	if s.Unread {
		return s.Baseline(transcript, now), nil
	}
	res, err := reader.ReadSession(transcript, s.Files, s.CountedFrom, s.SessionID)
	if err != nil {
		return nil, err
	}
	s.TranscriptPath = transcript
	s.Add(res)
	return res.LeftOut, nil
}

// Add adds one reading: the counts go to each work item the session is on,
// in equal shares, or to "no work item" with nothing on. They are added
// whether a turn is open or not. The files' states and the newest time
// read are saved. The tokens by hour are added to the session's own, one
// time, whatever it is on. The time that calls waited for a person is added to the
// open turn's. With no turn open and a Stop's time kept, it moves that
// time forward, so that a Stop that follows a turn-back does not count it.
// With neither it is dropped.
//
// Claude Code's own total. The session keeps a record that the reading
// met, in the place of the one before, on two conditions: Tally counted
// the session from its start, and no call that the reading counted from
// the transcript stands after the record. In every other case the kept
// total goes when the reading counted a call, in any file. The session
// then went on, and the total is older than the counts. A reading that
// counts no call leaves the total.
func (s *Session) Add(res reader.Result) {
	counted := false
	for _, counts := range res.Models {
		counted = counted || counts.Calls > 0
	}
	switch {
	case res.Total != nil && !res.CallAfterTotal && s.FromStart:
		s.ClaudeCode = &ClaudeCode{Models: res.Total, CostUSD: res.Cost}
	case counted:
		s.ClaudeCode = nil
	}
	for model, counts := range res.Models {
		for i := range s.keys() {
			sum := s.target(i)
			part := sum.Models[model]
			part.Add(shareCounts(counts, len(s.keys()), i))
			sum.Models[model] = part
		}
	}
	for hour, tokens := range res.Hours {
		if s.Hours == nil {
			s.Hours = map[string]reader.Total{}
		}
		sum := s.Hours[hour]
		sum.Add(tokens)
		s.Hours[hour] = sum
	}
	if res.Files != nil {
		s.Files = res.Files
	}
	if t := second(res.LastRecord); !res.LastRecord.IsZero() && t.After(s.LastRecordAt) {
		s.LastRecordAt = t
	}
	switch {
	case res.Waited <= 0:
	case s.Turn != nil:
		s.Turn.WaitedMS += res.Waited.Milliseconds()
	case !s.StoppedAt.IsZero():
		s.StoppedAt = s.StoppedAt.Add(res.Waited)
	}
}

// Only a Stop closes a turn at now. A prompt, a session's start, a
// session's end and a change of the set close or cut it at the newest
// record that was read, because nothing else says how long the session
// went on working.

// lastRecord gives the newest time read, and now when a record's time is
// after now: a clock that was wrong must not add time that did not pass.
func (s *Session) lastRecord(now time.Time) time.Time {
	if s.LastRecordAt.After(now) {
		return now
	}
	return s.LastRecordAt
}

// Prompt is the turn rule of a prompt, after the reading. A turn is open
// at a prompt when no Stop closed it: the user interrupted it, or a
// subagent still worked at its Stop. It is closed at the newest time read.
// Then a new turn is opened at now.
func (s *Session) Prompt(now time.Time) {
	if s.Turn != nil {
		s.closeTurn(s.lastRecord(now))
	}
	s.Turn = &Turn{StartedAt: second(now)}
	s.StoppedAt = time.Time{}
}

// Start is the turn rule of a session's start with the source startup or
// resume, after the reading. A turn that is open then was left by a
// process that ended with no SessionEnd: it is closed at the newest time
// read, so a turn left open a day ago adds no day.
func (s *Session) Start(now time.Time) {
	if s.Turn != nil {
		s.closeTurn(s.lastRecord(now))
	}
	s.StoppedAt = time.Time{}
}

// Ended is what the hook SessionEnd does after its turn rule: the session
// keeps now as the time it ended.
func (s *Session) Ended(now time.Time) { s.EndedAt = second(now) }

// GoesOn is what the hooks SessionStart and UserPromptSubmit do: the
// session is no longer an ended one.
func (s *Session) GoesOn() { s.EndedAt = time.Time{} }

// Task is one background task that a Stop names.
type Task struct {
	// Type is `subagent` or `shell`.
	Type string `json:"type"`
	// Status is `running` for a task that still works.
	Status string `json:"status"`
}

// Stop is the turn rule of a Stop, after the reading. When a subagent
// still runs, the turn stays open. Otherwise the turn is closed at now,
// and the session keeps that time. A running shell task does not keep a
// turn open: a server left running in the background is not work.
//
// turnedBack is the input's stop_hook_active: another plugin's hook turned
// the Stop before this one back, and the model went on with no prompt. A
// Stop like that, which finds no turn open, adds the seconds since the
// time the session kept. A Stop that finds no turn open and was not
// turned back adds nothing and keeps now: the time before it is no
// turned-back part.
func (s *Session) Stop(now time.Time, background []Task, turnedBack bool) {
	if s.Turn == nil {
		// With no time kept there is nothing to count from: a session that
		// Tally first sees in the middle of such a loop starts here.
		if turnedBack && !s.StoppedAt.IsZero() {
			s.addSeconds(wholeSeconds(second(now).Sub(s.StoppedAt)))
		}
		s.StoppedAt = second(now)
		return
	}
	for _, task := range background {
		if task.Type == "subagent" && task.Status == "running" {
			return
		}
	}
	s.closeTurn(now)
	s.StoppedAt = second(now)
}

// End is the turn rule of a session's end, after the reading: an open
// turn is closed at the newest time read. The records that a session's
// end appends carry no time, so an Esc and a late exit add no wait.
func (s *Session) End(now time.Time) {
	if s.Turn != nil {
		s.closeTurn(s.lastRecord(now))
	}
	s.StoppedAt = time.Time{}
}

// Cut is what `on` and `off` do before they change the set, after their
// own reading: the open turn is cut at the newest time read, never before
// its start. The seconds before the cut, less the time its calls waited,
// go to the work items the session is on now, and the turn starts again
// at the cut. So a command that waits at its own permission dialog gives
// that wait to neither set: the wait is after the cut, and the command's
// result takes it out when it is read.
func (s *Session) Cut(now time.Time) {
	if s.Turn == nil {
		return
	}
	cut := second(s.lastRecord(now))
	if cut.Before(s.Turn.StartedAt) {
		cut = s.Turn.StartedAt
	}
	s.closeTurn(cut)
	s.Turn = &Turn{StartedAt: cut}
}

// SetOn adds work items to the set. One that is on already keeps its
// place, and takes the id when it had none. When a work item gets an id
// here, as a new entry or as one that had none, the session's sum of that
// number takes it too, when there is such a sum and it has no id.
func (s *Session) SetOn(items []WorkItem) {
	for _, item := range items {
		if !ValidID(item.ID) {
			item.ID = ""
		}
		found, gotID := false, false
		for i := range s.On {
			if s.On[i].Number == item.Number {
				found = true
				if s.On[i].ID == "" && item.ID != "" {
					s.On[i].ID = item.ID
					gotID = true
				}
			}
		}
		if !found {
			s.On = append(s.On, item)
			gotID = item.ID != ""
		}
		if sum := s.Sums[sumKey(item.Number)]; gotID && sum != nil && sum.ID == "" {
			sum.ID = item.ID
		}
	}
}

// SetOff takes work items out of the set by their numbers; with no number
// it empties the set.
func (s *Session) SetOff(numbers []int64) {
	if len(numbers) == 0 {
		s.On = nil
		return
	}
	var kept []WorkItem
	for _, item := range s.On {
		off := false
		for _, n := range numbers {
			off = off || n == item.Number
		}
		if !off {
			kept = append(kept, item)
		}
	}
	s.On = kept
}

// closeTurn adds the turn's seconds, from its start to at, less the time
// its calls waited for a person, to the work items the session is on, and
// ends the turn.
func (s *Session) closeTurn(at time.Time) {
	worked := second(at).Sub(s.Turn.StartedAt) - time.Duration(s.Turn.WaitedMS)*time.Millisecond
	s.addSeconds(wholeSeconds(worked))
	s.Turn = nil
}

// wholeSeconds gives a time in whole seconds, and never less than 0.
func wholeSeconds(d time.Duration) int64 {
	if d < 0 {
		return 0
	}
	return int64(d / time.Second)
}

// addSeconds adds seconds to the work items the session is on, in shares.
func (s *Session) addSeconds(seconds int64) {
	for i := range s.keys() {
		s.target(i).Seconds += share(seconds, len(s.keys()), i)
	}
}

// target gives the sum that seconds and counts are added to for the i-th
// key of keys. A sum that has no id takes the id that its work item has in
// `on`. A sum that has one keeps it, and "no work item" never has one.
func (s *Session) target(i int) *Sum {
	sum := s.sum(s.keys()[i])
	if i < len(s.On) && sum.ID == "" && ValidID(s.On[i].ID) {
		sum.ID = s.On[i].ID
	}
	return sum
}

// keys gives the keys of the sums that a count is added to now: the
// numbers of the work items the session is on, in their order, or "no
// work item".
func (s *Session) keys() []string {
	if len(s.On) == 0 {
		return []string{NoWorkItem}
	}
	keys := make([]string, len(s.On))
	for i, item := range s.On {
		keys[i] = sumKey(item.Number)
	}
	return keys
}

func (s *Session) sum(key string) *Sum {
	if s.Sums == nil {
		s.Sums = map[string]*Sum{}
	}
	sum := s.Sums[key]
	if sum == nil {
		sum = &Sum{}
		s.Sums[key] = sum
	}
	if sum.Models == nil {
		sum.Models = map[string]reader.Counts{}
	}
	return sum
}

// share gives the i-th of n equal shares of a total. A share is the whole
// number division; the remainder goes to the first, so that the shares
// add up to the total.
func share(total int64, n, i int) int64 {
	part := total / int64(n)
	if i == 0 {
		part += total % int64(n)
	}
	return part
}

func shareCounts(c reader.Counts, n, i int) reader.Counts {
	return reader.Counts{
		Calls:             share(c.Calls, n, i),
		Input:             share(c.Input, n, i),
		Output:            share(c.Output, n, i),
		CacheRead:         share(c.CacheRead, n, i),
		CacheWrite5m:      share(c.CacheWrite5m, n, i),
		CacheWrite1h:      share(c.CacheWrite1h, n, i),
		CacheWriteUnsplit: share(c.CacheWriteUnsplit, n, i),
		FastCalls:         share(c.FastCalls, n, i),
	}
}

// Row is what all the sessions of a machine added to one work item of one
// board.
type Row struct {
	// Number is the work item's number, and nil for "no work item".
	Number *int64 `json:"number"`
	// ID is the work item's id on its board, or empty when no sum of the
	// row has one.
	ID      string                   `json:"id"`
	Seconds int64                    `json:"seconds"`
	Models  map[string]reader.Counts `json:"models"`
}

// add adds a sum to the row.
func (r *Row) add(sum *Sum) {
	// As a count does, the seconds stop at the largest number and never
	// wrap to a negative one.
	if r.Seconds += sum.Seconds; r.Seconds < 0 {
		r.Seconds = math.MaxInt64
	}
	for model, counts := range sum.Models {
		part := r.Models[model]
		part.Add(counts)
		r.Models[model] = part
	}
}

// Rows adds up the sums of several sessions by work item: by number and by
// id, because two boards can have one number. For each number:
//
//   - when no sum of the number has an id, or all the ids are the same
//     one: one row, with every sum of the number added, the ones with no
//     id too;
//   - when the sums have two or more ids: one row for each id, in the
//     order of the ids, and after them one row for the sums with no id,
//     when there are any.
//
// "No work item" is one row. The rows are in the order they are printed:
// by number, then "no work item".
func Rows(sessions []*Session) []Row {
	byKey := map[string][]*Sum{}
	for _, s := range sessions {
		for key, sum := range s.Sums {
			if sum != nil {
				byKey[key] = append(byKey[key], sum)
			}
		}
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sortKeys(keys)
	rows := []Row{}
	for _, key := range keys {
		var number *int64
		ids := []string{}
		if n, ok := keyNumber(key); ok {
			number = &n
			for _, sum := range byKey[key] {
				if sum.ID != "" && !slices.Contains(ids, sum.ID) {
					ids = append(ids, sum.ID)
				}
			}
			sort.Strings(ids)
		}
		// With one id or none, every sum of the number is one row.
		if len(ids) < 2 {
			row := Row{Number: number, Models: map[string]reader.Counts{}}
			if len(ids) == 1 {
				row.ID = ids[0]
			}
			for _, sum := range byKey[key] {
				row.add(sum)
			}
			rows = append(rows, row)
			continue
		}
		for _, id := range append(ids, "") {
			row := Row{Number: number, ID: id, Models: map[string]reader.Counts{}}
			some := false
			for _, sum := range byKey[key] {
				if sum.ID == id {
					row.add(sum)
					some = true
				}
			}
			if some {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// Keys gives the keys of sums in the order they are printed: the work
// items by their numbers, then "no work item".
func Keys(sums map[string]*Sum) []string {
	keys := make([]string, 0, len(sums))
	for key := range sums {
		keys = append(keys, key)
	}
	sortKeys(keys)
	return keys
}

// sortKeys puts keys of sums in the order they are printed.
func sortKeys(keys []string) {
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if (a == NoWorkItem) != (b == NoWorkItem) {
			return b == NoWorkItem
		}
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
}
