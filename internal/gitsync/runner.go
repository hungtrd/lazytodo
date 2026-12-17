package gitsync

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Runner executes git in a fixed directory. Local commands never receive the
// auth token in their environment; only network commands do.
type Runner struct {
	dir  string
	auth Auth
}

func NewRunner(dir string, auth Auth) *Runner { return &Runner{dir: dir, auth: auth} }

func (r *Runner) Dir() string { return r.dir }

func (r *Runner) Auth() Auth { return r.auth }

func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

func (r *Runner) run(args ...string) (string, error) {
	return r.exec(nil, args, false)
}

func (r *Runner) runNetwork(args ...string) (string, error) {
	return r.exec(r.auth.Args(), args, true)
}

func (r *Runner) exec(prefix []string, args []string, network bool) (string, error) {
	full := make([]string, 0, len(prefix)+len(args))
	full = append(full, prefix...)
	full = append(full, args...)

	cmd := exec.Command("git", full...)
	cmd.Dir = r.dir
	if network && r.auth.Mode == AuthToken {
		cmd.Env = append(os.Environ(), r.auth.Env()...)
	} else {
		cmd.Env = append(stripTokenEnv(os.Environ(), r.auth.TokenEnv), r.auth.LocalEnv()...)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return "", fmt.Errorf("git %s: %w: %s",
			r.auth.Scrub(strings.Join(args, " ")), err, r.auth.Scrub(detail))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func stripTokenEnv(env []string, tokenEnv string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if key == childTokenEnv || key == childUserEnv || (tokenEnv != "" && key == tokenEnv) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// TopLevel returns the git work-tree root containing r.dir, if any.
func (r *Runner) TopLevel() (string, error) {
	return r.run("rev-parse", "--show-toplevel")
}

// IsRepoRoot reports whether r.dir itself is the exact top-level root of a git
// repository (not merely a subdirectory inside a parent repository).
func (r *Runner) IsRepoRoot() bool {
	if _, err := os.Stat(r.dir); err != nil {
		return false
	}
	top, err := r.TopLevel()
	if err != nil || top == "" {
		return false
	}
	return samePath(top, r.dir)
}

// IsInsideOtherRepo reports whether r.dir (or its nearest existing ancestor)
// sits inside a parent git work tree whose root is not r.dir.
func (r *Runner) IsInsideOtherRepo() bool {
	checkDir := r.dir
	for {
		if info, err := os.Stat(checkDir); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(checkDir)
		if parent == checkDir {
			return false
		}
		checkDir = parent
	}
	probe := NewRunner(checkDir, r.auth)
	top, err := probe.TopLevel()
	if err != nil || top == "" {
		return false
	}
	return !samePath(top, r.dir)
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	if realA, err := filepath.EvalSymlinks(absA); err == nil {
		absA = realA
	}
	if realB, err := filepath.EvalSymlinks(absB); err == nil {
		absB = realB
	}
	return filepath.Clean(absA) == filepath.Clean(absB)
}

// ListRemoteBranches queries remote heads using ls-remote. A network or auth
// failure returns an error rather than being mistaken for an empty remote.
func (r *Runner) ListRemoteBranches(url string) ([]string, error) {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create sync directory: %w", err)
	}
	out, err := r.runNetwork("ls-remote", "--heads", url)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	var branches []string
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if name, ok := strings.CutPrefix(fields[1], "refs/heads/"); ok {
			branches = append(branches, name)
		}
	}
	return branches, nil
}

// Init creates a repository whose initial branch is branch.
func (r *Runner) Init(branch string) error {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return fmt.Errorf("create sync directory: %w", err)
	}
	if _, err := r.run("init"); err != nil {
		return err
	}
	_, err := r.run("symbolic-ref", "HEAD", "refs/heads/"+branch)
	return err
}

// Clone fetches url into r.dir, checking out branch when specified.
func (r *Runner) Clone(url, branch string) error {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return fmt.Errorf("create sync directory: %w", err)
	}
	args := []string{"clone", url, "."}
	if branch != "" {
		args = []string{"clone", "--branch", branch, url, "."}
	}
	_, err := r.runNetwork(args...)
	return err
}

func (r *Runner) CheckoutNewBranch(branch string) error {
	_, err := r.run("checkout", "-b", branch)
	return err
}

func (r *Runner) IsEmptyDir() (bool, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	return len(entries) == 0, nil
}

func (r *Runner) SetRemote(name, url string) error {
	if _, err := r.run("remote", "add", name, url); err == nil {
		return nil
	}
	_, err := r.run("remote", "set-url", name, url)
	return err
}

func (r *Runner) RemoteURL(name string) (string, error) {
	return r.run("remote", "get-url", name)
}

func (r *Runner) CurrentBranch() (string, error) {
	return r.run("rev-parse", "--abbrev-ref", "HEAD")
}

func (r *Runner) HeadCommit() string {
	out, err := r.run("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

func (r *Runner) ConfigSet(key, value string) error {
	_, err := r.run("config", key, value)
	return err
}

func (r *Runner) HasChanges() (bool, error) {
	out, err := r.run("status", "--porcelain")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// CommitAll stages all changes in the sync repository and commits them.
func (r *Runner) CommitAll(message string) (bool, error) {
	changed, err := r.HasChanges()
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}
	if _, err := r.run("add", "-A"); err != nil {
		return false, err
	}
	if _, err := r.run("commit", "-m", message); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Runner) Fetch(remote, branch string) error {
	_, err := r.runNetwork("fetch", remote, branch)
	return err
}

func (r *Runner) RefExists(ref string) bool {
	_, err := r.run("rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

func (r *Runner) HasCommits() bool { return r.RefExists("HEAD") }

func (r *Runner) Merge(ref string) error {
	if _, err := r.run("merge", "--no-edit", ref); err != nil {
		_, _ = r.run("merge", "--abort")
		return err
	}
	return nil
}

func (r *Runner) Push(remote, branch string) error {
	_, err := r.runNetwork("push", "--set-upstream", remote, branch)
	return err
}

func (r *Runner) AheadBehind(remote, branch string) (ahead, behind int, err error) {
	remoteRef := remote + "/" + branch
	if !r.RefExists(remoteRef) {
		out, countErr := r.run("rev-list", "--count", "HEAD")
		if countErr != nil {
			return 0, 0, countErr
		}
		ahead, _ = strconv.Atoi(out)
		return ahead, 0, nil
	}
	out, err := r.run("rev-list", "--left-right", "--count", "HEAD..."+remoteRef)
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("unexpected rev-list output %q", out)
	}
	ahead, _ = strconv.Atoi(fields[0])
	behind, _ = strconv.Atoi(fields[1])
	return ahead, behind, nil
}
