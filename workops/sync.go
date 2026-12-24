package workops

import (
	"fmt"
	"os"
	"strings"

	"github.com/xhd2015/dot-pkgs/go-pkgs/git/worktree"
)

// syncOptions configures post-land / bare sync between main and linked worktrees.
type syncOptions struct {
	DryRun bool
	// Quiet suppresses stdout summary lines (library default for MergeBack Sync).
	// Warnings still go to stderr.
	Quiet bool
	// PretendMainAt, when non-empty, is used as the main tip ref for relation
	// comparisons (composition dry-run after a planned merge).
	PretendMainAt string
}

// syncLinkedWorktrees performs FF-only bi-directional sync between the main
// checkout and linked named-branch worktrees.
//
// The passes themselves live in the shared library that wrk's CLI and eluc's
// Code tab also run; this function is the composition-facing wrapper that turns
// its events into the lines a ship stage prints.
func syncLinkedWorktrees(checkout string, opts syncOptions) error {
	mainRepo, err := resolveMainRepo(checkout)
	if err != nil {
		return err
	}

	var details []string
	summary, err := worktree.SyncLinked(mainRepo, worktree.SyncOptions{
		DryRun:        opts.DryRun,
		PretendMainAt: opts.PretendMainAt,
		OnEvent: func(ev worktree.SyncEvent) {
			if ev.Skipped() {
				label := ev.Branch
				if label == "" {
					label = ev.Path
				}
				fmt.Fprintf(os.Stderr, "warning: skip %s: %s%s\n", label, ev.SkipReason, ev.Hint)
				return
			}
			if ev.Pass == worktree.SyncPassHarvest {
				details = append(details, fmt.Sprintf("main ← %s  (+%d %s)", ev.Branch, ev.Moved, syncCommitWord(ev.Moved)))
				return
			}
			suffix := ""
			if ev.Rebased {
				suffix = ", rebased"
			}
			details = append(details, fmt.Sprintf("%s ← main  (+%d %s%s)", ev.Branch, ev.Moved, syncCommitWord(ev.Moved), suffix))
		},
	})
	if err != nil {
		return fmt.Errorf("workops: %w", err)
	}

	if !opts.Quiet {
		writeSyncStdout(details, summary.IntoMain, summary.IntoWT, summary.Skipped, opts.DryRun)
	}
	return nil
}

// Sync runs FF bi-directional sync for a checkout's main + linked worktrees.
// DryRun plans only (no merges). Library callers may prefer Quiet via internal
// options; this exported form prints a summary like wrk --sync.
func Sync(checkout string, dryRun bool) error {
	return syncLinkedWorktrees(checkout, syncOptions{DryRun: dryRun, Quiet: false})
}

func syncCommitWord(n int) string {
	if n == 1 {
		return "commit"
	}
	return "commits"
}

func writeSyncStdout(details []string, intoMain, intoWT, skipped int, dryRun bool) {
	prefix := ""
	if dryRun {
		prefix = "would: "
	}
	var b strings.Builder
	for _, d := range details {
		b.WriteString(prefix)
		b.WriteString(d)
		b.WriteByte('\n')
	}
	if len(details) > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(prefix)
	fmt.Fprintf(&b, "synced: %d into main, %d into worktrees, %d skipped\n", intoMain, intoWT, skipped)
	fmt.Fprint(os.Stdout, b.String())
}
