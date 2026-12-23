package planner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestImportInvalidSnapshotID(t *testing.T) {
	_, _, findings := Import(sample(), planJSON(t, "nope", []Operation{{
		ID: "op1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Correspondence", Decision: Pending, Revision: 1,
	}}))
	if !hasCode(findings, "snapshot_mismatch") {
		t.Fatalf("snapshot id: %+v", findings)
	}
	if ImportErrors(findings)[0].Hint == "" {
		t.Fatal("expected corrective hint")
	}
}

func TestImportMissingTarget(t *testing.T) {
	s := sample()
	_, _, findings := Import(s, planJSON(t, s.ID, []Operation{{
		ID: "op1", Action: Rename, TargetIDs: []string{"missing"}, NewName: "Correspondence", Decision: Pending, Revision: 1,
	}}))
	if !hasCode(findings, "missing_target") {
		t.Fatalf("missing target: %+v", findings)
	}
}

func TestImportCycle(t *testing.T) {
	s := sample()
	_, _, findings := Import(s, planJSON(t, s.ID, []Operation{
		{ID: "m1", Action: Move, TargetIDs: []string{"hr"}, DestinationParentID: "destination", Decision: Pending, Revision: 1},
		{ID: "m2", Action: Move, TargetIDs: []string{"destination"}, DestinationParentID: "hr", Decision: Pending, Revision: 1},
	}))
	if !hasCode(findings, "cycle") {
		t.Fatalf("cycle: %+v", findings)
	}
}

func TestImportDuplicateOp(t *testing.T) {
	s := sample()
	_, _, findings := Import(s, planJSON(t, s.ID, []Operation{
		{ID: "op1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "A", Decision: Pending, Revision: 1},
		{ID: "op1", Action: Rename, TargetIDs: []string{"destination"}, NewName: "B", Decision: Pending, Revision: 1},
	}))
	if !hasCode(findings, "duplicate_operation") {
		t.Fatalf("duplicate: %+v", findings)
	}
}

func TestImportApprovedBecomesPending(t *testing.T) {
	s := sample()
	p, previews, findings := Import(s, planJSON(t, s.ID, []Operation{{
		ID: "op1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Correspondence", Decision: Approved, Revision: 1,
	}}))
	if len(ImportErrors(findings)) != 0 {
		t.Fatalf("unexpected: %+v", findings)
	}
	if len(p.Operations) != 1 || p.Operations[0].Decision != Pending {
		t.Fatalf("imported approval must be pending: %+v", p.Operations)
	}
	if len(previews) != 1 || previews[0].Decision != Pending {
		t.Fatalf("preview kept imported approval: %+v", previews)
	}
}

func TestImportStaleSnapshot(t *testing.T) {
	s := sample()
	_, _, findings := Import(s, planJSON(t, s.ID, []Operation{{
		ID: "op1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Correspondence",
		ExpectedRevisions: map[string]string{"letters": "old"}, Decision: Pending, Revision: 1,
	}}))
	if !hasCode(findings, "stale_source") {
		t.Fatalf("stale: %+v", findings)
	}
}

func TestImportRejectsUnknownFieldsAndWrongSchema(t *testing.T) {
	s := sample()
	_, _, findings := Import(s, []byte(`{"schemaVersion":"0.1","id":"p","snapshotId":"scan-1","operations":[],"extra":true}`))
	if !hasCode(findings, "invalid_json") {
		t.Fatalf("unknown field: %+v", findings)
	}
	_, _, findings = Import(s, []byte(`{"schemaVersion":"9","id":"p","snapshotId":"scan-1","operations":[{"id":"op1","revision":1,"action":"rename","targetIds":["letters"],"newName":"X","decision":"pending"}]}`))
	if !hasCode(findings, "schema_version") {
		t.Fatalf("schema: %+v", findings)
	}
}

func TestDocsExamplesImport(t *testing.T) {
	snapRaw, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "example.snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	planRaw, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "example.plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	if err := json.Unmarshal(snapRaw, &snap); err != nil {
		t.Fatal(err)
	}
	p, _, findings := Import(snap, planRaw)
	if n := ImportErrors(findings); len(n) != 0 {
		t.Fatalf("example plan: %+v", n)
	}
	if p.SnapshotID != snap.ID || p.Operations[0].Decision != Pending {
		t.Fatalf("example identity: %+v", p)
	}
}

func planJSON(t *testing.T, snapshotID string, ops []Operation) []byte {
	t.Helper()
	raw, err := json.Marshal(Plan{SchemaVersion: SchemaV01, ID: "p1", SnapshotID: snapshotID, Operations: ops})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAIParentDependency(t *testing.T) {
	p := Plan{ID: "demo", SnapshotID: "scan-1", SchemaVersion: "0.2", Operations: []Operation{
		{ID: "a", Revision: 1, Decision: Pending, Action: Create, TargetIDs: []string{"fresh"}, DestinationParentID: "hr", NewName: "People"},
		{ID: "b", Revision: 1, Decision: Approved, Action: Move, TargetIDs: []string{"letters"}, DestinationParentID: "fresh", DependsOn: []string{"a"}, Reason: "Group templates", Risk: "low"},
	}}
	raw, _ := json.Marshal(p)
	got, _, findings := Import(sample(), raw)
	if len(findings) > 0 || got.Operations[1].Decision != Pending {
		t.Fatal(findings)
	}
	if _, f := ParsePlanJSON(append(raw, []byte("{}")...)); len(f) == 0 {
		t.Fatal("trailing JSON accepted")
	}
	p.Operations[1].DependsOn = []string{"missing"}
	raw, _ = json.Marshal(p)
	if _, f := ParsePlanJSON(raw); len(f) == 0 {
		t.Fatal("bad dependency accepted")
	}
}
