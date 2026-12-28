package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/appshapes/tally/internal/state"
)

// startLine is what the SessionStart hook hands the model: the plan's
// point 30 has these words, and they are its words and no others. A
// skill's description does not make every model run `tally on`; this line
// does (experiment E3).
const startLine = "Tally is installed in this session: it counts the time and the tokens of each work item. When you start work on a work item, first run `tally on <number>` with the Bash tool. Leave it on from turn to turn while the work on it goes on. Run `tally off <number>` only when that work item is finished or landed, or the user moves this session to other work. When you go from one work item to another, run `tally on` for the new one before `tally off` for the old one. Run each `tally` command as a Bash call of its own, never joined to another command."

// maxHookInputBytes caps what a hook reads from stdin. The input of a
// prompt's hook holds the whole prompt.
const maxHookInputBytes = 8 << 20

// The events, in Claude Code's own spelling.
const (
	eventSessionStart     = "SessionStart"
	eventUserPromptSubmit = "UserPromptSubmit"
	eventStop             = "Stop"
	eventSubagentStop     = "SubagentStop"
	eventSessionEnd       = "SessionEnd"
	// eventLimits is no event of Claude Code's: the plugin's hooks module
	// hands on the limits of the member's subscription with it.
	eventLimits = "Limits"
)

// hookInput is what a hook reads of its input. The decoder passes over
// every other member.
// Each member is kept as it is written and decoded apart, so that a member
// of a shape the hook does not know does not lose the hook, and so that a
// text that is no valid UTF-8 is seen as it is.
type hookInput struct {
	SessionID      jsontext.Value `json:"session_id"`
	TranscriptPath jsontext.Value `json:"transcript_path"`
	// Source is a SessionStart's: startup, resume, clear or compact.
	Source jsontext.Value `json:"source"`
	// BackgroundTasks is a Stop's, and so is StopHookActive: another
	// plugin's hook turned the Stop before this one back.
	BackgroundTasks jsontext.Value `json:"background_tasks"`
	StopHookActive  jsontext.Value `json:"stop_hook_active"`
}

// lenientInput is how a hook's input is decoded: a text that is no valid
// UTF-8 elsewhere in it, such as in the prompt, does not lose the hook.
var lenientInput = json.JoinOptions(jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))

// text gives a member that is a JSON string of valid UTF-8. ok is false
// for any other member: such a text could not be written into the
// session file and read back.
func text(v jsontext.Value) (s string, ok bool) {
	if len(v) == 0 || v.Kind() != '"' || !utf8.Valid(v) || json.Unmarshal(v, &s) != nil {
		return "", false
	}
	return s, true
}

// backgroundTasks gives the tasks of a Stop's input. A member, or one
// task, of a shape the hook does not know is passed over.
func backgroundTasks(v jsontext.Value) []state.Task {
	var raw []jsontext.Value
	if len(v) == 0 || json.Unmarshal(v, &raw, lenientInput) != nil {
		return nil
	}
	var tasks []state.Task
	for _, one := range raw {
		var task state.Task
		if json.Unmarshal(one, &task, lenientInput) == nil {
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// hook is `tally hook <event>`: what Claude Code runs at each of the five
// events. It reads the hook's JSON from stdin, reads the transcript, and
// applies the event's turn rule, all under the session's lock.
//
// A hook's stdout is the harness's. Only the SessionStart hook prints
// there, and only what the harness reads: one JSON object that hands the
// model the start line. A hook never fails a turn: it always exits 0. On
// an error it writes one line to stderr and changes nothing, so the next
// event counts what this one could not.
func (a app) hook(words []string) (code int) {
	event := ""
	if len(words) == 1 {
		event = words[0]
	}
	var on []state.WorkItem
	defer func() {
		// A fault in Tally is one line too, never a failed turn.
		if recover() != nil {
			fmt.Fprintf(a.stderr, "tally: hook %s: a fault in Tally; nothing was changed\n", event)
			on, code = nil, exitOK
		}
		if event == eventSessionStart {
			a.sayStartLine(on)
		}
	}()
	on, err := a.runHook(event)
	if err != nil {
		fmt.Fprintf(a.stderr, "tally: hook %s: %v\n", event, err)
		on = nil
	}
	return exitOK
}

// sayStartLine prints what the SessionStart hook hands the model: the
// start line and, when the session is on work items, a sentence that
// names them, because after a compaction or a resume the model may no
// longer know what it turned on. It is printed also when the hook's
// reading failed, then with no such sentence.
func (a app) sayStartLine(on []state.WorkItem) {
	text := startLine
	if len(on) > 0 {
		text += " It is on now: " + strings.TrimPrefix(onLine(on), "on: ") + "."
	}
	var out struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	out.HookSpecificOutput.HookEventName = eventSessionStart
	out.HookSpecificOutput.AdditionalContext = text
	if data, err := json.Marshal(out); err == nil {
		fmt.Fprintf(a.stdout, "%s\n", data)
	}
}

// runHook does the hook's work, and gives the work items the session is
// on after it.
func (a app) runHook(event string) (on []state.WorkItem, err error) {
	switch event {
	case eventSessionStart, eventUserPromptSubmit, eventStop, eventSubagentStop, eventSessionEnd, eventLimits:
	default:
		return nil, errors.New("it is none of the five events")
	}
	data, err := io.ReadAll(io.LimitReader(a.stdin, maxHookInputBytes+1))
	if err != nil {
		return nil, errors.New("the input cannot be read")
	}
	if len(data) > maxHookInputBytes {
		return nil, errors.New("the input is over its cap")
	}
	if event == eventLimits {
		return nil, a.takeLimits(data)
	}
	var in hookInput
	if err := json.Unmarshal(data, &in, lenientInput); err != nil {
		return nil, errors.New("the input is no JSON")
	}
	sessionID, okID := text(in.SessionID)
	transcript, okPath := text(in.TranscriptPath)
	if !okID || !okPath || sessionID == "" || transcript == "" {
		return nil, errors.New("the input has no session_id or no transcript_path that is a text")
	}
	source, _ := text(in.Source)
	tasks := backgroundTasks(in.BackgroundTasks)
	// Any shape of the member but true is false.
	turnedBack := string(in.StopHookActive) == "true"
	dir, err := state.In(a.env("HOME"))
	if err != nil {
		return nil, err
	}
	var leftOut []string
	err = dir.Update(sessionID, func(s *state.Session, isNew bool) error {
		// The reading comes first, then the turn rule.
		now := a.now()
		if isNew {
			// A session with no file has no reading yet: what it spent
			// before now is no work item's.
			leftOut = s.Baseline(transcript, now)
			// A session that starts, or starts again after a clear, has
			// spent nothing before now: Tally counts it from its start. With
			// no baseline it does not: a later hook then makes the baseline,
			// and the calls before that hook are not counted.
			s.FromStart = !s.Unread && event == eventSessionStart && (source == "startup" || source == "clear")
		} else {
			var err error
			if leftOut, err = s.Read(transcript, now); err != nil {
				return err
			}
		}
		switch event {
		case eventSessionStart:
			// Only a new process closes a turn that was left open. A
			// compaction can come in the middle of a turn that goes on,
			// and its Stop must still find the turn.
			if source == "startup" || source == "resume" {
				s.Start(now)
			}
			s.GoesOn()
		case eventUserPromptSubmit:
			s.Prompt(now)
			s.GoesOn()
		case eventStop:
			s.Stop(now, tasks, turnedBack)
		case eventSessionEnd:
			s.End(now)
			s.Ended(now)
		}
		on = s.On
		return nil
	})
	for _, path := range leftOut {
		fmt.Fprintf(a.stderr, "tally: hook %s: left out %q: it cannot be read\n", event, filepath.Base(path))
	}
	if err != nil {
		return nil, err
	}
	return on, nil
}

// takeLimits keeps the limits that the hooks module handed on: a list of
// Claude Code's own entries. An entry that Tally does not know is passed
// over.
func (a app) takeLimits(data []byte) error {
	var entries []jsontext.Value
	if err := json.Unmarshal(data, &entries); err != nil {
		return errors.New("the input is no list")
	}
	limits := map[string]state.Limit{}
	for _, entry := range entries {
		var in struct {
			Kind        string    `json:"kind"`
			PercentUsed *float64  `json:"percentUsed"`
			ResetsAt    time.Time `json:"resetsAt"`
		}
		if json.Unmarshal(entry, &in) != nil || in.PercentUsed == nil || in.Kind != state.FiveHours && in.Kind != state.Week {
			continue
		}
		if l := (state.Limit{PercentUsed: *in.PercentUsed, ResetsAt: in.ResetsAt, ReadAt: a.now().UTC()}); l.Valid() {
			limits[in.Kind] = l
		}
	}
	if len(limits) == 0 {
		return nil
	}
	dir, err := state.In(a.env("HOME"))
	if err != nil {
		return err
	}
	return dir.SetLimits(limits)
}
