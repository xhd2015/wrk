# Scenario

**Feature**: a worktree behind a main that was rewritten by a fetch is rebased onto main by sync

```
# main's own commits M1/M2 were replayed onto an upstream commit U1
myrepo (master) + wt/feature-login (at old M1) -> wrk --sync
  -> feature-login ← main  (+3 commits, rebased)
  -> synced: 0 into main, 1 into worktrees, 0 skipped
```

Before the rewrite the worktree was strictly behind main (FF-able). The
upstream rebase gave M1/M2 new hashes, so plain ancestry comparison reports
`diverged`; the worktree still carries no patch of its own (every patch it has,
main has too), so sync rebases it onto main and lands it on main's tip.

## Steps

1. Init main + linked `feature-login` at a shared base.
2. Commit M1 on main, fast-forward the worktree to M1 (strictly behind when M2 lands).
3. Commit M2 on main.
4. Make an upstream commit U1 on top of the base, then `git rebase upstream` main.
5. Run `wrk --sync` from main.

```go
func Setup(t *testing.T, d *session.Doctest, req *Request) error {
	_ = d
	req.InProcess = true
	mainRepo, wtPath := initMainWithLinkedBranch(t, req, "feature-login", "wt-feature-login")

	commitFile(t, mainRepo, "m1.txt", "m1\n", "M1")
	// The worktree was fast-forwarded to the old main tip: behind before the
	// rewrite, diverged after it.
	runGitIsolated(t, wtPath, "merge", "--ff-only", "main")
	commitFile(t, mainRepo, "m2.txt", "m2\n", "M2")

	base := strings.TrimSpace(gitOutputIsolated(t, mainRepo, "rev-parse", "main~2"))
	runGitIsolated(t, mainRepo, "branch", "upstream", base)
	upDir := filepath.Join(req.WorkRoot, "upstream-worktree")
	runGitIsolated(t, mainRepo, "worktree", "add", upDir, "upstream")
	commitFile(t, upDir, "upstream.txt", "u\n", "U1")
	runGitIsolated(t, mainRepo, "worktree", "remove", upDir)
	runGitIsolated(t, mainRepo, "rebase", "upstream")

	req.MainRepo = mainRepo
	req.RepoDir = mainRepo
	req.WtPath = wtPath
	req.WtBranch = "feature-login"
	req.MainSHA = revParseHEAD(t, mainRepo)
	req.WtSHA = revParseHEAD(t, wtPath)
	req.Args = []string{"--sync"}
	return nil
}
```
