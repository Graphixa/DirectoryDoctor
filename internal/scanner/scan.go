// Package scanner builds immutable, read-only directory snapshots.
// It never opens file contents and never follows symlink or junction targets.
package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/planner"
)

type Options struct {
	Root     string
	MaxDepth int // 0 = unlimited
	Exclude  []string
	Progress func(Progress)
}

type Progress struct {
	Visited int
	Errors  int
	Current string
}

type Node struct {
	ID       string   `json:"id"`
	ParentID string   `json:"parentId,omitempty"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Path     string   `json:"path"`
	Size     int64    `json:"size,omitempty"`
	ModTime  string   `json:"modTime,omitempty"`
	Revision string   `json:"revision,omitempty"`
	Attrs    []string `json:"attrs,omitempty"`
	Error    string   `json:"error,omitempty"`
}

type ScanError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Snapshot struct {
	SchemaVersion string      `json:"schemaVersion"`
	ID            string      `json:"id"`
	Root          string      `json:"root"`
	Created       string      `json:"created"`
	Provider      string      `json:"provider"`
	Nodes         []Node      `json:"nodes"`
	Errors        []ScanError `json:"errors,omitempty"`
}

func (s Snapshot) Planner() planner.Snapshot {
	nodes := make([]planner.Node, 0, len(s.Nodes))
	for _, n := range s.Nodes {
		if n.Kind != string(planner.Folder) && n.Kind != string(planner.File) {
			continue
		}
		if n.Error != "" && n.Name == "" {
			continue
		}
		nodes = append(nodes, planner.Node{
			ID:       n.ID,
			ParentID: n.ParentID,
			Name:     n.Name,
			Kind:     planner.NodeKind(n.Kind),
			Provider: "local",
			Revision: n.Revision,
		})
	}
	return planner.Snapshot{ID: s.ID, Nodes: nodes}
}

func Scan(ctx context.Context, opt Options) (Snapshot, error) {
	root, err := validateRoot(opt.Root)
	if err != nil {
		return Snapshot{}, err
	}
	created := time.Now().UTC().Truncate(time.Second)
	rootName := filepath.Base(root)
	if rootName == "" || rootName == "." || rootName == string(filepath.Separator) {
		rootName = strings.TrimRight(filepath.VolumeName(root)+string(filepath.Separator), `\/`)
		if rootName == "" {
			rootName = root
		}
	}

	info, err := os.Lstat(root)
	if err != nil {
		return Snapshot{}, err
	}

	type pending struct {
		abs, rel, parentID string
		depth              int
		info               os.FileInfo
	}
	rootNode := makeNode(root, rootName, "", info)
	nodes := []Node{rootNode}
	errs := []ScanError{}
	visitedIDs := map[string]bool{rootNode.ID: true}
	queue := []pending{{abs: root, rel: rootName, parentID: rootNode.ID, depth: 0, info: info}}
	seen := 1

	report := func(current string) {
		if opt.Progress == nil {
			return
		}
		opt.Progress(Progress{Visited: seen, Errors: len(errs), Current: current})
	}
	report(root)

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		item := queue[0]
		queue = queue[1:]
		if !item.info.IsDir() {
			continue
		}
		if isLink(item.info) && item.depth > 0 {
			continue
		}
		if opt.MaxDepth > 0 && item.depth >= opt.MaxDepth {
			continue
		}

		entries, readErr := os.ReadDir(item.abs)
		if readErr != nil {
			errs = append(errs, ScanError{Path: item.rel, Message: readErr.Error()})
			if i := indexOf(nodes, item.parentID); i >= 0 {
				nodes[i].Error = readErr.Error()
			}
			report(item.rel)
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return Snapshot{}, err
			}
			name := entry.Name()
			if !validName(name) {
				errs = append(errs, ScanError{Path: filepath.ToSlash(filepath.Join(item.rel, name)), Message: "skipped invalid name"})
				continue
			}
			rel := item.rel + "/" + name
			if excluded(rel, name, opt.Exclude) {
				continue
			}
			abs := filepath.Join(item.abs, name)
			fi, statErr := entry.Info()
			if statErr != nil {
				fi, statErr = os.Lstat(abs)
			}
			if statErr != nil {
				errs = append(errs, ScanError{Path: rel, Message: statErr.Error()})
				seen++
				continue
			}
			n := makeNode(abs, name, item.parentID, fi)
			n.Path = rel
			if dup := visitedIDs[n.ID]; dup {
				n.Attrs = append(n.Attrs, "duplicate-id")
				n.ID = pathID(rel)
			}
			visitedIDs[n.ID] = true
			if isLink(fi) {
				n.Attrs = appendUnique(n.Attrs, "reparse")
			}
			nodes = append(nodes, n)
			seen++
			report(rel)
			if fi.IsDir() && !isLink(fi) {
				queue = append(queue, pending{abs: abs, rel: rel, parentID: n.ID, depth: item.depth + 1, info: fi})
			}
		}
	}

	snap := Snapshot{
		SchemaVersion: "0.1",
		Root:          root,
		Created:       created.Format(time.RFC3339),
		Provider:      "local",
		Nodes:         nodes,
		Errors:        errs,
	}
	snap.ID = snapshotID(snap)
	return snap, nil
}

func validateRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("directory is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if isLink(info) {
		return "", errors.New("refusing to scan a symbolic link or junction as the workspace root")
	}
	if !info.IsDir() {
		return "", errors.New("path is not a directory")
	}
	return abs, nil
}

func makeNode(abs, name, parentID string, info os.FileInfo) Node {
	kind := "file"
	if info.IsDir() {
		kind = "folder"
	}
	rel := name
	id := platformFileID(abs)
	if id == "" {
		id = pathID(rel + "\x00" + parentID)
	}
	n := Node{
		ID:       id,
		ParentID: parentID,
		Name:     name,
		Kind:     kind,
		Path:     rel,
		Revision: RevisionOf(info),
		ModTime:  info.ModTime().UTC().Format(time.RFC3339),
		Attrs:    platformAttrs(abs, info),
	}
	if !info.IsDir() {
		n.Size = info.Size()
	}
	return n
}

// FileID is the live platform identity for path. Empty when the platform has none.
func FileID(path string) string { return platformFileID(path) }

// RevisionOf matches the snapshot revision token (mtime nanos + size).
func RevisionOf(info os.FileInfo) string {
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

func pathID(s string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.ToSlash(s))))
	return "p:" + hex.EncodeToString(sum[:16])
}

func snapshotID(s Snapshot) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n", s.Root, s.Created)
	for _, n := range s.Nodes {
		fmt.Fprintf(h, "%s\t%s\t%s\t%s\t%s\n", n.ID, n.ParentID, n.Path, n.Kind, n.Revision)
	}
	return "snap-" + hex.EncodeToString(h.Sum(nil)[:16])
}

func isLink(info os.FileInfo) bool {
	m := info.Mode()
	return m&os.ModeSymlink != 0 || m&os.ModeIrregular != 0 || platformIsReparse(info)
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

func excluded(rel, name string, patterns []string) bool {
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.EqualFold(name, p) {
			return true
		}
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
		if ok, _ := filepath.Match(p, rel); ok {
			return true
		}
		if ok, _ := filepath.Match(p, filepath.Base(rel)); ok {
			return true
		}
	}
	return false
}

func appendUnique(xs []string, v string) []string {
	for _, x := range xs {
		if x == v {
			return xs
		}
	}
	return append(xs, v)
}

func indexOf(nodes []Node, id string) int {
	for i := range nodes {
		if nodes[i].ID == id {
			return i
		}
	}
	return -1
}
