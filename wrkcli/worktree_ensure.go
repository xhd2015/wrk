package wrkcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	worktree "github.com/xhd2015/dot-pkgs/go-pkgs/git/worktree"
)

// ensureWorktree is the wrk CLI's adapter over dot-pkgs' idempotent worktree
// protocol. Callers retain naming and retry policy; this adapter preserves
// wrk's verbose Git logging and captured error diagnostics.
func ensureWorktree(repo, wtPath, branch string, mode worktree.EnsureMode) error {
	var captured bytes.Buffer
	output := io.Writer(&captured)
	if invocationVerbose {
		output = io.MultiWriter(os.Stderr, &captured)
	}

	_, err := worktree.Ensure(context.Background(), worktree.EnsureOptions{
		Repo:   repo,
		Path:   wtPath,
		Branch: branch,
		Mode:   mode,
		Output: output,
		OnGitCommand: func(args []string) {
			logGitCommand(append([]string{"-C", repo}, args...))
		},
	})
	if err == nil {
		return nil
	}
	if !strings.HasPrefix(err.Error(), "git worktree add") {
		err = fmt.Errorf("git worktree add: %w", err)
	}
	if !invocationVerbose {
		if out := strings.TrimSpace(captured.String()); out != "" {
			return fmt.Errorf("%w\n%s", err, out)
		}
	}
	return err
}

// isRetryableBranchConflict reports whether a typed Ensure conflict means the
// caller should try the next generated branch suffix.
func isRetryableBranchConflict(err error) bool {
	var branchExists *worktree.BranchExistsError
	if errors.As(err, &branchExists) {
		return true
	}
	var checkedOut *worktree.BranchCheckedOutElsewhereError
	return errors.As(err, &checkedOut)
}

// isRetryableAutoPathConflict reports whether an auto-named path/branch can
// be moved to the next suffix after a concurrent creation.
func isRetryableAutoPathConflict(err error) bool {
	if isRetryableBranchConflict(err) {
		return true
	}
	var worktreeExists *worktree.WorktreeExistsError
	if errors.As(err, &worktreeExists) {
		return true
	}
	var otherBranch *worktree.PathRegisteredOnOtherBranchError
	if errors.As(err, &otherBranch) {
		return true
	}
	var unregistered *worktree.PathUnregisteredError
	return errors.As(err, &unregistered)
}
