// purpose: Enumerate tracked and untracked changes with read-only Git plumbing.
package cli

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type diffChange struct {
	path, status, oldMode, newMode, oldID, newID string
	untracked                                    bool
	recreated                                    bool
}

func parseDiffRaw(data []byte) ([]diffChange, error) {
	parts := bytes.Split(data, []byte{0})
	changes := []diffChange{}
	for i := 0; i < len(parts)-1; i += 2 {
		if i+1 >= len(parts)-1 {
			return nil, fmt.Errorf("invalid Git raw diff")
		}
		fields := strings.Fields(string(parts[i]))
		if len(fields) != 5 || !strings.HasPrefix(fields[0], ":") {
			return nil, fmt.Errorf("invalid Git raw diff record")
		}
		status := "updated"
		if fields[4] == "A" {
			status = "created"
		}
		if fields[4] == "D" {
			status = "deleted"
		}
		changes = append(changes, diffChange{path: string(parts[i+1]), status: status, oldMode: fields[0][1:], newMode: fields[1], oldID: fields[2], newID: fields[3]})
	}
	return changes, nil
}
func (g diffGit) checkUnmerged() error {
	conflicts, err := g.run("ls-files", "--unmerged", "-z")
	if err != nil {
		return err
	}
	if len(conflicts) > 0 {
		paths := map[string]bool{}
		for _, entry := range bytes.Split(conflicts, []byte{0}) {
			if _, p, ok := bytes.Cut(entry, []byte{'\t'}); ok {
				paths[strconv.Quote(string(p))] = true
			}
		}
		names := []string{}
		for p := range paths {
			names = append(names, p)
		}
		sort.Strings(names)
		return fmt.Errorf("resolve unmerged paths before comparing: %s", strings.Join(names, ", "))
	}
	return nil
}

func (g diffGit) workingTreeChanges(baseline, head string) ([]diffChange, map[string]bool, error) {
	args := append(diffArgs(), "--raw", "-z", "--no-abbrev", baseline, "--")
	raw, err := g.run(args...)
	if err != nil {
		return nil, nil, err
	}
	changes, err := parseDiffRaw(raw)
	if err != nil {
		return nil, nil, err
	}
	untracked, err := g.run("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, err
	}
	for _, p := range bytes.Split(untracked, []byte{0}) {
		if len(p) > 0 {
			changes = append(changes, diffChange{path: string(p), status: "created", untracked: true})
		}
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].path < changes[j].path })
	// A path deleted from the index and recreated untracked is one net change.
	unique := changes[:0]
	for _, c := range changes {
		if len(unique) > 0 && unique[len(unique)-1].path == c.path {
			old := unique[len(unique)-1]
			old.untracked = false
			old.recreated = true
			old.status = "updated"
			old.newMode = ""
			unique[len(unique)-1] = old
		} else {
			unique = append(unique, c)
		}
	}
	local, err := g.run(append(diffArgs(), "--name-only", "-z", head, "--")...)
	if err != nil {
		return nil, nil, err
	}
	localPaths := map[string]bool{}
	for _, p := range bytes.Split(append(append(local, 0), untracked...), []byte{0}) {
		if len(p) > 0 {
			localPaths[string(p)] = true
		}
	}
	return unique, localPaths, nil
}
