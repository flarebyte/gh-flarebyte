// purpose: Collect and summarize baseline-to-working-tree changes.
package cli

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func collectDiff(ctx context.Context, opts diffOptions, now time.Time) (diffReport, error) {
	report := diffReport{SchemaVersion: 1, Files: []diffFile{}}
	g := diffGit{ctx: ctx, root: "."}
	rootBytes, err := g.run("rev-parse", "--show-toplevel")
	root := strings.TrimSuffix(string(rootBytes), "\n")
	if err != nil {
		return report, fmt.Errorf("run inside a Git working tree: %w", err)
	}
	g.root = root
	if err := g.disableFilters(); err != nil {
		return report, err
	}
	if err := g.disableSubmoduleFilters(); err != nil {
		return report, err
	}
	head, err := g.text("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return report, fmt.Errorf("a committed HEAD is required: %w", err)
	}
	baseline, ref := head, "HEAD"
	if opts.Against == "main" {
		if _, err = g.text("rev-parse", "--verify", "refs/heads/main^{commit}"); err != nil {
			return report, fmt.Errorf("local main is required: %w", err)
		}
		bases, baseErr := g.text("merge-base", "--all", "HEAD", "refs/heads/main")
		if baseErr != nil || len(strings.Fields(bases)) != 1 {
			return report, fmt.Errorf("expected one merge base with local main; check history (deepen a shallow clone if necessary)")
		}
		baseline, ref = bases, "refs/heads/main"
	}
	if err := g.checkUnmerged(); err != nil {
		return report, err
	}
	before, err := g.state()
	if err != nil {
		return report, err
	}
	changes, localPaths, err := g.workingTreeChanges(baseline, head)
	if err != nil {
		return report, err
	}
	comparison := &diffComparison{Mode: opts.Against, RequestedBase: opts.Against, ResolvedRef: ref, BaselineCommit: baseline, HeadCommit: head, Target: "working-tree", AgeAsOf: now}
	if branch, e := g.text("symbolic-ref", "--quiet", "--short", "HEAD"); e == nil {
		comparison.Branch = &branch
	}
	report.Comparison = comparison
	report.Summary = &diffSummary{}
	fingerprints := map[string][32]byte{}
	for _, change := range changes {
		file, detail, hash, e := g.collectFile(change, baseline, head, opts.Context, now, localPaths[change.path], &report.Warnings)
		if e != nil {
			return report, e
		}
		// Index deletions with an identical recreated file have no effective change.
		if file.Status == "updated" && detail.Content.Kind == "unified-diff" && detail.Content.Text != nil && *detail.Content.Text == "" {
			continue
		}
		report.Files = append(report.Files, file)
		report.Details = append(report.Details, detail)
		if hash != nil {
			fingerprints[change.path] = *hash
		}
		report.Summary.addFile(file)
	}
	report.HasChanges = len(report.Files) > 0
	report.Summary.FilesChanged = len(report.Files)
	if report.HasChanges {
		if err = g.enrichMetadata(&report); err != nil {
			return report, err
		}
	}
	if err := g.verifySnapshot(before, head, fingerprints); err != nil {
		return report, err
	}
	if !report.HasChanges {
		report.Comparison = nil
		report.Summary = nil
		report.Details = nil
		report.Warnings = nil
	}
	return report, nil
}

func (summary *diffSummary) addFile(file diffFile) {
	switch file.Status {
	case "created":
		summary.Created++
	case "deleted":
		summary.Deleted++
	default:
		summary.Updated++
	}
	if file.Additions == nil || file.Deletions == nil {
		summary.FilesWithUnknownLineCounts++
	} else {
		summary.Insertions += *file.Additions
		summary.Deletions += *file.Deletions
	}
}
