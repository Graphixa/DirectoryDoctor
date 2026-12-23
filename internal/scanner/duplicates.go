package scanner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// DuplicateCheck is a local, point-in-time comparison. Digests and contents
// are never attached to snapshots, imported plans or provider requests.
type DuplicateCheck struct {
	Pairs   []DuplicatePair `json:"pairs"`
	Checked int             `json:"checked"`
	Skipped int             `json:"skipped"`
}
type DuplicatePair struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Older string `json:"older,omitempty"`
}

func unavailable(attrs []string) bool {
	for _, attr := range attrs {
		switch attr {
		case "cloud", "reparse", "duplicate-id":
			return true
		}
	}
	return false
}

var errChanged = errors.New("unavailable or changed since scan")

func openCandidate(root *os.Root, n Node) (*os.File, error) {
	_, rel, ok := strings.Cut(n.Path, "/")
	if !ok || !filepath.IsLocal(rel) || filepath.ToSlash(filepath.Clean(rel)) != rel {
		return nil, errChanged
	}
	name := filepath.FromSlash(rel)
	for path := name; path != "."; path = filepath.Dir(path) {
		info, err := root.Lstat(path)
		if err != nil || isLink(info) || unavailable(platformAttrs(path, info)) {
			return nil, errChanged
		}
		if path == name && (!info.Mode().IsRegular() || RevisionOf(info) != n.Revision) {
			return nil, errChanged
		}
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	if !unchanged(f, n) {
		f.Close()
		return nil, errChanged
	}
	return f, nil
}
func unchanged(f *os.File, n Node) bool {
	info, err := f.Stat()
	return err == nil && info.Mode().IsRegular() && RevisionOf(info) == n.Revision && info.Size() == n.Size
}
func fingerprint(ctx context.Context, root *os.Root, n Node, buf []byte) ([32]byte, error) {
	var digest [32]byte
	f, err := openCandidate(root, n)
	if err != nil {
		return digest, err
	}
	defer f.Close()
	h := sha256.New()
	for left := n.Size; left > 0; {
		if ctx.Err() != nil {
			return digest, ctx.Err()
		}
		part := buf[:min(int64(len(buf)), left)]
		if _, err := io.ReadFull(f, part); err != nil {
			return digest, err
		}
		h.Write(part)
		left -= int64(len(part))
	}
	if !unchanged(f, n) {
		return digest, errChanged
	}
	h.Sum(digest[:0])
	return digest, nil
}

func identical(ctx context.Context, root, other *os.Root, a, b Node, x, y []byte) bool {
	f, err := openCandidate(root, a)
	if err != nil {
		return false
	}
	defer f.Close()
	g, err := openCandidate(other, b)
	if err != nil {
		return false
	}
	defer g.Close()
	fi, e := f.Stat()
	gi, h := g.Stat()
	if e != nil || h != nil || os.SameFile(fi, gi) || a.Size != b.Size {
		return false
	}
	for left := a.Size; left > 0; {
		if ctx.Err() != nil {
			return false
		}
		size := min(int64(len(x)), left)
		if _, err := io.ReadFull(f, x[:size]); err != nil {
			return false
		}
		if _, err := io.ReadFull(g, y[:size]); err != nil || !bytes.Equal(x[:size], y[:size]) {
			return false
		}
		left -= size
	}
	return unchanged(f, a) && unchanged(g, b)
}

func CheckDuplicates(ctx context.Context, s *Snapshot, scope []string) (DuplicateCheck, error) {
	report := DuplicateCheck{Pairs: []DuplicatePair{}}
	refs := s.Roots
	if len(refs) == 0 {
		refs = []RootRef{{Path: s.Root}}
	}
	roots := map[string]*os.Root{}
	for _, ref := range refs {
		if _, err := validateRoot(ref.Path); err != nil {
			return report, err
		}
		root, err := os.OpenRoot(ref.Path)
		if err != nil {
			return report, err
		}
		defer root.Close()
		roots[ref.Name] = root
	}
	rootFor := func(n Node) *os.Root {
		if len(s.Roots) == 0 {
			return roots[""]
		}
		name, _, _ := strings.Cut(n.Path, "/")
		return roots[name]
	}
	counts := map[string]int{}
	for _, n := range s.Nodes {
		counts[n.ID]++
	}
	selected := map[string]bool{}
	for _, id := range scope {
		selected[id] = true
	}
	sizes := map[int64]int{}
	var candidates []Node
	for _, n := range s.Nodes {
		if n.Kind != "file" || !selected[n.ID] {
			continue
		}
		if counts[n.ID] != 1 || rootFor(n) == nil || n.Error != "" || unavailable(n.Attrs) || n.Size <= 0 {
			report.Skipped++
			continue
		}
		sizes[n.Size]++
		candidates = append(candidates, n)
	}
	// Compare each matching copy with the most recently modified one.
	slices.SortStableFunc(candidates, func(a, b Node) int { return strings.Compare(b.ModTime, a.ModTime) })
	seen := map[[32]byte]Node{}
	x, y := make([]byte, 65536), make([]byte, 65536)
	for _, n := range candidates {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		if sizes[n.Size] < 2 {
			continue
		}
		sum, err := fingerprint(ctx, rootFor(n), n, x)
		if err != nil {
			report.Skipped++
			continue
		}
		report.Checked++
		first, ok := seen[sum]
		if !ok {
			seen[sum] = n
			continue
		}
		if !identical(ctx, rootFor(first), rootFor(n), first, n, x, y) {
			report.Skipped++
			continue
		}
		pair := DuplicatePair{A: first.ID, B: n.ID}
		if n.ModTime != "" && first.ModTime > n.ModTime {
			pair.Older = n.ID
		}
		report.Pairs = append(report.Pairs, pair)
	}
	return report, ctx.Err()
}
