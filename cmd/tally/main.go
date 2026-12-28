// Command tally counts the time and the tokens of a coding session by
// work item. It is the command a session's model runs:
//
//	tally on 346 349        this session works on 346 and 349 from now on
//	tally off 346           it no longer works on 346
//	tally                   what this session works on, and what it has added to each
//	tally report            every work item this machine has added to: time and tokens
//	tally report --by tag   the same, in groups: by roadmap item, by tag or by model
//	tally report --page     the usage page, a file for the browser
//
// A machine can hold the boards of two teams, and both can have one number:
// the report adds by number and by the work item's id on its board.
//
// It is also the program the plugin's hooks run, as `tally hook <event>`.
//
// The plan (.context/plans/tally-plan.md, section 4) has the rules.
package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/appshapes/tally/internal/reader"
	"github.com/appshapes/tally/internal/state"
)

// The exit codes: 2 for a usage error, a refused number and "not inside a
// session"; 1 for another failure.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

const usage = `usage:
  tally on <number>...          this session works on these work items from now on
  tally off [<number>...]       it no longer works on them; with no number, on none
  tally [--json]                what this session works on, and what it has added to each
  tally report [<number>] [--json]   every work item this machine has added to
  tally report --by roadmap|tag|model [--json]   the same, in groups
  tally report --page           writes a page for the browser and prints its path
  tally version                 the version of this build
`

// version is the release's version. The release's build sets it; any
// other build is a developer's.
var version = "0.0.0-dev"

// lastLine is always the last line of `tally` and of `tally report`.
const lastLine = "counted from the transcripts; the calls Claude Code makes for itself are not in them"

// sessionVariable holds the session's id, in a hook and in a command the
// model runs.
const sessionVariable = "CLAUDE_CODE_SESSION_ID"

// brigadeWait is how long Tally waits for one answer of brigade.
var brigadeWait = 10 * time.Second

// brigadeEnvironment is what the brigade child gets, and nothing else.
var brigadeEnvironment = []string{"HOME", "PATH", "CLAUDE_PID", "CLAUDE_CONFIG_DIR"}

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr, time.Now))
}

// app is one run of the command.
type app struct {
	env    func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
}

func run(args []string, env func(string) string, stdin io.Reader, stdout, stderr io.Writer, now func() time.Time) int {
	a := app{env: env, stdin: stdin, stdout: stdout, stderr: stderr, now: now}
	if len(args) > 0 && args[0] == "hook" {
		return a.hook(args[1:])
	}
	asJSON, page := false, false
	by, hasBy := "", false
	var words []string
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--json":
			asJSON = true
		case arg == "--page":
			page = true
		case arg == "--by":
			// `--by` takes the next argument as its word, and comes one time.
			if hasBy || i+1 == len(args) {
				return a.usage()
			}
			i++
			by, hasBy = args[i], true
		case strings.HasPrefix(arg, "-"):
			return a.usage()
		default:
			words = append(words, arg)
		}
	}
	if page {
		// It goes with `report` alone, with nothing beside it.
		if hasBy || asJSON || len(words) != 1 || words[0] != "report" {
			return a.usage()
		}
		return a.page()
	}
	if hasBy {
		// It goes with `report` alone, with no number, and its word is one of three.
		if len(words) != 1 || words[0] != "report" || !slices.Contains(byWords, by) {
			return a.usage()
		}
		return a.reportBy(by, asJSON)
	}
	switch {
	case len(words) == 0:
		return a.status(asJSON)
	case words[0] == "on" && !asJSON && len(words) > 1:
		return a.on(words[1:])
	case words[0] == "off" && !asJSON:
		return a.off(words[1:])
	case words[0] == "report" && len(words) <= 2:
		return a.report(words[1:], asJSON)
	case words[0] == "version" && len(words) == 1 && !asJSON:
		fmt.Fprintln(a.stdout, "tally "+version)
		return exitOK
	}
	return a.usage()
}

func (a app) usage() int {
	fmt.Fprint(a.stderr, usage)
	return exitUsage
}

func (a app) fail(err error) int {
	fmt.Fprintf(a.stderr, "tally: %v\n", err)
	return exitFailure
}

// session gives the session's id and Tally's directory. ok is false, with
// the line printed, when the command is not inside a session.
func (a app) session() (id string, dir state.Dir, code int, ok bool) {
	id = a.env(sessionVariable)
	if id == "" {
		fmt.Fprintln(a.stderr, "tally: not inside a session")
		return "", state.Dir{}, exitUsage, false
	}
	dir, err := state.In(a.env("HOME"))
	if err != nil {
		return "", state.Dir{}, a.fail(err), false
	}
	return id, dir, exitOK, true
}

// numbers reads work item numbers: whole numbers over 0, each one time.
func numbers(words []string) ([]int64, bool) {
	var out []int64
	for _, word := range words {
		n, err := strconv.ParseInt(word, 10, 64)
		if err != nil || n <= 0 || strings.HasPrefix(word, "+") {
			return nil, false
		}
		seen := false
		for _, m := range out {
			seen = seen || m == n
		}
		if !seen {
			out = append(out, n)
		}
	}
	return out, true
}

func (a app) on(words []string) int {
	nums, ok := numbers(words)
	if !ok {
		return a.usage()
	}
	id, dir, code, ok := a.session()
	if !ok {
		return code
	}
	// Brigade is asked before the lock is taken: an answer can take seconds.
	items := make([]state.WorkItem, len(nums))
	for i, n := range nums {
		itemID, known := a.ask(n)
		if !known {
			fmt.Fprintf(a.stderr, "tally: the board has no work item %d; nothing was changed\n", n)
			return exitUsage
		}
		items[i] = state.WorkItem{Number: n, ID: itemID}
	}
	return a.change(id, dir, func(s *state.Session) { s.SetOn(items) })
}

func (a app) off(words []string) int {
	nums, ok := numbers(words)
	if !ok {
		return a.usage()
	}
	id, dir, code, ok := a.session()
	if !ok {
		return code
	}
	return a.change(id, dir, func(s *state.Session) { s.SetOff(nums) })
}

// change is `on` and `off`: it settles, then changes the set, then prints
// the set. A file it makes is marked unread. To settle is to read and add
// the tokens to the old set, and to cut an open turn at the newest record
// read; it needs the transcript's path, which a hook saved.
func (a app) change(id string, dir state.Dir, set func(*state.Session)) int {
	var onNow []state.WorkItem
	err := dir.Update(id, func(s *state.Session, isNew bool) error {
		if isNew {
			s.Unread = true
		}
		if s.TranscriptPath != "" && !s.Unread {
			now := a.now()
			leftOut, err := s.Read(s.TranscriptPath, now)
			if err != nil {
				return err
			}
			a.sayLeftOut(leftOut)
			s.Cut(now)
		}
		set(s)
		onNow = s.On
		return nil
	})
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(a.stdout, onLine(onNow))
	return exitOK
}

func (a app) sayLeftOut(paths []string) {
	for _, path := range paths {
		fmt.Fprintf(a.stderr, "tally: left out %q: it cannot be read\n", filepath.Base(path))
	}
}

// ask asks brigade for a work item. known is false only when the board
// says it has no such work item. With no brigade on PATH, and for any
// other outcome, the number is taken with an empty id; the other outcomes
// print one line. An id that is no id (state.ValidID) is such an outcome.
func (a app) ask(number int64) (id string, known bool) {
	// An answer that is whole is taken, also from a call that then did not
	// end in time: so it was before the report in groups.
	out, found, _ := a.brigade("work-item", "show", strconv.FormatInt(number, 10), "--json")
	if !found {
		return "", true
	}
	var answer struct {
		OK     *bool `json:"ok"`
		Result struct {
			Item struct {
				ID string `json:"id"`
			} `json:"item"`
		} `json:"result"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	switch err := json.Unmarshal(out, &answer); {
	case err == nil && answer.OK != nil && *answer.OK && (answer.Result.Item.ID == "" || state.ValidID(answer.Result.Item.ID)):
		return answer.Result.Item.ID, true
	case err == nil && answer.OK != nil && !*answer.OK && answer.Error.Code == "not_found":
		return "", false
	}
	fmt.Fprintf(a.stderr, "tally: brigade gave no answer for work item %d; it is taken without its id\n", number)
	return "", true
}

// brigade runs the brigade of PATH with these arguments, and gives what it
// printed: at most maxAnswerBytes of it. found is false when PATH has no
// brigade. inTime is false when the call did not end within brigadeWait
// and was ended. Every call that Tally makes to brigade is made here:
// with an argument array and no shell, with the variables of
// brigadeEnvironment and no other, and for at most brigadeWait.
func (a app) brigade(args ...string) (out []byte, found, inTime bool) {
	brigade := lookPath("brigade", a.env("PATH"))
	if brigade == "" {
		return nil, false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), brigadeWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, brigade, args...)
	cmd.Env = []string{}
	for _, name := range brigadeEnvironment {
		if value := a.env(name); value != "" {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	// The child has a process group of its own, and at the end of the wait
	// the whole group is killed, so that nothing it started stays alive.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	answerBytes := &capped{max: maxAnswerBytes}
	cmd.Stdout = answerBytes
	_ = cmd.Run()
	return answerBytes.data, true, ctx.Err() == nil
}

// maxAnswerBytes caps what Tally keeps of an answer of brigade. A longer
// answer is cut, and is then no JSON.
const maxAnswerBytes = 8 << 20

// capped keeps the first max bytes that are written to it.
type capped struct {
	data []byte
	max  int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - len(c.data); room > 0 {
		c.data = append(c.data, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// lookPath finds a program in the directories of a PATH value. It gives ""
// when there is none. An entry that is no absolute path is passed over, so
// that a program of the current directory is never run.
func lookPath(name, path string) string {
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		if fi, err := os.Stat(candidate); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return ""
}

func (a app) status(asJSON bool) int {
	id, dir, code, ok := a.session()
	if !ok {
		return code
	}
	s, err := dir.Load(id)
	if err != nil {
		return a.fail(err)
	}
	if s == nil {
		s = &state.Session{SessionID: id}
	}
	if asJSON {
		return a.printJSON(struct {
			SessionID string                `json:"session_id"`
			On        []state.WorkItem      `json:"on"`
			Sums      map[string]*state.Sum `json:"sums"`
		}{id, orEmpty(s.On), orNoSums(s.Sums)})
	}
	fmt.Fprintln(a.stdout, onLine(s.On))
	on := map[string]bool{}
	for _, item := range s.On {
		on[strconv.FormatInt(item.Number, 10)] = true
	}
	a.printSums(s.Sums, on)
	fmt.Fprintln(a.stdout, lastLine)
	return exitOK
}

func (a app) report(words []string, asJSON bool) int {
	nums, ok := numbers(words)
	if !ok {
		return a.usage()
	}
	sessions, code, ok := a.sessions()
	if !ok {
		return code
	}
	rows := state.Rows(sessions)
	if len(nums) == 1 {
		// The report of one work item has nothing of Claude Code's own
		// total. The total is a session's, and no part of it is a work
		// item's.
		var one []state.Row
		for _, row := range rows {
			if row.Number != nil && *row.Number == nums[0] {
				one = append(one, row)
			}
		}
		rows = one
		if len(rows) == 0 && !asJSON {
			fmt.Fprintf(a.stdout, "%d: nothing counted\n%s\n", nums[0], lastLine)
			return exitOK
		}
		if asJSON {
			// A list with no row prints as `[]`: json/v2 writes a nil slice so.
			return a.printJSON(struct {
				Rows []state.Row `json:"rows"`
			}{rows})
		}
		return a.printRows(rows)
	}
	own := ownTotals(sessions)
	if asJSON {
		return a.printJSON(struct {
			Rows       []state.Row `json:"rows"`
			ClaudeCode ownTotal    `json:"claude_code"`
		}{rows, own})
	}
	for i, name := range rowNames(rows) {
		a.printEntry(name, rows[i].Seconds, rows[i].Models)
	}
	a.printOwnTotal(own)
	fmt.Fprintln(a.stdout, lastLine)
	return exitOK
}

// rows gives the rows of the machine: what all its sessions added to each
// work item. ok is false, with the line printed, when Tally's directory
// cannot be read.
func (a app) rows() (rows []state.Row, code int, ok bool) {
	sessions, code, ok := a.sessions()
	if !ok {
		return nil, code, false
	}
	return state.Rows(sessions), exitOK, true
}

// sessions gives the session files of the machine, for a report, with the
// ended sessions brought up to date first. ok is false, with the line
// printed, when Tally's directory cannot be read.
func (a app) sessions() (sessions []*state.Session, code int, ok bool) {
	dir, err := state.In(a.env("HOME"))
	if err != nil {
		return nil, a.fail(err), false
	}
	sessions, leftOut, err := dir.All()
	if err != nil {
		return nil, a.fail(err), false
	}
	if a.readEnded(dir, sessions) {
		if sessions, leftOut, err = dir.All(); err != nil {
			return nil, a.fail(err), false
		}
	}
	for _, name := range leftOut {
		fmt.Fprintf(a.stderr, "tally: left out %s: it is no session file of this version\n", name)
	}
	return sessions, exitOK, true
}

// readEnded brings the ended sessions up to date, for every form of `tally
// report`. At `/clear` Claude Code appends its own total to a transcript
// after the session's last hook has run. So a report reads an ended
// session one time more when its transcript is larger than the offset that
// its file holds. The reading is a hook's reading under the session's
// lock, with no turn rule. What it counts goes to the work items the
// session was on.
//
// It does not wait for a lock, and it prints no line. When another
// process holds the lock, or the transcript cannot be read, the next
// report tries again. A reading that changes nothing writes no file: a
// last line with no newline stays unread. done says that a session's file
// was written.
func (a app) readEnded(dir state.Dir, sessions []*state.Session) (done bool) {
	grown := func(s *state.Session) bool {
		if s.EndedAt.IsZero() || s.TranscriptPath == "" {
			return false
		}
		fi, err := os.Lstat(s.TranscriptPath)
		return err == nil && fi.Mode().IsRegular() && fi.Size() > s.Files[s.TranscriptPath].Offset
	}
	for _, s := range sessions {
		if !grown(s) {
			continue
		}
		err := dir.UpdateNow(s.SessionID, func(s *state.Session, isNew bool) error {
			// The file can have changed before the lock was taken: a hook
			// of the session ran, or another report read it.
			if isNew || !grown(s) {
				return errNothingToRead
			}
			before, _ := json.Marshal(s, json.Deterministic(true))
			if _, err := s.Read(s.TranscriptPath, a.now()); err != nil {
				return err
			}
			if after, _ := json.Marshal(s, json.Deterministic(true)); bytes.Equal(before, after) {
				return errNothingToRead
			}
			return nil
		})
		done = done || err == nil
	}
	return done
}

// errNothingToRead ends a late reading that has nothing to do, so that the
// session's file is not written.
var errNothingToRead = errors.New("nothing to read")

// printRows prints what `tally report` prints: each row, then the last
// line.
func (a app) printRows(rows []state.Row) int {
	for i, name := range rowNames(rows) {
		a.printEntry(name, rows[i].Seconds, rows[i].Models)
	}
	fmt.Fprintln(a.stdout, lastLine)
	return exitOK
}

// shortID is how many characters of an id a row's name shows.
const shortID = 8

// rowNames gives each row's name as it is printed. A number with one row
// is the number alone. A number with several rows names each by the first
// characters of its id, `346 (id 9f3c1a20)`, and the row with no id as
// `346 (id not known)`; an id whose first characters are those of another
// id of the same number prints whole.
func rowNames(rows []state.Row) []string {
	short := func(id string) string { return id[:min(shortID, len(id))] }
	names := make([]string, len(rows))
	for i, row := range rows {
		if row.Number == nil {
			names[i] = "no work item"
			continue
		}
		names[i] = strconv.FormatInt(*row.Number, 10)
		var others []string
		for j, other := range rows {
			if j != i && other.Number != nil && *other.Number == *row.Number {
				others = append(others, other.ID)
			}
		}
		switch {
		case len(others) == 0:
		case row.ID == "":
			names[i] += " (id not known)"
		default:
			id := short(row.ID)
			for _, other := range others {
				if other != "" && short(other) == id {
					id = row.ID
				}
			}
			names[i] += " (id " + id + ")"
		}
	}
	return names
}

func (a app) printJSON(v any) int {
	data, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.stdout, "%s\n", data)
	return exitOK
}

func orEmpty(on []state.WorkItem) []state.WorkItem {
	if on == nil {
		return []state.WorkItem{}
	}
	return on
}

func orNoSums(sums map[string]*state.Sum) map[string]*state.Sum {
	if sums == nil {
		return map[string]*state.Sum{}
	}
	return sums
}

// onLine is the line that says what a session is on.
func onLine(on []state.WorkItem) string {
	if len(on) == 0 {
		return "on: nothing"
	}
	parts := make([]string, len(on))
	for i, item := range on {
		parts[i] = strconv.FormatInt(item.Number, 10)
	}
	return "on: " + strings.Join(parts, ", ")
}

// printSums prints, for each work item, its time and then one line for
// each model. on marks the work items the session is on.
func (a app) printSums(sums map[string]*state.Sum, on map[string]bool) {
	for _, key := range state.Keys(sums) {
		sum := sums[key]
		if sum == nil {
			continue
		}
		name := key
		if key == state.NoWorkItem {
			name = "no work item"
		}
		if on[key] {
			name += " (on)"
		}
		a.printEntry(name, sum.Seconds, sum.Models)
	}
}

// printEntry prints one work item's time, and then one line for each
// model.
func (a app) printEntry(name string, seconds int64, counts map[string]reader.Counts) {
	fmt.Fprintf(a.stdout, "%s: %s\n", name, duration(seconds))
	a.printModels(counts)
}

// printModels prints one line for each model.
func (a app) printModels(counts map[string]reader.Counts) {
	models := make([]string, 0, len(counts))
	for model := range counts {
		models = append(models, model)
	}
	sortModels(models)
	for _, model := range models {
		fmt.Fprintf(a.stdout, "  %s\n", modelLine(model, counts[model]))
	}
}

func modelLine(model string, c reader.Counts) string {
	line := modelName(model) + ": " + thousands(c.Calls) + " calls"
	if c.FastCalls != 0 {
		line += ", fast calls " + thousands(c.FastCalls)
	}
	written := plus(plus(c.CacheWrite5m, c.CacheWrite1h), c.CacheWriteUnsplit)
	return line + ", input " + thousands(c.Input) + ", output " + thousands(c.Output) +
		", cache read " + thousands(c.CacheRead) + ", cache write " + thousands(written)
}

// duration prints seconds as hours and minutes: `1 h 5 min`, `5 min`, and
// `0 min` under a minute.
func duration(seconds int64) string {
	minutes := seconds / 60
	if minutes < 60 {
		return strconv.FormatInt(minutes, 10) + " min"
	}
	return strconv.FormatInt(minutes/60, 10) + " h " + strconv.FormatInt(minutes%60, 10) + " min"
}

// thousands prints a count in full, with a thousands separator. A number
// below 0 has its sign in front.
func thousands(n int64) string {
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	if n < 0 {
		b.WriteByte('-')
		digits = digits[1:]
	}
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}
