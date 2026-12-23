package executor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Graphixa/DirectoryDoctor/internal/planner"
	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
)

func TestPreflightStaleAndMissing(t *testing.T) {
	snap, root, file := scanFile(t)
	plan := planner.Plan{ID: "p1", SnapshotID: snap.ID, Operations: []planner.Operation{
		renameOp("op1", file, "b.txt", planner.Approved),
	}}
	in := Input{Root: root, Snapshot: snap, Plan: plan}
	if sum := Preflight(context.Background(), in); !sum.OK {
		t.Fatalf("fresh preflight: %+v", sum)
	}

	if err := os.WriteFile(filepath.Join(root, file.Name), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	stale := Preflight(context.Background(), in)
	if stale.OK || !hasCode(stale, "stale_source") {
		t.Fatalf("stale: %+v", stale)
	}
	if stepStatus(stale, "op1") == "ok" {
		t.Fatalf("stale step still ok: %+v", stale.Steps)
	}

	if err := os.Remove(filepath.Join(root, file.Name)); err != nil {
		t.Fatal(err)
	}
	missing := Preflight(context.Background(), in)
	if missing.OK || !hasCode(missing, "missing_source") {
		t.Fatalf("missing: %+v", missing)
	}
}

func TestDryRunCreateBeforeMove(t *testing.T) {
	snap, root, file := scanFile(t)
	rootN := rootNode(snap)
	before := treeStamp(t, root)
	plan := planner.Plan{ID: "p1", SnapshotID: snap.ID, Operations: []planner.Operation{
		{ID: "move", Action: planner.Move, TargetIDs: []string{file.ID}, DestinationParentID: "people", Decision: planner.Approved, Revision: 1},
		{ID: "mkdir", Action: planner.Create, TargetIDs: []string{"people"}, DestinationParentID: rootN.ID, NewName: "People", Decision: planner.Approved, Revision: 1},
	}}
	sum := DryRun(context.Background(), Input{Root: root, Snapshot: snap, Plan: plan}, nil)
	if !sum.OK || !sum.DryRun || sum.ExecutionEnabled {
		t.Fatalf("dry-run: %+v", sum)
	}
	if len(sum.Steps) != 2 || sum.Steps[0].OperationID != "mkdir" || sum.Steps[1].OperationID != "move" {
		t.Fatalf("order: %+v", sum.Steps)
	}
	if sum.Steps[0].Action != "create" || sum.Steps[1].Action != "move" {
		t.Fatalf("actions: %+v", sum.Steps)
	}
	if sum.Steps[1].Resulting != rootN.Path+"/People/"+file.Name {
		t.Fatalf("move dest: %+v", sum.Steps[1])
	}
	assertUnchanged(t, root, before)
}

func TestUnapprovedExcluded(t *testing.T) {
	snap, root, file := scanFile(t)
	inbox := folderNamed(snap, "Inbox")
	plan := planner.Plan{ID: "p1", SnapshotID: snap.ID, Operations: []planner.Operation{
		renameOp("ok", file, "b.txt", planner.Approved),
		{ID: "no", Action: planner.Move, TargetIDs: []string{file.ID}, DestinationParentID: inbox.ID, Decision: planner.Pending, Revision: 1},
	}}
	sum := DryRun(context.Background(), Input{Root: root, Snapshot: snap, Plan: plan}, nil)
	if !sum.OK || sum.Runnable != 1 || len(sum.Steps) != 1 || sum.Steps[0].OperationID != "ok" {
		t.Fatalf("runnable: %+v", sum)
	}
}

func TestPartialFailureDoesNotMarkLaterOK(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.txt"), "a")
	mustWrite(t, filepath.Join(root, "c.txt"), "c")
	mustMkdir(t, filepath.Join(root, "Inbox"))
	snap := mustScan(t, root)
	a, c := nodeNamed(snap, "a.txt"), nodeNamed(snap, "c.txt")
	plan := planner.Plan{ID: "p1", SnapshotID: snap.ID, Operations: []planner.Operation{
		renameOp("first", a, "b.txt", planner.Approved),
		renameOp("second", c, "d.txt", planner.Approved),
	}}
	if err := os.Remove(filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	sum := DryRun(context.Background(), Input{Root: root, Snapshot: snap, Plan: plan}, nil)
	if sum.OK || stepStatus(sum, "first") == "ok" || stepStatus(sum, "second") == "ok" {
		t.Fatalf("later step must not be ok: %+v", sum.Steps)
	}
	if stepStatus(sum, "second") != "blocked" {
		t.Fatalf("expected blocked follow-on: %+v", sum.Steps)
	}
}

func TestDryRunMoveBetweenRoots(t *testing.T) {
	base := t.TempDir()
	downloads := filepath.Join(base, "Downloads")
	photos := filepath.Join(base, "Photos")
	mustMkdir(t, downloads)
	mustMkdir(t, photos)
	mustWrite(t, filepath.Join(downloads, "shot.jpg"), "img")
	snap, err := scanner.Scan(context.Background(), scanner.Options{Roots: []string{downloads, photos}})
	if err != nil {
		t.Fatal(err)
	}
	file, dest := nodeNamed(snap, "shot.jpg"), folderNamed(snap, "Photos")
	beforeA, beforeB := treeStamp(t, downloads), treeStamp(t, photos)
	plan := planner.Plan{ID: "p1", SnapshotID: snap.ID, Operations: []planner.Operation{
		{ID: "move", Action: planner.Move, TargetIDs: []string{file.ID}, DestinationParentID: dest.ID, Decision: planner.Approved, Revision: 1},
	}}
	sum := DryRun(context.Background(), Input{Root: snap.Root, Snapshot: snap, Plan: plan}, nil)
	if !sum.OK || len(sum.Steps) != 1 || sum.Steps[0].Original != "Downloads/shot.jpg" || sum.Steps[0].Resulting != "Photos/shot.jpg" {
		t.Fatalf("cross-root dry-run: %+v", sum)
	}
	assertUnchanged(t, downloads, beforeA)
	assertUnchanged(t, photos, beforeB)
}

func TestInterruptedDryRun(t *testing.T) {
	snap, root, file := scanFile(t)
	before := treeStamp(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sum := DryRun(ctx, Input{Root: root, Snapshot: snap, Plan: planner.Plan{
		ID: "p1", SnapshotID: snap.ID,
		Operations: []planner.Operation{renameOp("op1", file, "b.txt", planner.Approved)},
	}}, nil)
	if sum.OK || stepStatus(sum, "op1") == "ok" {
		t.Fatalf("cancelled: %+v", sum)
	}
	assertUnchanged(t, root, before)
}

func TestCrossVolumeWarning(t *testing.T) {
	if filepath.VolumeName(`C:\`) == "" {
		if crossVolume("/src/a.txt", "/dest") {
			t.Fatal("unix paths have no volume names")
		}
		return
	}
	if !crossVolume(`C:\src\a.txt`, `D:\dest`) {
		t.Fatal("expected cross-volume")
	}
	if crossVolume(`C:\src\a.txt`, `C:\dest`) {
		t.Fatal("same volume")
	}
}

func TestEnabledStaysFalse(t *testing.T) {
	if Enabled {
		t.Fatal("execution must stay disabled")
	}
}

func scanFile(t *testing.T) (scanner.Snapshot, string, scanner.Node) {
	t.Helper()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Inbox"))
	mustWrite(t, filepath.Join(root, "a.txt"), "x")
	snap := mustScan(t, root)
	return snap, root, nodeNamed(snap, "a.txt")
}

func mustScan(t *testing.T, root string) scanner.Snapshot {
	t.Helper()
	snap, err := scanner.Scan(context.Background(), scanner.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func renameOp(id string, n scanner.Node, name string, d planner.Decision) planner.Operation {
	return planner.Operation{ID: id, Action: planner.Rename, TargetIDs: []string{n.ID}, NewName: name, Decision: d, Revision: 1}
}

func rootNode(snap scanner.Snapshot) scanner.Node {
	for _, n := range snap.Nodes {
		if n.ParentID == "" {
			return n
		}
	}
	return scanner.Node{}
}

func nodeNamed(snap scanner.Snapshot, name string) scanner.Node {
	for _, n := range snap.Nodes {
		if n.Name == name {
			return n
		}
	}
	return scanner.Node{}
}

func folderNamed(snap scanner.Snapshot, name string) scanner.Node {
	for _, n := range snap.Nodes {
		if n.Name == name && n.Kind == "folder" {
			return n
		}
	}
	return scanner.Node{}
}

func hasCode(sum Summary, code string) bool {
	for _, c := range sum.Checks {
		if c.Code == code {
			return true
		}
	}
	return false
}

func stepStatus(sum Summary, id string) string {
	for _, st := range sum.Steps {
		if st.OperationID == id {
			return st.Status
		}
	}
	return ""
}

type stamp struct {
	mod  int64
	size int64
	data string
}

func treeStamp(t *testing.T, dir string) map[string]stamp {
	t.Helper()
	out := map[string]stamp{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = stamp{mod: info.ModTime().UnixNano(), size: info.Size(), data: string(b)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertUnchanged(t *testing.T, dir string, before map[string]stamp) {
	t.Helper()
	after := treeStamp(t, dir)
	if len(after) != len(before) {
		t.Fatalf("tree changed: before=%d after=%d", len(before), len(after))
	}
	for path, a := range before {
		b, ok := after[path]
		if !ok || a != b {
			t.Fatalf("mutated %s: before=%+v after=%+v", path, a, after[path])
		}
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
