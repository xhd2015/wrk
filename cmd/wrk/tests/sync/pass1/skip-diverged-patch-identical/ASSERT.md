---
label: slow
explanation: isolated git + patch-identical diverged worktree skip hint
---

## Expected Output

```
synced: 0 into main, 0 into worktrees, 1 skipped
```

## Expected

- Exit code 0.
- Stdout is exactly zero-action summary with skipped=1.
- Stderr contains `warning: skip feature-login: diverged from main (patch-identical to main;`
  and the `wrk --merge-back` hint.
- Nothing is rewritten: both HEADs are unchanged.

## Exit Code

- 0

```go
func Assert(t *testing.T, d *session.Doctest, req *Request, resp *Response, err error) {
	assertErrIsNil(t, err)
	if resp.ExitCode != 0 {
		t.Fatalf("exit code %d stderr=%q stdout=%q", resp.ExitCode, resp.Stderr, resp.Stdout)
	}

	wantOut := buildSyncStdout(nil, 0, 0, 1, false)
	assertOutputExact(t, resp.Stdout, syncStdoutV2(wantOut))
	assertContains(t, resp.Stderr, "warning: skip feature-login: diverged from main (patch-identical to main;")
	assertContains(t, resp.Stderr, "wrk --merge-back")

	// The hint is advice only: syncing must not move either side.
	assertHEADUnchanged(t, req.MainRepo, req.MainSHA)
	assertHEADUnchanged(t, req.WtPath, req.WtSHA)
}
```
