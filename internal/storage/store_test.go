package storage

import (
	"path/filepath"
	"testing"

	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
)

func TestSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "directorydoctor.db")

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var ver int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&ver); err != nil || ver != 1 {
		t.Fatalf("migrate: ver=%d err=%v", ver, err)
	}
	for _, table := range []string{
		"workspaces", "snapshots", "nodes", "plans", "operations", "operation_revisions",
		"decisions", "notes", "conflict_resolutions", "execution_history", "recovery", "preferences",
	} {
		var name string
		if err := s.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name); err != nil {
			t.Fatalf("missing table %s: %v", table, err)
		}
	}

	root := filepath.Join(dir, "workspace")
	snap := scanner.Snapshot{
		SchemaVersion: "0.1",
		ID:            "snap-1",
		Root:          root,
		Created:       "2026-01-01T00:00:00Z",
		Provider:      "local",
		Nodes: []scanner.Node{
			{ID: "n1", Name: "workspace", Kind: "folder", Path: "workspace"},
			{ID: "n2", ParentID: "n1", Name: "a.txt", Kind: "file", Path: "workspace/a.txt", Size: 3, Revision: "1"},
		},
		Errors: []scanner.ScanError{{Path: "workspace/skip", Message: "access denied"}},
	}
	if err := s.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReview(snap.ID, Review{
		PlanID:   "plan-1",
		Imported: true,
		Items: []ReviewItem{{
			ID: "op1", Index: 0, From: "workspace/a.txt", To: "workspace/b.txt",
			Type: "Rename", Status: "Approved", Note: "clearer name", Why: "imported",
			Choices: map[string]string{"0": "both"},
		}},
	}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s2.Close() })
	sess, err := s2.LoadSession()
	if err != nil {
		t.Fatal(err)
	}
	if sess.Snapshot == nil || sess.Snapshot.ID != "snap-1" || sess.Snapshot.Root != root {
		t.Fatalf("snapshot: %+v", sess.Snapshot)
	}
	if len(sess.Snapshot.Nodes) != 2 || sess.Snapshot.Nodes[1].Name != "a.txt" {
		t.Fatalf("nodes: %+v", sess.Snapshot.Nodes)
	}
	if len(sess.Snapshot.Errors) != 1 {
		t.Fatalf("errors: %+v", sess.Snapshot.Errors)
	}
	if sess.Review == nil || len(sess.Review.Items) != 1 {
		t.Fatalf("review: %+v", sess.Review)
	}
	item := sess.Review.Items[0]
	if item.Status != "Pending" || item.Decision != "pending" {
		t.Fatalf("imported decision must be pending: %+v", item)
	}
	if item.Note != "clearer name" || item.ID != "op1" {
		t.Fatalf("note/id: %+v", item)
	}

	snap2 := snap
	snap2.ID = "snap-2"
	snap2.Nodes = []scanner.Node{{ID: "n1", Name: "workspace", Kind: "folder", Path: "workspace"}}
	if err := s2.SaveSnapshot(snap2); err != nil {
		t.Fatal(err)
	}
	first, err := s2.LoadSnapshot("snap-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Nodes) != 2 {
		t.Fatalf("finished snapshot nodes mutated: %+v", first.Nodes)
	}
}

func TestSaveMultiRootAfterSingleRoot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "directorydoctor.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "A")
	b := filepath.Join(dir, "B")
	single := scanner.Snapshot{
		SchemaVersion: "0.1", ID: "snap-a", Root: a, Created: "2026-01-01T00:00:00Z", Provider: "local",
		Nodes: []scanner.Node{{ID: "na", Name: "A", Kind: "folder", Path: "A"}},
	}
	if err := s.SaveSnapshot(single); err != nil {
		t.Fatal(err)
	}
	multi := scanner.Snapshot{
		SchemaVersion: "0.1", ID: "snap-ab", Root: a, Created: "2026-01-01T00:00:01Z", Provider: "local",
		Roots: []scanner.RootRef{{Path: a, Name: "A"}, {Path: b, Name: "B"}},
		Nodes: []scanner.Node{
			{ID: "na", Name: "A", Kind: "folder", Path: "A", Attrs: []string{"scanRoot=" + a}},
			{ID: "nb", Name: "B", Kind: "folder", Path: "B", Attrs: []string{"scanRoot=" + b}},
		},
	}
	if err := s.SaveSnapshot(multi); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s2.Close() })
	sess, err := s2.LoadSession()
	if err != nil {
		t.Fatal(err)
	}
	if sess.Snapshot == nil || sess.Snapshot.ID != "snap-ab" || len(sess.Snapshot.Roots) != 2 {
		t.Fatalf("resume: %+v", sess.Snapshot)
	}
}
