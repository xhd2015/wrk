package workops

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/xhd2015/dot-pkgs/go-pkgs/git/worktree"
	"github.com/xhd2015/gitops/git"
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
// checkout and linked named-branch worktrees (parity with wrk --sync core).
//
// Pass 1 harvests each strictly-ahead worktree into main (merge --ff-only).
// Pass 2 distributes main into each strictly-behind worktree.
// Partial skips warn on stderr and still return nil.
func syncLinkedWorktrees(checkout string, opts syncOptions) error {
	top, err := resolveCheckoutRoot(checkout)
	if err != nil {
		return err
	}
	mainRepo, err := resolveMainRepo(top)
	if err != nil {
		return err
	}

	mainBranch, err := worktree.ReadBranch(mainRepo)
	if err != nil {
		return err
	}
	if mainBranch == "" || mainBranch == "HEAD" {
		return fmt.Errorf("workops: main repository is in detached HEAD (not on a named branch)")
	}

	mainTipRef := mainBranch
	if opts.PretendMainAt != "" {
		mainTipRef = opts.PretendMainAt
	}

	linked, err := worktree.ListLinked(mainRepo)
	if err != nil {
		return err
	}

	var details []string
	intoMain, intoWT, skipped := 0, 0, 0
	skipOnce := map[string]struct{}{}

	// Pass 1: harvest main ← each linked named-branch worktree.
	for _, entry := range linked {
		key := syncEntryKey(entry)
		if worktree.IsDead(entry.Path) {
			if _, seen := skipOnce[key]; !seen {
				fmt.Fprintf(os.Stderr, "warning: skip %s: dead worktree\n", entry.Path)
				skipOnce[key] = struct{}{}
				skipped++
			}
			continue
		}
		if entry.Branch == "" {
			if _, seen := skipOnce[key]; !seen {
				fmt.Fprintf(os.Stderr, "warning: skip %s: detached HEAD\n", entry.Path)
				skipOnce[key] = struct{}{}
				skipped++
			}
			continue
		}

		cmp, err := git.CompareBranches(mainRepo, mainTipRef, entry.Branch)
		if err != nil {
			return err
		}
		switch cmp.Relation {
		case git.BranchRelationSame, git.BranchRelationBIsAncestorOfA:
			continue
		case git.BranchRelationDiverged:
			if _, seen := skipOnce[key]; !seen {
				fmt.Fprintf(os.Stderr, "warning: skip %s: diverged from main\n", entry.Branch)
				skipOnce[key] = struct{}{}
				skipped++
			}
			continue
		case git.BranchRelationAIsAncestorOfB:
			// main is ancestor of wt → wt strictly ahead.
		default:
			continue
		}

		if err := worktree.IsClean(mainRepo); err != nil {
			if _, seen := skipOnce[key]; !seen {
				fmt.Fprintf(os.Stderr, "warning: skip %s: dirty main\n", entry.Branch)
				skipOnce[key] = struct{}{}
				skipped++
			}
			continue
		}

		if short, subject, ok, err := findFirstWipInRange(mainRepo, mainTipRef, entry.Branch); err != nil {
			return err
		} else if ok {
			if _, seen := skipOnce[key]; !seen {
				fmt.Fprintf(os.Stderr, "warning: skip %s: wip commit in range (%s %s)\n", entry.Branch, short, subject)
				skipOnce[key] = struct{}{}
				skipped++
			}
			continue
		}

		n := cmp.CommitsAheadB
		details = append(details, syncDetailPass1Line(entry.Branch, n))
		if !opts.DryRun {
			if err := gitRun(mainRepo, "merge", "--ff-only", "--quiet", entry.Branch); err != nil {
				return fmt.Errorf("workops: git merge --ff-only %s: %w", entry.Branch, err)
			}
			mainTipRef = mainBranch
		}
		intoMain++
	}

	// Pass 2: distribute each linked named-branch worktree ← main.
	for _, entry := range linked {
		key := syncEntryKey(entry)
		if _, seen := skipOnce[key]; seen {
			continue
		}
		if worktree.IsDead(entry.Path) {
			fmt.Fprintf(os.Stderr, "warning: skip %s: dead worktree\n", entry.Path)
			skipOnce[key] = struct{}{}
			skipped++
			continue
		}
		if entry.Branch == "" {
			fmt.Fprintf(os.Stderr, "warning: skip %s: detached HEAD\n", entry.Path)
			skipOnce[key] = struct{}{}
			skipped++
			continue
		}

		cmp, err := git.CompareBranches(mainRepo, mainTipRef, entry.Branch)
		if err != nil {
			return err
		}
		switch cmp.Relation {
		case git.BranchRelationSame, git.BranchRelationAIsAncestorOfB:
			continue
		case git.BranchRelationDiverged:
			fmt.Fprintf(os.Stderr, "warning: skip %s: diverged from main\n", entry.Branch)
			skipOnce[key] = struct{}{}
			skipped++
			continue
		case git.BranchRelationBIsAncestorOfA:
			// wt is ancestor of main → main strictly ahead.
		default:
			continue
		}

		if err := worktree.IsClean(entry.Path); err != nil {
			fmt.Fprintf(os.Stderr, "warning: skip %s: dirty worktree\n", entry.Branch)
			skipOnce[key] = struct{}{}
			skipped++
			continue
		}

		n := cmp.CommitsAheadA
		details = append(details, syncDetailPass2Line(entry.Branch, n))
		if !opts.DryRun {
			if err := gitRun(entry.Path, "merge", "--ff-only", "--quiet", mainBranch); err != nil {
				return fmt.Errorf("workops: git merge --ff-only %s: %w", mainBranch, err)
			}
		}
		intoWT++
	}

	if !opts.Quiet {
		writeSyncStdout(details, intoMain, intoWT, skipped, opts.DryRun)
	}
	return nil
}

// Sync runs FF bi-directional sync for a checkout's main + linked worktrees.
// DryRun plans only (no merges). Library callers may prefer Quiet via internal
// options; this exported form prints a summary like wrk --sync.
func Sync(checkout string, dryRun bool) error {
	return syncLinkedWorktrees(checkout, syncOptions{DryRun: dryRun, Quiet: false})
}

func syncEntryKey(e worktree.Entry) string {
	if e.Path != "" {
		return e.Path
	}
	return e.Branch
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

// isWipSubject reports WIP commit subjects for sync pass-1 skip.
func isWipSubject(subject string) bool {
	s := strings.ToLower(strings.TrimSpace(subject))
	if s == "" {
		return false
	}
	return strings.HasPrefix(s, "wip:") ||
		strings.HasPrefix(s, "wip(") ||
		strings.HasPrefix(s, "[wip]")
}

func findFirstWipInRange(repo, mainBranch, wtBranch string) (short, subject string, found bool, err error) {
	out, err := gitOutput(repo, "log", "--reverse", "--format=%H\t%s", mainBranch+".."+wtBranch)
	if err != nil {
		return "", "", false, fmt.Errorf("git log %s..%s: %w", mainBranch, wtBranch, err)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", "", false, nil
	}
	for _, line := range strings.Split(out, "\n") {
		hash, subj, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if !isWipSubject(subj) {
			continue
		}
		shortOut, err := gitOutput(repo, "rev-parse", "--short=7", hash)
		if err != nil {
			if len(hash) >= 7 {
				return hash[:7], subj, true, nil
			}
			return hash, subj, true, nil
		}
		return strings.TrimSpace(shortOut), subj, true, nil
	}
	return "", "", false, nil
}

// DivergedAdoptHint returns a trailing note for a diverged-branch skip when the
// branch contributes no patch of its own — every commit it carries is already
// in main under a different hash. That happens after an upstream rebase moved
// main's commits: the branch's content is identical to main's, but the hashes
// differ, so plain FF sync sees divergence.
//
// The note names the one command that fixes it. Adopting main's history is
// still the user's decision, so nothing here rewrites the branch.
func DivergedAdoptHint(mainRepo, mainTipRef, branch string) string {
	out, err := gitRunOutput(mainRepo, "rev-list", "--right-only", "--cherry-pick", "--no-merges", "--count", mainTipRef+"..."+branch)
	if err != nil {
		return ""
	}
	if strings.TrimSpace(out) != "0" {
		// The branch has patches of its own: adoption would drop them.
		return ""
	}
	return " (patch-identical to main; run `wrk --merge-back` in it to adopt main's history)"
}

// gitRunOutput runs git in dir and returns trimmed stdout.
func gitRunOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
