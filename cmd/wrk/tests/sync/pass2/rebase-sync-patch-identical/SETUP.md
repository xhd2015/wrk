# Scenario

**Feature**: a diverged branch that contributes no patch is rebased onto main by sync

```
# main and the worktree each committed the same patch under different hashes
myrepo + wt/feature-login -> wrk --sync
  -> feature-login ← main  (+1 commit, rebased)
  -> synced: 0 into main, 1 into worktrees, 0 skipped
```

This is the state left behind when main's own history was rewritten (fetch +
rebase onto the upstream): the worktree carries no patch of main's — every
commit it has is already applied under a different hash — so it is behind in
content, not a real divergence. Sync rebases it onto main, git skips the
already-applied commit, and nothing is lost.

## Steps

1. Init main + linked `feature-login` at a shared base.
2. Commit the *same* file content on main and on the worktree, so the two
   commits are patch-identical but have different hashes.
3. Run `wrk --sync` from main.

```go
func Setup(t *testing.T, d *session.Doctest, req *Request) error {
	_ = d
	req.InProcess = true
	mainRepo, wtPath := initMainWithLinkedBranch(t, req, "feature-login", "wt-feature-login")

	// Same path and content — one patch, two hashes. The subjects differ on
	// purpose: identical tree, parent and message would hash to the same commit
	// and the pair would read as `same`, not `diverged`. patch-id ignores the
	// message, so the two commits stay patch-identical.
	mainTip := commitFile(t, mainRepo, "shared.txt", "s\n", "add shared")
	wtTip := commitFile(t, wtPath, "shared.txt", "s\n", "add shared from the worktree")

	req.MainRepo = mainRepo
	req.RepoDir = mainRepo
	req.WtPath = wtPath
	req.WtBranch = "feature-login"
	req.MainSHA = mainTip
	req.WtSHA = wtTip
	req.Args = []string{"--sync"}
	return nil
}
```
