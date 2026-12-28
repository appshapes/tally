package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Step 5a. The launcher, `plugin/bin/tally`: a POSIX sh script that runs a
// developer's binary, or the binary of the release, fetched one time and
// checked. The tests run the script itself as `/bin/sh <the script>`, in a
// copy of `plugin/bin` with a VERSION and a checksums.txt of their own.
// Each test has a HOME of its own. Its PATH is one directory: stand-ins
// for `curl` and `uname`, and the few tools the script needs.

// theBinary is what stands in for the release's binary: it prints its
// arguments and its stdin, and exits 7.
const theBinary = "#!/bin/sh\nprintf 'the binary ran:'\nfor a in \"$@\"; do printf ' [%s]' \"$a\"; done\nprintf '\\n'\ncat\nexit 7\n"

// theDevBinary stands in for a developer's build, and exits 9.
const theDevBinary = "#!/bin/sh\nprintf 'the developer binary ran:'\nfor a in \"$@\"; do printf ' [%s]' \"$a\"; done\nprintf '\\n'\ncat\nexit 9\n"

// standInCurl writes down each call, waits while `$HOME/curl-wait` is
// there, fails when `$HOME/curl-fail` is there, and else writes
// `$HOME/curl-body` to the file that `-o` names. It prints a line on each
// of its two streams: the launcher passes nothing of curl's on.
const standInCurl = `#!/bin/sh
printf '%s\n' "$*" >> "$HOME/curl-calls"
echo "a line of curl on stdout"
echo "a line of curl on stderr" >&2
while [ -e "$HOME/curl-wait" ]; do sleep 1; done
[ -e "$HOME/curl-fail" ] && exit 22
out=
prev=
for a in "$@"; do
  [ "$prev" = -o ] && out=$a
  prev=$a
done
cat "$HOME/curl-body" > "$out"
`

const standInUname = "#!/bin/sh\ncat \"$HOME/uname\"\n"

const notReleased = "tally: not released: run make dev-on in a checkout of the repository\n"

type launcher struct {
	t *testing.T
	// home is HOME, bin the copy of plugin/bin, tools the one directory of
	// PATH, and script the launcher in bin.
	home, bin, tools, script string
	// env is what the launcher gets, and nothing else.
	env map[string]string
	// pid is the process of the launcher that was started last. It has a
	// process group of its own.
	pid int
	// shell runs the script: `/bin/sh` when it is empty.
	shell string
	// last is the start of the launcher that was made last.
	last *launcherStart
}

// shells gives the shells of this machine that a test runs the launcher
// with: `/bin/sh`, and `/bin/dash` where it is another program. On macOS
// `/bin/sh` is bash, which runs an EXIT trap also when a signal ends it;
// dash, the `/bin/sh` of Debian and Ubuntu, does not.
func shells() []string {
	list := []string{"/bin/sh"}
	sh, _ := filepath.EvalSymlinks("/bin/sh")
	if dash, err := filepath.EvalSymlinks("/bin/dash"); err == nil && dash != sh {
		list = append(list, "/bin/dash")
	}
	return list
}

// newLauncher is a copy of the launcher with this version, on a machine
// that says `Darwin arm64`, with a release whose binary is theBinary.
func newLauncher(t *testing.T, version string) *launcher {
	t.Helper()
	root := t.TempDir()
	l := &launcher{t: t, home: filepath.Join(root, "home"), bin: filepath.Join(root, "plugin", "bin"), tools: filepath.Join(root, "tools")}
	for _, dir := range []string{l.home, l.bin, l.tools} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "plugin", "bin", "tally"))
	if err != nil {
		t.Fatal(err)
	}
	l.script = filepath.Join(l.bin, "tally")
	l.write(l.script, string(script), 0o755)
	l.write(filepath.Join(l.bin, "VERSION"), version+"\n", 0o644)
	l.checksums("tally_" + version + "_darwin_arm64")
	// The tools the script runs, and no other: the PATH is this one directory.
	for _, tool := range launcherTools {
		l.tool(tool)
	}
	if _, err := realTool("shasum"); err == nil {
		l.tool("shasum")
	} else {
		l.tool("sha256sum")
	}
	l.write(filepath.Join(l.tools, "curl"), standInCurl, 0o755)
	l.write(filepath.Join(l.tools, "uname"), standInUname, 0o755)
	l.write(filepath.Join(l.home, "uname"), "Darwin arm64\n", 0o600)
	l.write(filepath.Join(l.home, "curl-body"), theBinary, 0o600)
	l.env = map[string]string{"HOME": l.home, "PATH": l.tools}
	return l
}

func (l *launcher) write(path, body string, mode os.FileMode) {
	l.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		l.t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		l.t.Fatal(err)
	}
}

// launcherTools are the tools the launcher runs, besides `curl`, `uname`
// and the one of `shasum` and `sha256sum` that the machine has.
var launcherTools = []string{"awk", "cat", "chmod", "find", "mkdir", "mktemp", "mv", "readlink", "rm", "rmdir", "sleep"}

// systemFolders are the folders a system keeps its own tools in: what
// `getconf PATH` prints on macOS, in that order. Debian and Ubuntu name
// the first two.
var systemFolders = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

// systemTool gives the path of a tool in the first of systemFolders that
// holds it, and nothing where none of them does.
func systemTool(name string) string {
	for _, dir := range systemFolders {
		path := filepath.Join(dir, name)
		if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return path
		}
	}
	return ""
}

// realTool gives the path of a real tool of this machine: the system's
// own, and the first on the PATH of whoever runs the tests only where the
// system's folders hold none.
//
// That PATH is not asked first, because a stand-in can be first on it, and
// a stand-in finds the tool behind it by reading the PATH. The launcher's
// PATH is one directory, so there is nothing behind it there. Claude Code
// puts such a check before `rm` for the commands of a session. A test that
// took it for the real rm and called it from rmThatSignals saw the check
// find that stand-in as the next rm, which called the check again: it
// stopped after 200 calls, with the signal sent 200 times and nothing
// removed (work item 595).
func realTool(name string) (string, error) {
	if path := systemTool(name); path != "" {
		return path, nil
	}
	return exec.LookPath(name)
}

// tool puts a real tool of this machine on the launcher's PATH.
func (l *launcher) tool(name string) {
	l.t.Helper()
	path, err := realTool(name)
	if err != nil {
		l.t.Fatalf("this machine has no %s", name)
	}
	if err := os.Symlink(path, filepath.Join(l.tools, name)); err != nil {
		l.t.Fatal(err)
	}
}

// checksums writes a checksums.txt that names theBinary under these file
// names.
func (l *launcher) checksums(assets ...string) {
	l.t.Helper()
	sum := sha256.Sum256([]byte(theBinary))
	var lines string
	for _, asset := range assets {
		lines += hex.EncodeToString(sum[:]) + "  " + asset + "\n"
	}
	l.write(filepath.Join(l.bin, "checksums.txt"), lines, 0o644)
}

func (l *launcher) place(version string) string {
	return filepath.Join(l.home, ".local", "state", "tally", "bin", version, "tally")
}

func (l *launcher) lock(version string) string {
	return filepath.Join(l.home, ".local", "state", "tally", "bin", version+".lock")
}

// warm puts the release's binary into its place.
func (l *launcher) warm(version string) {
	l.t.Helper()
	l.write(l.place(version), theBinary, 0o700)
}

// curlCalls gives the calls that the stand-in for curl wrote down.
func (l *launcher) curlCalls() []string {
	data, _ := os.ReadFile(filepath.Join(l.home, "curl-calls"))
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

type launched struct {
	code           int
	stdout, stderr string
}

// launcherStart is one start of the launcher.
type launcherStart struct {
	t    *testing.T
	args []string
	// group is the launcher's process group: the launcher is its leader.
	group int
	// pipe is the read end of a pipe. The launcher gets the write end as
	// its file 3, and each process that it starts gets it from it. No
	// process writes to it. So the read end comes to its end when the last
	// of them is gone: a test knows that moment with no clock. A process
	// that is ended and that its parent did not collect holds no file, so
	// it does not count.
	pipe *os.File
	// collect waits for the launcher's own process, one time, and gives
	// what it gave.
	collect func() (launched, bool, error)
}

// look reads the pipe one time, and does not wait. It says what it saw:
// the pipe's end, which is no process left; or a process that still holds
// the pipe; or an error of the look itself, which is neither. A read
// deadline that has passed is such an error: the read is then not made.
func (s *launcherStart) look() (ended bool, err error) {
	conn, err := s.pipe.SyscallConn()
	if err != nil {
		return false, err
	}
	var read bool
	var saw error
	err = conn.Read(func(fd uintptr) bool {
		read = true
		var buf [64]byte
		for {
			n, err := syscall.Read(int(fd), buf[:])
			// The loop reads again after bytes, and after a signal that
			// came in the read.
			if n > 0 || err == syscall.EINTR {
				continue
			}
			// The pipe's end is a read of nothing with no error.
			ended, saw = n == 0 && err == nil, err
			return true
		}
	})
	switch {
	case err != nil:
		return false, err
	case !read:
		return false, errors.New("the pipe was not read")
	case ended:
		return true, nil
	case saw == syscall.EAGAIN:
		// A process still holds the pipe: the read end does not wait.
		return false, nil
	}
	return false, saw
}

// left says whether the test's end sends KILL to the group: only when the
// look saw a process that holds the pipe. An error of the look is no proof
// that a process is left, so it sends nothing, and the error comes back.
func (s *launcherStart) left() (kill bool, err error) {
	ended, err := s.look()
	return err == nil && !ended, err
}

// untilEnded waits until no process is left of this start: of the launcher
// and of what it started. The minute is a hang catcher and no bound.
func (s *launcherStart) untilEnded(what string) {
	s.t.Helper()
	if err := s.pipe.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		s.t.Fatal(err)
	}
	// The deadline goes away at the end of this wait: a deadline that has
	// passed stops each later look before it reads.
	defer func() { _ = s.pipe.SetReadDeadline(time.Time{}) }()
	var buf [64]byte
	for {
		_, err := s.pipe.Read(buf[:])
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			s.t.Fatalf("it did not come: %s (%v)", what, err)
		}
	}
}

// start starts the launcher as `/bin/sh <script>`. The minute is a hang
// catcher and no bound. The function it gives back waits for the launcher's
// own process. The test's end stops what is left of this start, and
// collects the launcher's process when the test did not.
func (l *launcher) start(script, stdin string, args ...string) func() launched {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	shell := l.shell
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.CommandContext(ctx, shell, append([]string{script}, args...)...)
	cmd.Env = []string{}
	for name, value := range l.env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	// The launcher runs in the home directory: a path that is not absolute
	// is then a path under it.
	cmd.Dir = l.home
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	// When the launcher is ended at the minute, a process that it started
	// can still hold its streams: the wait for them ends too.
	cmd.WaitDelay = 2 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r, w, err := os.Pipe()
	if err != nil {
		cancel()
		l.t.Fatal(err)
	}
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		_ = r.Close()
		cancel()
		l.t.Fatal(err)
	}
	s := &launcherStart{t: l.t, args: args, group: cmd.Process.Pid, pipe: r}
	var once sync.Once
	var got launched
	var waitErr error
	var late bool
	s.collect = func() (launched, bool, error) {
		once.Do(func() {
			waitErr = cmd.Wait()
			late = ctx.Err() != nil
			cancel()
			got = launched{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
		})
		return got, late, waitErr
	}
	l.last = s
	l.pid = s.group
	// The test's end, set here, before a wait: a test that fails in a wait
	// leaves no process. It looks at the pipe by itself, and sends KILL to
	// the group only when the look saw a process that holds the pipe. An
	// error of the look fails the test, and sends nothing. On each path it
	// collects the launcher's process, one time, and closes the pipe: the
	// two are deferred, so a wait that fails after the KILL does not skip
	// them.
	//
	// A small window stays. The last process can end between the look and
	// the KILL. When the test collected the launcher before, the group's
	// number is then free, and another group can get it in that moment.
	l.t.Cleanup(func() {
		defer func() { _ = r.Close() }()
		defer s.collect()
		kill, err := s.left()
		if err != nil {
			l.t.Errorf("the look at the pipe of the launcher %v: %v: no KILL is sent", args, err)
		}
		if kill {
			_ = syscall.Kill(-s.group, syscall.SIGKILL)
			s.untilEnded(fmt.Sprintf("the end of the launcher %v and of what it started, after KILL", args))
		}
	})
	return func() launched {
		l.t.Helper()
		got, err := s.wait()
		if err != nil {
			l.t.Fatal(err)
		}
		return got
	}
}

// wait waits for the launcher's own process.
func (s *launcherStart) wait() (launched, error) {
	got, late, err := s.collect()
	if late {
		return got, fmt.Errorf("the launcher did not come back from %v", s.args)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return got, err
	}
	return got, nil
}

func (l *launcher) run(stdin string, args ...string) launched {
	l.t.Helper()
	return l.start(l.script, stdin, args...)()
}

// until waits for a condition: the minute is a hang catcher and no bound.
func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("it did not come: %s", what)
		}
	}
}

// untilEnded waits until no process is left of the launcher that was
// started last, and of what it started. A test that starts the launcher
// again keeps `l.last` of the start it wants to wait for.
func (l *launcher) untilEnded(what string) {
	l.t.Helper()
	l.last.untilEnded(what)
}

// sleepThatWritesItsCaller puts a stand-in for `sleep` on the launcher's
// PATH. It writes down the process that called it, and its arguments, and
// then is the real sleep. A launcher that waits for a lock calls `sleep 1`:
// so a test knows with no clock that the launcher waits. The stand-in for
// curl that is held calls `sleep` also, so the line names the caller.
func (l *launcher) sleepThatWritesItsCaller() {
	l.t.Helper()
	real, err := realTool("sleep")
	if err != nil {
		l.t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.tools, "sleep")); err != nil {
		l.t.Fatal(err)
	}
	l.write(filepath.Join(l.tools, "sleep"), "#!/bin/sh\nprintf '%s sleep %s\\n' \"$PPID\" \"$*\" >> \"$HOME/sleep-calls\"\nexec \""+real+"\" \"$@\"\n", 0o755)
}

// waits says whether the launcher with this process number called `sleep
// 1`: it is in its wait for a lock.
func (l *launcher) waits(pid int) bool {
	calls, _ := os.ReadFile(filepath.Join(l.home, "sleep-calls"))
	return strings.Contains("\n"+string(calls), fmt.Sprintf("\n%d sleep 1\n", pid))
}

// The test's end sends KILL to a launcher's group only with a proof that a
// process of it is left. A launcher whose processes have all ended: the
// look sees the pipe's end, and nothing is sent. The same start with a read
// deadline that has passed on its pipe: the look does not read, it gives
// its error, and nothing is sent. A launcher whose download still runs: the
// look sees a process that holds the pipe. The test needs no wait.
func TestTheEndOfATestSendsKillOnlyWithAProof(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	l.warm("1.2.3")
	if got := l.run("", "report"); got.code != 7 {
		t.Fatalf("a command with a warm cache: %+v", got)
	}
	ended := l.last
	ended.untilEnded("the end of the command")
	if kill, err := ended.left(); kill || err != nil {
		t.Fatalf("a launcher that has ended: KILL %v, %v", kill, err)
	}
	if err := ended.pipe.SetReadDeadline(time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	kill, err := ended.left()
	// The deadline goes away before the test's end, which looks again.
	if err := ended.pipe.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if kill || err == nil {
		t.Fatalf("a launcher that has ended, with a deadline that has passed: KILL %v, %v: want no KILL, and the look's error", kill, err)
	}

	running := newLauncher(t, "1.2.3")
	running.hold()
	if got := running.run("{}", "hook", "SessionStart"); got.code != 0 {
		t.Fatalf("hook SessionStart on a cold cache: %+v", got)
	}
	if kill, err := running.last.left(); !kill || err != nil {
		t.Fatalf("a launcher whose download runs: KILL %v, %v", kill, err)
	}
}

// hold makes the stand-in for curl wait until the test lets it go. At the
// test's end it is let go in every case, so that no process stays.
func (l *launcher) hold() (letGo func()) {
	l.t.Helper()
	wait := filepath.Join(l.home, "curl-wait")
	l.write(wait, "", 0o600)
	l.t.Cleanup(func() { _ = os.Remove(wait) })
	return func() {
		l.t.Helper()
		if err := os.Remove(wait); err != nil {
			l.t.Fatal(err)
		}
	}
}

// theStartLine is what the binary's SessionStart hook prints for a session
// that is on nothing: the launcher prints the same bytes on a cold cache.
func theStartLine(t *testing.T) string {
	t.Helper()
	w := newWorld(t)
	w.stdin = input(filepath.Join(w.home, "t.jsonl"), `,"source":"startup"`)
	code, stdout, stderr := w.tally("hook", "SessionStart")
	if code != 0 || stderr != "" || startText(t, stdout) != theLine {
		t.Fatalf("the binary's SessionStart hook: exit %d, %q, %q", code, stdout, stderr)
	}
	return stdout
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// The developer's binary: with the pointer, the launcher runs that file
// with the arguments, the stdin and the exit code passed through. A
// pointer that names no absolute path of a regular file that can be run is
// passed over.
func TestLauncherRunsTheDevelopersBinary(t *testing.T) {
	l := newLauncher(t, "0.0.0")
	dev := filepath.Join(l.home, "checkout", "bin", "tally")
	l.write(dev, theDevBinary, 0o755)
	pointer := filepath.Join(l.home, ".local", "state", "tally", "dev-binary")
	l.write(pointer, dev+"\n", 0o600)
	got := l.run("the stdin\n", "report", "--by", "tag", "a b", "*", "")
	if want := "the developer binary ran: [report] [--by] [tag] [a b] [*] []\nthe stdin\n"; got.code != 9 || got.stdout != want || got.stderr != "" {
		t.Fatalf("with the pointer: %+v, want stdout %q and exit 9", got, want)
	}
	// A hook goes to the developer's binary too, and a pointer with no line feed at its end is read.
	l.write(pointer, dev, 0o600)
	if got := l.run("{}", "hook", "Stop"); got.code != 9 || got.stdout != "the developer binary ran: [hook] [Stop]\n{}" {
		t.Fatalf("a hook with the pointer: %+v", got)
	}
	// It comes before the release's binary, also when that one is there.
	released := newLauncher(t, "1.2.3")
	released.warm("1.2.3")
	released.write(filepath.Join(released.home, "dev"), theDevBinary, 0o755)
	released.write(filepath.Join(released.home, ".local", "state", "tally", "dev-binary"), filepath.Join(released.home, "dev")+"\n", 0o600)
	if got := released.run("", "report"); got.code != 9 {
		t.Fatalf("with the pointer and a release's binary: %+v", got)
	}

	// Passed over: the launcher then goes on to the version, which is 0.0.0.
	directory := filepath.Join(l.home, "a-directory")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	noRun := filepath.Join(l.home, "no-run")
	l.write(noRun, theDevBinary, 0o644)
	for name, line := range map[string]string{
		// The two name the developer's binary, from the directory the launcher runs in.
		"a path that is not absolute":         "checkout/bin/tally",
		"a path that begins with a dot":       "./checkout/bin/tally",
		"a file that is not there":            filepath.Join(l.home, "gone"),
		"a directory":                         directory,
		"a file that cannot be run":           noRun,
		"an empty file":                       "",
		"an empty first line":                 "\n" + dev,
		"a first line with a space in front":  " " + dev,
		"a first line with more after a path": dev + " --flag",
	} {
		l.write(pointer, line+"\n", 0o600)
		if got := l.run("", "report"); got.code != 1 || got.stdout != "" || got.stderr != notReleased {
			t.Errorf("a pointer that names %s: %+v", name, got)
		}
		if got := l.run("", "hook", "Stop"); got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Errorf("a pointer that names %s, a hook: %+v", name, got)
		}
	}
	// A symbolic link in the pointer's place is no pointer, and so is a directory.
	if err := os.Remove(pointer); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(l.home, "real-pointer")
	l.write(real, dev+"\n", 0o600)
	if err := os.Symlink(real, pointer); err != nil {
		t.Fatal(err)
	}
	if got := l.run("", "report"); got.code != 1 || got.stderr != notReleased {
		t.Fatalf("a symbolic link in the pointer's place: %+v", got)
	}
	// A pointer that cannot be read is passed over, with no line of the shell's own.
	if os.Geteuid() != 0 {
		if err := os.Remove(pointer); err != nil {
			t.Fatal(err)
		}
		l.write(pointer, dev+"\n", 0o000)
		if got := l.run("", "report"); got.code != 1 || got.stdout != "" || got.stderr != notReleased {
			t.Fatalf("a pointer that cannot be read: %+v", got)
		}
		if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Fatalf("a pointer that cannot be read, a hook: %+v", got)
		}
	}
}

// `0.0.0` and no pointer: a hook exits 0 with nothing on stdout or stderr,
// and a command exits 1 with the one line. The same for a VERSION that is
// no version.
func TestLauncherOfNoRelease(t *testing.T) {
	for name, version := range map[string]string{
		"0.0.0":               "0.0.0\n",
		"a space in it":       "1.2 3\n",
		"a slash in it":       "1.2/3\n",
		"two dots and more":   "../../1.2.3\n",
		"a quote in it":       "1.2.3\"\n",
		"a dollar in it":      "$HOME\n",
		"an empty file":       "",
		"an empty first line": "\n1.2.3\n",
		"a second line":       "1.2.3\n1.2.4\n",
		"a space in front":    " 1.2.3\n",
		"a space at its end":  "1.2.3 \n",
		"two dots":            "..\n",
		"one dot":             ".\n",
		"a dash in front":     "-1.2.3\n",
		"a plus in front":     "+1.2.3\n",
	} {
		l := newLauncher(t, "1.2.3")
		l.write(filepath.Join(l.bin, "VERSION"), version, 0o644)
		// A binary that is in a place: the launcher does not run it.
		l.warm("1.2.3")
		l.warm("0.0.0")
		for _, hook := range []string{"SessionStart", "UserPromptSubmit", "Stop", "SubagentStop", "SessionEnd"} {
			if got := l.run("{}", "hook", hook); got.code != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("a VERSION with %s, hook %s: %+v", name, hook, got)
			}
		}
		if got := l.run("", "report"); got.code != 1 || got.stdout != "" || got.stderr != notReleased {
			t.Errorf("a VERSION with %s, a command: %+v", name, got)
		}
		if calls := l.curlCalls(); calls != nil {
			t.Errorf("a VERSION with %s: curl was called: %v", name, calls)
		}
	}
	// No VERSION file at all.
	l := newLauncher(t, "1.2.3")
	if err := os.Remove(filepath.Join(l.bin, "VERSION")); err != nil {
		t.Fatal(err)
	}
	if got := l.run("", "report"); got.code != 1 || got.stderr != notReleased {
		t.Fatalf("with no VERSION: %+v", got)
	}
	// A VERSION that cannot be read: the same, with no line of the shell's own.
	if os.Geteuid() != 0 {
		l.write(filepath.Join(l.bin, "VERSION"), "1.2.3\n", 0o000)
		l.warm("1.2.3")
		if got := l.run("", "report"); got.code != 1 || got.stdout != "" || got.stderr != notReleased {
			t.Fatalf("a VERSION that cannot be read: %+v", got)
		}
		if got := l.run("{}", "hook", "Stop"); got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Fatalf("a VERSION that cannot be read, a hook: %+v", got)
		}
	}
	// A version with a letter, a plus and a dash in it is a version.
	other := newLauncher(t, "1.2.3-rc.1+b7")
	other.warm("1.2.3-rc.1+b7")
	if got := other.run("", "report"); got.code != 7 {
		t.Fatalf("the version 1.2.3-rc.1+b7: %+v", got)
	}
}

// A warm cache: the binary is run, with the arguments, the stdin and the
// exit code passed through, and curl is not called.
func TestLauncherWithAWarmCache(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	l.warm("1.2.3")
	got := l.run("the stdin\n", "report", "346", "a b", "*")
	if want := "the binary ran: [report] [346] [a b] [*]\nthe stdin\n"; got.code != 7 || got.stdout != want || got.stderr != "" {
		t.Fatalf("a command: %+v, want stdout %q and exit 7", got, want)
	}
	if got := l.run("{}", "hook", "SessionStart"); got.code != 7 || got.stdout != "the binary ran: [hook] [SessionStart]\n{}" {
		t.Fatalf("a hook: %+v", got)
	}
	// With no argument at all.
	if got := l.run(""); got.code != 7 || got.stdout != "the binary ran:\n" {
		t.Fatalf("with no argument: %+v", got)
	}
	if calls := l.curlCalls(); calls != nil {
		t.Fatalf("curl was called: %v", calls)
	}
	// A file in the binary's place that cannot be run is no warm cache.
	if err := os.Chmod(l.place("1.2.3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := l.run("", "hook", "Stop"); got.code != 0 || got.stdout != "" {
		t.Fatalf("a file that cannot be run, a hook: %+v", got)
	}
}

// A cold cache and a command: curl is called one time, for the release's
// URL; the file is in its place with mode 0700 in a directory of mode
// 0700; the command's output is the binary's. A second call does not call
// curl.
func TestLauncherFetchesTheBinaryOneTime(t *testing.T) {
	for system, asset := range map[string]string{
		"Darwin arm64":  "tally_1.2.3_darwin_arm64",
		"Darwin x86_64": "tally_1.2.3_darwin_amd64",
		"Linux aarch64": "tally_1.2.3_linux_arm64",
		"Linux x86_64":  "tally_1.2.3_linux_amd64",
		"Linux amd64":   "tally_1.2.3_linux_amd64",
		"Linux arm64":   "tally_1.2.3_linux_arm64",
	} {
		l := newLauncher(t, "1.2.3")
		l.write(filepath.Join(l.home, "uname"), system+"\n", 0o600)
		l.checksums("tally_1.2.3_darwin_amd64", "tally_1.2.3_darwin_arm64", "tally_1.2.3_linux_amd64", "tally_1.2.3_linux_arm64")
		got := l.run("the stdin\n", "report", "a b")
		if want := "the binary ran: [report] [a b]\nthe stdin\n"; got.code != 7 || got.stdout != want || got.stderr != "" {
			t.Fatalf("%s: %+v, want stdout %q and exit 7", system, got, want)
		}
		calls := l.curlCalls()
		url := "https://github.com/appshapes/tally/releases/download/v1.2.3/" + asset
		if len(calls) != 1 || !strings.HasPrefix(calls[0], "-q -fsSL --proto =https --tlsv1.2 --max-time 120 -o "+filepath.Dir(l.place("1.2.3"))+"/") || !strings.HasSuffix(calls[0], " "+url) {
			t.Fatalf("%s: the calls to curl: %q, want one for %s", system, calls, url)
		}
		for path, want := range map[string]os.FileMode{l.place("1.2.3"): 0o700, filepath.Dir(l.place("1.2.3")): os.ModeDir | 0o700, filepath.Join(l.home, ".local", "state", "tally"): os.ModeDir | 0o700} {
			if fi, err := os.Lstat(path); err != nil || fi.Mode() != want {
				t.Fatalf("%s: %s: %v, %v, want mode %v", system, path, fi, err, want)
			}
		}
		// Nothing is left beside the binary, and the lock is gone.
		if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 1 || exists(l.lock("1.2.3")) {
			t.Fatalf("%s: beside the binary: %v, the lock %v", system, entries, exists(l.lock("1.2.3")))
		}
		if got := l.run("", "report"); got.code != 7 || len(l.curlCalls()) != 1 {
			t.Fatalf("%s: a second call: %+v, the calls to curl %q", system, got, l.curlCalls())
		}
	}
	// A directory for the binary that is there with another mode is made private.
	l := newLauncher(t, "1.2.3")
	if err := os.MkdirAll(filepath.Dir(l.place("1.2.3")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(l.place("1.2.3")), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := l.run("", "report"); got.code != 7 {
		t.Fatalf("with a directory of mode 0755: %+v", got)
	}
	if fi, err := os.Lstat(filepath.Dir(l.place("1.2.3"))); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the directory that was there: %v, %v", fi, err)
	}
	// A new file that a killed download left is removed by the next download.
	left := newLauncher(t, "1.2.3")
	left.write(filepath.Join(filepath.Dir(left.place("1.2.3")), ".tally.aB3dE9"), "half a file", 0o700)
	if got := left.run("", "report"); got.code != 7 {
		t.Fatalf("with a file that a download left: %+v", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(left.place("1.2.3"))); len(entries) != 1 {
		t.Fatalf("beside the binary: %v", entries)
	}
}

// A file that does not match its checksum: exit 1, one line, nothing in
// the binary's place, no file left beside it. An asset that checksums.txt
// does not name: exit 1, one line, and curl is not called.
func TestLauncherRefusesAFileThatDoesNotMatch(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	l.write(filepath.Join(l.home, "curl-body"), strings.Replace(theBinary, "exit 7", "exit 8", 1), 0o600)
	got := l.run("", "report")
	if want := "tally: the file of release 1.2.3 does not match its checksum: it is removed, and nothing is installed\n"; got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Fatalf("a file that does not match: %+v", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 0 || exists(l.lock("1.2.3")) || len(l.curlCalls()) != 1 {
		t.Fatalf("after a file that does not match: beside the binary %v, the lock %v, the calls to curl %q", entries, exists(l.lock("1.2.3")), l.curlCalls())
	}
	// curl fails: the same, with its own line.
	failed := newLauncher(t, "1.2.3")
	failed.write(filepath.Join(failed.home, "curl-fail"), "", 0o600)
	got = failed.run("", "report")
	if want := "tally: cannot fetch https://github.com/appshapes/tally/releases/download/v1.2.3/tally_1.2.3_darwin_arm64\n"; got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Fatalf("curl fails: %+v", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(failed.place("1.2.3"))); len(entries) != 0 || exists(failed.lock("1.2.3")) {
		t.Fatalf("after curl failed: beside the binary %v, the lock %v", entries, exists(failed.lock("1.2.3")))
	}

	// checksums.txt does not name the asset: nothing is fetched.
	for name, lines := range map[string]string{
		"an empty file":                 "",
		"another system's line":         strings.Repeat("a", 64) + "  tally_1.2.3_linux_amd64\n",
		"another version's line":        strings.Repeat("a", 64) + "  tally_1.2.4_darwin_arm64\n",
		"a checksum of 63 digits":       strings.Repeat("a", 63) + "  tally_1.2.3_darwin_arm64\n",
		"a checksum that is no hex":     strings.Repeat("g", 64) + "  tally_1.2.3_darwin_arm64\n",
		"a checksum in capital letters": strings.Repeat("A", 64) + "  tally_1.2.3_darwin_arm64\n",
		"a name with more after it":     strings.Repeat("a", 64) + "  tally_1.2.3_darwin_arm64.sig\n",
	} {
		l := newLauncher(t, "1.2.3")
		l.write(filepath.Join(l.bin, "checksums.txt"), lines, 0o644)
		got := l.run("", "report")
		if want := "tally: version 1.2.3 has no binary for darwin/arm64\n"; got.code != 1 || got.stdout != "" || got.stderr != want || l.curlCalls() != nil {
			t.Errorf("checksums.txt with %s: %+v, the calls to curl %q", name, got, l.curlCalls())
		}
		if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != "" || got.stderr != "" || l.curlCalls() != nil {
			t.Errorf("checksums.txt with %s, hook SessionStart: %+v, the calls to curl %q", name, got, l.curlCalls())
		}
	}
	// No checksums.txt at all.
	none := newLauncher(t, "1.2.3")
	if err := os.Remove(filepath.Join(none.bin, "checksums.txt")); err != nil {
		t.Fatal(err)
	}
	if got := none.run("", "report"); got.code != 1 || got.stderr != "tally: the plugin has no checksums.txt\n" || none.curlCalls() != nil {
		t.Fatalf("with no checksums.txt: %+v", got)
	}
}

// A cold cache and `hook SessionStart`: the hook exits 0 while the download
// still runs. Its stdout is the start line, the same bytes that the
// binary's SessionStart hook prints for a session that is on nothing. Its
// stderr is empty. Afterwards the binary is in its place. The test holds
// "does not wait" with no clock. The stand-in for curl does not come back
// until the test lets it go, so a hook that waited would not come back.
// Every other hook on a cold cache: exit 0, no output, and no call to
// curl.
func TestHookOnAColdCacheNeverWaits(t *testing.T) {
	startLine := theStartLine(t)
	l := newLauncher(t, "1.2.3")
	for _, hook := range []string{"UserPromptSubmit", "Stop", "SubagentStop", "SessionEnd", "Limits"} {
		if got := l.run("{}", "hook", hook); got.code != 0 || got.stdout != "" || got.stderr != "" || l.curlCalls() != nil {
			t.Fatalf("hook %s on a cold cache: %+v, the calls to curl %q", hook, got, l.curlCalls())
		}
	}
	letGo := l.hold()
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
		t.Fatalf("hook SessionStart on a cold cache: %+v, want the start line %q", got, startLine)
	}
	// The hook is back, and the download still runs. The test keeps this
	// start: the launcher is started again before the download's end.
	download := l.last
	until(t, "the call to curl", func() bool { return len(l.curlCalls()) == 1 })
	if exists(l.place("1.2.3")) {
		t.Fatal("the binary is in its place before curl came back")
	}
	// A second SessionStart in that time finds the download: it prints the
	// start line too, does not wait and does not fetch. Another hook prints
	// nothing.
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
		t.Fatalf("a second hook SessionStart while the download runs: %+v", got)
	}
	if got := l.run("{}", "hook", "Stop"); got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Fatalf("hook Stop while the download runs: %+v", got)
	}
	letGo()
	download.untilEnded("the end of the download")
	if !exists(l.place("1.2.3")) || exists(l.lock("1.2.3")) {
		t.Fatalf("after the download: the binary %v, the lock %v", exists(l.place("1.2.3")), exists(l.lock("1.2.3")))
	}
	if fi, err := os.Lstat(l.place("1.2.3")); err != nil || fi.Mode() != 0o700 {
		t.Fatalf("the binary: %v, %v", fi, err)
	}
	if calls := l.curlCalls(); len(calls) != 1 {
		t.Fatalf("the calls to curl: %q", calls)
	}
	// The next hook runs the binary.
	if got := l.run("{}", "hook", "Stop"); got.code != 7 || got.stdout != "the binary ran: [hook] [Stop]\n{}" {
		t.Fatalf("the next hook: %+v", got)
	}

	// A download in the background that does not match leaves nothing. The
	// hook has printed the start line: it cannot know what the file will be.
	bad := newLauncher(t, "1.2.3")
	bad.write(filepath.Join(bad.home, "curl-body"), "another file\n", 0o600)
	if got := bad.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
		t.Fatalf("hook SessionStart with a file that does not match: %+v", got)
	}
	bad.untilEnded("the end of the download of a file that does not match")
	if entries, _ := os.ReadDir(filepath.Dir(bad.place("1.2.3"))); len(bad.curlCalls()) != 1 || len(entries) != 0 || exists(bad.lock("1.2.3")) {
		t.Fatalf("after a file that does not match: the calls to curl %q, beside the binary's place %v, the lock %v", bad.curlCalls(), entries, exists(bad.lock("1.2.3")))
	}
}

// The start line that the launcher holds is the binary's, byte for byte:
// one JSON object and a newline, with the event's name and the plan's
// words of point 30.
func TestLauncherHoldsTheStartLine(t *testing.T) {
	startLine := theStartLine(t)
	script, err := os.ReadFile(filepath.Join("..", "..", "plugin", "bin", "tally"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "\nstart_line='" + strings.TrimSuffix(startLine, "\n") + "'\n"; !strings.Contains(string(script), want) {
		t.Fatalf("the launcher does not hold the binary's start line:\n%s", want)
	}
	if startText(t, startLine) != theLine {
		t.Fatalf("the start line: %q", startLine)
	}
}

// A cold cache and `hook SessionStart` with a lock that is new: another
// download runs. The hook prints the start line and exits 0, and curl is
// not called.
func TestColdSessionStartThatFindsADownload(t *testing.T) {
	startLine := theStartLine(t)
	l := newLauncher(t, "1.2.3")
	if err := os.MkdirAll(l.lock("1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
		t.Fatalf("with a lock that is new: %+v", got)
	}
	// The other download's lock is not this hook's to take away. The test
	// looks when the hook, and what it started, is at its end.
	l.untilEnded("the end of the hook that found a download")
	if l.curlCalls() != nil || !exists(l.lock("1.2.3")) || exists(l.place("1.2.3")) {
		t.Fatalf("the calls to curl %q, the lock is there: %v", l.curlCalls(), exists(l.lock("1.2.3")))
	}
	// A lock of eleven minutes is no download: this hook starts one.
	old := time.Now().Add(-11 * time.Minute)
	if err := os.Chtimes(l.lock("1.2.3"), old, old); err != nil {
		t.Fatal(err)
	}
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine {
		t.Fatalf("with a lock of eleven minutes: %+v", got)
	}
	l.untilEnded("the end of the download that the hook started")
	if calls := l.curlCalls(); len(calls) != 1 || !exists(l.place("1.2.3")) || exists(l.lock("1.2.3")) {
		t.Fatalf("the calls to curl: %q, the binary %v, the lock %v", calls, exists(l.place("1.2.3")), exists(l.lock("1.2.3")))
	}
}

// Two commands at once on a cold cache: curl is called one time, and both
// run the binary.
func TestTwoCommandsAtOnceFetchOneTime(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	l.sleepThatWritesItsCaller()
	letGo := l.hold()
	first := l.start(l.script, "", "report", "first")
	until(t, "the first command's call to curl", func() bool { return len(l.curlCalls()) == 1 })
	second := l.start(l.script, "", "report", "second")
	// The second command finds the lock and waits: it calls `sleep`, and the
	// line of that call names it. So the two commands run at one time. A
	// command that did not wait would call curl.
	until(t, "the second command's wait at the lock", func() bool { return l.waits(l.pid) || len(l.curlCalls()) > 1 })
	if calls := l.curlCalls(); len(calls) != 1 {
		t.Fatalf("with one download running, the calls to curl: %q", calls)
	}
	letGo()
	for name, done := range map[string]func() launched{"first": first, "second": second} {
		if got := done(); got.code != 7 || got.stdout != "the binary ran: [report] ["+name+"]\n" || got.stderr != "" {
			t.Fatalf("the %s command: %+v", name, got)
		}
	}
	if calls := l.curlCalls(); len(calls) != 1 || exists(l.lock("1.2.3")) {
		t.Fatalf("the calls to curl: %q, the lock %v", calls, exists(l.lock("1.2.3")))
	}
}

// A lock directory that is eleven minutes old is taken over. With a lock
// that is new, a command waits, and runs the binary when it is put into
// its place: it does not fetch, and it leaves the lock that is not its
// own.
func TestLauncherLock(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	if err := os.MkdirAll(l.lock("1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-11 * time.Minute)
	if err := os.Chtimes(l.lock("1.2.3"), old, old); err != nil {
		t.Fatal(err)
	}
	if got := l.run("", "report"); got.code != 7 || len(l.curlCalls()) != 1 || exists(l.lock("1.2.3")) {
		t.Fatalf("with a lock of eleven minutes: %+v, the calls to curl %q", got, l.curlCalls())
	}

	// A lock of nine minutes is another download's: the command waits.
	n := newLauncher(t, "1.2.3")
	if err := os.MkdirAll(n.lock("1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	nine := time.Now().Add(-9 * time.Minute)
	if err := os.Chtimes(n.lock("1.2.3"), nine, nine); err != nil {
		t.Fatal(err)
	}
	n.sleepThatWritesItsCaller()
	done := n.start(n.script, "", "report")
	waiting := n.pid
	until(t, "the command's wait at the lock", func() bool { return n.waits(waiting) || n.curlCalls() != nil })
	if calls := n.curlCalls(); calls != nil {
		t.Fatalf("with a lock that is new, the command fetched: %q", calls)
	}
	// A hook in that time does not wait.
	if got := n.run("{}", "hook", "Stop"); got.code != 0 || got.stdout != "" || n.curlCalls() != nil {
		t.Fatalf("a hook with a lock that is new: %+v, the calls to curl %q", got, n.curlCalls())
	}
	n.warm("1.2.3")
	if got := done(); got.code != 7 || got.stdout != "the binary ran: [report]\n" || got.stderr != "" {
		t.Fatalf("the command that waited: %+v", got)
	}
	if n.curlCalls() != nil || !exists(n.lock("1.2.3")) {
		t.Fatalf("after the wait: the calls to curl %q, the other download's lock is there: %v", n.curlCalls(), exists(n.lock("1.2.3")))
	}
}

// sent is a signal that a test sends, with its name for a shell's `kill`.
type sent struct {
	name string
	sig  syscall.Signal
}

// taken has the signals that the test's program took with signal.Notify,
// and proven has those for which a program that it starts has the default
// action.
var (
	signalsMu sync.Mutex
	taken     = map[string]bool{}
	proven    = map[string]bool{}
)

// theSignals gives the signals of these names, of HUP, INT and TERM, and
// never leaves one out. A process can be started with a signal ignored. It
// hands that on to each program it starts, and no shell can then trap the
// signal: a test would send nothing, or hang. So when the test's process
// ignores a signal, the test's program takes it with signal.Notify: a
// program that it starts then has the signal's default action. The test
// holds that with a shell that sends the signal to itself. If the signal
// does not end that shell, the test fails and names the signal.
func theSignals(t *testing.T, names ...string) []sent {
	t.Helper()
	all := map[string]syscall.Signal{"HUP": syscall.SIGHUP, "INT": syscall.SIGINT, "TERM": syscall.SIGTERM}
	signalsMu.Lock()
	defer signalsMu.Unlock()
	var out []sent
	for _, name := range names {
		sig, known := all[name]
		if !known {
			t.Fatalf("no signal of these tests has the name %q", name)
		}
		if signal.Ignored(sig) && !taken[name] {
			signal.Notify(make(chan os.Signal, 1), sig)
			taken[name] = true
		}
		if !proven[name] {
			probe := exec.Command("/bin/sh", "-c", "kill -"+name+" $$; echo lived")
			output, err := probe.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != -1 || len(output) != 0 {
				t.Fatalf("this test's process ignores %s, and a program that it starts ignores it also (%q, %v): the test cannot send %s", name, output, err, name)
			}
			proven[name] = true
		}
		out = append(out, sent{name, sig})
	}
	return out
}

// A command that a signal ends in its download leaves nothing: not its new
// file, and not the lock. That holds for each of HUP, INT and TERM, in each
// shell of this machine.
//
// A signal to a process group does not come to each of its processes at one
// moment. Under load, a shell can see curl end, and come to its own end,
// before its own signal comes: a launcher with no trap for the signal then
// leaves nothing also. So the test sends the signal to the launcher's shell
// first, while curl still runs, and then to the group.
//
// The stand-in for curl here writes its call down and then is `sleep`, by
// `exec`: as the real curl, it is no shell, and the signal ends it.
func TestSignalInADownloadLeavesNothing(t *testing.T) {
	for _, shell := range shells() {
		for _, s := range theSignals(t, "HUP", "INT", "TERM") {
			what := shell + ", " + s.name
			l := newLauncher(t, "1.2.3")
			l.shell = shell
			l.write(filepath.Join(l.tools, "curl"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$HOME/curl-calls\"\nexec sleep 3600\n", 0o755)
			done := l.start(l.script, "", "report")
			until(t, "the call to curl", func() bool { return len(l.curlCalls()) == 1 })
			if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 1 || !exists(l.lock("1.2.3")) {
				t.Fatalf("%s, in the download: beside the binary's place %v, the lock %v", what, entries, exists(l.lock("1.2.3")))
			}
			// The signal goes to the launcher's shell first, and then to the
			// group: to the launcher and to what it started. Ctrl-C sends INT
			// to the group alone, and the lines above say why the test does
			// more.
			if err := syscall.Kill(l.pid, s.sig); err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(-l.pid, s.sig); err != nil {
				t.Fatal(err)
			}
			if got := done(); got.code == 0 || got.stdout != "" {
				t.Fatalf("%s, after the signal: %+v", what, got)
			}
			l.untilEnded(what + ": the end of the command and of what it started")
			if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 0 || exists(l.lock("1.2.3")) {
				t.Fatalf("%s, after the signal: beside the binary's place %v, the lock %v", what, entries, exists(l.lock("1.2.3")))
			}
		}
	}
}

// The launcher does the same in each shell of this machine: a cold command
// fetches and runs, and a cold `hook SessionStart` prints the start line
// and does not wait.
func TestLauncherInEachShell(t *testing.T) {
	startLine := theStartLine(t)
	for _, shell := range shells() {
		l := newLauncher(t, "1.2.3")
		l.shell = shell
		letGo := l.hold()
		if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
			t.Fatalf("%s, hook SessionStart on a cold cache: %+v", shell, got)
		}
		until(t, "the call to curl", func() bool { return len(l.curlCalls()) == 1 })
		letGo()
		l.untilEnded(shell + ": the end of the download")
		if !exists(l.place("1.2.3")) || exists(l.lock("1.2.3")) {
			t.Fatalf("%s, after the download: the binary %v, the lock %v", shell, exists(l.place("1.2.3")), exists(l.lock("1.2.3")))
		}
		if got := l.run("in", "report", "a b"); got.code != 7 || got.stdout != "the binary ran: [report] [a b]\nin" || got.stderr != "" {
			t.Fatalf("%s, a command: %+v", shell, got)
		}
		cold := newLauncher(t, "1.2.3")
		cold.shell = shell
		if got := cold.run("", "report"); got.code != 7 || got.stderr != "" || len(cold.curlCalls()) != 1 || exists(cold.lock("1.2.3")) {
			t.Fatalf("%s, a command on a cold cache: %+v, the calls to curl %q", shell, got, cold.curlCalls())
		}
		none := newLauncher(t, "0.0.0")
		none.shell = shell
		if got := none.run("", "report"); got.code != 1 || got.stderr != notReleased {
			t.Fatalf("%s, with no release: %+v", shell, got)
		}
	}
}

// A HUP or a TERM to the background download of a cold `hook SessionStart`
// leaves no new file and no lock, in each shell of this machine. With dash,
// a download with no trap for the signal would leave both. The test does
// not send INT: a shell makes a background command ignore it, so the
// download's trap for INT never runs.
//
// The stand-in for curl here writes its call down and then is `sleep`, by
// `exec`: as the real curl, it is no shell, and the signal ends it. A
// stand-in that is a shell script does not always end at the signal.
//
// The stand-in also writes down the process that called it, which is the
// download's shell. The test sends the signal to that shell first, while
// curl still runs, and then to the group: TestSignalInADownloadLeavesNothing
// says why.
func TestSignalInABackgroundDownloadLeavesNothing(t *testing.T) {
	for _, shell := range shells() {
		for _, s := range theSignals(t, "HUP", "TERM") {
			what := shell + ", " + s.name
			l := newLauncher(t, "1.2.3")
			l.shell = shell
			l.write(filepath.Join(l.tools, "curl"), "#!/bin/sh\nprintf '%s\\n' \"$PPID\" > \"$HOME/curl-parent\"\nprintf '%s\\n' \"$*\" >> \"$HOME/curl-calls\"\nexec sleep 3600\n", 0o755)
			if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stderr != "" {
				t.Fatalf("%s, hook SessionStart on a cold cache: %+v", what, got)
			}
			// The hook is back. Its download runs in the hook's process group.
			until(t, "the call to curl", func() bool { return len(l.curlCalls()) == 1 })
			if len(l.newFiles("1.2.3")) != 1 || !exists(l.lock("1.2.3")) {
				t.Fatalf("%s, in the download: the new files %v, the lock %v", what, l.newFiles("1.2.3"), exists(l.lock("1.2.3")))
			}
			parent, err := os.ReadFile(filepath.Join(l.home, "curl-parent"))
			if err != nil {
				t.Fatal(err)
			}
			download, err := strconv.Atoi(strings.TrimSpace(string(parent)))
			if err != nil || download <= 1 || download == l.pid {
				t.Fatalf("%s: the download's shell is process %q (%v), and the hook was process %d", what, parent, err, l.pid)
			}
			if err := syscall.Kill(download, s.sig); err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(-l.pid, s.sig); err != nil {
				t.Fatal(err)
			}
			// The download ends by itself: the test waits for the last of its
			// processes, and then looks at what it left.
			l.untilEnded(what + ": the end of the download after the signal")
			if len(l.newFiles("1.2.3")) != 0 || exists(l.lock("1.2.3")) || exists(l.place("1.2.3")) {
				t.Fatalf("%s, after the signal: the new files %v, the lock %v, the binary %v",
					what, l.newFiles("1.2.3"), exists(l.lock("1.2.3")), exists(l.place("1.2.3")))
			}
		}
	}
}

// newFiles gives the new files of a download that are beside the binary's
// place: a download writes to `.tally.` and six characters, and moves that
// file into the binary's place only when it matches its checksum.
func (l *launcher) newFiles(version string) []string {
	entries, _ := os.ReadDir(filepath.Dir(l.place(version)))
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tally.") {
			names = append(names, entry.Name())
		}
	}
	return names
}

// rmThatSignals puts a stand-in for `rm` on the launcher's PATH. When its
// last argument names the new file of a download, it sends the signal to
// the shell that called it, and then removes the file as the real rm does,
// by its absolute path. So the shell gets the signal in the middle of
// `tidy`, with no load and no clock. The call of `fetch` that removes what
// a killed download left names no file here, and ends in `*`: the stand-in
// sends nothing for it.
func (l *launcher) rmThatSignals(name string) {
	l.t.Helper()
	real, err := realTool("rm")
	if err != nil {
		l.t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.tools, "rm")); err != nil {
		l.t.Fatal(err)
	}
	l.write(filepath.Join(l.tools, "rm"), `#!/bin/sh
for last in "$@"; do :; done
case $last in
  *'*') ;;
  */.tally.*)
    printf 'the new file\n' >> "$HOME/rm-calls"
    kill -`+name+` "$PPID" ;;
esac
exec "`+real+`" "$@"
`, 0o755)
}

// rmdirThatSignals puts a stand-in for `rmdir` on the launcher's PATH. On
// the call that names the lock, it writes one line, removes the lock as
// the real rmdir does, and then sends the signal to the shell that called
// it. So the shell gets the signal after the lock is gone and before `tidy`
// knows it.
func (l *launcher) rmdirThatSignals(name string) {
	l.t.Helper()
	real, err := realTool("rmdir")
	if err != nil {
		l.t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.tools, "rmdir")); err != nil {
		l.t.Fatal(err)
	}
	l.write(filepath.Join(l.tools, "rmdir"), `#!/bin/sh
for last in "$@"; do :; done
case $last in
  *.lock)
    printf 'the lock\n' >> "$HOME/rmdir-calls"
    "`+real+`" "$@"
    kill -`+name+` "$PPID"
    exit 0 ;;
esac
exec "`+real+`" "$@"
`, 0o755)
}

// failedDownloadThatTidies runs a cold `hook SessionStart` whose download
// fails: the download's shell comes to its end and tidies. It comes back
// when no process of the download is left. A launcher that starts `tidy`
// again and again does not end by itself: the minute of `untilEnded` is its
// bound, and the test's end stops it in every case.
func (l *launcher) failedDownloadThatTidies(shell string) {
	l.t.Helper()
	l.shell = shell
	l.write(filepath.Join(l.home, "curl-fail"), "", 0o600)
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stderr != "" {
		l.t.Fatalf("%s, hook SessionStart on a cold cache: %+v", shell, got)
	}
	l.untilEnded(shell + ": the end of the download's shell")
}

// failedCommandThatTidies runs a cold command whose download fails: the
// command's own shell tidies, in the foreground, and says that it cannot
// fetch. The minute of the launcher's start is the bound for a launcher
// that starts `tidy` again and again.
func (l *launcher) failedCommandThatTidies(shell string) {
	l.t.Helper()
	l.shell = shell
	l.write(filepath.Join(l.home, "curl-fail"), "", 0o600)
	got := l.run("", "report")
	l.untilEnded(shell + ": the end of the command and of what it started")
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "tally: cannot fetch ") || strings.Count(got.stderr, "\n") != 1 {
		l.t.Errorf("%s, a command whose download fails: %+v", shell, got)
	}
}

// A signal in the middle of `tidy` does not end the shell before the lock
// is given back, and does not start `tidy` again. A download fails, its
// shell tidies, and a stand-in sends the signal to that shell from inside
// `tidy`, in each shell of this machine.
//
// From `rm`, the signal comes before the lock is removed. Without the first
// line of `tidy`, a signal's trap that is `exit 1` ends the shell there,
// and the lock stays.
//
// From `rmdir`, the signal comes after the lock is removed and before
// `tidy` knows it. Without the first line of `tidy`, a signal's trap that
// calls `tidy` removes the lock a second time, and that lock can be
// another process's. One call is right.
//
// Two shells run `tidy`, and the test has both. The download of a cold
// `hook SessionStart` runs it in the background: there the test sends HUP
// and TERM, because a shell makes a background command ignore INT. A
// command runs it in the foreground: there the test sends HUP, INT and
// TERM. So the command's part is the one that holds INT in `tidy`.
//
// This is the test that holds the fault of the plan's Step 5a.1, line 5.
// TestSignalInADownloadLeavesNothing and
// TestSignalInABackgroundDownloadLeavesNothing send the signal to the shell
// first, so they no longer show that fault by themselves.
func TestSignalInTheMiddleOfTidy(t *testing.T) {
	left := func(t *testing.T, l *launcher, where string) {
		t.Helper()
		if len(l.newFiles("1.2.3")) != 0 || exists(l.lock("1.2.3")) || exists(l.place("1.2.3")) || len(l.curlCalls()) != 1 {
			t.Errorf("after a signal at %s: the new files %v, the lock %v, the binary %v, the calls to curl %q",
				where, l.newFiles("1.2.3"), exists(l.lock("1.2.3")), exists(l.place("1.2.3")), l.curlCalls())
		}
	}
	for _, shell := range shells() {
		for _, part := range []struct {
			name    string
			signals []sent
			tidies  func(l *launcher, shell string)
		}{
			{"download", theSignals(t, "HUP", "TERM"), (*launcher).failedDownloadThatTidies},
			{"command", theSignals(t, "HUP", "INT", "TERM"), (*launcher).failedCommandThatTidies},
		} {
			for _, s := range part.signals {
				name := filepath.Base(shell) + "/" + part.name + "/" + s.name
				t.Run(name+"/rm", func(t *testing.T) {
					l := newLauncher(t, "1.2.3")
					l.rmThatSignals(s.name)
					part.tidies(l, shell)
					if calls, _ := os.ReadFile(filepath.Join(l.home, "rm-calls")); string(calls) != "the new file\n" {
						t.Errorf("the stand-in for rm sent the signal %q, and one time is right", calls)
					}
					left(t, l, "rm")
				})
				t.Run(name+"/rmdir", func(t *testing.T) {
					l := newLauncher(t, "1.2.3")
					l.rmdirThatSignals(s.name)
					part.tidies(l, shell)
					if calls, _ := os.ReadFile(filepath.Join(l.home, "rmdir-calls")); string(calls) != "the lock\n" {
						t.Errorf("the calls of rmdir on the lock: %q, and one is right", calls)
					}
					left(t, l, "rmdir")
				})
			}
		}
	}
}

// The tools on the launcher's PATH are the system's own, whatever is first
// on the PATH of whoever runs the tests (work item 595). Here that PATH
// begins with a directory that has a stand-in under the name of every tool
// that the system's folders hold, and each of them writes its name down and
// fails. A command whose download fails then tidies behind the test's own
// stand-in for `rm`, as in TestSignalInTheMiddleOfTidy: no link on the
// launcher's PATH leads into that directory, no stand-in of it ran, and
// `rm` is called one time.
//
// A sum that the system's folders do not hold gets no stand-in: realTool
// asks the PATH for it, as it must on a machine that keeps it elsewhere,
// and would find the stand-in.
func TestLauncherToolsAreTheSystemsOwn(t *testing.T) {
	sums := []string{"shasum", "sha256sum"}
	if systemTool(sums[0]) == "" && systemTool(sums[1]) == "" {
		t.Skipf("the system's folders %v hold neither of %v", systemFolders, sums)
	}
	first := t.TempDir()
	ran := filepath.Join(t.TempDir(), "ran")
	for _, name := range append(append([]string{}, launcherTools...), sums...) {
		if systemTool(name) == "" {
			if name == sums[0] || name == sums[1] {
				continue
			}
			t.Skipf("the system's folders %v hold no %s", systemFolders, name)
		}
		body := "#!/bin/sh\necho " + name + " >> \"" + ran + "\"\nexit 99\n"
		if err := os.WriteFile(filepath.Join(first, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", first+string(os.PathListSeparator)+os.Getenv("PATH"))
	if path, err := exec.LookPath("rm"); err != nil || filepath.Dir(path) != first {
		t.Fatalf("the stand-in is not the first rm of the PATH: %q, %v", path, err)
	}

	l := newLauncher(t, "1.2.3")
	l.rmThatSignals("TERM")
	entries, err := os.ReadDir(l.tools)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		path := filepath.Join(l.tools, entry.Name())
		if target, err := os.Readlink(path); err == nil && filepath.Dir(target) == first {
			t.Errorf("%s on the launcher's PATH leads to %s", entry.Name(), target)
		}
		if body, err := os.ReadFile(path); err != nil || strings.Contains(string(body), first) {
			t.Errorf("%s on the launcher's PATH names the PATH's first directory, or cannot be read (%v)", entry.Name(), err)
		}
	}
	l.failedCommandThatTidies("/bin/sh")
	if calls, _ := os.ReadFile(filepath.Join(l.home, "rm-calls")); string(calls) != "the new file\n" {
		t.Errorf("the stand-in for rm sent the signal %q, and one time is right", calls)
	}
	if len(l.newFiles("1.2.3")) != 0 || exists(l.lock("1.2.3")) || len(l.curlCalls()) != 1 {
		t.Errorf("after the command: the new files %v, the lock %v, the calls to curl %q", l.newFiles("1.2.3"), exists(l.lock("1.2.3")), l.curlCalls())
	}
	if names, err := os.ReadFile(ran); err == nil {
		t.Errorf("stand-ins of the PATH that ran the tests were called: %q", names)
	}
}

// The binary that a command runs after a download gets HUP, INT and TERM:
// each ends it. `tidy` makes the shell ignore the three, and a program
// keeps what its shell ignores: so the launcher puts them back before it
// runs the binary. The binary here sends the signal to itself. The binary
// of a warm cache, which runs with no `tidy` before it, does the same.
func TestBinaryAfterADownloadGetsTheSignals(t *testing.T) {
	for _, shell := range shells() {
		for _, s := range theSignals(t, "HUP", "INT", "TERM") {
			binary := "#!/bin/sh\nkill -" + s.name + " $$\necho 'the signal did not end the binary'\n"
			warm := newLauncher(t, "1.2.3")
			warm.shell = shell
			warm.write(warm.place("1.2.3"), binary, 0o700)
			if got := warm.run("", "report"); got != (launched{code: -1}) {
				t.Fatalf("%s, a binary with a warm cache that sends %s to itself: %+v", shell, s.name, got)
			}
			cold := newLauncher(t, "1.2.3")
			cold.shell = shell
			sum := sha256.Sum256([]byte(binary))
			cold.write(filepath.Join(cold.bin, "checksums.txt"), hex.EncodeToString(sum[:])+"  tally_1.2.3_darwin_arm64\n", 0o644)
			cold.write(filepath.Join(cold.home, "curl-body"), binary, 0o600)
			if got := cold.run("", "report"); got != (launched{code: -1}) {
				t.Fatalf("%s, a binary that sends %s to itself, after a download: %+v", shell, s.name, got)
			}
			if len(cold.curlCalls()) != 1 || !exists(cold.place("1.2.3")) || exists(cold.lock("1.2.3")) {
				t.Fatalf("%s, %s: the calls to curl %q, the binary %v, the lock %v",
					shell, s.name, cold.curlCalls(), exists(cold.place("1.2.3")), exists(cold.lock("1.2.3")))
			}
		}
	}
}

// A command that waits at a lock that is new tries the lock again. When
// the other download ends with no binary in its place, the command fetches
// by itself, with one call to curl, and runs the binary. A stand-in for
// `sleep` writes each call down, so the test knows with no clock that the
// command waits. That holds in each shell of this machine.
func TestWaitingCommandFetchesWhenTheLockGoes(t *testing.T) {
	for _, shell := range shells() {
		l := newLauncher(t, "1.2.3")
		l.shell = shell
		l.sleepThatWritesItsCaller()
		if err := os.MkdirAll(l.lock("1.2.3"), 0o700); err != nil {
			t.Fatal(err)
		}
		done := l.start(l.script, "in", "report")
		// The command finds the lock and waits: it calls `sleep`, and not curl.
		until(t, shell+": the command's first wait at the lock", func() bool { return l.waits(l.pid) || l.curlCalls() != nil })
		if calls := l.curlCalls(); calls != nil {
			t.Fatalf("%s, with a lock that is new, the command fetched: %q", shell, calls)
		}
		// The other download ends, and leaves no binary.
		if err := os.Remove(l.lock("1.2.3")); err != nil {
			t.Fatal(err)
		}
		if got := done(); got.code != 7 || got.stdout != "the binary ran: [report]\nin" || got.stderr != "" {
			t.Fatalf("%s, the command that waited: %+v", shell, got)
		}
		if calls := l.curlCalls(); len(calls) != 1 || exists(l.lock("1.2.3")) {
			t.Fatalf("%s, the calls to curl: %q, the lock %v", shell, calls, exists(l.lock("1.2.3")))
		}
		if calls, _ := os.ReadFile(filepath.Join(l.home, "sleep-calls")); strings.ReplaceAll(string(calls), fmt.Sprintf("%d sleep 1\n", l.pid), "") != "" {
			t.Fatalf("%s, the command's waits: %q", shell, calls)
		}
	}
}

// mkdirThatBringsTheBinary puts a stand-in for `mkdir` on the launcher's
// PATH. It acts only on the call that makes the lock, the one whose last
// argument ends in `.lock`: it puts the binary into its place, and then
// does what `then` says. Every other call goes to the real mkdir, by its
// absolute path. So the binary comes into its place in the moment after
// the launcher's first look, and before its look under the lock.
func (l *launcher) mkdirThatBringsTheBinary(then string) {
	l.t.Helper()
	real, err := realTool("mkdir")
	if err != nil {
		l.t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.tools, "mkdir")); err != nil {
		l.t.Fatal(err)
	}
	place := filepath.Dir(l.place("1.2.3"))
	l.write(filepath.Join(l.tools, "mkdir"), `#!/bin/sh
for last in "$@"; do :; done
case $last in
  *.lock)
    printf 'the lock\n' >> "$HOME/mkdir-calls"
    "`+real+`" -p "`+place+`"
    cat "$HOME/curl-body" > "`+place+`/tally"
    chmod 0700 "`+place+`/tally"
    `+strings.ReplaceAll(then, "REAL", real)+` ;;
esac
exec "`+real+`" "$@"
`, 0o755)
}

// The binary that comes into its place in the moment after a call's first
// look, in each shell of this machine. A cold `hook SessionStart` that then
// cannot take the lock runs the binary: it looks for the binary before it
// looks for the lock of a download that runs, and the lock stays. A command
// that then takes the lock looks again, and runs the binary. Neither calls
// curl.
func TestBinaryThatComesInTheMoment(t *testing.T) {
	for _, shell := range shells() {
		// The other download puts the binary into its place, and still holds
		// the lock: the stand-in makes the lock, as that download did, and
		// this call's mkdir then fails.
		hook := newLauncher(t, "1.2.3")
		hook.shell = shell
		hook.mkdirThatBringsTheBinary(`"REAL" "$@"; exit 1`)
		if got := hook.run("{}", "hook", "SessionStart"); got.code != 7 || got.stdout != "the binary ran: [hook] [SessionStart]\n{}" || got.stderr != "" {
			t.Fatalf("%s, a hook, with a binary that came in the moment: %+v", shell, got)
		}
		if calls, _ := os.ReadFile(filepath.Join(hook.home, "mkdir-calls")); string(calls) != "the lock\n" || hook.curlCalls() != nil {
			t.Fatalf("%s, the hook: the stand-in for mkdir acted %q, the calls to curl %q", shell, calls, hook.curlCalls())
		}
		if !exists(hook.lock("1.2.3")) {
			t.Fatalf("%s, the hook: the lock of the other download is gone", shell)
		}

		// The other download puts the binary into its place and gives the
		// lock back: this call's mkdir makes the lock.
		command := newLauncher(t, "1.2.3")
		command.shell = shell
		command.mkdirThatBringsTheBinary(`exec "REAL" "$@"`)
		if got := command.run("in", "report"); got.code != 7 || got.stdout != "the binary ran: [report]\nin" || got.stderr != "" {
			t.Fatalf("%s, a command, with a binary that came in the moment: %+v", shell, got)
		}
		if calls, _ := os.ReadFile(filepath.Join(command.home, "mkdir-calls")); string(calls) != "the lock\n" || command.curlCalls() != nil || exists(command.lock("1.2.3")) {
			t.Fatalf("%s, the command: the stand-in for mkdir acted %q, the calls to curl %q, the lock %v", shell, calls, command.curlCalls(), exists(command.lock("1.2.3")))
		}
	}
}

// A command that finds a lock that is new waits for the binary, for 130
// seconds at most, one second at a time. The stand-in for `sleep` comes
// back at once and writes each call down, so the test holds the limit with
// no clock.
func TestCommandWaitsFor130Seconds(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	if err := os.MkdirAll(l.lock("1.2.3"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.tools, "sleep")); err != nil {
		t.Fatal(err)
	}
	l.write(filepath.Join(l.tools, "sleep"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$HOME/sleep-calls\"\n", 0o755)
	got := l.run("", "report")
	if want := "tally: another download of release 1.2.3 did not end in 130 seconds\n"; got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Fatalf("with a lock that stays: %+v", got)
	}
	calls, _ := os.ReadFile(filepath.Join(l.home, "sleep-calls"))
	if string(calls) != strings.Repeat("1\n", 130) {
		t.Fatalf("%d calls of sleep, want 130 of one second: %q", strings.Count(string(calls), "\n"), calls)
	}
	// The lock is another download's: it stays. Nothing was fetched.
	if !exists(l.lock("1.2.3")) || l.curlCalls() != nil {
		t.Fatalf("the lock is there: %v, the calls to curl %q", exists(l.lock("1.2.3")), l.curlCalls())
	}
}

// When the launcher cannot go on, a hook exits 0 with no output and a
// command exits 1 with one line: a system with no release, no curl on
// PATH, and no HOME.
func TestLauncherThatCannotGoOn(t *testing.T) {
	cases := map[string]struct {
		change func(l *launcher)
		line   string
	}{
		"uname says SunOS sun4u": {func(l *launcher) { l.write(filepath.Join(l.home, "uname"), "SunOS sun4u\n", 0o600) },
			"tally: no release for this system: macOS and Linux only\n"},
		"uname says Linux riscv64": {func(l *launcher) { l.write(filepath.Join(l.home, "uname"), "Linux riscv64\n", 0o600) },
			"tally: no release for this processor: arm64 and amd64 only\n"},
		"no uname on PATH": {func(l *launcher) { _ = os.Remove(filepath.Join(l.tools, "uname")) },
			"tally: cannot tell which system this is\n"},
		"no curl on PATH": {func(l *launcher) { _ = os.Remove(filepath.Join(l.tools, "curl")) },
			"tally: curl is not on PATH: it fetches the binary of the release\n"},
		"no tool for a checksum on PATH": {func(l *launcher) {
			_ = os.Remove(filepath.Join(l.tools, "shasum"))
			_ = os.Remove(filepath.Join(l.tools, "sha256sum"))
		}, "tally: shasum or sha256sum is not on PATH: one of them checks the binary of the release\n"},
		"HOME is not set":          {func(l *launcher) { delete(l.env, "HOME") }, "tally: HOME is not set\n"},
		"HOME is empty":            {func(l *launcher) { l.env["HOME"] = "" }, "tally: HOME is not set\n"},
		"HOME is no absolute path": {func(l *launcher) { l.env["HOME"] = "home" }, "tally: HOME is not set\n"},
		"HOME is a file, not a directory": {func(l *launcher) {
			l.env["HOME"] = filepath.Join(l.home, "uname")
		}, "tally: cannot tell which system this is\n"},
	}
	for name, c := range cases {
		l := newLauncher(t, "1.2.3")
		c.change(l)
		for _, hook := range []string{"SessionStart", "Stop"} {
			if got := l.run("{}", "hook", hook); got.code != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("%s, hook %s: %+v", name, hook, got)
			}
		}
		if got := l.run("", "report"); got.code != 1 || got.stdout != "" || got.stderr != c.line {
			t.Errorf("%s, a command: %+v, want the line %q", name, got, c.line)
		}
		if calls := l.curlCalls(); calls != nil {
			t.Errorf("%s: curl was called: %q", name, calls)
		}
	}
	// A home in which nothing can be made.
	if os.Geteuid() != 0 {
		l := newLauncher(t, "1.2.3")
		if err := os.Chmod(l.home, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(l.home, 0o700) })
		if got := l.run("", "report"); got.code != 1 || got.stderr != "tally: cannot make the directory for the binary of the release\n" {
			t.Errorf("a home in which nothing can be made, a command: %+v", got)
		}
		if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Errorf("a home in which nothing can be made, a hook: %+v", got)
		}
	}
}

// The launcher reached through a symbolic link in another directory works
// as the script itself: it reads the VERSION beside the script.
func TestLauncherThroughASymbolicLink(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	l.warm("1.2.3")
	elsewhere := filepath.Join(l.home, "elsewhere")
	if err := os.MkdirAll(filepath.Join(elsewhere, "more"), 0o700); err != nil {
		t.Fatal(err)
	}
	absolute, relative, chain := filepath.Join(elsewhere, "tally"), filepath.Join(elsewhere, "tally-relative"), filepath.Join(elsewhere, "more", "tally")
	rel, err := filepath.Rel(elsewhere, l.script)
	if err != nil {
		t.Fatal(err)
	}
	// An absolute link, a relative one, and a link to that link.
	for _, pair := range [][2]string{{absolute, l.script}, {relative, rel}, {chain, filepath.Join("..", "tally-relative")}} {
		link, target := pair[0], pair[1]
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if got := l.start(link, "in", "report")(); got.code != 7 || got.stdout != "the binary ran: [report]\nin" || got.stderr != "" {
			t.Fatalf("through the link %s: %+v", link, got)
		}
	}
	// A link in the directory that the launcher runs in, named with no
	// slash, to a path that is not absolute.
	fromHome, err := filepath.Rel(l.home, l.script)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fromHome, filepath.Join(l.home, "tally-here")); err != nil {
		t.Fatal(err)
	}
	if got := l.start("tally-here", "in", "report")(); got.code != 7 || got.stdout != "the binary ran: [report]\nin" || got.stderr != "" {
		t.Fatalf("through a link named with no slash: %+v", got)
	}
}

// `tally version` prints `tally 0.0.0-dev` for a build with no version
// given. A build with `-X main.version=1.2.3` prints `tally 1.2.3`.
func TestVersion(t *testing.T) {
	w := newWorld(t)
	delete(w.env, sessionVariable)
	if code, stdout, stderr := w.tally("version"); code != 0 || stdout != "tally 0.0.0-dev\n" || stderr != "" {
		t.Fatalf("tally version: exit %d, %q, %q", code, stdout, stderr)
	}
	for _, args := range [][]string{{"version", "--json"}, {"version", "more"}, {"--version"}} {
		if code, stdout, _ := w.tally(args...); code != exitUsage || stdout != "" {
			t.Errorf("tally %v: exit %d, %q", args, code, stdout)
		}
	}
	built := filepath.Join(t.TempDir(), "tally")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=1.2.3", "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(built, "version").Output()
	if err != nil || string(out) != "tally 1.2.3\n" {
		t.Fatalf("the build with a version printed %q, %v", out, err)
	}
}

// `make dev-on` builds bin/tally and writes the pointer, with mode 0600
// and the path of bin/tally. `make dev-off` removes it. The launcher of
// the checkout then runs that binary.
func TestMakeDevOnAndDevOff(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// `make` writes the path of the tree with no symbolic link in it. The
	// test's own path can have one: on macOS, `/tmp` is a link.
	if repo, err = filepath.EvalSymlinks(repo); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	// Go keeps its caches where they are: the home is a new one.
	env := append(os.Environ(), "HOME="+home)
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		env = append(env, name+"="+strings.TrimSpace(string(out)))
	}
	make := func(target string) {
		t.Helper()
		cmd := exec.Command("make", "-C", repo, target)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("make %s: %v\n%s", target, err, out)
		}
	}
	pointer := filepath.Join(home, ".local", "state", "tally", "dev-binary")
	// A symbolic link in the pointer's place is replaced, not written through.
	other := filepath.Join(home, "other")
	if err := os.MkdirAll(filepath.Dir(pointer), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, pointer); err != nil {
		t.Fatal(err)
	}
	make("dev-on")
	fi, err := os.Lstat(pointer)
	data, _ := os.ReadFile(pointer)
	if err != nil || fi.Mode() != 0o600 || string(data) != filepath.Join(repo, "bin", "tally")+"\n" || exists(other) {
		t.Fatalf("the pointer: %v, %v, %q; written through the link: %v", fi, err, data, exists(other))
	}
	if dir, err := os.Lstat(filepath.Dir(pointer)); err != nil || dir.Mode().Perm() != 0o700 {
		t.Fatalf("the pointer's directory: %v, %v", dir, err)
	}
	// The launcher of the checkout runs the binary that the pointer names.
	cmd := exec.Command("/bin/sh", filepath.Join(repo, "plugin", "bin", "tally"), "version")
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "tally 0.0.0-dev\n" {
		t.Fatalf("the launcher with the pointer: %q, %v", out, err)
	}
	make("dev-off")
	if exists(pointer) {
		t.Fatal("make dev-off left the pointer")
	}
	// A second dev-off finds no pointer, and is no fault.
	make("dev-off")
	// At 0.0.0 the launcher of the checkout then has nothing to run. With
	// a release's version it would fetch, so the test stops here.
	if version, _ := os.ReadFile(filepath.Join(repo, "plugin", "bin", "VERSION")); string(version) == "0.0.0\n" {
		again := exec.Command("/bin/sh", filepath.Join(repo, "plugin", "bin", "tally"), "version")
		again.Env = cmd.Env
		if out, err := again.CombinedOutput(); err == nil || string(out) != notReleased {
			t.Fatalf("the launcher with no pointer: %q, %v", out, err)
		}
	}
}

// The files of the plugin's bin directory: the launcher can be run, the
// version is the same in VERSION and in plugin.json, and the checksums
// file is empty until a release. No script of the repository writes a
// binary to the launcher's place.
func TestPluginBinFiles(t *testing.T) {
	bin := filepath.Join("..", "..", "plugin", "bin")
	// Git keeps one bit of a file's mode: that its owner can run it.
	fi, err := os.Lstat(filepath.Join(bin, "tally"))
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("plugin/bin/tally: %v, %v, want a file that can be run", fi, err)
	}
	script, _ := os.ReadFile(filepath.Join(bin, "tally"))
	if !strings.HasPrefix(string(script), "#!/bin/sh\n") {
		t.Fatalf("plugin/bin/tally is no sh script: it begins %q", string(script[:min(20, len(script))]))
	}
	version, err := os.ReadFile(filepath.Join(bin, "VERSION"))
	if err != nil || !strings.HasSuffix(string(version), "\n") || strings.Count(string(version), "\n") != 1 {
		t.Fatalf("plugin/bin/VERSION is not one line: %q, %v", version, err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin", ".claude-plugin", "plugin.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.Version+"\n" != string(version) {
		t.Fatalf("plugin.json has the version %q, VERSION has %q", manifest.Version, version)
	}
	// Until the first release the version is 0.0.0, and no binary has a checksum.
	if sums, err := os.ReadFile(filepath.Join(bin, "checksums.txt")); err != nil || (string(version) == "0.0.0\n") != (len(sums) == 0) {
		t.Fatalf("plugin/bin/checksums.txt with the version %q: %q, %v", version, sums, err)
	}
	if entries, _ := os.ReadDir(bin); len(entries) != 3 {
		t.Fatalf("plugin/bin holds %d files, want the launcher, VERSION and checksums.txt", len(entries))
	}
	// No script and no page builds into the launcher's place.
	root := filepath.Join("..", "..")
	var found []string
	for _, start := range []string{"Makefile", "README.md", "scripts", "docs", ".github"} {
		_ = filepath.WalkDir(filepath.Join(root, start), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			body, _ := os.ReadFile(path)
			for _, bad := range []string{"-o plugin/bin/tally", `"-o", BIN`, "> plugin/bin/tally", `o "$repo/plugin/bin/tally"`} {
				if strings.Contains(string(body), bad) {
					found = append(found, path+": "+bad)
				}
			}
			return nil
		})
	}
	if found != nil {
		t.Fatalf("a file still writes to plugin/bin/tally: %v", found)
	}
}
