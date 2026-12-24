---
label: slow
explanation: isolated git + patch-identical diverged worktree rebased onto main by sync
---

## Expected Output

```
feature-login ← main  (+1 commit, rebased)

synced: 0 into main, 1 into worktrees, 0 skipped
```

## Expected

- Exit code 0.
- Stdout is exactly the pass-2 detail line with `, rebased`, blank line, and summary with 1 into worktrees, 0 skipped.
- Stderr empty: the former diverged warning and hint are gone.
- The worktree HEAD is main's tip; main tip unchanged; `shared.txt` still holds `s`.

## Exit Code

- 0

```go
func Assert(t *testing.T, d *session.Doctest, req *Request, resp *Response, err error) {
	assertErrIsNil(t, err)
	if resp.ExitCode != 0 {
		t.Fatalf("exit code %d stderr=%q stdout=%q", resp.ExitCode, resp.Stderr, resp.Stdout)
	}
	assertEmptyStderr(t, resp.Stderr)

	want := buildSyncStdout(
		[]string{"feature-login ← main  (+1 commit, rebased)\n"},
		0, 1, 0, false,
	)
	assertOutputExact(t, resp.Stdout, syncStdoutV2(want))

	assertHEAD(t, req.MainRepo, req.MainSHA)
	assertHEAD(t, req.WtPath, req.MainSHA)
	if _, err := os.Stat(filepath.Join(req.WtPath, "shared.txt")); err != nil {
		t.Fatalf("shared.txt missing after rebase-sync: %v", err)
	}
}
```
