// Package state keeps what Tally counted for one session: the work items
// the session is on, the open turn, the sums by work item and where the
// reader stopped in each file. One file holds one session,
// `$HOME/.local/state/tally/sessions/<key>.json`.
//
// The file is private (mode 0600 in a directory of mode 0700), written
// whole and atomically, and changed only under the session's lock, because
// a hook and a command can run at once. No symlink is followed and no file
// over MaxFileBytes is read. The private write and the capped read come
// from Brigade's removed build (appshapes/brigade at 57b659c8,
// internal/adapterkit and internal/harness/usage).
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/appshapes/tally/internal/reader"
)

// Version is the "v" of a session file this build reads and writes.
const Version = 1

// MaxFileBytes caps a session file. A file in the state costs up to
// reader.MaxLastIDs ids, so a session with thousands of subagent files
// stays under it.
const MaxFileBytes = 8 << 20

// LockWait is how long a writer waits for a session's lock. A hook has ten
// seconds in all.
const LockWait = 5 * time.Second

// lockRetry is how often a waiting writer tries the lock again. It is a
// variable for the tests.
var lockRetry = 5 * time.Millisecond

// lockWait is LockWait, as a variable for the tests.
var lockWait = LockWait

// The errors of this package. Their text names no path.
var (
	// ErrNoHome: HOME is not set, so Tally has no place for its files.
	ErrNoHome = errors.New("HOME is not set")
	// ErrNotPrivate: a symbolic link or a file is in the place of one of
	// Tally's directories, or a symbolic link in the place of a file.
	ErrNotPrivate = errors.New("a symbolic link or a file is in the place of Tally's own")
	// ErrNotASession: the file is no session file of this build: no JSON,
	// another "v", another session than its name, a negative number in
	// its sums, its hours or in Claude Code's total, a sum under a key that
	// is no work item's number, an hour that is none, an entry of `on`
	// whose number is not over 0, or over the cap.
	ErrNotASession = errors.New("not a session file of this version")
	// ErrLocked: another process held the session's lock for LockWait.
	ErrLocked = errors.New("timed out waiting for the session's lock")
)

// WorkItem is one work item a session is on.
type WorkItem struct {
	Number int64 `json:"number"`
	// ID is the work item's id on the board, or empty when Brigade did not
	// give one.
	ID string `json:"id"`
}

// Turn is the open turn of a session. A file of an earlier build can have
// a member `waiting` here; it is passed over.
type Turn struct {
	StartedAt time.Time `json:"started_at"`
	// WaitedMS is the time, in milliseconds, that tool calls of this turn
	// waited for a person. It is taken out when the turn is closed or cut.
	WaitedMS int64 `json:"waited_ms,omitzero"`
}

// Sum is what a session added to one work item.
type Sum struct {
	// ID is the work item's id on its board. A machine can hold the boards
	// of two teams, and both can have one number: the id tells their sums
	// apart. It is empty when Brigade gave none, in a file that was written
	// before a sum kept it, and always for "no work item". A sum that has
	// an id keeps it.
	ID      string                   `json:"id,omitzero"`
	Seconds int64                    `json:"seconds"`
	Models  map[string]reader.Counts `json:"models"`
}

// MaxIDBytes is the most characters an id has.
const MaxIDBytes = 64

// ValidID says if a text can be a work item's id: 1 to MaxIDBytes
// characters, each one a digit, a letter `a` to `z` or `A` to `Z`, `-` or
// `_`. Brigade's ids are 16 hex digits; the rule is wider so that another
// form does not break Tally, and narrow enough that an id can be printed.
func ValidID(id string) bool {
	if len(id) < 1 || len(id) > MaxIDBytes {
		return false
	}
	for i := 0; i < len(id); i++ {
		switch c := id[i]; {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// sumKey is the key of a work item's sum: its number.
func sumKey(number int64) string { return strconv.FormatInt(number, 10) }

// keyNumber gives the number that a key of the sums names. ok is false for
// a key that sumKey does not write: "no work item" too.
func keyNumber(key string) (number int64, ok bool) {
	n, err := strconv.ParseInt(key, 10, 64)
	if err != nil || n <= 0 || sumKey(n) != key {
		return 0, false
	}
	return n, true
}

// Session is one session's file.
type Session struct {
	V         int    `json:"v"`
	SessionID string `json:"session_id"`
	// Unread marks a file that a command made. A command has no transcript
	// path, so the first hook that sees the mark sets each file's offset
	// to its size, and nothing before that is counted.
	Unread bool `json:"unread,omitzero"`
	// FromStart says that Tally counted the session from its start: the
	// hook SessionStart with the source `startup` or `clear` made the file.
	// It is set at no other time, and a file that has it keeps it. Only
	// such a file keeps Claude Code's own total.
	FromStart bool `json:"from_start,omitzero"`
	// TranscriptPath is the transcript a hook was handed.
	TranscriptPath string `json:"transcript_path,omitzero"`
	// CountedFrom is the time, in whole seconds, at which a hook made the
	// file or gave a file that a command made its baseline. A record that
	// is older is of a session before this one, and is passed over.
	CountedFrom time.Time `json:"counted_from,omitzero"`
	// StoppedAt is the time of the last Stop that closed a turn or found
	// none, moved forward by the waits read since. A Stop that another
	// plugin's hook turned back counts from it.
	StoppedAt time.Time `json:"stopped_at,omitzero"`
	// EndedAt is the time, in whole seconds, of the hook SessionEnd. The
	// hooks SessionStart and UserPromptSubmit take it away. A report reads
	// an ended session once more when its transcript has grown.
	EndedAt time.Time                   `json:"ended_at,omitzero"`
	Files   map[string]reader.FileState `json:"files"`
	On      []WorkItem                  `json:"on"`
	Turn    *Turn                       `json:"turn,omitzero"`
	// LastRecordAt is the newest timestamp of any record read so far.
	LastRecordAt time.Time `json:"last_record_at,omitzero"`
	// Sums has what was added to each work item, by its number. The key ""
	// is "no work item".
	Sums map[string]*Sum `json:"sums"`
	// Hours has the tokens of the same calls by the clock hour, in UTC, of
	// the record that each was counted from (reader.HourLayout). They are
	// the session's and name no work item. A file from before Tally kept
	// them has none, and its earlier calls stay in no hour.
	Hours map[string]reader.Total `json:"hours,omitempty"`
	// ClaudeCode is Claude Code's own total for the session, from the
	// newest record of it that a reading met. It is nil when there is none.
	ClaudeCode *ClaudeCode `json:"claude_code,omitzero"`
}

// ClaudeCode is what Claude Code itself counted for a whole session, by
// model, and the cost it states for it. Nothing else of its record is kept:
// no duration, no line count.
type ClaudeCode struct {
	Models map[string]reader.Total `json:"models"`
	// CostUSD is nil when the record states no whole cost.
	CostUSD *float64 `json:"cost_usd,omitzero"`
}

// Dir is Tally's data directory.
type Dir struct{ root string }

// In gives the data directory under a home directory. It makes nothing.
func In(home string) (Dir, error) {
	if home == "" {
		return Dir{}, ErrNoHome
	}
	return Dir{root: filepath.Join(home, ".local", "state", "tally")}, nil
}

func (d Dir) sessions() string { return filepath.Join(d.root, "sessions") }

// Key is the name of a session's file, without its ending: the first 32
// hex digits of the SHA-256 of the session id.
func Key(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:])[:32]
}

func (d Dir) path(sessionID string) string {
	return filepath.Join(d.sessions(), Key(sessionID)+".json")
}

// ensure makes the directories `tally` and `sessions` with mode 0700. A
// parent it has to make is made 0700 too; one that is there is left as it
// is. A symbolic link or a file in the place of `tally` or `sessions` is
// refused, and one of them with another mode is set to 0700.
func (d Dir) ensure() error {
	if err := os.MkdirAll(filepath.Dir(d.root), 0o700); err != nil {
		return fmt.Errorf("make the parent of Tally's directory: %w", bare(err))
	}
	for _, dir := range []string{d.root, d.sessions()} {
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("make one of Tally's directories: %w", bare(err))
		}
		fi, err := os.Lstat(dir)
		if err != nil {
			return fmt.Errorf("look at one of Tally's directories: %w", bare(err))
		}
		if !fi.IsDir() {
			return ErrNotPrivate
		}
		if fi.Mode().Perm() != 0o700 {
			if err := os.Chmod(dir, 0o700); err != nil {
				return fmt.Errorf("make one of Tally's directories private: %w", bare(err))
			}
		}
	}
	return nil
}

// check refuses a symbolic link or a file in the place of `tally` or
// `sessions`. It makes nothing: a directory that is not there is no fault.
func (d Dir) check() error {
	for _, dir := range []string{d.root, d.sessions()} {
		fi, err := os.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("look at one of Tally's directories: %w", bare(err))
		case !fi.IsDir():
			return ErrNotPrivate
		}
	}
	return nil
}

// Load reads a session's file. It gives nil and no error when there is
// none. It takes no lock: a file is written whole, so a reader sees one
// writer's file or the one before.
func (d Dir) Load(sessionID string) (*Session, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	s, err := readSession(d.path(sessionID))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case s.SessionID != sessionID:
		return nil, ErrNotASession
	}
	return s, nil
}

// Update changes a session's file under the session's lock: it reads the
// file, or makes a new session when there is none, calls change, and
// writes the file. isNew tells change that the session has no file yet.
// When change gives an error, or the file is no session file, nothing is
// written.
func (d Dir) Update(sessionID string, change func(s *Session, isNew bool) error) error {
	return d.update(sessionID, lockWait, change)
}

// UpdateNow is Update that does not wait for the session's lock: when
// another process holds it, it gives ErrLocked at once.
func (d Dir) UpdateNow(sessionID string, change func(s *Session, isNew bool) error) error {
	return d.update(sessionID, 0, change)
}

func (d Dir) update(sessionID string, wait time.Duration, change func(s *Session, isNew bool) error) error {
	if sessionID == "" {
		return errors.New("a session file names its session")
	}
	if err := d.ensure(); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(d.sessions(), Key(sessionID)+".lock"), wait)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := d.Load(sessionID)
	if err != nil {
		return err
	}
	isNew := s == nil
	if isNew {
		s = &Session{V: Version, SessionID: sessionID}
	}
	if err := change(s, isNew); err != nil {
		return err
	}
	return writeSession(d.path(sessionID), s)
}

// All reads every session file of the directory, in the order of their
// names. A file that cannot be read, or that is no session file, is left
// out and named in leftOut, by its name with no path.
func (d Dir) All() (sessions []*Session, leftOut []string, err error) {
	if err := d.check(); err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(d.sessions())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, nil
	case err != nil:
		return nil, nil, fmt.Errorf("list Tally's sessions: %w", bare(err))
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		s, err := readSession(filepath.Join(d.sessions(), name))
		if err != nil || Key(s.SessionID)+".json" != name {
			leftOut = append(leftOut, name)
			continue
		}
		sessions = append(sessions, s)
	}
	return sessions, leftOut, nil
}

// readPrivate reads one of Tally's files: a regular file, no symlink, of at
// most MaxFileBytes.
func readPrivate(path string) ([]byte, error) {
	// O_NOFOLLOW refuses a symlink in the file's place. O_NONBLOCK makes
	// the open of a FIFO return at once.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fs.ErrNotExist
	case errors.Is(err, syscall.ELOOP):
		return nil, ErrNotPrivate
	case err != nil:
		return nil, fmt.Errorf("open a session file: %w", bare(err))
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("look at a session file: %w", bare(err))
	}
	if !fi.Mode().IsRegular() {
		return nil, ErrNotPrivate
	}
	if fi.Size() > MaxFileBytes {
		return nil, ErrNotASession
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read a session file: %w", bare(err))
	}
	if len(data) > MaxFileBytes {
		return nil, ErrNotASession
	}
	return data, nil
}

// readSession reads one session file: a file of readPrivate that holds a
// session of this version.
func readSession(path string) (*Session, error) {
	data, err := readPrivate(path)
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil || s.V != Version || s.SessionID == "" {
		return nil, ErrNotASession
	}
	// An id that is no id is read as none: the file is no error. A number
	// that is not over 0 is no work item's: Tally writes no such entry.
	for i := range s.On {
		if s.On[i].Number <= 0 {
			return nil, ErrNotASession
		}
		if !ValidID(s.On[i].ID) {
			s.On[i].ID = ""
		}
	}
	for key, sum := range s.Sums {
		if _, ok := keyNumber(key); !ok && key != NoWorkItem {
			return nil, ErrNotASession
		}
		if sum == nil {
			continue
		}
		if key == NoWorkItem || !ValidID(sum.ID) {
			sum.ID = ""
		}
		if sum.Seconds < 0 {
			return nil, ErrNotASession
		}
		for _, c := range sum.Models {
			if c.Calls < 0 || c.Input < 0 || c.Output < 0 || c.CacheRead < 0 || c.CacheWrite5m < 0 ||
				c.CacheWrite1h < 0 || c.CacheWriteUnsplit < 0 || c.FastCalls < 0 {
				return nil, ErrNotASession
			}
		}
	}
	for hour, t := range s.Hours {
		if at, err := time.Parse(reader.HourLayout, hour); err != nil || at.Format(reader.HourLayout) != hour ||
			t.Input < 0 || t.Output < 0 || t.CacheRead < 0 || t.CacheWrite < 0 {
			return nil, ErrNotASession
		}
	}
	if s.ClaudeCode != nil {
		if s.ClaudeCode.CostUSD != nil && *s.ClaudeCode.CostUSD < 0 {
			return nil, ErrNotASession
		}
		for _, t := range s.ClaudeCode.Models {
			if t.Input < 0 || t.Output < 0 || t.CacheRead < 0 || t.CacheWrite < 0 {
				return nil, ErrNotASession
			}
		}
	}
	// A sum with no id takes the id that its number has in `on`. A file of
	// the first version holds ids in `on` and none in its sums, and a
	// session mostly ends with its work items still on.
	for _, item := range s.On {
		if sum := s.Sums[sumKey(item.Number)]; sum != nil && sum.ID == "" {
			sum.ID = item.ID
		}
	}
	return &s, nil
}

// WritePage writes the usage page, `report.html` in Tally's directory, as a
// session's file is written, and gives its path. It makes the directory
// when it is not there.
func (d Dir) WritePage(page []byte) (path string, err error) {
	if err := d.ensure(); err != nil {
		return "", err
	}
	path = filepath.Join(d.root, "report.html")
	if err := writePrivate(path, page); err != nil {
		return "", fmt.Errorf("write the page: %w", err)
	}
	return path, nil
}

// writeSession writes a session's file.
func writeSession(path string, s *Session) error {
	if s.Files == nil {
		s.Files = map[string]reader.FileState{}
	}
	if s.On == nil {
		s.On = []WorkItem{}
	}
	if s.Sums == nil {
		s.Sums = map[string]*Sum{}
	}
	data, err := json.Marshal(s, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("write a session file: %w", err)
	}
	if len(data)+1 > MaxFileBytes {
		return errors.New("the session file would be over its cap")
	}
	if err := writePrivate(path, append(data, '\n')); err != nil {
		return fmt.Errorf("write a session file: %w", err)
	}
	return nil
}

// writePrivate writes a file whole and atomically, with mode 0600: a
// temporary file in the same directory, the write, a sync, a rename over
// the file, and a sync of the directory. A reader never sees a part of it,
// and a symbolic link in the file's place is replaced, not followed.
func writePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return bare(err)
	}
	tmp := f.Name()
	fail := func(err error) error {
		_ = f.Close()
		_ = os.Remove(tmp)
		return bare(err)
	}
	if err := f.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := f.Write(data); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return bare(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return bare(err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// lock takes the session's lock: an exclusive flock on a file beside the
// session file, which is never renamed over. It tries every few
// milliseconds for the wait, then gives ErrLocked; with a wait of 0 it
// tries one time. The lock is given back by unlock, or when the process
// ends. The lock file stays.
func lock(path string, wait time.Duration) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, ErrNotPrivate
		}
		return nil, fmt.Errorf("open the session's lock: %w", bare(err))
	}
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("take the session's lock: %w", err)
		}
		if !time.Now().Before(deadline) {
			_ = f.Close()
			return nil, ErrLocked
		}
		time.Sleep(lockRetry)
	}
}

// bare gives the cause of a file error without the path that the os
// package puts before it: an error of this package names no path.
func bare(err error) error {
	if cause := errors.Unwrap(err); cause != nil {
		return cause
	}
	return err
}
