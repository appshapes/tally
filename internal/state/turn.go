package state

import (
	"sort"
	"strconv"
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
	res, err := reader.Read(transcript, s.Files, s.CountedFrom)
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
// read are saved. The time that calls waited for a person is added to the
// open turn's. With no turn open and a Stop's time kept, it moves that
// time forward, so that a Stop that follows a turn-back does not count it.
// With neither it is dropped.
func (s *Session) Add(res reader.Result) {
	for model, counts := range res.Models {
		for i, key := range s.keys() {
			sum := s.sum(key)
			part := sum.Models[model]
			part.Add(shareCounts(counts, len(s.keys()), i))
			sum.Models[model] = part
		}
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
// place, and takes the id when it had none.
func (s *Session) SetOn(items []WorkItem) {
	for _, item := range items {
		found := false
		for i := range s.On {
			if s.On[i].Number == item.Number {
				found = true
				if s.On[i].ID == "" {
					s.On[i].ID = item.ID
				}
			}
		}
		if !found {
			s.On = append(s.On, item)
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
	for i, key := range s.keys() {
		s.sum(key).Seconds += share(seconds, len(s.keys()), i)
	}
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
		keys[i] = strconv.FormatInt(item.Number, 10)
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

// Total adds up the sums of several sessions by work item.
func Total(sessions []*Session) map[string]*Sum {
	total := map[string]*Sum{}
	for _, s := range sessions {
		for key, sum := range s.Sums {
			if sum == nil {
				continue
			}
			t := total[key]
			if t == nil {
				t = &Sum{Models: map[string]reader.Counts{}}
				total[key] = t
			}
			t.Seconds += sum.Seconds
			for model, counts := range sum.Models {
				part := t.Models[model]
				part.Add(counts)
				t.Models[model] = part
			}
		}
	}
	return total
}

// Keys gives the keys of sums in the order they are printed: the work
// items by their numbers, then "no work item".
func Keys(sums map[string]*Sum) []string {
	keys := make([]string, 0, len(sums))
	for key := range sums {
		keys = append(keys, key)
	}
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
	return keys
}
