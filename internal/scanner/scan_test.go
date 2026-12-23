package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/planner"
)

func TestScanTreeAndSkipSymlink(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Letters"))
	mustWrite(t, filepath.Join(root, "Letters", "offer.docx"), "meta-only")
	mustWrite(t, filepath.Join(root, "keep.txt"), "x")
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "secret.txt"), "no")
	link := filepath.Join(root, "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Log("symlink skipped:", err)
	}

	var last Progress
	snap, err := Scan(context.Background(), Options{
		Root: root,
		Progress: func(p Progress) {
			last = p
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if snap.ID == "" || snap.Root != root {
		t.Fatalf("snapshot: %+v", snap)
	}
	byPath := map[string]Node{}
	for _, n := range snap.Nodes {
		byPath[n.Path] = n
	}
	rootName := filepath.Base(root)
	if byPath[rootName].Kind != "folder" {
		t.Fatalf("root node: %+v", byPath[rootName])
	}
	file := byPath[rootName+"/Letters/offer.docx"]
	if file.Kind != "file" || file.Size == 0 || file.Revision == "" {
		t.Fatalf("file node: %+v", file)
	}
	if _, ok := byPath[rootName+"/outside-link/secret.txt"]; ok {
		t.Fatal("followed symlink into another tree")
	}
	if last.Visited < 3 {
		t.Fatalf("progress: %+v", last)
	}

	ps := snap.Planner()
	preview, findings := planner.PreviewPlan(ps, planner.Plan{SnapshotID: ps.ID})
	if len(findings) != 0 || len(preview) != 0 {
		t.Fatalf("planner: %v %v", preview, findings)
	}
}

func TestExcludeAndMaxDepth(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "skipme"))
	mustWrite(t, filepath.Join(root, "skipme", "a.txt"), "a")
	mustMkdir(t, filepath.Join(root, "keep"))
	mustWrite(t, filepath.Join(root, "keep", "b.txt"), "b")
	mustMkdir(t, filepath.Join(root, "keep", "deep"))
	mustWrite(t, filepath.Join(root, "keep", "deep", "c.txt"), "c")

	snap, err := Scan(context.Background(), Options{Root: root, MaxDepth: 1, Exclude: []string{"skipme"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range snap.Nodes {
		if n.Name == "skipme" || n.Name == "c.txt" || n.Name == "deep" {
			t.Fatalf("should have been excluded or beyond depth: %+v", n)
		}
	}
}

func TestCancelScan(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		mustMkdir(t, filepath.Join(root, "d"+string(rune('a'+i%26))+filepath.Base(root)+string(rune('0'+i%10))))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Scan(ctx, Options{Root: root})
	if err == nil {
		t.Fatal("expected cancel")
	}
}

func TestRejectSymlinkRoot(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	mustMkdir(t, target)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	_, err := Scan(context.Background(), Options{Root: link})
	if err == nil {
		t.Fatal("expected symlink root rejection")
	}
}

func TestSnapshotIDStableForSameTree(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.txt"), "a")
	ctx := context.Background()
	a, err := Scan(ctx, Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	b, err := Scan(ctx, Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("new scan must mint a new snapshot id")
	}
	ids := map[string]string{}
	for _, n := range a.Nodes {
		ids[n.Path] = n.ID
	}
	for _, n := range b.Nodes {
		if ids[n.Path] != n.ID {
			t.Fatalf("node id changed for %s: %s -> %s", n.Path, ids[n.Path], n.ID)
		}
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
