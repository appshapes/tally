package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Step 5b. The release's build, its script and its checksums check: `make
// cross`, `scripts/release.sh`, `scripts/release-ci-check.sh` and
// `scripts/checksums-check.sh`. Each test works in a scratch repository of
// its own: a copy of what a release needs of this tree, with a bare
// repository beside it as its origin. No test reads the network: a stand-in
// for `gh` on the PATH answers from files, and a stand-in for `sleep` does
// not wait. No tag and no commit of a test leaves its directory.

// scratch is a scratch repository.
type scratch struct {
	t *testing.T
	// dir is the repository, origin the bare repository it pushes to, and
	// tools the directory of the stand-ins, first on the PATH.
	dir, origin, tools string
	// gh is the directory that the stand-in for gh answers from.
	gh string
}

// standInGh answers three calls from files of `$GH_ANSWERS`, and writes
// each call down. `gh run list --workflow ci.yml --commit <sha>` prints the
// file `ci-<sha>`, or `ci` when there is none. `gh run list --workflow
// release.yml --event push` prints `release-run`, and without that event
// `release-run-by-hand`. `gh api` answers from the file `api`, one line for
// each call: a line `false <n>` is a published release with n files, and
// for any other line, and with no file, the call fails, as GitHub's does
// for a tag with no published release. Each line of `calls` begins
// with the GH_REPO that the call had. The stand-in knows each call that the
// scripts make: the repository, the workflow, the event, the whole sha of
// HEAD as the commit, and the address of the release. Any other call writes
// a line to the file `unknown`, and the test's end fails for that file. A
// file `fail`
// makes each call fail. A file whose name ends in `.next` takes the place
// of its file after the first call that read it.
const standInGh = `#!/bin/sh
printf 'GH_REPO=%s %s\n' "$GH_REPO" "$*" >> "$GH_ANSWERS/calls"
[ ! -e "$GH_ANSWERS/fail" ] || exit 1
all=$*
# A call that the stand-in does not know fails the test: the stand-in writes
# it down, and the test's end looks for that file.
unknown() {
  printf '%s: gh %s\n' "$1" "$all" >> "$GH_ANSWERS/unknown"
  exit 1
}
answer() {
  [ -e "$GH_ANSWERS/$1" ] || exit 0
  cat "$GH_ANSWERS/$1"
  [ ! -e "$GH_ANSWERS/$1.next" ] || mv "$GH_ANSWERS/$1.next" "$GH_ANSWERS/$1"
  exit 0
}
case "$1 $2" in
  "run list")
    shift 2
    repo=
    workflow=
    sha=
    event=
    while [ $# -gt 0 ]; do
      [ $# -ge 2 ] || unknown "an argument with no value ($1)"
      case "$1" in
        --repo) repo=$2 ;;
        --workflow) workflow=$2 ;;
        --commit) sha=$2 ;;
        --event) event=$2 ;;
        --limit|--json|--jq) ;;
        *) unknown "an argument that the stand-in does not know ($1)" ;;
      esac
      shift 2
    done
    [ "$repo" = appshapes/tally ] || unknown "another repository ($repo)"
    [ "$sha" = "$("$REAL_GIT" rev-parse HEAD)" ] || unknown "a commit that is not the whole sha of HEAD ($sha)"
    case "$workflow $event" in
      "ci.yml ")
        [ ! -e "$GH_ANSWERS/ci-$sha" ] || answer "ci-$sha"
        answer ci ;;
      "release.yml push") answer release-run ;;
      "release.yml ") answer release-run-by-hand ;;
    esac
    unknown "a workflow or an event that the stand-in does not know ($workflow, $event)" ;;
  "api "*)
    [ $# -eq 4 ] && [ "$3" = --jq ] || unknown "the arguments of gh api"
    printf '%s\n' "$2" | grep -Eq '^repos/appshapes/tally/releases/tags/v[0-9]+\.[0-9]+\.[0-9]+$' || unknown "an address that the stand-in does not know ($2)"
    # The file ` + "`api`" + ` has one line for each call, and its last line stays. GitHub answers this address for
    # a published release only: for a tag with no release, and for a draft, the call fails. So only a line
    # that begins with "false", which is the release's "draft", is an answer.
    [ -e "$GH_ANSWERS/api" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
    line=$(head -n 1 "$GH_ANSWERS/api")
    if [ "$(wc -l < "$GH_ANSWERS/api")" -gt 1 ]; then
      tail -n +2 "$GH_ANSWERS/api" > "$GH_ANSWERS/api.rest" && mv "$GH_ANSWERS/api.rest" "$GH_ANSWERS/api"
    fi
    case $line in
      "false "*) printf '%s\n' "$line"; exit 0 ;;
    esac
    echo "gh: Not Found (HTTP 404)" >&2
    exit 1 ;;
esac
unknown "a call that the stand-in does not know"
`

// standInMake does what `make push message=...` comes to, without the
// gate: it commits every change and pushes to origin. The gate would run
// these tests again. Every other target goes to the real make.
//
// Files of `$GH_ANSWERS` change what it does. `push-fails`: a push fails
// before its commit. `push-fails-after-staging`: it fails after `git add`.
// `push-fails-after-the-commit`: it fails after. `cross-fails`: the build
// fails.
// `hold-cross`: `make cross` writes the file `cross-called` and then does
// not come back, so that a test can send a signal in the build.
// `pin-push-fails`: the push of the marketplace's commit fails after
// `git add`. `pin-push-fails-after-the-commit`: it fails after the commit.
// `pin-push-fails-after-the-push`: it fails after origin took the commit.
// `hold-pin-push`: it stages the file, writes the file `pin-push-called`
// and does not come back. `hold-pin-push-after-the-commit`: the same, after
// the commit. Four more for the push of the marketplace, each of which
// fails: `pin-push-fails-after-the-push-with-a-file`, after origin took the
// commit, with an untracked file left in the tree;
// `pin-push-fails-after-origin-went-on`, after origin took the commit and
// one more commit of another clone; `pin-push-fails-after-a-pull`, after
// its pull brought a commit and before the commit of the file; and
// `pin-push-fails-and-origin-is-gone`, after the commit, with an origin
// that does not answer from then on.
const standInMake = `#!/bin/sh
case "$1" in
  push)
    case "$2" in
      *"Point the marketplace"*)
        if [ -e "$GH_ANSWERS/pin-push-fails" ]; then
          git add -A
          exit 1
        fi
        if [ -e "$GH_ANSWERS/hold-pin-push" ]; then
          git add -A
          echo "$PPID" > "$GH_ANSWERS/inner-shell"
          : > "$GH_ANSWERS/pin-push-called"
          exec "$REAL_SLEEP" 3600
        fi
        if [ -e "$GH_ANSWERS/hold-pin-push-after-the-commit" ]; then
          git add -A && git commit -q -m "${2#message=}"
          echo "$PPID" > "$GH_ANSWERS/inner-shell"
          : > "$GH_ANSWERS/pin-push-called"
          exec "$REAL_SLEEP" 3600
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-after-the-commit" ]; then
          git add -A && git commit -q -m "${2#message=}"
          exit 1
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-after-the-push" ]; then
          git add -A && git commit -q -m "${2#message=}" && git push -q origin master
          exit 1
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-after-the-push-with-a-file" ]; then
          git add -A && git commit -q -m "${2#message=}" && git push -q origin master
          : > left-by-make.txt
          exit 1
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-after-origin-went-on" ]; then
          git add -A && git commit -q -m "${2#message=}" && git push -q origin master
          git commit -q --allow-empty -m "0: A commit of another clone" && git push -q origin master && git reset -q --soft HEAD^
          exit 1
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-after-a-pull" ]; then
          git commit -q --allow-empty -m "0: A commit that the pull brought"
          exit 1
        fi
        if [ -e "$GH_ANSWERS/pin-push-fails-and-origin-is-gone" ]; then
          git add -A && git commit -q -m "${2#message=}"
          : > "$GH_ANSWERS/origin-is-gone"
          exit 1
        fi ;;
    esac
    [ ! -e "$GH_ANSWERS/push-fails" ] || exit 1
    git add -A || exit 1
    [ ! -e "$GH_ANSWERS/push-fails-after-staging" ] || exit 1
    git commit -q -m "${2#message=}" || exit 1
    [ ! -e "$GH_ANSWERS/push-fails-after-the-commit" ] || exit 1
    git push -q origin master
    exit ;;
  cross)
    [ ! -e "$GH_ANSWERS/cross-fails" ] || exit 1
    if [ -e "$GH_ANSWERS/hold-cross" ]; then
      : > "$GH_ANSWERS/cross-called"
      exec "$REAL_SLEEP" 3600
    fi ;;
esac
exec "$REAL_MAKE" "$@"
`

// versionLine is the version's line of plugin.json.
var versionLine = regexp.MustCompile(`"version": "[^"]*"`)

// standInGit stands in for the push of a tag, and for origin's answer about
// it, by a file of `$GH_ANSWERS`. `tag-push-lost`: the push is made, and
// gives an error. `tag-push-other`: the push fails, and origin has the tag
// on the commit that the file names. `tag-push-unknown`: the push fails,
// and `git ls-remote` fails also. `hold-tag-push`: the push writes the file
// `tag-push-called` and does not come back. `hold-after-the-tag-push`: the
// push is made, and then the same. `no-network`: a call that reads origin
// fails, and writes a line to the file `unknown`, which fails the test.
// `checkout-fails`: `git checkout HEAD` fails, and changes nothing.
// `origin-is-gone`: a call that reads or writes origin fails. Every
// other call is the real git's.
const standInGit = `#!/bin/sh
if [ "$1" = checkout ] && [ "$2" = HEAD ] && [ -e "$GH_ANSWERS/checkout-fails" ]; then
  exit 1
fi
if [ -e "$GH_ANSWERS/origin-is-gone" ]; then
  case "$1" in
    fetch|pull|push|ls-remote) exit 1 ;;
  esac
fi
if [ -e "$GH_ANSWERS/no-network" ]; then
  case "$1" in
    fetch|pull|push|ls-remote|clone)
      printf 'a call of git that reads origin, where nothing of the network is read: git %s\n' "$*" >> "$GH_ANSWERS/unknown"
      exit 1 ;;
  esac
fi
if [ "$1" = push ] && [ "$2" = origin ]; then
  case "$3" in
    v*)
      if [ -e "$GH_ANSWERS/tag-push-lost" ]; then
        "$REAL_GIT" "$@" >/dev/null 2>&1
        exit 1
      fi
      if [ -e "$GH_ANSWERS/tag-push-other" ]; then
        "$REAL_GIT" push -q origin "$(cat "$GH_ANSWERS/tag-push-other"):refs/tags/$3"
        exit 1
      fi
      [ ! -e "$GH_ANSWERS/tag-push-unknown" ] || exit 1
      if [ -e "$GH_ANSWERS/hold-tag-push" ]; then
        : > "$GH_ANSWERS/tag-push-called"
        exec "$REAL_SLEEP" 3600
      fi
      if [ -e "$GH_ANSWERS/hold-after-the-tag-push" ]; then
        "$REAL_GIT" "$@" >/dev/null 2>&1
        : > "$GH_ANSWERS/tag-push-called"
        exec "$REAL_SLEEP" 3600
      fi ;;
  esac
fi
if [ "$1" = ls-remote ] && [ -e "$GH_ANSWERS/tag-push-unknown" ]; then
  exit 128
fi
exec "$REAL_GIT" "$@"
`

// standInTar fails one of the two calls of the dry run's copy, by a file of
// `$GH_ANSWERS`, and is the real tar else. `tar-create-fails`: the call
// that makes the archive leaves an archive of no file, and fails.
// `tar-extract-fails`: the call that reads the archive fails. So a script
// that goes on after one of the two does not stop at the other.
const standInTar = `#!/bin/sh
archive=
prev=
for a in "$@"; do
  [ "$prev" = -cf ] && archive=$a
  [ "$prev" = -xf ] && extract=1
  prev=$a
done
if [ -n "$archive" ] && [ -e "$GH_ANSWERS/tar-create-fails" ]; then
  "$REAL_TAR" -cf "$archive" -T /dev/null
  exit 1
fi
if [ -n "${extract:-}" ] && [ -e "$GH_ANSWERS/tar-extract-fails" ]; then
  exit 1
fi
exec "$REAL_TAR" "$@"
`

// standInBrigade is no board. A release prints the board's step and runs
// none of it (ADR 0009): a call of `brigade` is written to the file that
// the end of each test reads, and fails. So every test of a scratch
// repository holds that no script of a release calls the board.
const standInBrigade = `#!/bin/sh
printf 'brigade %s\n' "$*" >> "$GH_ANSWERS/unknown"
exit 1
`

// originAddress is the address of the scratch repository's origin as its
// configuration has it: the repository that the marketplace file names. git
// goes to the bare repository beside it in its place (`insteadOf`). And the
// tests' git can use no protocol but `file` (GIT_ALLOW_PROTOCOL): so no
// test reads the network, and none can push to that repository.
const originAddress = "https://github.com/appshapes/tally.git"

const greenRun = "101 completed success https://example.invalid/run/101\n"
const redRun = "102 completed failure https://example.invalid/run/102\n"

// newScratch copies what a release needs of this tree into a new
// repository on `master`, commits it, and pushes it to a bare origin.
func newScratch(t *testing.T) *scratch {
	t.Helper()
	root := t.TempDir()
	s := &scratch{t: t, dir: filepath.Join(root, "tally"), origin: filepath.Join(root, "origin.git"), tools: filepath.Join(root, "tools"), gh: filepath.Join(root, "gh")}
	for _, dir := range []string{s.dir, s.tools, s.gh, filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	top := filepath.Join("..", "..")
	for _, name := range []string{"Makefile", "go.mod", "CHANGELOG.md", ".gitignore", "cmd", "internal", "plugin", filepath.Join("scripts", "release.sh"), filepath.Join("scripts", "release-ci-check.sh"), filepath.Join("scripts", "release-version.sh"), filepath.Join("scripts", "release-pin.sh"), filepath.Join("scripts", "release-lib.sh"), filepath.Join("scripts", "marketplace.sh"), filepath.Join("scripts", "checksums-check.sh")} {
		copyTree(t, filepath.Join(top, name), filepath.Join(s.dir, name))
	}
	// The scratch tree is the tree of no release, whatever this tree holds:
	// at a release's commit the files of this tree hold that release, and
	// these tests run in that commit also.
	s.write(filepath.Join(s.dir, "plugin", "bin", "VERSION"), "0.0.0\n", 0o644)
	s.write(filepath.Join(s.dir, "plugin", "bin", "checksums.txt"), "", 0o644)
	manifest := versionLine.ReplaceAllString(s.read("plugin/.claude-plugin/plugin.json"), `"version": "0.0.0"`)
	if strings.Count(manifest, `"version": "0.0.0"`) != 1 {
		t.Fatalf("plugin.json has no one line for the version:\n%s", manifest)
	}
	s.write(filepath.Join(s.dir, "plugin", ".claude-plugin", "plugin.json"), manifest, 0o644)
	s.write(filepath.Join(s.dir, "CHANGELOG.md"), "# Changelog\n\n## [Unreleased]\n\nNothing is released yet.\n", 0o644)
	if err := os.RemoveAll(filepath.Join(s.dir, ".claude-plugin")); err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(s.tools, "gh"), standInGh, 0o755)
	s.write(filepath.Join(s.tools, "make"), standInMake, 0o755)
	s.write(filepath.Join(s.tools, "git"), standInGit, 0o755)
	s.write(filepath.Join(s.tools, "tar"), standInTar, 0o755)
	s.write(filepath.Join(s.tools, "brigade"), standInBrigade, 0o755)
	s.write(filepath.Join(s.tools, "sleep"), "#!/bin/sh\nexit 0\n", 0o755)
	s.write(filepath.Join(s.gh, "ci"), greenRun, 0o600)
	s.git("init", "-q", "-b", "master")
	s.git("config", "user.name", "A test of Tally")
	s.git("config", "user.email", "test@example.invalid")
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Start")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "master", s.origin).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if unknown, err := os.ReadFile(filepath.Join(s.gh, "unknown")); err == nil {
			t.Errorf("a stand-in got a call that it does not know:\n%s", unknown)
		}
	})
	s.git("remote", "add", "origin", originAddress)
	s.git("config", "url."+s.origin+".insteadOf", originAddress)
	s.git("push", "-q", "origin", "master")
	return s
}

// copyTree copies a file or a directory, with the files' modes. It leaves
// out the test files of Go: the scratch repository runs no test.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if strings.HasSuffix(path, "_test.go") || !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (s *scratch) write(path, body string, mode os.FileMode) {
	s.t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scratch) read(name string) string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

// ran is what a command gave.
type ran struct {
	code           int
	stdout, stderr string
}

// command runs a command in the scratch repository. Its environment is the
// test's own, so that the build finds Go's caches, with the stand-ins first
// on the PATH, no configuration of git but the repository's, a directory of
// its own for temporary files, and the variables that `more` gives. Five
// minutes are a hang catcher and no bound: after them the command's process
// group is ended.
func (s *scratch) command(more []string, name string, args ...string) ran {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := s.prepared(ctx, more, name, args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	// The command has a process group of its own. At the bound the group
	// ends, and not the command's own process alone. A process that the
	// command left can still hold the two streams: the wait for them ends
	// two seconds after the command.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		s.t.Fatalf("%s %v did not come back", name, args)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		s.t.Fatal(err)
	}
	return ran{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

// prepared gives a command in the scratch repository, with the
// environment that `command` says, and not started.
func (s *scratch) prepared(ctx context.Context, more []string, name string, args ...string) *exec.Cmd {
	s.t.Helper()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = s.dir
	realMake, err := exec.LookPath("make")
	if err != nil {
		s.t.Fatal(err)
	}
	realSleep, err := exec.LookPath("sleep")
	if err != nil {
		s.t.Fatal(err)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		s.t.Fatal(err)
	}
	realTar, err := exec.LookPath("tar")
	if err != nil {
		s.t.Fatal(err)
	}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch key {
		case "PATH", "TMPDIR", "DRY_RUN", "work_item", "version", "MAKEFLAGS", "MAKELEVEL", "MFLAGS", "GOFLAGS", "GOENV", "GOWORK", "GODEBUG", "GOEXPERIMENT", "GOFIPS140", "GOAMD64", "GOARM64", "CGO_ENABLED":
		default:
			if !strings.HasPrefix(key, "RELEASE_") && !strings.HasPrefix(key, "GIT_") && !strings.HasPrefix(key, "GH_") && !strings.HasPrefix(key, "GITHUB_") {
				cmd.Env = append(cmd.Env, pair)
			}
		}
	}
	cmd.Env = append(cmd.Env, "PATH="+s.tools+string(os.PathListSeparator)+os.Getenv("PATH"), "TMPDIR="+filepath.Join(filepath.Dir(s.dir), "tmp"),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_ALLOW_PROTOCOL=file", "GH_ANSWERS="+s.gh, "REAL_MAKE="+realMake, "REAL_SLEEP="+realSleep, "REAL_GIT="+realGit, "REAL_TAR="+realTar, "RELEASE_CI_POLL_SECONDS=1")
	cmd.Env = append(cmd.Env, more...)
	return cmd
}

// git runs git in the scratch repository, and gives what it printed.
func (s *scratch) git(args ...string) string {
	s.t.Helper()
	got := s.command(nil, "git", args...)
	if got.code != 0 {
		s.t.Fatalf("git %v: %+v", args, got)
	}
	return strings.TrimSpace(got.stdout)
}

// release runs the release script, as `make release` does.
func (s *scratch) release(version string, more ...string) ran {
	s.t.Helper()
	return s.command(append([]string{"work_item=542"}, more...), "sh", "scripts/release.sh", version)
}

// state is what a refusal must not change: the commit, the tree, the tags
// here and every name on origin.
func (s *scratch) state() string {
	s.t.Helper()
	return strings.Join([]string{s.git("rev-parse", "HEAD"), s.git("status", "--porcelain", "--untracked-files=all"), s.git("tag", "-l"),
		s.git("ls-remote", "origin"), s.read("plugin/bin/VERSION"), s.read("plugin/bin/checksums.txt")}, "\n--\n")
}

// oneLine holds that a command refused with one line on stderr, which has
// the words, and with nothing on stdout.
func oneLine(t *testing.T, what string, got ran, words string) {
	t.Helper()
	if got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "release: ") || !strings.Contains(got.stderr, words) {
		t.Fatalf("%s: want exit 1 and the one line with %q, have %+v", what, words, got)
	}
}

// cross runs `make cross`, and gives the checksums file.
func (s *scratch) cross(version string) string {
	s.t.Helper()
	if got := s.command(nil, "make", "cross", "version="+version); got.code != 0 {
		s.t.Fatalf("make cross version=%s: %+v", version, got)
	}
	return s.read("dist/checksums.txt")
}

// pin makes the tree hold a release, as line 2 of the release's steps
// does, and commits it.
func (s *scratch) pin(version string) {
	s.t.Helper()
	sums := s.cross(version)
	s.write(filepath.Join(s.dir, "plugin", "bin", "VERSION"), version+"\n", 0o644)
	s.write(filepath.Join(s.dir, "plugin", "bin", "checksums.txt"), sums, 0o644)
	manifest := s.read("plugin/.claude-plugin/plugin.json")
	if len(versionLine.FindAllString(manifest, -1)) != 1 {
		s.t.Fatalf("plugin.json: %s", manifest)
	}
	s.write(filepath.Join(s.dir, "plugin", ".claude-plugin", "plugin.json"), versionLine.ReplaceAllString(manifest, `"version": "`+version+`"`), 0o644)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Pin "+version)
}

// changeGo changes one line of Go that goes into the binary.
func (s *scratch) changeGo() {
	s.t.Helper()
	source := s.read("cmd/tally/main.go")
	if strings.Count(source, "the version of this build") != 1 {
		s.t.Fatal("cmd/tally/main.go has no such words to change")
	}
	s.write(filepath.Join(s.dir, "cmd", "tally", "main.go"), strings.Replace(source, "the version of this build", "the version of this build, changed", 1), 0o644)
}

// `make cross` two times, in two directories, gives the same four files
// and the same checksums file, byte for byte. The file has one line for
// each binary, in the order of the names, and the binary of this machine
// prints its version.
func TestCrossGivesTheSameBytes(t *testing.T) {
	one, two := newScratch(t), newScratch(t)
	sums := one.cross("0.0.1")
	if again := one.cross("0.0.1"); again != sums {
		t.Fatalf("two builds in one directory:\n%s\n%s", sums, again)
	}
	if other := two.cross("0.0.1"); other != sums {
		t.Fatalf("two builds in two directories:\n%s\n%s", sums, other)
	}
	// A value from the command line, or from MAKEFLAGS, does not take the
	// place of one of the four variables of the build.
	for _, variable := range []string{"go_build_flags=-buildvcs=false", "go_build_env=GOAMD64=v3", "release_targets=darwin/arm64", "sha256=cksum"} {
		if got := two.command(nil, "make", "cross", "version=0.0.1", variable); got.code != 0 || two.read("dist/checksums.txt") != sums {
			t.Fatalf("make cross with %s on the command line: %+v\n%s\nwant\n%s", variable, got, two.read("dist/checksums.txt"), sums)
		}
		if got := two.command([]string{"MAKEFLAGS=" + variable}, "make", "cross", "version=0.0.1"); got.code != 0 || two.read("dist/checksums.txt") != sums {
			t.Fatalf("make cross with %s in MAKEFLAGS: %+v\n%s\nwant\n%s", variable, got, two.read("dist/checksums.txt"), sums)
		}
	}
	// The settings of Go that a user can have, in the environment and in
	// the file that `go env -w` writes, do not go into the bytes.
	settings := filepath.Join(filepath.Dir(two.dir), "go-env")
	two.write(settings, "GOFLAGS=-gcflags=all=-l\nGOEXPERIMENT=nodwarf5\nGOAMD64=v3\n", 0o600)
	hostile := []string{"GOENV=" + settings, "GOFLAGS=-gcflags=all=-N", "GOAMD64=v3", "GOARM64=v8.2", "CGO_ENABLED=1", "GODEBUG=madvdontneed=1"}
	if got := two.command(hostile, "make", "cross", "version=0.0.1"); got.code != 0 || two.read("dist/checksums.txt") != sums {
		t.Fatalf("a build with a user's settings of Go: %+v\n%s\nwant\n%s", got, two.read("dist/checksums.txt"), sums)
	}
	names := []string{"tally_0.0.1_darwin_amd64", "tally_0.0.1_darwin_arm64", "tally_0.0.1_linux_amd64", "tally_0.0.1_linux_arm64"}
	lines := strings.Split(strings.TrimSuffix(sums, "\n"), "\n")
	if len(lines) != len(names) {
		t.Fatalf("the checksums file:\n%s", sums)
	}
	for i, name := range names {
		hex, file, ok := strings.Cut(lines[i], "  ")
		if !ok || file != name || len(hex) != 64 || strings.Trim(hex, "0123456789abcdef") != "" {
			t.Fatalf("line %d of the checksums file: %q", i+1, lines[i])
		}
		a, errA := os.ReadFile(filepath.Join(one.dir, "dist", name))
		b, errB := os.ReadFile(filepath.Join(two.dir, "dist", name))
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s is not the same file in the two directories (%v, %v)", name, errA, errB)
		}
	}
	entries, err := os.ReadDir(filepath.Join(one.dir, "dist"))
	if err != nil || len(entries) != 5 {
		t.Fatalf("dist holds %v (%v), and a release has five files", entries, err)
	}
	own := "tally_0.0.1_" + runtime.GOOS + "_" + runtime.GOARCH
	if strings.Contains(sums, own+"\n") {
		if got := one.command(nil, filepath.Join(one.dir, "dist", own), "version"); got != (ran{0, "tally 0.0.1\n", ""}) {
			t.Fatalf("%s version: %+v", own, got)
		}
	}
	if got := one.command(nil, "make", "cross", "version=0.1"); got.code == 0 || !strings.Contains(got.stderr, "usage: make cross version=<n>.<n>.<n>") {
		t.Fatalf("make cross with a version that is none: %+v", got)
	}
}

// `scripts/checksums-check.sh` holds the version files and the checksums
// file to one release: each case of the plan's Step 5b, in a scratch
// repository with tags of its own.
func TestChecksumsCheck(t *testing.T) {
	check := func(s *scratch) ran { return s.command(nil, "sh", "scripts/checksums-check.sh") }
	passes := func(what string, s *scratch, words string) {
		t.Helper()
		if got := check(s); got.code != 0 || got.stderr != "" || !strings.HasPrefix(got.stdout, "checksums-check: ok: ") || !strings.Contains(got.stdout, words) {
			t.Fatalf("%s: want a pass with %q, have %+v", what, words, got)
		}
	}
	fails := func(what string, s *scratch, words string) {
		t.Helper()
		if got := check(s); got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "checksums-check: ") || !strings.Contains(got.stderr, words) {
			t.Fatalf("%s: want exit 1 and the one line with %q, have %+v", what, words, got)
		}
	}
	sums := filepath.Join("plugin", "bin", "checksums.txt")

	s := newScratch(t)
	passes("0.0.0 and the empty file", s, "0.0.0")
	s.write(filepath.Join(s.dir, sums), strings.Repeat("0", 64)+"  tally_0.0.0_darwin_amd64\n", 0o644)
	fails("0.0.0 and one line in the file", s, "is not empty at the version 0.0.0")

	s = newScratch(t)
	s.write(filepath.Join(s.dir, "plugin", "bin", "VERSION"), "0.0.1\n", 0o644)
	fails("VERSION and plugin.json with two versions", s, "the two hold one version")

	// A version, no tag of it, and the file that a fresh build gives.
	s = newScratch(t)
	s.pin("0.0.1")
	passes("a version, no tag, the file of a fresh build", s, "a fresh build of 0.0.1")
	good := s.read(sums)
	digit := "1"
	if good[0] == '1' {
		digit = "2"
	}
	s.write(filepath.Join(s.dir, sums), digit+good[1:], 0o644)
	fails("a version, no tag, one digit changed", s, "is not what a fresh build of 0.0.1 gives")
	s.write(filepath.Join(s.dir, sums), strings.Join(strings.Split(good, "\n")[1:], "\n"), 0o644)
	fails("a version, three lines", s, "does not have the four lines of 0.0.1")
	s.write(filepath.Join(s.dir, sums), good, 0o644)

	// A version, its tag on the commit that holds the file, and a later
	// commit that changes a line of Go.
	s.git("tag", "v0.0.1")
	s.changeGo()
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Change a line of Go")
	passes("a tag, and a later commit that changes Go", s, "is the file of the tag v0.0.1")

	// That later commit in a clone that has no tags.
	bare := filepath.Join(filepath.Dir(s.dir), "no-tags")
	if got := s.command(nil, "git", "clone", "-q", "--no-tags", s.dir, bare); got.code != 0 {
		t.Fatalf("git clone --no-tags: %+v", got)
	}
	noTags := &scratch{t: t, dir: bare, tools: s.tools, gh: s.gh}
	fails("a later commit, in a clone with no tags", noTags, "fetch the tags: git fetch --tags origin")

	// The same, with the file changed in that later commit.
	s.write(filepath.Join(s.dir, sums), digit+good[1:], 0o644)
	fails("a tag, and the file changed after it", s, "is not the file of the tag v0.0.1")
}

// Each refusal of the release's line 1 is one line, and changes nothing.
// A run that passes each of them makes the release.
func TestReleaseRefusals(t *testing.T) {
	s := newScratch(t)
	changelog := s.read("CHANGELOG.md")
	s.write(filepath.Join(s.dir, "CHANGELOG.md"), changelog+"\n## [0.0.1]\n\nThe first release.\n", 0o644)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Write the section of 0.0.1")
	s.git("push", "-q", "origin", "master")
	head := s.git("rev-parse", "HEAD")
	start := s.state()
	// refused runs the script, holds the one line, and holds that the
	// state is the one before the run.
	refused := func(what, version, words string, more ...string) {
		t.Helper()
		before := s.state()
		oneLine(t, what, s.release(version, more...), words)
		if after := s.state(); after != before {
			t.Fatalf("%s changed the repository:\n%s\n----\n%s", what, before, after)
		}
	}

	for _, version := range []string{"", "0.1", "v0.0.1", "0.0.1-rc1", "0.0.1 ", "1.2.3.4"} {
		refused("the version "+version, version, "not a version <n>.<n>.<n>")
	}
	refused("a version of two lines", "0.0.1\nx", "not a version <n>.<n>.<n>")
	refused("the version 0.0.0", "0.0.0", "0.0.0 is the version of no release")
	refused("a wait that is no number", "0.0.1", "RELEASE_PUBLISH_WAIT_SECONDS and RELEASE_CI_POLL_SECONDS are whole numbers of seconds (got '30m')", "RELEASE_PUBLISH_WAIT_SECONDS=30m")
	refused("a poll of 0", "0.0.1", "RELEASE_CI_POLL_SECONDS is at least 1", "RELEASE_CI_POLL_SECONDS=0")
	oneLine(t, "no work item", s.command([]string{"work_item="}, "sh", "scripts/release.sh", "0.0.1"), "work_item is the number")
	oneLine(t, "a work item that is no number", s.command([]string{"work_item=five"}, "sh", "scripts/release.sh", "0.0.1"), "work_item is the number")

	s.write(filepath.Join(s.dir, "a-new-file"), "untracked\n", 0o644)
	refused("an untracked file", "0.0.1", "the tree is not clean")
	if err := os.Remove(filepath.Join(s.dir, "a-new-file")); err != nil {
		t.Fatal(err)
	}

	s.git("checkout", "-q", "-b", "other")
	refused("a branch other than master", "0.0.1", "this is the branch 'other'")
	s.git("checkout", "-q", "master")
	s.git("branch", "-q", "-D", "other")

	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit that origin does not have")
	refused("a master that is not origin's", "0.0.1", "master is not origin's master")
	s.git("reset", "-q", "--hard", head)

	// An origin that cannot be fetched: one line, and git's own lines stay
	// out.
	missing := filepath.Join(filepath.Dir(s.dir), "no-such-origin.git")
	s.git("config", "--unset", "url."+s.origin+".insteadOf")
	s.git("config", "url."+missing+".insteadOf", originAddress)
	oneLine(t, "an origin that cannot be fetched", s.release("0.0.1"), "cannot fetch origin's master")
	s.git("config", "--unset", "url."+missing+".insteadOf")
	s.git("config", "url."+s.origin+".insteadOf", originAddress)

	// An origin that is another repository than the marketplace's.
	another := "https://github.com/another/tally.git"
	s.git("config", "url."+s.origin+".insteadOf", another)
	s.git("remote", "set-url", "origin", another)
	oneLine(t, "an origin that is another repository", s.release("0.0.1"), "origin is the repository another/tally, and the marketplace file names appshapes/tally")
	s.git("remote", "set-url", "origin", originAddress)
	s.git("config", "url."+s.origin+".insteadOf", originAddress)

	// A push address of its own would send each push to another place.
	s.git("config", "remote.origin.pushurl", s.origin)
	refused("an origin with a push address of its own", "0.0.1", "origin has a push address of its own")
	s.git("config", "--unset", "remote.origin.pushurl")

	// A master that is behind origin's, in a clone that does not know it
	// yet: the script fetches origin's master before it compares.
	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit that this clone will not have")
	s.git("push", "-q", "origin", "master")
	s.git("reset", "-q", "--hard", head)
	s.git("update-ref", "refs/remotes/origin/master", head)
	oneLine(t, "a master that is behind origin's", s.release("0.0.1"), "master is not origin's master")
	s.git("reset", "-q", "--hard", "origin/master")
	head = s.git("rev-parse", "HEAD")

	// A version that is no step up from the highest release of origin. The
	// numbers are compared as numbers: 0.0.9 is not higher than 0.0.10.
	s.git("tag", "-a", "v0.0.10", "-m", "v0.0.10")
	s.git("push", "-q", "origin", "v0.0.10")
	s.git("tag", "-d", "v0.0.10")
	oneLine(t, "a version that is no step up", s.release("0.0.9"), "the version 0.0.9 is not higher than the release 0.0.10")
	oneLine(t, "a version that is a step up", s.release("0.0.11"), "CHANGELOG.md has no section '## [0.0.11]'")
	s.git("push", "-q", "origin", ":refs/tags/v0.0.10")
	s.git("tag", "-d", "v0.0.10")
	// The first and the second number count as numbers also, each before
	// the numbers after it.
	for _, c := range []struct {
		tag, version string
		higher       bool
	}{{"v0.10.0", "0.9.0", false}, {"v0.9.5", "0.10.0", true}, {"v1.0.0", "0.9.9", false}, {"v0.9.9", "1.0.0", true}, {"v10.0.0", "9.0.0", false}, {"v9.0.0", "10.0.0", true}} {
		s.git("tag", "-a", c.tag, "-m", c.tag)
		s.git("push", "-q", "origin", c.tag)
		words := "the version " + c.version + " is not higher than the release " + strings.TrimPrefix(c.tag, "v")
		if c.higher {
			words = "CHANGELOG.md has no section '## [" + c.version + "]'"
		}
		oneLine(t, c.version+" after "+c.tag, s.release(c.version), words)
		s.git("push", "-q", "origin", ":refs/tags/"+c.tag)
		s.git("tag", "-d", c.tag)
	}

	s.git("tag", "v0.0.1")
	refused("the tag, here", "0.0.1", "the tag v0.0.1 is there already")
	s.git("push", "-q", "origin", "v0.0.1")
	s.git("tag", "-d", "v0.0.1")
	// The script fetches origin's tags before it looks, so the tag of
	// origin is here after the run: that is all a refusal may change.
	oneLine(t, "the tag, on origin", s.release("0.0.1"), "the tag v0.0.1 is there already")
	s.git("push", "-q", "origin", ":refs/tags/v0.0.1")
	s.git("tag", "-d", "v0.0.1")

	refused("no section in the changelog", "0.0.2", "CHANGELOG.md has no section '## [0.0.2]'")
	// The heading's own text, and no pattern: `## [0-0-3]` is no section of
	// 0.0.3, and a heading that is not at a line's start is none.
	s.write(filepath.Join(s.dir, "CHANGELOG.md"), s.read("CHANGELOG.md")+"\n## [0-0-3]\n\nNo release.\n\nSee ## [0.0.4] for more.\n", 0o644)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Write two headings that are no sections")
	s.git("push", "-q", "origin", "master")
	head = s.git("rev-parse", "HEAD")
	start = s.state()
	refused("a heading that a pattern takes", "0.0.3", "CHANGELOG.md has no section '## [0.0.3]'")
	refused("a heading in the middle of a line", "0.0.4", "CHANGELOG.md has no section '## [0.0.4]'")

	s.write(filepath.Join(s.gh, "ci"), redRun, 0o600)
	refused("a red run of ci.yml", "0.0.1", "no green run of ci.yml on the commit this release starts from, and nothing is changed: ci.yml on "+head+": failure (run 102")
	s.write(filepath.Join(s.gh, "ci"), "", 0o600)
	refused("no run of ci.yml", "0.0.1", "ci.yml has no run on "+head, "RELEASE_CI_APPEAR_SECONDS=0")
	// In the next two the check waits first: its lines of progress are on
	// stdout, and the refusal is still the one line on stderr.
	afterAWait := func(what, words string, more ...string) {
		t.Helper()
		before := s.state()
		got := s.release("0.0.1", more...)
		for _, line := range strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n") {
			if !strings.HasPrefix(line, "release-ci: ") {
				t.Fatalf("%s: a line on stdout is no line of the check's progress: %+v", what, got)
			}
		}
		got.stdout = ""
		oneLine(t, what, got, words)
		if after := s.state(); after != before {
			t.Fatalf("%s changed the repository:\n%s\n----\n%s", what, before, after)
		}
	}
	s.write(filepath.Join(s.gh, "ci"), "103 in_progress - https://example.invalid/run/103\n", 0o600)
	afterAWait("a run of ci.yml that does not end", "run 103 is still in_progress after 2s", "RELEASE_CI_WAIT_SECONDS=2")
	s.write(filepath.Join(s.gh, "fail"), "", 0o600)
	afterAWait("a GitHub that does not answer", "five times in a row")
	if err := os.Remove(filepath.Join(s.gh, "fail")); err != nil {
		t.Fatal(err)
	}

	if now := s.state(); now != start {
		t.Fatalf("the refusals changed the repository:\n%s\n----\n%s", start, now)
	}
	// A run in progress is waited for, and then read: green. So every
	// refusal is passed, and the release is made.
	s.write(filepath.Join(s.gh, "ci"), "104 in_progress - https://example.invalid/run/104\n", 0o600)
	s.write(filepath.Join(s.gh, "ci.next"), greenRun, 0o600)
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	got := s.release("0.0.1")
	if got.code != 0 || ownLines(got.stderr) != "" ||
		!strings.HasPrefix(got.stdout, "release-ci: ci.yml on "+head+": run 104 is in_progress; waiting for it to end (https://example.invalid/run/104)\n"+
			"release-ci: ci.yml on "+head+": success (run 101, https://example.invalid/run/101)\n") ||
		!strings.HasSuffix(got.stdout, "release: 6. the marketplace is at 0.0.1: the release is done\n"+boardStep("release", "0.0.1")) {
		t.Fatalf("a run that passes every refusal: %+v", got)
	}
}

// With DRY_RUN=1 the script builds in a copy of the tree, prints the
// checksums, lines 3 to 6 and the board's step, reads nothing of GitHub, and
// changes nothing:
// the tree is as it was, and no tag is made.
func TestReleaseDryRun(t *testing.T) {
	s := newScratch(t)
	want := newScratch(t)
	want.pin("0.0.1")
	before := s.state()
	// With this file, a call of git that reads origin fails the test.
	s.write(filepath.Join(s.gh, "no-network"), "", 0o600)
	got := s.release("0.0.1", "DRY_RUN=1")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("the dry run: %+v", got)
	}
	if unknown, err := os.ReadFile(filepath.Join(s.gh, "unknown")); err == nil {
		t.Fatalf("the dry run read origin:\n%s", unknown)
	}
	if err := os.Remove(filepath.Join(s.gh, "no-network")); err != nil {
		t.Fatal(err)
	}
	head := s.git("rev-parse", "HEAD")
	if wantOut := "release: DRY_RUN=1: a run that is no dry run fetches origin here, with its tags, and refuses when master is not origin's or the tag v0.0.1 is on origin\n" +
		"release: DRY_RUN=1: a run that is no dry run refuses here: CHANGELOG.md has no section '## [0.0.1]': write the release's section first\n" +
		"release: DRY_RUN=1: a run that is no dry run reads ci.yml's run on " + head + " here, waits for one in progress, and refuses unless it is green\n" +
		"release: DRY_RUN=1: 2. the version 0.0.1 in plugin/bin/VERSION and plugin/.claude-plugin/plugin.json, the four binaries, and these lines for plugin/bin/checksums.txt:\n" +
		want.read("plugin/bin/checksums.txt") +
		"release: DRY_RUN=1: 3. make push message=\"542: Release 0.0.1\", and a wait for a green run of ci.yml on that commit\n" +
		"release: DRY_RUN=1: 4. git tag -a v0.0.1 -m v0.0.1 on that commit, and git push origin v0.0.1\n" +
		"release: DRY_RUN=1: 5. a wait until release.yml has published the release v0.0.1 with its five files\n" +
		"release: DRY_RUN=1: 6. make push message=\"542: Point the marketplace at 0.0.1\", with this file as .claude-plugin/marketplace.json, where the sha is that commit's:\n" +
		marketplaceFile("<the commit of the release>") +
		boardStep("release: DRY_RUN=1", "0.0.1") +
		"release: DRY_RUN=1: nothing is changed in the tree, and no tag is made\n"; got.stdout != wantOut {
		t.Fatalf("the dry run printed:\n%s\nwant:\n%s", got.stdout, wantOut)
	}
	if after := s.state(); after != before {
		t.Fatalf("the dry run changed the repository:\n%s\n----\n%s", before, after)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "dist")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the dry run built in the tree: dist is there (%v)", err)
	}
	if entries, err := os.ReadDir(filepath.Join(filepath.Dir(s.dir), "tmp")); err != nil || len(entries) != 0 {
		t.Fatalf("the dry run left its copy of the tree: %v (%v)", entries, err)
	}
	if calls, err := os.ReadFile(filepath.Join(s.gh, "calls")); err == nil {
		t.Fatalf("the dry run asked GitHub: %s", calls)
	}
	// A dry run in a tree that is not clean says so, and builds that tree.
	s.write(filepath.Join(s.dir, "a-new-file"), "untracked\n", 0o644)
	if got := s.release("0.0.1", "DRY_RUN=1"); got.code != 0 || !strings.HasPrefix(got.stdout, "release: DRY_RUN=1: a run that is no dry run refuses here: the tree is not clean") {
		t.Fatalf("the dry run in a tree that is not clean: %+v", got)
	}
}

// withSection writes the changelog's section of a version into the scratch
// repository, and pushes that: a release refuses without it.
func (s *scratch) withSection(version string) {
	s.t.Helper()
	s.write(filepath.Join(s.dir, "CHANGELOG.md"), s.read("CHANGELOG.md")+"\n## ["+version+"]\n\nA release.\n", 0o644)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: Write the section of "+version)
	s.git("push", "-q", "origin", "master")
}

// Lines 2 to 6 of the release's steps: the version files and the
// checksums, the release commit on origin, the tag on that commit, the wait
// for the release, and the commit that points the marketplace at the
// release.
func TestReleaseSteps(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	start := s.git("rev-parse", "HEAD")
	want := newScratch(t)
	want.pin("0.0.1")
	// Line 5's own path. At first GitHub has no release of the tag, and the
	// call for it fails, while release.yml's run is in progress: the script
	// waits. A published release with four files is not the release yet:
	// the script asks again, and takes the one with five.
	s.write(filepath.Join(s.gh, "api"), "no release\nfalse 4\nfalse 5\n", 0o600)
	s.write(filepath.Join(s.gh, "release-run"), "in_progress -\n", 0o600)
	got := s.release("0.0.1")
	if got.code != 0 || ownLines(got.stderr) != "" {
		t.Fatalf("the release: %+v", got)
	}
	if asked := strings.Count(string(must(os.ReadFile(filepath.Join(s.gh, "calls")))), " api repos/appshapes/tally/releases/tags/v0.0.1 "); asked != 4 {
		t.Fatalf("the scripts asked for the release %d times: no release, then one with four files, then one with five, and one time more for the marketplace, is four times", asked)
	}
	if runs := strings.Count(string(must(os.ReadFile(filepath.Join(s.gh, "calls")))), " run list --repo appshapes/tally --workflow release.yml --event push "); runs != 2 {
		t.Fatalf("the script looked at release.yml's run %d times: one time after each look that found no release of five files, which is two times", runs)
	}
	// The last commit points the marketplace at the release, and the commit
	// before it is the release commit.
	last, commit := s.git("rev-parse", "HEAD"), s.git("rev-parse", "HEAD^")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(commit) || s.git("log", "-1", "--format=%s") != "542: Point the marketplace at 0.0.1" || s.git("show", "--format=", "--name-only", "HEAD") != ".claude-plugin/marketplace.json" {
		t.Fatalf("line 6: the file\n%s\nthe commit %q with %q", s.read(".claude-plugin/marketplace.json"), s.git("log", "-1", "--format=%s"), s.git("show", "--format=", "--name-only", "HEAD"))
	}
	if s.read("plugin/bin/VERSION") != "0.0.1\n" || !strings.Contains(s.read("plugin/.claude-plugin/plugin.json"), `"version": "0.0.1"`) || s.read("plugin/bin/checksums.txt") != want.read("plugin/bin/checksums.txt") {
		t.Fatalf("line 2: VERSION %q, plugin.json %s, the checksums\n%s", s.read("plugin/bin/VERSION"), s.read("plugin/.claude-plugin/plugin.json"), s.read("plugin/bin/checksums.txt"))
	}
	if commit == start || s.git("rev-parse", commit+"^") != start || s.git("log", "-1", "--format=%s", commit) != "542: Release 0.0.1" || s.git("status", "--porcelain") != "" {
		t.Fatalf("line 3: the commit %s on %s, %q", commit, start, s.git("log", "-1", "--format=%s", commit))
	}
	if origin := s.git("ls-remote", "origin", "refs/heads/master", "refs/tags/v0.0.1^{}"); origin != last+"\trefs/heads/master\n"+commit+"\trefs/tags/v0.0.1^{}" {
		t.Fatalf("lines 3, 4 and 6: origin holds\n%s\nthe release commit is %s, and the last commit is %s", origin, commit, last)
	}
	if kind := s.git("cat-file", "-t", "v0.0.1"); kind != "tag" || s.git("tag", "-l", "--format=%(contents:subject)", "v0.0.1") != "v0.0.1" {
		t.Fatalf("line 4: the tag is a %s with the message %q", kind, s.git("tag", "-l", "--format=%(contents:subject)", "v0.0.1"))
	}
	if !strings.HasSuffix(got.stdout, "release: 6. the marketplace is at 0.0.1: the release is done\n"+boardStep("release", "0.0.1")) || !strings.Contains(got.stdout, "release: 5. the release v0.0.1 is published with its five files\n") || !strings.Contains(got.stdout, "release: 3. ci.yml is green on the release commit "+commit+"\n") {
		t.Fatalf("the release printed:\n%s", got.stdout)
	}
	if calls := string(must(os.ReadFile(filepath.Join(s.gh, "calls")))); !strings.Contains(calls, "--commit "+start+" ") || !strings.Contains(calls, "--commit "+commit+" ") || !strings.Contains(calls, "releases/tags/v0.0.1") {
		t.Fatalf("the calls to gh:\n%s", calls)
	}
}

// boardStep is the board's step as a release prints it (ADR 0009, ADR 0012). `first` is
// what stands before the first line's words: the name of the script whose
// lines they are, and `DRY_RUN=1` behind it in a dry run. Each line after
// the first has the script's name alone. The release's work item is 542 in
// these tests.
func boardStep(first, version string) string {
	script, _, _ := strings.Cut(first, ":")
	var b strings.Builder
	b.WriteString(first + `: after the release, by hand, once work item 542 is in Done: write the release on the board, one command at a time (docs/agent/repository/gates.md, "A release is written on the board"):` + "\n")
	for _, line := range []string{
		"     brigade release Tally   (the releases, with the one to come)",
		"     brigade release rename Tally <the one to come> " + version + "   (when " + version + " is not there, and the one to come has another number and never came out)",
		"     brigade release add Tally " + version + "   (when " + version + " is not there, and none is to come)",
		"     brigade release show Tally " + version + "   (the work items that it has already)",
		"     brigade work-item list --list done --tag tally",
		"     brigade work-item release <n> Tally " + version + "   (each one whose work is in the tag v" + version + " and that the release does not have yet, 542 too)",
		"     brigade work-item release <n> Tally " + version + " --not   (before the next line, each one that the release has and whose work is not in the tag)",
		"     brigade release publish Tally " + version,
		"     brigade release add Tally <next>   (the release to come after " + version + ", unless one is to come already)",
		"     brigade work-item release <n> Tally <next>   (each one in Done whose work ships and is not in the tag)",
		"     brigade work-item close <n> done   (each one whose landing comment says that nothing ships)",
		"     brigade roadmap --project Tally",
		"     brigade work-item close <roadmap item> done   (each one to settle, when all work under it is closed or out, and no part of its goal is without a work item)",
	} {
		b.WriteString(script + ": " + line + "\n")
	}
	return b.String()
}

// The board's step is the last thing that a release prints, one time, and
// no script of a release runs `brigade` (ADR 0009). `newScratch` puts a
// stand-in for `brigade` first on the PATH of every test of a scratch
// repository: it fails, and writes its call where the end of the test reads
// it. So each of those tests holds that a release makes no call to the
// board; this one says it by name, and shows that the stand-in is what a
// script would find. `TestReleaseWithNoBrigadeOnThePath` is the run with no
// `brigade` at all.
func TestReleasePrintsTheBoardsStepAndRunsNoneOfIt(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	const words = "write the release on the board"
	got := s.release("0.0.1")
	step := boardStep("release", "0.0.1")
	if got.code != 0 || !strings.HasSuffix(got.stdout, "release: 6. the marketplace is at 0.0.1: the release is done\n"+step) || strings.Count(got.stdout, words) != 1 {
		t.Fatalf("the release prints the board's step last, one time: %+v", got)
	}
	// `make release-pin` by itself prints the same step, as its own lines.
	got = s.command([]string{"work_item=542"}, "make", "release-pin", "version=0.0.1")
	if got.code != 0 || got.stderr != "" || !strings.HasSuffix(got.stdout, boardStep("release-pin", "0.0.1")) || strings.Count(got.stdout, words) != 1 {
		t.Fatalf("make release-pin prints the board's step last, one time: %+v", got)
	}
	// A dry run prints it after its line 6, before its own last line.
	got = s.release("0.0.2", "DRY_RUN=1")
	if got.code != 0 || !strings.HasSuffix(got.stdout, boardStep("release: DRY_RUN=1", "0.0.2")+"release: DRY_RUN=1: nothing is changed in the tree, and no tag is made\n") || strings.Count(got.stdout, words) != 1 {
		t.Fatalf("the dry run prints the board's step: %+v", got)
	}
	// None of the step was run: the stand-in got no call.
	unknown := filepath.Join(s.gh, "unknown")
	if calls, err := os.ReadFile(unknown); err == nil {
		t.Fatalf("a release ran brigade:\n%s", calls)
	}
	// The control: a script that does call `brigade` finds the stand-in,
	// and the call is seen.
	if got := s.command(nil, "sh", "-c", "brigade release Tally"); got.code != 1 {
		t.Fatalf("the stand-in for brigade: %+v", got)
	}
	if calls := string(must(os.ReadFile(unknown))); calls != "brigade release Tally\n" {
		t.Fatalf("the stand-in for brigade wrote %q", calls)
	}
	if err := os.Remove(unknown); err != nil {
		t.Fatal(err)
	}
}

// A release needs no `brigade`: with none on the PATH, a release runs to its
// end and prints the board's step, and so do `release-pin` by itself and a
// dry run. The PATH here is the stand-ins without the one for `brigade`,
// and each directory of the test's own PATH that holds no `brigade`. When a
// directory that is left out holds a tool that a release needs, this machine
// cannot make such a PATH, and the test is skipped: CI's runner has no
// `brigade`, so nothing is left out there and the test runs.
func TestReleaseWithNoBrigadeOnThePath(t *testing.T) {
	s := newScratch(t)
	if err := os.Remove(filepath.Join(s.tools, "brigade")); err != nil {
		t.Fatal(err)
	}
	dirs := []string{s.tools}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "brigade")); err == nil {
			continue
		}
		dirs = append(dirs, dir)
	}
	path := "PATH=" + strings.Join(dirs, string(os.PathListSeparator))
	if got := s.command([]string{path}, "sh", "-c", "command -v brigade"); got.code == 0 {
		t.Fatalf("this PATH still has a brigade: %+v", got)
	}
	const tools = "for tool in sh go cat cp rm mkdir awk sed grep mktemp sort cut tr xargs; do command -v \"$tool\" >/dev/null || { echo \"$tool\"; exit 1; }; done; command -v sha256sum >/dev/null || command -v shasum >/dev/null || { echo shasum; exit 1; }"
	if got := s.command([]string{path}, "sh", "-c", tools); got.code != 0 {
		t.Skipf("a directory of the PATH that holds brigade is the only one with this tool: %s", got.stdout)
	}
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	if got := s.release("0.0.1", path); got.code != 0 || !strings.HasSuffix(got.stdout, "release: 6. the marketplace is at 0.0.1: the release is done\n"+boardStep("release", "0.0.1")) {
		t.Fatalf("a release with no brigade on the PATH: %+v", got)
	}
	if got := s.command([]string{"work_item=542", path}, "sh", "scripts/release-pin.sh", "0.0.1"); got.code != 0 || got.stderr != "" || !strings.HasSuffix(got.stdout, boardStep("release-pin", "0.0.1")) {
		t.Fatalf("release-pin with no brigade on the PATH: %+v", got)
	}
	if got := s.release("0.0.2", "DRY_RUN=1", path); got.code != 0 || !strings.HasSuffix(got.stdout, boardStep("release: DRY_RUN=1", "0.0.2")+"release: DRY_RUN=1: nothing is changed in the tree, and no tag is made\n") {
		t.Fatalf("a dry run with no brigade on the PATH: %+v", got)
	}
}

// stopLines gives the lines of the release script and of release-pin of a
// stream, in their order.
func stopLines(stream string) string {
	var own string
	for _, line := range strings.SplitAfter(stream, "\n") {
		if strings.HasPrefix(line, "release: ") || strings.HasPrefix(line, "release-pin: ") {
			own += line
		}
	}
	return own
}

// signalInTheLastLine is the release's own line for a signal in its last
// line. It says only what is sure.
const signalInTheLastLine = "release: STOPPED: a signal ended the release in its last line, and the release v0.0.1 is published. When a line of release-pin before this one begins STOPPED, or says that the marketplace is at 0.0.1, that line says where the marketplace is and what comes next. Else release-pin changed nothing: run make release-pin version=0.0.1 work_item=542\n"

// pinStopped is the release's own line after `release-pin` stopped. It says
// only what is sure also.
const pinStopped = "release: STOPPED: the release v0.0.1 is published, and release-pin stopped. When its line before this one begins STOPPED, that line says where the marketplace is and what comes next. Else release-pin changed nothing: mend what its line names, and run make release-pin version=0.0.1 work_item=542\n"

// ownLines gives the script's own lines of a stream: git prints lines of
// its own on stderr when it pushes.
func ownLines(stream string) string {
	var own string
	for _, line := range strings.SplitAfter(stream, "\n") {
		if strings.HasPrefix(line, "release: ") {
			own += line
		}
	}
	return own
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

// A release that stopped. A red run on the release commit: the line says
// so, and no tag is made; the same command again, with the run green, makes
// no second commit and goes on. A release.yml that failed after the tag:
// the line says so. A release that is not published in time: the line says
// so.
func TestReleaseThatStopped(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	start := s.git("rev-parse", "HEAD")
	// Green on the commit the release starts from, red on every other.
	s.write(filepath.Join(s.gh, "ci-"+start), greenRun, 0o600)
	s.write(filepath.Join(s.gh, "ci"), redRun, 0o600)
	got := s.release("0.0.1")
	if got.code != 1 || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "release: STOPPED: the run of ci.yml on the release commit is not green, and no tag is made (ci.yml on ") || !strings.Contains(got.stderr, "failure (run 102") {
		t.Fatalf("a red run on the release commit: %+v", got)
	}
	commit := s.git("rev-parse", "HEAD")
	if s.git("rev-parse", "HEAD^") != start || s.git("tag", "-l") != "" || s.git("ls-remote", "--refs", "origin") != commit+"\trefs/heads/master" {
		t.Fatalf("after the stop: HEAD %s, the tags %q, origin\n%s", commit, s.git("tag", "-l"), s.git("ls-remote", "--refs", "origin"))
	}

	// The job is run again and is green: the same command goes on from the
	// wait, with no second commit. Then release.yml fails.
	s.write(filepath.Join(s.gh, "ci"), greenRun, 0o600)
	s.write(filepath.Join(s.gh, "release-run"), "completed failure\n", 0o600)
	got = s.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || strings.Count(own, "\n") != 1 || !strings.HasPrefix(own, "release: STOPPED: the tag v0.0.1 is pushed and release.yml failed: nothing is published") {
		t.Fatalf("a release.yml that failed: %+v", got)
	}
	if !strings.Contains(got.stdout, "release: 3. nothing to commit: this commit holds the release 0.0.1 already, and origin has it\n") || s.git("rev-parse", "HEAD") != commit {
		t.Fatalf("the second run made a commit, or did not say that it made none: HEAD %s, was %s\n%s", s.git("rev-parse", "HEAD"), commit, got.stdout)
	}
	if origin := s.git("ls-remote", "origin", "refs/tags/v0.0.1^{}"); origin != commit+"\trefs/tags/v0.0.1^{}" {
		t.Fatalf("the tag on origin: %q, and the release commit is %s", origin, commit)
	}

	// A release that no run publishes in time.
	other := newScratch(t)
	other.withSection("0.0.1")
	other.write(filepath.Join(other.gh, "release-run"), "in_progress -\n", 0o600)
	got = other.release("0.0.1", "RELEASE_PUBLISH_WAIT_SECONDS=3")
	if own := ownLines(got.stderr); got.code != 1 || strings.Count(own, "\n") != 1 || !strings.HasPrefix(own, "release: STOPPED: the tag v0.0.1 is pushed, and the release is not published after 3s") {
		t.Fatalf("a release that is not published in time: %+v", got)
	}
}

// A release that stopped before its tag is on origin. A `make push` that
// fails before the release commit: the line says so, and the three files
// are as they were. A `make push` that fails after the commit: the line
// says to push it. A tag that origin refuses: the line says so, the tag is
// not left here, and the same command again goes on when origin takes it.
func TestReleaseThatStoppedBeforeItsTag(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	before := s.state()
	s.write(filepath.Join(s.gh, "push-fails"), "", 0o600)
	got := s.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: make push failed, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\n" {
		t.Fatalf("a make push that failed before the commit: %+v", got)
	}
	if after := s.state(); after != before {
		t.Fatalf("a make push that failed before the commit changed the repository:\n%s\n----\n%s", before, after)
	}
	if err := os.Remove(filepath.Join(s.gh, "push-fails")); err != nil {
		t.Fatal(err)
	}

	s.write(filepath.Join(s.gh, "push-fails-after-the-commit"), "", 0o600)
	got = s.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: the release commit is made and is not on origin, and no tag is made. Push it with git push, and run the same command again\n" {
		t.Fatalf("a make push that failed after the commit: %+v", got)
	}
	commit := s.git("rev-parse", "HEAD")
	if s.git("log", "-1", "--format=%s") != "542: Release 0.0.1" || s.git("status", "--porcelain") != "" || s.git("tag", "-l") != "" || strings.Contains(s.git("ls-remote", "--refs", "origin"), commit) {
		t.Fatalf("after that stop: %q, the tags %q, origin\n%s", s.git("log", "-1", "--format=%s"), s.git("tag", "-l"), s.git("ls-remote", "--refs", "origin"))
	}
	if err := os.Remove(filepath.Join(s.gh, "push-fails-after-the-commit")); err != nil {
		t.Fatal(err)
	}
	s.git("push", "-q", "origin", "master")

	// Origin refuses each tag.
	hook := filepath.Join(s.origin, "hooks", "update")
	s.write(hook, "#!/bin/sh\ncase \"$1\" in refs/tags/*) echo 'no tag here' >&2; exit 1 ;; esac\nexit 0\n", 0o755)
	got = s.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: the tag v0.0.1 could not be pushed, and it is taken away here: origin has no tag, and nothing is published. Run the same command again\n" {
		t.Fatalf("a tag that origin refuses: %+v", got)
	}
	if s.git("tag", "-l") != "" || s.git("ls-remote", "--refs", "origin") != commit+"\trefs/heads/master" || s.git("rev-parse", "HEAD") != commit {
		t.Fatalf("after a tag that origin refused: the tags %q, origin\n%s", s.git("tag", "-l"), s.git("ls-remote", "--refs", "origin"))
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	if got = s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" || s.git("ls-remote", "origin", "refs/tags/v0.0.1^{}") != commit+"\trefs/tags/v0.0.1^{}" {
		t.Fatalf("the same command again: %+v", got)
	}
}

// startInAGroup starts a command in a process group of its own, as the
// launcher's tests start a launcher: with the pipe that says when its last
// process is gone, and with the same end of the test. The end sends KILL to
// the group only when its look at the pipe saw a process that is left, and
// it collects the command's process on each path, one time.
func startInAGroup(t *testing.T, ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd) *launcherStart {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cmd.ExtraFiles = []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		_ = r.Close()
		cancel()
		t.Fatal(err)
	}
	s := &launcherStart{t: t, args: cmd.Args, group: cmd.Process.Pid, pipe: r}
	var once sync.Once
	var got launched
	var waitErr error
	var late bool
	s.collect = func() (launched, bool, error) {
		once.Do(func() {
			waitErr = cmd.Wait()
			late = ctx.Err() != nil
			cancel()
			got = launched{code: cmd.ProcessState.ExitCode()}
		})
		return got, late, waitErr
	}
	t.Cleanup(func() {
		defer func() { _ = r.Close() }()
		defer s.collect()
		kill, err := s.left()
		if err != nil {
			t.Errorf("the look at the pipe of %v: %v: no KILL is sent", cmd.Args, err)
		}
		if kill {
			_ = syscall.Kill(-s.group, syscall.SIGKILL)
			s.untilEnded(fmt.Sprintf("the end of %v and of what it started, after KILL", cmd.Args))
		}
	})
	return s
}

// A dry run that a signal ends leaves no copy of the tree, in each shell
// of this machine. dash does not run its EXIT trap when a signal ends it:
// the script has a trap for the signal also. The stand-in for make holds
// the build, and the test sends TERM to the script's shell first and then
// to its group: the launcher's tests say why. Each shell and each of HUP,
// INT and TERM has a part of its own, with its own end. No signal is left
// out: theSignals says how, for a signal that the test's process ignores.
func TestReleaseDryRunThatASignalEnds(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "HUP", "INT", "TERM") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) { dryRunThatASignalEnds(t, shell, sig) })
		}
	}
}

func dryRunThatASignalEnds(t *testing.T, shell string, sig sent) {
	s := newScratch(t)
	s.write(filepath.Join(s.gh, "hold-cross"), "", 0o600)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	run := startInAGroup(t, ctx, cancel, s.prepared(ctx, []string{"work_item=542", "DRY_RUN=1"}, shell, "scripts/release.sh", "0.0.1"))
	tmp := filepath.Join(filepath.Dir(s.dir), "tmp")
	until(t, "the dry run's build in its copy", func() bool { return exists(filepath.Join(s.gh, "cross-called")) })
	if entries, _ := os.ReadDir(tmp); len(entries) != 1 {
		t.Fatalf("in the build: the directory for temporary files holds %v", entries)
	}
	if err := syscall.Kill(run.group, sig.sig); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(-run.group, sig.sig); err != nil {
		t.Fatal(err)
	}
	if got, late, _ := run.collect(); late || got.code == 0 {
		t.Fatalf("the dry run that a signal ended: %+v, at the test's bound: %v", got, late)
	}
	run.untilEnded("the end of the dry run and of what it started")
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Fatalf("the dry run that a signal ended left %v", entries)
	}
}

// A failure of line 2 or 3 before the release commit leaves the tree and
// the index as the commit has them, and prints the stop's line: a build
// that fails, and a `make push` that fails after it staged the files.
func TestReleaseThatStoppedBeforeItsCommit(t *testing.T) {
	for file, words := range map[string]string{
		"cross-fails":              "release: STOPPED: the build failed (make cross version=0.0.1), before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\n",
		"push-fails-after-staging": "release: STOPPED: make push failed, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\n",
	} {
		s := newScratch(t)
		s.withSection("0.0.1")
		before := s.state()
		s.write(filepath.Join(s.gh, file), "", 0o600)
		got := s.release("0.0.1")
		if own := ownLines(got.stderr); got.code != 1 || own != words {
			t.Fatalf("%s: %+v", file, got)
		}
		if after := s.state(); after != before || s.git("diff", "--cached", "--name-only") != "" {
			t.Fatalf("%s changed the repository, or left a file staged (%q):\n%s\n----\n%s", file, s.git("diff", "--cached", "--name-only"), before, after)
		}
		// The same command again, with the fault mended, makes the release.
		if err := os.Remove(filepath.Join(s.gh, file)); err != nil {
			t.Fatal(err)
		}
		s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
		if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" {
			t.Fatalf("%s, the same command again: %+v", file, got)
		}
	}
}

// A push of the tag that fails, or whose answer is lost: the script asks
// origin for the tag's commit. Origin has the tag on the release commit:
// the release goes on. Origin has it on another commit: the line names the
// two commits. Origin does not answer: the line says that the tag's state
// is not known, and how to look. In each stop the tag is not left here.
// (Origin has no tag: TestReleaseThatStoppedBeforeItsTag.)
func TestReleaseWhoseTagPushFails(t *testing.T) {
	lost := newScratch(t)
	lost.withSection("0.0.1")
	lost.write(filepath.Join(lost.gh, "tag-push-lost"), "", 0o600)
	lost.write(filepath.Join(lost.gh, "api"), "false 5\n", 0o600)
	got := lost.release("0.0.1")
	commit := lost.git("rev-parse", "v0.0.1^{commit}")
	if got.code != 0 || ownLines(got.stderr) != "" || !strings.Contains(got.stdout, "release: 4. the push of the tag v0.0.1 gave an error, and origin has the tag on the release commit: the release goes on\n") ||
		!strings.HasSuffix(got.stdout, "release: 6. the marketplace is at 0.0.1: the release is done\n"+boardStep("release", "0.0.1")) || commit != lost.git("rev-parse", "HEAD^") || lost.git("ls-remote", "origin", "refs/tags/v0.0.1^{}") != commit+"\trefs/tags/v0.0.1^{}" {
		t.Fatalf("a push whose answer is lost, with the tag on origin: %+v", got)
	}

	other := newScratch(t)
	other.withSection("0.0.1")
	start := other.git("rev-parse", "HEAD")
	other.write(filepath.Join(other.gh, "tag-push-other"), start+"\n", 0o600)
	got = other.release("0.0.1")
	commit = other.git("rev-parse", "HEAD")
	if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: the tag v0.0.1 could not be pushed: origin has a tag v0.0.1 on the commit "+start+", and the release commit is "+commit+". This run did not make that tag, and the tag is taken away here. A release tag is never changed: the next try is the next version\n" {
		t.Fatalf("a tag of origin on another commit: %+v", got)
	}
	if commit == start || other.git("tag", "-l") != "" {
		t.Fatalf("after that stop: the tags here %q, HEAD %s, the start %s", other.git("tag", "-l"), commit, start)
	}

	unknown := newScratch(t)
	unknown.withSection("0.0.1")
	unknown.write(filepath.Join(unknown.gh, "tag-push-unknown"), "", 0o600)
	got = unknown.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: the tag v0.0.1 could not be pushed, and origin does not answer: the tag's state on origin is not known, and the tag is taken away here. Look with git ls-remote origin refs/tags/v0.0.1. When origin has no such tag, run the same command again. When origin has it, release.yml runs for it: look at that run\n" {
		t.Fatalf("an origin that does not answer: %+v", got)
	}
	if err := os.Remove(filepath.Join(unknown.gh, "tag-push-unknown")); err != nil {
		t.Fatal(err)
	}
	if unknown.git("tag", "-l") != "" || strings.Contains(unknown.git("ls-remote", "origin"), "refs/tags/") {
		t.Fatalf("after that stop: the tags here %q, origin\n%s", unknown.git("tag", "-l"), unknown.git("ls-remote", "origin"))
	}
}

// In line 5, a run of release.yml that a person started by hand on the
// release commit is no run of the tag: a rehearsal that failed does not
// stop the release. And each call of `gh` by the two scripts has the name
// of the repository from origin's address: another GH_REPO in the caller's
// environment does not count.
func TestReleaseReadsItsOwnRepositoryAndItsOwnRun(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "release-run-by-hand"), "completed failure\n", 0o600)
	s.write(filepath.Join(s.gh, "api"), "no release\nfalse 5\n", 0o600)
	got := s.release("0.0.1", "GH_REPO=another/repository")
	if got.code != 0 || ownLines(got.stderr) != "" || !strings.Contains(got.stdout, "release: 5. the release v0.0.1 is published with its five files\n") {
		t.Fatalf("a release with a rehearsal's run on its commit: %+v", got)
	}
	calls := strings.Split(strings.TrimSuffix(string(must(os.ReadFile(filepath.Join(s.gh, "calls")))), "\n"), "\n")
	var ci, release, api int
	for _, call := range calls {
		switch {
		case !strings.HasPrefix(call, "GH_REPO=appshapes/tally "):
			t.Fatalf("a call of gh for another repository: %q", call)
		case strings.Contains(call, " run list --repo appshapes/tally --workflow ci.yml "):
			ci++
		case strings.Contains(call, " run list --repo appshapes/tally --workflow release.yml --event push "):
			release++
		case strings.Contains(call, " api repos/appshapes/tally/releases/tags/v0.0.1 "):
			api++
		default:
			t.Fatalf("a call of gh that names no repository, or that the test does not know: %q", call)
		}
	}
	if ci != 2 || release != 1 || api != 3 {
		t.Fatalf("the calls of gh: %d for ci.yml, %d for release.yml, %d for the release:\n%s", ci, release, api, strings.Join(calls, "\n"))
	}

	// The check of ci.yml's run by itself, as the release workflow runs it:
	// it sets the name also, and does not get it from the release script.
	if err := os.Remove(filepath.Join(s.gh, "calls")); err != nil {
		t.Fatal(err)
	}
	if got := s.command([]string{"GH_REPO=another/repository"}, "sh", "scripts/release-ci-check.sh", s.git("rev-parse", "HEAD")); got.code != 0 || got.stderr != "" {
		t.Fatalf("the check of ci.yml's run by itself: %+v", got)
	}
	if alone := string(must(os.ReadFile(filepath.Join(s.gh, "calls")))); strings.Count(alone, "\n") != 1 || !strings.HasPrefix(alone, "GH_REPO=appshapes/tally run list --repo appshapes/tally --workflow ci.yml ") {
		t.Fatalf("the call of gh by the check of ci.yml's run by itself: %q", alone)
	}

	// An origin whose address names no GitHub repository is a refusal.
	s.git("remote", "set-url", "origin", s.origin)
	oneLine(t, "an origin that is no GitHub repository", s.release("0.0.2"), "origin's address names no GitHub repository")
	if got := s.command(nil, "sh", "scripts/release-ci-check.sh", s.git("rev-parse", "HEAD")); got.code != 1 || !strings.Contains(got.stderr, "origin's address names no GitHub repository") {
		t.Fatalf("the check of ci.yml's run, with such an origin: %+v", got)
	}
}

// `scripts/release-version.sh` takes a version <n>.<n>.<n> that is not
// 0.0.0, and nothing else: no value of two lines whose one line is a
// version. The release workflow runs it for its tag and for its input.
func TestReleaseVersion(t *testing.T) {
	s := newScratch(t)
	for _, good := range []string{"0.0.1", "1.2.3", "10.20.30", "0.10.0", "100.0.101"} {
		if got := s.command(nil, "sh", "scripts/release-version.sh", good); got != (ran{}) {
			t.Fatalf("the version %q: %+v", good, got)
		}
	}
	for bad, words := range map[string]string{
		"":                         "not a version <n>.<n>.<n>",
		"0.1":                      "not a version <n>.<n>.<n>: '0.1'",
		"1.2.3.4":                  "not a version <n>.<n>.<n>: '1.2.3.4'",
		"v1.2.3":                   "not a version <n>.<n>.<n>",
		"1.2.3-rc1":                "not a version <n>.<n>.<n>",
		"1.2.3\nx":                 "not a version <n>.<n>.<n>",
		"x\n1.2.3":                 "not a version <n>.<n>.<n>",
		"1.2.3\n":                  "not a version <n>.<n>.<n>",
		"1.2.3 ":                   "not a version <n>.<n>.<n>",
		"0.0.0":                    "0.0.0 is the version of no release",
		"1..3":                     "not a version <n>.<n>.<n>: '1..3'",
		"1.2.12345678901234567890": "has more than nine digits",
		"0.0.01":                   "a number of more than one digit of '0.0.01' starts with a zero",
		"00.1.0":                   "a number of more than one digit of '00.1.0' starts with a zero",
		"0.0.00":                   "a number of more than one digit of '0.0.00' starts with a zero",
		"0.01.0":                   "a number of more than one digit of '0.01.0' starts with a zero",
		"1.2.3;echo":               "not a version <n>.<n>.<n>",
	} {
		if got := s.command(nil, "sh", "scripts/release-version.sh", bad); got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.Contains(got.stderr, words) {
			t.Fatalf("the value %q: want exit 1 and the one line with %q, have %+v", bad, words, got)
		}
	}
}

// The dry run and a tree that it cannot build as it stands. A tracked
// file that is gone from the tree: the dry run copies the files that the
// tree has, says that the tree is not clean, and ends with 0 and nothing
// on stderr. A part of the copy that fails: one line, and exit 1. A
// plugin.json whose version has no line of its own: the version does not
// go into it, and the dry run says so and stops, as a run that is no dry
// run does.
func TestReleaseDryRunInATreeThatIsNotAsItExpects(t *testing.T) {
	gone := newScratch(t)
	gone.write(filepath.Join(gone.dir, "notes.txt"), "a tracked file\n", 0o644)
	gone.git("add", "-A")
	gone.git("commit", "-q", "-m", "0: Add a file")
	if err := os.Remove(filepath.Join(gone.dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	want := newScratch(t)
	want.pin("0.0.1")
	got := gone.release("0.0.1", "DRY_RUN=1")
	if got.code != 0 || got.stderr != "" || !strings.HasPrefix(got.stdout, "release: DRY_RUN=1: a run that is no dry run refuses here: the tree is not clean") ||
		!strings.Contains(got.stdout, want.read("plugin/bin/checksums.txt")) || !strings.HasSuffix(got.stdout, "release: DRY_RUN=1: nothing is changed in the tree, and no tag is made\n") {
		t.Fatalf("the dry run with a tracked file that is gone from the tree: %+v", got)
	}

	for _, part := range []string{"tar-create-fails", "tar-extract-fails"} {
		failed := newScratch(t)
		failed.write(filepath.Join(failed.gh, part), "", 0o600)
		if got := failed.release("0.0.1", "DRY_RUN=1"); got.code != 1 || got.stderr != "release: DRY_RUN=1: cannot copy the tree\n" || strings.Contains(got.stdout, "tally_0.0.1_") {
			t.Fatalf("the dry run with %s: %+v", part, got)
		}
		if entries, err := os.ReadDir(filepath.Join(filepath.Dir(failed.dir), "tmp")); err != nil || len(entries) != 0 {
			t.Fatalf("the dry run with %s left %v (%v)", part, entries, err)
		}
	}

	oneLineJSON := newScratch(t)
	oneLineJSON.write(filepath.Join(oneLineJSON.dir, "plugin", ".claude-plugin", "plugin.json"), `{"name": "tally", "version": "0.0.0", "description": "On one line."}`+"\n", 0o644)
	oneLineJSON.git("add", "-A")
	oneLineJSON.git("commit", "-q", "-m", "0: Put plugin.json on one line")
	got = oneLineJSON.release("0.0.1", "DRY_RUN=1")
	if got.code != 1 || got.stderr != "release: DRY_RUN=1: the version 0.0.1 did not go into plugin/.claude-plugin/plugin.json in the copy of the tree: the file holds the version '0.0.0'. \"version\" must start a line of its own. A run that is no dry run stops here also\n" || strings.Contains(got.stdout, "tally_0.0.1_") {
		t.Fatalf("the dry run with a plugin.json on one line: %+v", got)
	}
}

// marketplaceFile is the marketplace file for a commit, to the byte: the
// form of the plan's point 47.
func marketplaceFile(sha string) string {
	return `{
  "name": "tally",
  "owner": {
    "name": "appshapes"
  },
  "plugins": [
    {
      "name": "tally",
      "source": {
        "source": "git-subdir",
        "url": "https://github.com/appshapes/tally.git",
        "path": "plugin",
        "sha": "` + sha + `"
      }
    }
  ]
}
`
}

// `scripts/marketplace.sh` writes the marketplace file for a commit: the
// form of point 47, to the byte. Read back, it is one plugin, `tally`,
// pinned to the directory `plugin` of this repository at that commit. A
// value that is no full sha gives one line and no file.
func TestMarketplaceFile(t *testing.T) {
	s := newScratch(t)
	sha := "0123456789abcdef0123456789abcdef01234567"
	got := s.command(nil, "sh", "scripts/marketplace.sh", sha)
	if got != (ran{0, marketplaceFile(sha), ""}) {
		t.Fatalf("the marketplace file for %s: %+v", sha, got)
	}
	var file struct {
		Name  string `json:"name"`
		Owner struct {
			Name string `json:"name"`
		} `json:"owner"`
		Plugins []struct {
			Name   string `json:"name"`
			Source struct {
				Source string `json:"source"`
				URL    string `json:"url"`
				Path   string `json:"path"`
				SHA    string `json:"sha"`
			} `json:"source"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &file, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("the marketplace file is no JSON of the form of point 47: %v", err)
	}
	if file.Name != "tally" || file.Owner.Name != "appshapes" || len(file.Plugins) != 1 {
		t.Fatalf("the marketplace file: %+v", file)
	}
	if p := file.Plugins[0]; p.Name != "tally" || p.Source.Source != "git-subdir" || p.Source.URL != "https://github.com/appshapes/tally.git" || p.Source.Path != "plugin" || p.Source.SHA != sha {
		t.Fatalf("the plugin's entry: %+v", p)
	}
	// The scripts have the repository's name in one place, and the launcher
	// has it in the address of its download: the two are one repository.
	name := regexp.MustCompile(`(?m)^marketplace_repo=(\S+)$`).FindStringSubmatch(string(must(os.ReadFile(filepath.Join("..", "..", "scripts", "release-lib.sh")))))
	if name == nil || !strings.Contains(got.stdout, `"url": "https://github.com/`+name[1]+`.git"`) {
		t.Fatalf("the scripts' name of the repository, %q, is not the one of the marketplace file's address", name)
	}
	if launcher := string(must(os.ReadFile(filepath.Join("..", "..", "plugin", "bin", "tally")))); strings.Count(launcher, "github.com/") != 1 || !strings.Contains(launcher, "\nurl=https://github.com/"+name[1]+"/releases/download/v$version/$asset\n") {
		t.Fatalf("the launcher's address does not name the repository %s one time", name[1])
	}
	for _, bad := range []string{"", sha[:39], sha + "0", strings.ToUpper(sha), "master", sha[:39] + "\n"} {
		if got := s.command(nil, "sh", "scripts/marketplace.sh", bad); got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "marketplace: ") {
			t.Fatalf("the value %q: want exit 1, no file and one line, have %+v", bad, got)
		}
	}
}

// `scripts/checksums-check.sh` with a marketplace file: each case of the
// plan's Step 5c, in a scratch repository with tags of its own.
func TestChecksumsCheckWithAMarketplaceFile(t *testing.T) {
	s := newScratch(t)
	s.pin("0.0.1")
	s.git("tag", "v0.0.1")
	released := s.git("rev-parse", "HEAD")
	market := filepath.Join(s.dir, ".claude-plugin", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(market), 0o755); err != nil {
		t.Fatal(err)
	}
	check := func() ran { return s.command(nil, "sh", "scripts/checksums-check.sh") }
	fails := func(what, file, words string) {
		t.Helper()
		s.write(market, file, 0o644)
		if got := check(); got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "checksums-check: ") || !strings.Contains(got.stderr, words) {
			t.Fatalf("%s: want exit 1 and the one line with %q, have %+v", what, words, got)
		}
	}

	// The form of point 47, and the commit of the tag of plugin/bin/VERSION.
	s.write(market, marketplaceFile(released), 0o644)
	if got := check(); got != (ran{0, "checksums-check: ok: plugin/bin/checksums.txt is the file of the tag v0.0.1; .claude-plugin/marketplace.json names the commit of a release's tag\n", ""}) {
		t.Fatalf("the marketplace at the release of plugin/bin/VERSION: %+v", got)
	}
	good := marketplaceFile(released)
	form := "is not the file that a release writes"
	fails("a relative path", strings.Replace(good, "\"source\": {\n        \"source\": \"git-subdir\",\n        \"url\": \"https://github.com/appshapes/tally.git\",\n        \"path\": \"plugin\",\n        \"sha\": \""+released+"\"\n      }", "\"source\": \"./plugin\"", 1), form)
	fails("a sha of 39 characters", marketplaceFile(released[:39]), form)
	fails("two plugins", strings.Replace(good, "  ]\n", "    ,{\n      \"name\": \"other\",\n      \"source\": \"./other\"\n    }\n  ]\n", 1), form)
	fails("two plugins with a commit each", strings.Replace(good, "        \"sha\": \""+released+"\"\n", "        \"sha\": \""+released+"\"\n      }\n    },\n    {\n      \"name\": \"tally\",\n      \"source\": {\n        \"sha\": \""+released+"\"\n", 1), form)
	fails("another url", strings.Replace(good, "https://github.com/appshapes/tally.git", "https://github.com/another/tally.git", 1), form)
	fails("a last line with no end", strings.TrimSuffix(good, "\n"), form)
	fails("a line more", good+"\n", form)

	// A later release, 0.0.2, in its own commit before its tag: the
	// marketplace is at the release before. That is `behind:`, and it passes.
	s.write(market, good, 0o644)
	s.changeGo()
	s.pin("0.0.2")
	later := s.git("rev-parse", "HEAD")
	if got := check(); got.code != 0 || got.stderr != "" || got.stdout != "behind: the marketplace is at 0.0.1, and plugin/bin/VERSION holds 0.0.2: members get 0.0.1 until the release's last step moves the marketplace (make release-pin)\n"+
		"checksums-check: ok: a fresh build of 0.0.2 gives plugin/bin/checksums.txt (this clone knows no tag v0.0.2); .claude-plugin/marketplace.json names the commit of a release's tag\n" {
		t.Fatalf("the marketplace at an older release: %+v", got)
	}
	// A commit that no tag names, and a commit with a tag that is no
	// release's.
	fails("a commit that no tag names", marketplaceFile(later), "no tag v* that this clone knows is on that commit")
	s.git("tag", "vnext", later)
	fails("a commit with a tag that is no release's", marketplaceFile(later), "no tag v* that this clone knows is on that commit")
	// The sha of an annotated tag's own object is no commit.
	s.git("tag", "-a", "v0.0.9", "-m", "v0.0.9", released)
	fails("the sha of a tag's own object", marketplaceFile(s.git("rev-parse", "v0.0.9")), "which is no commit that this clone has")
	// The tag `v0.0.0` is the tag of no release.
	s.git("tag", "v0.0.0", later)
	fails("a commit with the tag v0.0.0", marketplaceFile(later), "no tag v* that this clone knows is on that commit")
	// The tag `v0.0.20` is not the tag of the version 0.0.2: the marketplace
	// is behind then, and the line says so.
	s.git("tag", "v0.0.20", later)
	s.write(market, marketplaceFile(later), 0o644)
	if got := check(); got.code != 0 || !strings.HasPrefix(got.stdout, "behind: the marketplace is at 0.0.20, and plugin/bin/VERSION holds 0.0.2: ") {
		t.Fatalf("a marketplace at the tag v0.0.20, with the version 0.0.2: %+v", got)
	}
	// A symbolic link is no file of a release: one that names no file, and
	// one that names a right file in another place.
	if err := os.Remove(market); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(s.dir), "no-such-file"), market); err != nil {
		t.Fatal(err)
	}
	if got := check(); got.code != 1 || !strings.Contains(got.stderr, form) {
		t.Fatalf("a link that names no file: %+v", got)
	}
	elsewhere := filepath.Join(filepath.Dir(s.dir), "a-right-file")
	s.write(elsewhere, good, 0o644)
	if err := os.Remove(market); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, market); err != nil {
		t.Fatal(err)
	}
	if got := check(); got.code != 1 || !strings.Contains(got.stderr, form) {
		t.Fatalf("a link that names a right file in another place: %+v", got)
	}
}

// Each refusal of `scripts/release-pin.sh`, which `make release-pin` runs,
// is one line, and changes nothing. A second run for a marketplace that is
// at the release changes nothing, and says so. The marketplace is not moved
// back to a release before.
func TestReleasePinRefusals(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" {
		t.Fatalf("the release: %+v", got)
	}
	head := s.git("rev-parse", "HEAD")
	pin := func(version string, more ...string) ran {
		return s.command(append([]string{"work_item=542"}, more...), "sh", "scripts/release-pin.sh", version)
	}
	refused := func(what string, got ran, words string) {
		t.Helper()
		if got.code != 1 || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "release-pin: ") || !strings.Contains(got.stderr, words) {
			t.Fatalf("%s: want exit 1 and the one line with %q, have %+v", what, words, got)
		}
	}
	before := s.state()
	same := func(what string) {
		t.Helper()
		if after := s.state(); after != before {
			t.Fatalf("%s changed the repository:\n%s\n----\n%s", what, before, after)
		}
	}
	refused("a version of two numbers", pin("0.1"), "not a version <n>.<n>.<n>")
	refused("the version 0.0.0", pin("0.0.0"), "0.0.0 is the version of no release")
	refused("no work item", pin("0.0.1", "work_item="), "work_item is the number")
	same("a refusal for the version or the work item")

	s.write(filepath.Join(s.dir, "a-new-file"), "untracked\n", 0o644)
	refused("an untracked file", pin("0.0.1"), "the tree is not clean")
	if err := os.Remove(filepath.Join(s.dir, "a-new-file")); err != nil {
		t.Fatal(err)
	}
	s.git("checkout", "-q", "-b", "other")
	refused("a branch other than master", pin("0.0.1"), "this is the branch 'other'")
	s.git("checkout", "-q", "master")
	s.git("branch", "-q", "-D", "other")
	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit that origin does not have")
	refused("a master that is not origin's", pin("0.0.1"), "master is not origin's master")
	s.git("reset", "-q", "--hard", head)
	same("a refusal for the tree, the branch or origin's master")

	refused("a tag that origin does not have", pin("0.0.2"), "origin has no tag v0.0.2")
	// A tag that is here and not on origin: origin's answer counts.
	s.git("tag", "-a", "v0.0.5", "-m", "v0.0.5")
	before = s.state()
	refused("a tag that is here and not on origin", pin("0.0.5"), "origin has no tag v0.0.5")
	same("a refusal for a tag that is only here")
	s.git("tag", "-d", "v0.0.5")
	before = s.state()
	s.write(filepath.Join(s.gh, "api"), "no release\n", 0o600)
	refused("a release that is not published", pin("0.0.1"), "the release v0.0.1 is not published with its five files")
	s.write(filepath.Join(s.gh, "api"), "false 4\n", 0o600)
	refused("a release with four files", pin("0.0.1"), "the release v0.0.1 is not published with its five files")
	s.git("remote", "set-url", "origin", s.origin)
	refused("an origin that is no GitHub repository", pin("0.0.1"), "origin's address names no GitHub repository")
	s.git("remote", "set-url", "origin", originAddress)
	same("a refusal for the release, or for origin's address")
	// A tag of origin whose commit is not in master. The tag goes away
	// again: it is the tag of a higher version than each release here.
	s.git("checkout", "-q", "-b", "side")
	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit of a side branch")
	s.git("tag", "-a", "v0.0.3", "-m", "v0.0.3")
	s.git("push", "-q", "origin", "v0.0.3")
	s.git("checkout", "-q", "master")
	s.git("branch", "-q", "-D", "side")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	refused("a tag whose commit is not in master", pin("0.0.3"), "is not in origin's master")
	s.git("push", "-q", "origin", ":refs/tags/v0.0.3")
	s.git("tag", "-d", "v0.0.3")
	same("a refusal for a tag whose commit is not in master")

	// The marketplace is at the release already.
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	released := s.git("rev-parse", "v0.0.1^{commit}")
	if err := os.Remove(filepath.Join(s.gh, "calls")); err != nil {
		t.Fatal(err)
	}
	if got := pin("0.0.1", "GH_REPO=another/repository"); got != (ran{0, "release-pin: the marketplace is at 0.0.1 already (the commit " + released + "): nothing is changed\n" + boardStep("release-pin", "0.0.1"), ""}) {
		t.Fatalf("a second run of release-pin: %+v", got)
	}
	same("a second run of release-pin")
	// The script by itself names the repository of origin's address in its
	// call of gh, whatever GH_REPO the caller has.
	if calls := string(must(os.ReadFile(filepath.Join(s.gh, "calls")))); strings.Count(calls, "\n") != 1 || !strings.HasPrefix(calls, "GH_REPO=appshapes/tally api repos/appshapes/tally/releases/tags/v0.0.1 ") {
		t.Fatalf("the call of gh by release-pin by itself: %q", calls)
	}
	// A clone with no origin/master: one line, and no line of git's own.
	fetch := s.git("config", "--get", "remote.origin.fetch")
	s.git("config", "--unset", "remote.origin.fetch")
	s.git("update-ref", "-d", "refs/remotes/origin/master")
	refused("a clone with no origin/master", pin("0.0.1"), "this clone has no origin/master")
	oneLine(t, "a release in a clone with no origin/master", s.release("0.0.1"), "this clone has no origin/master")
	s.git("config", "remote.origin.fetch", fetch)
	s.git("fetch", "-q", "origin")
	same("a refusal in a clone with no origin/master")

	// A master that is behind origin's, in a clone that does not know it
	// yet: the script fetches origin's master before it compares.
	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit that this clone will not have")
	s.git("push", "-q", "origin", "master")
	s.git("reset", "-q", "--hard", head)
	s.git("update-ref", "refs/remotes/origin/master", head)
	refused("a master that is behind origin's", pin("0.0.1"), "master is not origin's master")
	s.git("config", "remote.origin.pushurl", s.origin)
	refused("an origin with a push address of its own", pin("0.0.1"), "origin has a push address of its own")
	s.git("config", "--unset", "remote.origin.pushurl")
	s.git("reset", "-q", "--hard", "origin/master")
	// An origin that is another repository than the marketplace's.
	another := "https://github.com/another/tally.git"
	s.git("config", "url."+s.origin+".insteadOf", another)
	s.git("remote", "set-url", "origin", another)
	refused("an origin that is another repository", pin("0.0.1"), "origin is the repository another/tally, and the marketplace file names appshapes/tally")
	s.git("remote", "set-url", "origin", originAddress)
	s.git("config", "url."+s.origin+".insteadOf", originAddress)

	// A second release, 0.0.5, moves the marketplace on.
	s.withSection("0.0.5")
	if got := s.release("0.0.5"); got.code != 0 || ownLines(got.stderr) != "" {
		t.Fatalf("the second release: %+v", got)
	}
	second := s.git("rev-parse", "v0.0.5^{commit}")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(second) || second == released {
		t.Fatalf("after the second release the marketplace is\n%s", s.read(".claude-plugin/marketplace.json"))
	}
	// The marketplace is never moved to a lower version. The tag of the
	// release that the marketplace is at is not here: the script needs no
	// tag of the clone, and reads that version from the commit's own
	// plugin/bin/VERSION.
	s.git("tag", "-d", "v0.0.5")
	refused("a release of a lower version", pin("0.0.1"), "the marketplace is at the release 0.0.5, and 0.0.1 is a lower version")
	// A lower version from a later commit: its commit comes after the
	// marketplace's, and its version does not.
	s.git("tag", "-a", "v0.0.4", "-m", "v0.0.4")
	s.git("push", "-q", "origin", "v0.0.4")
	refused("a lower version from a later commit", pin("0.0.4"), "the marketplace is at the release 0.0.5, and 0.0.4 is a lower version")
	// And it is not moved back to a commit before: a tag of a higher
	// version on the commit of the first release.
	s.git("tag", "-a", "v0.0.6", "-m", "v0.0.6", released)
	s.git("push", "-q", "origin", "v0.0.6")
	before = s.state()
	refused("a marketplace that would go back", pin("0.0.6"), "the marketplace is never moved back to a release before")
	same("a refusal to move the marketplace back")
}

// A release that stopped before its last line: the `make push` of the
// marketplace fails after it staged the file. The line says so, with the
// way on, and the tree and the index are as the commit has them. Then
// `make release-pin` moves the marketplace.
func TestReleaseThatStoppedBeforeItsPin(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	s.write(filepath.Join(s.gh, "pin-push-fails"), "", 0o600)
	got := s.release("0.0.1")
	if own := ownLines(got.stderr); got.code != 1 || own != pinStopped ||
		!strings.Contains(got.stderr, "release-pin: STOPPED: make push failed, and the marketplace is not moved: members stay on the release before. .claude-plugin/marketplace.json is as the commit has it. Mend what failed, and run make release-pin version=0.0.1 work_item=542\n") {
		t.Fatalf("a push of the marketplace that fails: %+v", got)
	}
	released := s.git("rev-parse", "HEAD")
	if s.git("status", "--porcelain", "--untracked-files=all") != "" || s.git("diff", "--cached", "--name-only") != "" || exists(filepath.Join(s.dir, ".claude-plugin", "marketplace.json")) || s.git("rev-parse", "v0.0.1^{commit}") != released {
		t.Fatalf("after that stop: status %q, staged %q, HEAD %s", s.git("status", "--porcelain", "--untracked-files=all"), s.git("diff", "--cached", "--name-only"), released)
	}
	if err := os.Remove(filepath.Join(s.gh, "pin-push-fails")); err != nil {
		t.Fatal(err)
	}
	// The tag is on origin and not here: the script asks origin for it.
	s.git("tag", "-d", "v0.0.1")
	// A commit comes to master after the release: the marketplace names the
	// commit of the release's tag, and not the last commit of master.
	s.git("commit", "-q", "--allow-empty", "-m", "0: A commit after the release")
	s.git("push", "-q", "origin", "master")
	between := s.git("rev-parse", "HEAD")
	got = s.command([]string{"work_item=542"}, "make", "release-pin", "version=0.0.1")
	if got.code != 0 || got.stderr != "" || got.stdout != "release-pin: the marketplace is at 0.0.1 (the commit "+released+"): from now on members get the release\n"+boardStep("release-pin", "0.0.1") {
		t.Fatalf("make release-pin after the stop: %+v", got)
	}
	head := s.git("rev-parse", "HEAD")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(released) || between == released || s.git("rev-parse", "HEAD^") != between || s.git("log", "-1", "--format=%s") != "542: Point the marketplace at 0.0.1" ||
		s.git("status", "--porcelain") != "" || s.git("ls-remote", "origin", "refs/heads/master") != head+"\trefs/heads/master" {
		t.Fatalf("after make release-pin: the file\n%s\nHEAD %s on %s, %q", s.read(".claude-plugin/marketplace.json"), head, released, s.git("log", "-1", "--format=%s"))
	}

	// A second release, with a marketplace file that is there. A push of
	// the marketplace that fails after it staged the file: the file is the
	// one of the release before again, in the index and in the tree.
	s.withSection("0.0.2")
	s.write(filepath.Join(s.gh, "pin-push-fails"), "", 0o600)
	if got := s.release("0.0.2"); got.code != 1 || !strings.Contains(got.stderr, "release-pin: STOPPED: make push failed, and the marketplace is not moved") {
		t.Fatalf("the second release, with a push of the marketplace that fails: %+v", got)
	}
	second := s.git("rev-parse", "v0.0.2^{commit}")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(released) || s.git("status", "--porcelain", "--untracked-files=all") != "" || s.git("diff", "--cached", "--name-only") != "" || s.git("rev-parse", "HEAD") != second {
		t.Fatalf("after that stop: the file\n%s\nstatus %q, staged %q", s.read(".claude-plugin/marketplace.json"), s.git("status", "--porcelain", "--untracked-files=all"), s.git("diff", "--cached", "--name-only"))
	}
	if err := os.Remove(filepath.Join(s.gh, "pin-push-fails")); err != nil {
		t.Fatal(err)
	}
	// The commit of the marketplace is made, and its push fails: the line
	// says to push it. After the push, the same command finds the
	// marketplace at the release.
	s.write(filepath.Join(s.gh, "pin-push-fails-after-the-commit"), "", 0o600)
	pin := func() ran { return s.command([]string{"work_item=542"}, "sh", "scripts/release-pin.sh", "0.0.2") }
	if got := pin(); got.code != 1 || got.stdout != "" || got.stderr != "release-pin: STOPPED: make push failed. The commit that moves the marketplace to 0.0.2 is made, and origin's master does not have it: members stay on the release before. Look with git status, and push it with git push\n" {
		t.Fatalf("a commit of the marketplace that is not pushed: %+v", got)
	}
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(second) || s.git("rev-parse", "HEAD^") != second || s.git("status", "--porcelain") != "" {
		t.Fatalf("after that stop: the file\n%s\nHEAD^ %s, the release commit %s", s.read(".claude-plugin/marketplace.json"), s.git("rev-parse", "HEAD^"), second)
	}
	if err := os.Remove(filepath.Join(s.gh, "pin-push-fails-after-the-commit")); err != nil {
		t.Fatal(err)
	}
	s.git("push", "-q", "origin", "master")
	if got := pin(); got != (ran{0, "release-pin: the marketplace is at 0.0.2 already (the commit " + second + "): nothing is changed\n" + boardStep("release-pin", "0.0.2"), ""}) {
		t.Fatalf("the same command after the push: %+v", got)
	}
}

// A marketplace file that is no file of a release, with no line for a
// commit: `release-pin` refuses, and the release says that the marketplace
// is not moved.
func TestReleasePinWithAMarketplaceFileThatIsNoReleases(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	if err := os.MkdirAll(filepath.Join(s.dir, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "{\n  \"name\": \"tally\",\n  \"plugins\": [{\"name\": \"tally\", \"source\": \"./plugin\"}]\n}\n"
	s.write(filepath.Join(s.dir, ".claude-plugin", "marketplace.json"), bad, 0o644)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "0: A marketplace file with a relative path")
	s.git("push", "-q", "origin", "master")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	got := s.release("0.0.1")
	if got.code != 1 || !strings.Contains(got.stderr, "release-pin: .claude-plugin/marketplace.json is not the file that a release writes: make check says what is wrong with it\n") ||
		!strings.HasPrefix(ownLines(got.stderr), "release: STOPPED: the release v0.0.1 is published, and release-pin stopped. ") {
		t.Fatalf("a release with a marketplace file that has no commit: %+v", got)
	}
	if s.read(".claude-plugin/marketplace.json") != bad || s.git("status", "--porcelain") != "" {
		t.Fatalf("the marketplace file changed:\n%s", s.read(".claude-plugin/marketplace.json"))
	}
}

// signalled starts a release that is no dry run, waits for a mark that a
// stand-in writes when it holds the release, sends the signal to the
// script's shell first, then to the shell of `release-pin` when that one
// holds the release, and then to the group, and gives what the script
// printed and its exit code, when no process of it is left.
func (s *scratch) signalled(shell string, sig sent, mark string) ran {
	s.t.Helper()
	return s.signalledAt("0.0.1", shell, sig, mark)
}

// signalledAt is signalled for a release of another version.
func (s *scratch) signalledAt(version, shell string, sig sent, mark string) ran {
	s.t.Helper()
	// Five minutes are a hang catcher and no bound: the release builds the
	// four binaries before it comes to some of the marks.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	cmd := s.prepared(ctx, []string{"work_item=542"}, shell, "scripts/release.sh", version)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	run := startInAGroup(s.t, ctx, cancel, cmd)
	// The wait for the mark has the same five minutes, and not the one
	// minute of `until`: under a high load, the build alone can take more.
	for !exists(filepath.Join(s.gh, mark)) {
		if ctx.Err() != nil {
			s.t.Fatalf("it did not come: the release's stop at %s", mark)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(run.group, sig.sig); err != nil {
		s.t.Fatal(err)
	}
	// The shell of `release-pin` is a shell of its own, and gets the signal
	// before the group also: a signal to a group can end the held `make`
	// before it comes to that shell, which then is in its failure path, and
	// says that `make push` failed. The stand-in for make writes the shell.
	if raw, err := os.ReadFile(filepath.Join(s.gh, "inner-shell")); err == nil {
		inner, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			s.t.Fatalf("the stand-in for make wrote no process: %q", raw)
		}
		if err := syscall.Kill(inner, sig.sig); err != nil {
			s.t.Fatal(err)
		}
	}
	if err := syscall.Kill(-run.group, sig.sig); err != nil {
		s.t.Fatal(err)
	}
	got, late, _ := run.collect()
	if late {
		s.t.Fatalf("the release did not end after %s", sig.name)
	}
	run.untilEnded("the end of the release and of what it started")
	return ran{got.code, out.String(), errOut.String()}
}

// A signal ends a release that is no dry run, in each shell of this machine
// and for each of HUP, INT and TERM. In the build of line 2: the three
// files go back, with a STOPPED line. At the push of the tag: the script
// asks origin, which has no tag, takes the tag away here, and says so. In
// each of the two the same command again makes the release. When origin
// has the tag at the signal, the line says so and names `make release-pin`:
// the tag stays, and `scripts/release-pin.sh` then moves the marketplace.
func TestReleaseThatASignalEnds(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "HUP", "INT", "TERM") {
			t.Run(filepath.Base(shell)+"/"+sig.name+"/the build", func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				before := s.state()
				s.write(filepath.Join(s.gh, "hold-cross"), "", 0o600)
				got := s.signalled(shell, sig, "cross-called")
				if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: a signal ended the release, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\n" {
					t.Fatalf("a signal in the build: %+v", got)
				}
				if after := s.state(); after != before || s.git("diff", "--cached", "--name-only") != "" {
					t.Fatalf("a signal in the build changed the repository:\n%s\n----\n%s", before, after)
				}
				for _, mark := range []string{"hold-cross", "cross-called"} {
					if err := os.Remove(filepath.Join(s.gh, mark)); err != nil {
						t.Fatal(err)
					}
				}
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" {
					t.Fatalf("the same command again: %+v", got)
				}
			})
			t.Run(filepath.Base(shell)+"/"+sig.name+"/the push of the tag", func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				s.write(filepath.Join(s.gh, "hold-tag-push"), "", 0o600)
				got := s.signalled(shell, sig, "tag-push-called")
				if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: a signal ended the release at the push of the tag v0.0.1, and it is taken away here: origin has no tag, and nothing is published. Run the same command again\n" {
					t.Fatalf("a signal at the push of the tag: %+v", got)
				}
				commit := s.git("rev-parse", "HEAD")
				if s.git("tag", "-l") != "" || s.git("ls-remote", "--refs", "origin") != commit+"\trefs/heads/master" || s.git("log", "-1", "--format=%s") != "542: Release 0.0.1" {
					t.Fatalf("after a signal at the push of the tag: the tags here %q, origin\n%s", s.git("tag", "-l"), s.git("ls-remote", "--refs", "origin"))
				}
				for _, mark := range []string{"hold-tag-push", "tag-push-called"} {
					if err := os.Remove(filepath.Join(s.gh, mark)); err != nil {
						t.Fatal(err)
					}
				}
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" || s.git("ls-remote", "origin", "refs/tags/v0.0.1^{}") != commit+"\trefs/tags/v0.0.1^{}" {
					t.Fatalf("the same command again: %+v", got)
				}
			})
			t.Run(filepath.Base(shell)+"/"+sig.name+"/after the push of the tag", func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				s.write(filepath.Join(s.gh, "hold-after-the-tag-push"), "", 0o600)
				got := s.signalled(shell, sig, "tag-push-called")
				if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: a signal ended the release, and origin has the tag v0.0.1 on the release commit: release.yml runs for it. When the release is published, run make release-pin version=0.0.1 work_item=542\n" {
					t.Fatalf("a signal after the push of the tag: %+v", got)
				}
				commit := s.git("rev-parse", "HEAD")
				if s.git("tag", "-l") != "v0.0.1" || s.git("ls-remote", "origin", "refs/tags/v0.0.1^{}") != commit+"\trefs/tags/v0.0.1^{}" {
					t.Fatalf("after a signal after the push of the tag: the tags here %q, origin\n%s", s.git("tag", "-l"), s.git("ls-remote", "--refs", "origin"))
				}
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				if got := s.command([]string{"work_item=542"}, shell, "scripts/release-pin.sh", "0.0.1"); got.code != 0 || got.stderr != "" || s.read(".claude-plugin/marketplace.json") != marketplaceFile(commit) {
					t.Fatalf("release-pin after the signal: %+v", got)
				}
			})
		}
	}
}

// A signal ends the release in its last line, in `release-pin`, in each
// shell of this machine and for each of HUP, INT and TERM. The marketplace
// file goes back to what the commit has, in the index and in the tree,
// and each of the two scripts prints its stop's line. Then
// `scripts/release-pin.sh` moves the marketplace.
func TestReleasePinThatASignalEnds(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "HUP", "INT", "TERM") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				s.write(filepath.Join(s.gh, "hold-pin-push"), "", 0o600)
				got := s.signalled(shell, sig, "pin-push-called")
				if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: a signal ended release-pin, and the marketplace is not moved: members stay on the release before. .claude-plugin/marketplace.json is as the commit has it. Mend what failed, and run make release-pin version=0.0.1 work_item=542\n"+signalInTheLastLine {
					t.Fatalf("a signal in release-pin, before the marketplace's commit: %+v", got)
				}
				released := s.git("rev-parse", "v0.0.1^{commit}")
				if s.git("status", "--porcelain", "--untracked-files=all") != "" || s.git("diff", "--cached", "--name-only") != "" || exists(filepath.Join(s.dir, ".claude-plugin", "marketplace.json")) || s.git("rev-parse", "HEAD") != released {
					t.Fatalf("after a signal in release-pin: status %q, staged %q", s.git("status", "--porcelain", "--untracked-files=all"), s.git("diff", "--cached", "--name-only"))
				}
				for _, mark := range []string{"hold-pin-push", "pin-push-called"} {
					if err := os.Remove(filepath.Join(s.gh, mark)); err != nil {
						t.Fatal(err)
					}
				}
				if got := s.command([]string{"work_item=542"}, shell, "scripts/release-pin.sh", "0.0.1"); got.code != 0 || got.stderr != "" || s.read(".claude-plugin/marketplace.json") != marketplaceFile(released) {
					t.Fatalf("release-pin after the signal: %+v", got)
				}
			})
		}
	}
}

// A push of the marketplace's commit that gives an error after origin took
// the commit: `release-pin` asks origin, and its line says that the
// marketplace is at the release. It does not say that origin has no commit.
func TestReleasePinWhosePushFailsAfterOriginTookIt(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	s.write(filepath.Join(s.gh, "pin-push-fails-after-the-push"), "", 0o600)
	got := s.release("0.0.1")
	// Each line of the two scripts: no line says that the marketplace is
	// not moved.
	if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: make push failed, after the commit that moves the marketplace to 0.0.1 came to origin: the marketplace is at 0.0.1, and members get the release\n"+
		pinStopped {
		t.Fatalf("a push of the marketplace that fails after origin took it: %+v", got)
	}
	head, released := s.git("rev-parse", "HEAD"), s.git("rev-parse", "v0.0.1^{commit}")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(released) || s.git("ls-remote", "origin", "refs/heads/master") != head+"\trefs/heads/master" || s.git("status", "--porcelain") != "" {
		t.Fatalf("after that stop: the file\n%s\norigin %q, HEAD %s", s.read(".claude-plugin/marketplace.json"), s.git("ls-remote", "origin", "refs/heads/master"), head)
	}
}

// A signal in the release's last line after the marketplace's commit is
// made and before its push, in each shell of this machine and for each of
// HUP, INT and TERM. The line of `release-pin` says that the commit is to
// push first, and the release's own line says only what is sure. After the
// push, `release-pin` finds the marketplace at the release.
func TestReleasePinThatASignalEndsAfterItsCommit(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "HUP", "INT", "TERM") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				s.write(filepath.Join(s.gh, "hold-pin-push-after-the-commit"), "", 0o600)
				got := s.signalled(shell, sig, "pin-push-called")
				if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: a signal ended release-pin. The commit that moves the marketplace to 0.0.1 is made, and origin's master does not have it: members stay on the release before. Look with git status, and push it with git push\n"+signalInTheLastLine {
					t.Fatalf("a signal in release-pin, after the marketplace's commit: %+v", got)
				}
				released := s.git("rev-parse", "v0.0.1^{commit}")
				if s.read(".claude-plugin/marketplace.json") != marketplaceFile(released) || s.git("rev-parse", "HEAD^") != released || s.git("status", "--porcelain") != "" || strings.Contains(s.git("ls-remote", "origin", "refs/heads/master"), s.git("rev-parse", "HEAD")) {
					t.Fatalf("after that signal: HEAD %s, the release commit %s, origin %q", s.git("rev-parse", "HEAD"), released, s.git("ls-remote", "origin", "refs/heads/master"))
				}
				s.git("push", "-q", "origin", "master")
				if got := s.command([]string{"work_item=542"}, shell, "scripts/release-pin.sh", "0.0.1"); got != (ran{0, "release-pin: the marketplace is at 0.0.1 already (the commit " + released + "): nothing is changed\n" + boardStep("release-pin", "0.0.1"), ""}) {
					t.Fatalf("release-pin after the push: %+v", got)
				}
			})
		}
	}
}

// A marketplace file that cannot be written: `release-pin` says that
// nothing is changed and that the marketplace is not moved. It does not say
// that the marketplace is at the release: a clean tree at the commit that
// the script started from is no commit of the marketplace.
func TestReleasePinThatCannotWriteItsFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a directory of mode 0555")
	}
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	dir := filepath.Join(s.dir, ".claude-plugin")
	if err := os.Mkdir(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	got := s.release("0.0.1")
	if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: .claude-plugin/marketplace.json could not be written. Nothing is changed, and the marketplace is not moved: members stay on the release before. Mend what failed, and run make release-pin version=0.0.1 work_item=542\n"+
		pinStopped {
		t.Fatalf("a marketplace file that cannot be written: %+v", got)
	}
	released := s.git("rev-parse", "v0.0.1^{commit}")
	if s.git("rev-parse", "HEAD") != released || s.git("status", "--porcelain", "--untracked-files=all") != "" || s.git("ls-remote", "origin", "refs/heads/master") != released+"\trefs/heads/master" {
		t.Fatalf("after that stop: HEAD %s, the release commit %s, status %q", s.git("rev-parse", "HEAD"), released, s.git("status", "--porcelain", "--untracked-files=all"))
	}
}

// A `git checkout` that fails when `release-pin` puts the marketplace file
// back: the file of the commit is not removed. It stays as the script wrote
// it, and the line says so and names `git status`.
func TestReleasePinThatCannotPutItsFileBack(t *testing.T) {
	s := newScratch(t)
	s.withSection("0.0.1")
	s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
	if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" {
		t.Fatalf("the first release: %+v", got)
	}
	s.withSection("0.0.2")
	s.write(filepath.Join(s.gh, "pin-push-fails"), "", 0o600)
	s.write(filepath.Join(s.gh, "checkout-fails"), "", 0o600)
	got := s.release("0.0.2")
	if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: make push failed, and the marketplace is not moved: members stay on the release before. .claude-plugin/marketplace.json could not be put back, and is as this script wrote it: look at git status, put the file back, and run make release-pin version=0.0.2 work_item=542\n"+
		strings.ReplaceAll(pinStopped, "0.0.1", "0.0.2") {
		t.Fatalf("a checkout that fails when the file goes back: %+v", got)
	}
	second := s.git("rev-parse", "v0.0.2^{commit}")
	if s.read(".claude-plugin/marketplace.json") != marketplaceFile(second) || s.git("rev-parse", "HEAD") != second {
		t.Fatalf("the marketplace file after a checkout that failed:\n%s", s.read(".claude-plugin/marketplace.json"))
	}
}

// gitThatSignalsAtACheckout is a stand-in for git that sends INT and HUP to
// the shell that called it, before each `git checkout HEAD`. Each other
// call is the real git's.
const gitThatSignalsAtACheckout = `#!/bin/sh
if [ "$1" = checkout ] && [ "$2" = HEAD ]; then
  kill -INT "$PPID"
  kill -HUP "$PPID"
  echo sent >> "$GH_ANSWERS/second-signal-sent"
fi
exec "$REAL_GIT" "$@"
`

// A second signal comes in the middle of the trap's work, when the trap
// puts the three files back: the trap ignores the three signals from its
// first line on, so the files go back and the stop's line is printed. The
// stand-in for git sends INT and HUP to the script's shell before each
// `git checkout HEAD`. (The reviewing session's control of Step 5c.1.)
func TestReleaseThatASecondSignalComesTo(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "TERM", "INT") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				before := s.state()
				s.write(filepath.Join(s.tools, "git"), gitThatSignalsAtACheckout, 0o755)
				s.write(filepath.Join(s.gh, "hold-cross"), "", 0o600)
				got := s.signalled(shell, sig, "cross-called")
				sent, err := os.ReadFile(filepath.Join(s.gh, "second-signal-sent"))
				if err != nil || strings.Count(string(sent), "\n") != 1 {
					t.Fatalf("the stand-in sent no second signal, or more than one time: %q %v", sent, err)
				}
				if own := ownLines(got.stderr); got.code != 1 || own != "release: STOPPED: a signal ended the release, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\n" {
					t.Fatalf("a second signal in the trap: %+v", got)
				}
				s.write(filepath.Join(s.tools, "git"), standInGit, 0o755)
				if after := s.state(); after != before || s.git("diff", "--cached", "--name-only") != "" {
					t.Fatalf("a second signal in the trap changed the repository:\n%s\n----\n%s", before, after)
				}
			})
		}
	}
}

// The same for `release-pin`: a second signal comes when its trap puts the
// marketplace file back. The trap ignores the three signals from its first
// line on, so the line is the one of the first signal. Without that line,
// the trap runs a second time, finds a clean tree, and says that nothing is
// changed. The release is the second one: the commit then has a marketplace
// file, and `git checkout HEAD` puts it back.
func TestReleasePinThatASecondSignalComesTo(t *testing.T) {
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "TERM", "INT") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) {
				s := newScratch(t)
				s.withSection("0.0.1")
				s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
				if got := s.release("0.0.1"); got.code != 0 || ownLines(got.stderr) != "" {
					t.Fatalf("the first release: %+v", got)
				}
				first := s.git("rev-parse", "v0.0.1^{commit}")
				s.withSection("0.0.2")
				s.write(filepath.Join(s.tools, "git"), gitThatSignalsAtACheckout, 0o755)
				s.write(filepath.Join(s.gh, "hold-pin-push"), "", 0o600)
				got := s.signalledAt("0.0.2", shell, sig, "pin-push-called")
				sent, err := os.ReadFile(filepath.Join(s.gh, "second-signal-sent"))
				if err != nil || strings.Count(string(sent), "\n") != 1 {
					t.Fatalf("the stand-in sent no second signal, or more than one time: %q %v", sent, err)
				}
				if got.code != 1 || stopLines(got.stderr) != "release-pin: STOPPED: a signal ended release-pin, and the marketplace is not moved: members stay on the release before. .claude-plugin/marketplace.json is as the commit has it. Mend what failed, and run make release-pin version=0.0.2 work_item=542\n"+strings.ReplaceAll(signalInTheLastLine, "0.0.1", "0.0.2") {
					t.Fatalf("a second signal in the trap of release-pin: %+v", got)
				}
				s.write(filepath.Join(s.tools, "git"), standInGit, 0o755)
				if s.read(".claude-plugin/marketplace.json") != marketplaceFile(first) || s.git("status", "--porcelain") != "" {
					t.Fatalf("the marketplace file after a second signal:\n%s", s.read(".claude-plugin/marketplace.json"))
				}
			})
		}
	}
}

// A signal comes in the middle of the dry run's own cleanup, in each shell
// of this machine and for each of HUP, INT and TERM, with no load and no
// clock. The stand-in for `rm` sends the signal to the shell that called it
// and to itself, when it is to remove the dry run's directory, and then
// removes it as the real rm does. The cleanup ignores the three signals
// first, and a command that a shell starts ignores what the shell ignores:
// so the directory goes. Without that first line, the signal ends the
// stand-in, and the directory stays.
func TestReleaseDryRunWhoseCleanupASignalComesIn(t *testing.T) {
	realRm, err := exec.LookPath("rm")
	if err != nil {
		t.Fatal(err)
	}
	for _, shell := range shells() {
		for _, sig := range theSignals(t, "HUP", "INT", "TERM") {
			t.Run(filepath.Base(shell)+"/"+sig.name, func(t *testing.T) {
				s := newScratch(t)
				s.write(filepath.Join(s.tools, "rm"), `#!/bin/sh
for last in "$@"; do :; done
case $last in
  */tally-release-dry-run.*/*) ;;
  */tally-release-dry-run.*)
    echo sent >> "$GH_ANSWERS/rm-signal-sent"
    kill -`+sig.name+` "$PPID"
    kill -`+sig.name+` "$$" ;;
esac
exec "`+realRm+`" "$@"
`, 0o755)
				// A copy of the tree that fails ends the dry run at once, after
				// it made its directory.
				s.write(filepath.Join(s.gh, "tar-create-fails"), "", 0o600)
				got := s.command([]string{"work_item=542", "DRY_RUN=1"}, shell, "scripts/release.sh", "0.0.1")
				if got.code != 1 || got.stderr != "release: DRY_RUN=1: cannot copy the tree\n" {
					t.Fatalf("the dry run: %+v", got)
				}
				sent, err := os.ReadFile(filepath.Join(s.gh, "rm-signal-sent"))
				if err != nil || strings.Count(string(sent), "\n") != 1 {
					t.Fatalf("the stand-in sent no signal, or more than one time: %q %v", sent, err)
				}
				if entries, err := os.ReadDir(filepath.Join(filepath.Dir(s.dir), "tmp")); err != nil || len(entries) != 0 {
					t.Fatalf("the dry run whose cleanup got %s left %v (%v)", sig.name, entries, err)
				}
			})
		}
	}
}

// What `release-pin` says after a failed push of the marketplace is read
// from the commit's own file and from origin, and not from the tree or
// from the commit's name.
//   - Origin took the commit, and an untracked file is in the tree: members
//     get the release.
//   - Origin took the commit, and then one more commit of another clone:
//     members get the release.
//   - The pull brought a commit, and the file is not committed: the file
//     goes back, and the marketplace is not moved.
//   - The commit is made, and origin does not answer: the line says that it
//     is not known whether origin has the commit.
func TestReleasePinSaysWhatTheCommitAndOriginHave(t *testing.T) {
	const moved = "release-pin: STOPPED: make push failed, after the commit that moves the marketplace to 0.0.1 came to origin: the marketplace is at 0.0.1, and members get the release\n"
	for file, words := range map[string]string{
		"pin-push-fails-after-the-push-with-a-file": moved,
		"pin-push-fails-after-origin-went-on":       moved,
		"pin-push-fails-after-a-pull":               "release-pin: STOPPED: make push failed, and the marketplace is not moved: members stay on the release before. .claude-plugin/marketplace.json is as the commit has it. Mend what failed, and run make release-pin version=0.0.1 work_item=542\n",
		"pin-push-fails-and-origin-is-gone":         "release-pin: STOPPED: make push failed. The commit that moves the marketplace to 0.0.1 is made, and origin does not answer: it is not known whether origin has the commit. Look with git status, and push the commit with git push when origin does not have it\n",
	} {
		s := newScratch(t)
		s.withSection("0.0.1")
		s.write(filepath.Join(s.gh, "api"), "false 5\n", 0o600)
		s.write(filepath.Join(s.gh, file), "", 0o600)
		got := s.release("0.0.1")
		if got.code != 1 || stopLines(got.stderr) != words+pinStopped {
			t.Fatalf("%s: %+v", file, got)
		}
		_ = os.Remove(filepath.Join(s.gh, "origin-is-gone"))
		released := s.git("rev-parse", "v0.0.1^{commit}")
		committed := func() string { return s.git("show", "HEAD:.claude-plugin/marketplace.json") + "\n" }
		switch file {
		case "pin-push-fails-after-a-pull":
			if exists(filepath.Join(s.dir, ".claude-plugin", "marketplace.json")) || s.git("status", "--porcelain", "--untracked-files=all") != "" {
				t.Fatalf("%s left the file, or a change: %q", file, s.git("status", "--porcelain", "--untracked-files=all"))
			}
		case "pin-push-fails-and-origin-is-gone":
			if committed() != marketplaceFile(released) || strings.Contains(s.git("ls-remote", "origin", "refs/heads/master"), s.git("rev-parse", "HEAD")) {
				t.Fatalf("%s: the commit's file\n%s\norigin %q", file, committed(), s.git("ls-remote", "origin", "refs/heads/master"))
			}
		default:
			if committed() != marketplaceFile(released) || s.git("merge-base", "--is-ancestor", "HEAD", "origin/master") != "" {
				t.Fatalf("%s: the commit's file\n%s", file, committed())
			}
		}
	}
}
