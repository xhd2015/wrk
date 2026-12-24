---
label: slow
explanation: isolated git + worktree behind a fetch-rebased main is rebased onto it by sync
---

## Expected Output

```
feature-login ← main  (+3 commits, rebased)

synced: 0 into main, 1 into worktrees, 0 skipped
```

## Expected

- Exit code 0.
- Stdout is exactly the pass-2 detail line with `, rebased`, blank line, and summary with 1 into worktrees, 0 skipped.
- Stderr empty.
- The worktree HEAD is main's rewritten tip; it carries both `upstream.txt` and `m2.txt`; main tip unchanged.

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
		[]string{"feature-login ← main  (+3 commits, rebased)\n"},
		0, 1, 0, false,
	)
	assertOutputExact(t, resp.Stdout, syncStdoutV2(want))

	assertHEAD(t, req.MainRepo, req.MainSHA)
	assertHEAD(t, req.WtPath, req.MainSHA)
	for _, name := range []string{"upstream.txt", "m2.txt"} {
		if _, err := os.Stat(filepath.Join(req.WtPath, name)); err != nil {
			t.Fatalf("%s missing in worktree after rebase-sync: %v", name, err)
		}
	}
}
```
