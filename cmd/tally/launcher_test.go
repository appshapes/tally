package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	for _, tool := range []string{"awk", "cat", "chmod", "find", "mkdir", "mktemp", "mv", "readlink", "rm", "rmdir", "sleep"} {
		l.tool(tool)
	}
	if _, err := exec.LookPath("shasum"); err == nil {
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

// tool puts a real tool of this machine on the launcher's PATH.
func (l *launcher) tool(name string) {
	l.t.Helper()
	path, err := exec.LookPath(name)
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

// start starts the launcher as `/bin/sh <script>`. The minute is a hang
// catcher and no bound.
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
	if err := cmd.Start(); err != nil {
		cancel()
		l.t.Fatal(err)
	}
	l.pid = cmd.Process.Pid
	return func() launched {
		l.t.Helper()
		defer cancel()
		err := cmd.Wait()
		if ctx.Err() != nil {
			l.t.Fatalf("the launcher did not come back from %v", args)
		}
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			l.t.Fatal(err)
		}
		return launched{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
	}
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
	for _, hook := range []string{"UserPromptSubmit", "Stop", "SubagentStop", "SessionEnd"} {
		if got := l.run("{}", "hook", hook); got.code != 0 || got.stdout != "" || got.stderr != "" || l.curlCalls() != nil {
			t.Fatalf("hook %s on a cold cache: %+v, the calls to curl %q", hook, got, l.curlCalls())
		}
	}
	letGo := l.hold()
	if got := l.run("{}", "hook", "SessionStart"); got.code != 0 || got.stdout != startLine || got.stderr != "" {
		t.Fatalf("hook SessionStart on a cold cache: %+v, want the start line %q", got, startLine)
	}
	// The hook is back, and the download still runs.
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
	until(t, "the binary in its place", func() bool { return exists(l.place("1.2.3")) })
	until(t, "the lock given back", func() bool { return !exists(l.lock("1.2.3")) })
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
	until(t, "the call to curl", func() bool { return len(bad.curlCalls()) == 1 })
	until(t, "the lock given back", func() bool { return !exists(bad.lock("1.2.3")) })
	if entries, _ := os.ReadDir(filepath.Dir(bad.place("1.2.3"))); len(entries) != 0 {
		t.Fatalf("after a file that does not match: %v", entries)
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
	// The other download's lock is not this hook's to take away.
	time.Sleep(500 * time.Millisecond)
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
	until(t, "the binary in its place", func() bool { return exists(l.place("1.2.3")) })
	until(t, "the lock given back", func() bool { return !exists(l.lock("1.2.3")) })
	if calls := l.curlCalls(); len(calls) != 1 {
		t.Fatalf("the calls to curl: %q", calls)
	}
}

// Two commands at once on a cold cache: curl is called one time, and both
// run the binary.
func TestTwoCommandsAtOnceFetchOneTime(t *testing.T) {
	l := newLauncher(t, "1.2.3")
	letGo := l.hold()
	first := l.start(l.script, "", "report", "first")
	until(t, "the first command's call to curl", func() bool { return len(l.curlCalls()) == 1 })
	second := l.start(l.script, "", "report", "second")
	// The second command finds the lock and waits. A command that did not
	// would call curl at once: two seconds are time enough to see it.
	time.Sleep(2 * time.Second)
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
	done := n.start(n.script, "", "report")
	time.Sleep(2 * time.Second)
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

// A command that a signal ends in its download leaves nothing: not its new
// file, and not the lock. That holds in each shell of this machine.
func TestSignalInADownloadLeavesNothing(t *testing.T) {
	for _, shell := range shells() {
		l := newLauncher(t, "1.2.3")
		l.shell = shell
		l.hold()
		done := l.start(l.script, "", "report")
		until(t, "the call to curl", func() bool { return len(l.curlCalls()) == 1 })
		if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 1 || !exists(l.lock("1.2.3")) {
			t.Fatalf("%s, in the download: beside the binary's place %v, the lock %v", shell, entries, exists(l.lock("1.2.3")))
		}
		// The signal goes to the launcher and to what it started, as Ctrl-C does.
		if err := syscall.Kill(-l.pid, syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if got := done(); got.code == 0 || got.stdout != "" {
			t.Fatalf("%s, after the signal: %+v", shell, got)
		}
		if entries, _ := os.ReadDir(filepath.Dir(l.place("1.2.3"))); len(entries) != 0 || exists(l.lock("1.2.3")) {
			t.Fatalf("%s, after the signal: beside the binary's place %v, the lock %v", shell, entries, exists(l.lock("1.2.3")))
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
		until(t, "the binary in its place", func() bool { return exists(l.place("1.2.3")) })
		until(t, "the lock given back", func() bool { return !exists(l.lock("1.2.3")) })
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
