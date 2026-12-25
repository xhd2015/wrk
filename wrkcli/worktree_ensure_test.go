package wrkcli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	worktree "github.com/xhd2015/dot-pkgs/go-pkgs/git/worktree"
)

func initEnsureTestRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ensureTestGit(t, dir, "init", "-b", "main")
	ensureTestGit(t, dir, "config", "user.email", "test@example.com")
	ensureTestGit(t, dir, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ensureTestGit(t, dir, "add", ".")
	ensureTestGit(t, dir, "commit", "-m", "init")
	return dir
}

func ensureTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestEnsureWorktreeAdapterCreateReuseAndConflict(t *testing.T) {
	repo := initEnsureTestRepo(t, t.TempDir())
	target := filepath.Join(t.TempDir(), "wt")
	if err := ensureWorktree(repo, target, "feature/ensure", worktree.EnsureCreate); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got := ensureTestGit(t, target, "branch", "--show-current"); got != "feature/ensure" {
		t.Fatalf("branch = %q", got)
	}
	if err := ensureWorktree(repo, target, "feature/ensure", worktree.EnsureCreate); err == nil {
		t.Fatal("strict create must reject an existing worktree")
	} else if !strings.Contains(err.Error(), "git worktree add") {
		t.Fatalf("conflict lost worktree error context: %v", err)
	}
	if err := ensureWorktree(repo, target, "feature/ensure", worktree.EnsureReuse); err != nil {
		t.Fatalf("reuse: %v", err)
	}

	occupied := filepath.Join(t.TempDir(), "occupied")
	if err := os.MkdirAll(occupied, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(occupied, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureWorktree(repo, occupied, "feature/other", worktree.EnsureCreate); err == nil {
		t.Fatal("must not adopt an unregistered directory")
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
		t.Fatalf("occupied path changed: %q err=%v", data, err)
	}
}

func TestEnsureWorktreeVerboseLogsCommandOnce(t *testing.T) {
	repo := initEnsureTestRepo(t, t.TempDir())
	target := filepath.Join(t.TempDir(), "wt-verbose")

	oldStderr := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = writer
	prevVerbose := invocationVerbose
	prevLogger := worktree.GitVerboseLogger
	setInvocationVerbose(true)
	worktree.GitVerboseLogger = logGitCommand
	t.Cleanup(func() {
		setInvocationVerbose(prevVerbose)
		worktree.GitVerboseLogger = prevLogger
		os.Stderr = oldStderr
		_ = reader.Close()
	})

	ensureErr := ensureWorktree(repo, target, "feature/verbose", worktree.EnsureCreate)
	_ = writer.Close()
	os.Stderr = oldStderr
	output, readErr := io.ReadAll(reader)
	if ensureErr != nil {
		t.Fatalf("ensureWorktree: %v", ensureErr)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	text := string(output)
	if got := strings.Count(text, "$ git "); got != 1 {
		t.Fatalf("verbose command log lines = %d, want 1; stderr=%q", got, text)
	}
	if !strings.Contains(text, "worktree add") {
		t.Fatalf("verbose stderr missing worktree add: %q", text)
	}
}

func TestCreateDefaultWorktreeConcurrentCallers(t *testing.T) {
	repo := initEnsureTestRepo(t, t.TempDir())
	home := t.TempDir()
	t.Setenv("WRK_DATE", "2026-12-25")
	const callers = 4
	results := make([]*CreateWorktreeResult, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = CreateDefaultWorktree(repo, home, "task")
		}(i)
	}
	close(start)
	wg.Wait()

	paths := make(map[string]bool, callers)
	branches := make(map[string]bool, callers)
	for i := 0; i < callers; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if results[i] == nil {
			t.Fatalf("caller %d returned nil result", i)
		}
		if _, err := os.Stat(results[i].Path); err != nil {
			t.Fatalf("caller %d path missing: %v", i, err)
		}
		if paths[results[i].Path] {
			t.Fatalf("duplicate path %s", results[i].Path)
		}
		if branches[results[i].Branch] {
			t.Fatalf("duplicate branch %s", results[i].Branch)
		}
		paths[results[i].Path] = true
		branches[results[i].Branch] = true
	}
}

func TestRunCreateTargetDirUsesEnsureAndRetriesBranchConflict(t *testing.T) {
	repo := initEnsureTestRepo(t, t.TempDir())
	branch := ensureTestGit(t, repo, "branch", "--show-current")
	branchBase, pathToken, err := resolveNamingInputs(repo, branch)
	if err != nil {
		t.Fatal(err)
	}
	const date = "2026-12-25"
	const slug = "task"
	preferred := branchBase + "-" + date + "-" + slug
	ensureTestGit(t, repo, "branch", preferred)

	target := filepath.Join(t.TempDir(), "exact")
	if err := runCreateTargetDir(repo, target, repo, repo, filepath.Base(repo), branchBase, pathToken, date, slug, true, false, nil, "", createUXPlan{}, nil); err != nil {
		t.Fatalf("runCreateTargetDir fixed path: %v", err)
	}
	if got := ensureTestGit(t, target, "branch", "--show-current"); got != preferred+"-1" {
		t.Fatalf("fixed-path branch = %q, want %q", got, preferred+"-1")
	}

	targetDir := t.TempDir()
	if err := runCreateTargetDir(repo, targetDir, repo, repo, filepath.Base(repo), branchBase, pathToken, date, slug, true, false, nil, "", createUXPlan{}, nil); err != nil {
		t.Fatalf("runCreateTargetDir auto name: %v", err)
	}
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("target dir entries = %v, want one created worktree", entries)
	}
}

func TestCreateExternalWorktreeForRepoUsesEnsure(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	consumer := initEnsureTestRepo(t, filepath.Join(root, "consumer"))
	dep := initEnsureTestRepo(t, filepath.Join(root, "dep"))
	t.Setenv("WRK_DATE", "2026-12-25")

	first, err := createExternalWorktreeForRepo(consumer, dep)
	if err != nil {
		t.Fatalf("first bring: %v", err)
	}
	want := filepath.Join(consumer, "external", "dep")
	if first != want {
		t.Fatalf("external path = %q, want %q", first, want)
	}
	if _, err := os.Stat(filepath.Join(first, "README.md")); err != nil {
		t.Fatalf("external worktree missing: %v", err)
	}
	second, err := createExternalWorktreeForRepo(consumer, dep)
	if err != nil {
		t.Fatalf("second bring: %v", err)
	}
	if second != first {
		t.Fatalf("reused path = %q, want %q", second, first)
	}
}
