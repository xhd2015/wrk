package wrkcli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xhd2015/dot-pkgs/go-pkgs/git/worktree"
)

// IsWipSubject reports whether a commit subject marks work in progress.
//
// The rule itself lives in the shared library, which owns the sync passes; this
// is a re-export so CLI callers and the wrk doctests keep one import.
func IsWipSubject(subject string) bool {
	return worktree.IsWipSubject(subject)
}

// SyncResult is the outcome of one runSync / runSyncOpts pass.
type SyncResult struct {
	IntoMain int
	IntoWT   int
	Skipped  int
}

// syncOpts configures runSync / composition dry-run planning.
type syncOpts struct {
	DryRun bool
	// PretendMainAt, when non-empty, is used as the main tip ref for relation
	// comparisons (composition dry-run after a planned merge that has not been
	// applied yet). Real merges still use the named main branch.
	PretendMainAt string
	// Color forces stdout ANSI on the sync summary when true; with NoColor
	// uses three-mode resolveStdoutColor.
	Color   bool
	NoColor bool
	// Out/Err override os.Stdout/os.Stderr for summary and warnings (nil → default).
	Out io.Writer
	Err io.Writer
}

// runSync performs FF-only bi-directional sync between the main checkout and
// linked named-branch worktrees.
//
// Pass 1 harvests each strictly-ahead worktree into main (merge --ff-only).
// Pass 2 distributes main into each strictly-behind worktree.
// Partial skips warn on stderr and still exit 0.
func runSync(workDir string, dryRun bool) error {
	_, err := runSyncOpts(workDir, syncOpts{DryRun: dryRun})
	return err
}

// runSyncWithColor is like runSync with explicit stdout color flags.
func runSyncWithColor(workDir string, dryRun, color, noColor bool) (SyncResult, error) {
	return runSyncOpts(workDir, syncOpts{DryRun: dryRun, Color: color, NoColor: noColor})
}

// runSyncWithColorTo is runSyncWithColor with custom writers for unwind HostIO.
func runSyncWithColorTo(workDir string, dryRun, color, noColor bool, out, errW io.Writer) (SyncResult, error) {
	return runSyncOpts(workDir, syncOpts{
		DryRun: dryRun, Color: color, NoColor: noColor, Out: out, Err: errW,
	})
}

func runSyncOpts(workDir string, opts syncOpts) (SyncResult, error) {
	var empty SyncResult
	outW, errW := opts.Out, opts.Err
	if outW == nil {
		outW = os.Stdout
	}
	if errW == nil {
		errW = os.Stderr
	}
	cwd, err := filepath.Abs(workDir)
	if err != nil {
		return empty, fmt.Errorf("resolve cwd: %w", err)
	}
	if !worktree.IsInsideWorkTree(cwd) {
		return empty, fmt.Errorf("%s is not a git repository", cwd)
	}

	top, err := worktree.ShowToplevel(cwd)
	if err != nil {
		return empty, fmt.Errorf("%s is not a git repository", cwd)
	}
	mainRepo, err := worktree.ResolveMainRepo(top)
	if err != nil {
		return empty, err
	}
	branch, err := worktree.ReadBranch(mainRepo)
	if err != nil {
		return empty, err
	}
	if branch == "" || branch == "HEAD" {
		return empty, fmt.Errorf("wrk: main repository is in detached HEAD (not on a named branch)")
	}

	// The sync itself lives in the shared library: wrk and eluc's Code tab run
	// the same two passes, and keeping a copy here is what let them drift.
	var details []string
	summary, err := worktree.SyncLinked(mainRepo, worktree.SyncOptions{
		DryRun:        opts.DryRun,
		PretendMainAt: opts.PretendMainAt,
		OnEvent: func(ev worktree.SyncEvent) {
			if ev.Skipped() {
				fmt.Fprintf(errW, "warning: skip %s: %s%s\n", syncEventLabel(ev), ev.SkipReason, ev.Hint)
				return
			}
			details = append(details, syncDetailLine(ev))
		},
	})
	if err != nil {
		return empty, fmt.Errorf("wrk: %w", err)
	}

	colorOn := resolveStdoutColor(opts.Color, opts.NoColor)
	writeSyncStdoutTo(outW, details, summary.IntoMain, summary.IntoWT, summary.Skipped, opts.DryRun, colorOn)
	return SyncResult{IntoMain: summary.IntoMain, IntoWT: summary.IntoWT, Skipped: summary.Skipped}, nil
}

// syncEventLabel is what a warning names: the branch when there is one, the
// path otherwise (a dead worktree or a detached HEAD has no branch).
func syncEventLabel(ev worktree.SyncEvent) string {
	if ev.Branch != "" {
		return ev.Branch
	}
	return ev.Path
}

// syncDetailLine renders one completed step: which way the commits moved and
// how many.
func syncDetailLine(ev worktree.SyncEvent) string {
	if ev.Pass == worktree.SyncPassHarvest {
		return fmt.Sprintf("main ← %s  (+%d %s)", ev.Branch, ev.Moved, syncCommitWord(ev.Moved))
	}
	suffix := ""
	if ev.Rebased {
		suffix = ", rebased"
	}
	return fmt.Sprintf("%s ← main  (+%d %s%s)", ev.Branch, ev.Moved, syncCommitWord(ev.Moved), suffix)
}

func syncCommitWord(n int) string {
	if n == 1 {
		return "commit"
	}
	return "commits"
}

func syncDetailPass1Line(branch string, n int) string {
	return fmt.Sprintf("main ← %s  (+%d %s)", branch, n, syncCommitWord(n))
}

func syncDetailPass2Line(branch string, n int) string {
	return fmt.Sprintf("%s ← main  (+%d %s)", branch, n, syncCommitWord(n))
}

func writeSyncStdout(details []string, intoMain, intoWT, skipped int, dryRun bool, colorOn bool) {
	writeSyncStdoutTo(os.Stdout, details, intoMain, intoWT, skipped, dryRun, colorOn)
}

func writeSyncStdoutTo(out io.Writer, details []string, intoMain, intoWT, skipped int, dryRun bool, colorOn bool) {
	if out == nil {
		out = os.Stdout
	}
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
	b.WriteString(formatSyncSummaryLine(intoMain, intoWT, skipped, colorOn))
	b.WriteByte('\n')
	fmt.Fprint(out, b.String())
}
