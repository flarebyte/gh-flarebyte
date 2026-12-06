// purpose: Collect file changes, content, and commit history.
package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

func (g diffGit) fileHistory(path, head, baseline string, now time.Time, local bool, warnings *[]string) (diffHistory, error) {
	history := diffHistory{HasLocalChanges: local}
	for _, ref := range []string{head, baseline} {
		stamp, err := g.text("log", "--no-show-signature", "--no-notes", "-1", "--format=%cI", ref, "--", path)
		if err != nil {
			return history, err
		}
		if stamp == "" {
			continue
		}
		updated, err := time.Parse(time.RFC3339, stamp)
		if err != nil {
			return history, fmt.Errorf("invalid Git commit timestamp for %q: %w", path, err)
		}
		updated = updated.UTC()
		days := int(now.Sub(updated).Hours() / 24)
		if updated.After(now) {
			days = 0
			*warnings = append(*warnings, fmt.Sprintf("future commit timestamp for %q; file age clamped to zero", path))
		}
		label := "HEAD"
		if ref != head {
			label = "baseline"
		}
		history.LastCommittedUpdate = &updated
		history.DaysSinceLastCommittedUpdate = &days
		history.HistoryRef = &label
		break
	}
	return history, nil
}

func (g diffGit) collectFile(c diffChange, baseline, head string, context int, now time.Time, local bool, warnings *[]string) (diffFile, diffDetail, *[32]byte, error) {
	path, encoding := diffPath(c.path)
	file := diffFile{Path: path, PathEncoding: encoding, Status: c.status, OldMode: diffMode(c.oldMode), NewMode: diffMode(c.newMode)}
	detail := diffDetail{Path: path, PathEncoding: encoding, Metadata: []diffMetadata{}}
	var data []byte
	var hash *[32]byte
	var err error
	if c.newMode != "160000" && c.status != "deleted" {
		var mode string
		data, mode, err = g.readTarget(c.path)
		if err != nil {
			return file, detail, nil, err
		}
		if c.newMode == "" {
			file.NewMode = &mode
		}
		h := sha256.Sum256(data)
		hash = &h
	}
	detail.FileHistory, err = g.fileHistory(c.path, head, baseline, now, local, warnings)
	if err != nil {
		return file, detail, nil, err
	}
	if c.newMode == "160000" || c.oldMode == "160000" {
		return g.collectSubmodule(c, file, detail, data, hash)
	}
	if c.recreated {
		old, e := g.run("cat-file", "blob", baseline+":"+c.path)
		if e != nil {
			return file, detail, nil, e
		}
		return g.collectRecreated(file, detail, c.path, old, data, context, hash)
	}

	if c.untracked {
		attrs, e := g.run("check-attr", "-z", "diff", "--", c.path)
		if e != nil {
			return file, detail, nil, e
		}
		fields := bytes.Split(attrs, []byte{0})
		file.Binary = !utf8.Valid(data) || bytes.ContainsRune(data, 0) || (len(fields) > 2 && string(fields[2]) == "unset")
		file.OldMode = nil
		if !file.Binary {
			file.Additions = diffInt(diffLineCount(data))
			file.Deletions = diffInt(0)
		}
	} else {
		stats, e := g.run(append(diffArgs(), "--numstat", "-z", baseline, "--", c.path)...)
		if e != nil {
			return file, detail, nil, e
		}
		fields := bytes.SplitN(stats, []byte{'\t'}, 3)
		if len(fields) == 3 && string(fields[0]) != "-" {
			a, e1 := strconv.Atoi(string(fields[0]))
			d, e2 := strconv.Atoi(string(fields[1]))
			if e1 != nil || e2 != nil {
				return file, detail, nil, fmt.Errorf("invalid Git line counts for %q", c.path)
			}
			file.Additions = &a
			file.Deletions = &d
		} else {
			file.Binary = len(stats) > 0
		}
		if !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
			file.Binary = true
			file.Additions = nil
			file.Deletions = nil
		}
	}
	if file.Binary {
		detail.Content = diffContent{Kind: "binary"}
	} else if c.status == "created" {
		detail.Content = diffContent{Kind: "full-file", Text: diffString(string(data))}
	} else {
		patch, e := g.run(append(diffArgs(), "--unified="+strconv.Itoa(context), baseline, "--", c.path)...)
		if e != nil {
			return file, detail, nil, e
		}
		if !utf8.Valid(patch) {
			file.Binary = true
			file.Additions = nil
			file.Deletions = nil
			detail.Content = diffContent{Kind: "binary"}
		} else {
			kind := "unified-diff"
			if !bytes.Contains(patch, []byte("@@")) && file.OldMode != nil && file.NewMode != nil && *file.OldMode != *file.NewMode {
				kind = "mode-change"
				file.Additions = diffInt(0)
				file.Deletions = diffInt(0)
			}
			detail.Content = diffContent{Kind: kind, Text: diffString(string(patch)), OldMode: file.OldMode, NewMode: file.NewMode}
		}
	}
	if file.Binary {
		if file.NewMode != nil {
			size := int64(len(data))
			detail.Content.NewBytes = &size
		}
		if file.OldMode != nil {
			size, e := g.text("cat-file", "-s", baseline+":"+c.path)
			if e != nil {
				return file, detail, nil, e
			}
			n, e := strconv.ParseInt(size, 10, 64)
			if e != nil {
				return file, detail, nil, e
			}
			detail.Content.OldBytes = &n
		}
	}

	return file, detail, hash, nil
}
func diffLineCount(data []byte) int {
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

func diffPath(path string) (string, string) {
	if utf8.ValidString(path) {
		return path, ""
	}
	return base64.StdEncoding.EncodeToString([]byte(path)), "base64"
}
func diffMode(mode string) *string {
	if mode == "000000" || mode == "" {
		return nil
	}
	return &mode
}
func diffInt(n int) *int          { return &n }
func diffString(s string) *string { return &s }
