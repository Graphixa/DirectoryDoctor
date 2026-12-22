package planner

import "testing"

func sample() Snapshot {
	return Snapshot{ID: "scan-1", Nodes: []Node{
		{ID: "root", Name: "G:", Kind: Folder, Provider: "local"},
		{ID: "hr", ParentID: "root", Name: "HR", Kind: Folder, Provider: "local"},
		{ID: "letters", ParentID: "hr", Name: "Letters", Kind: Folder, Provider: "local", Revision: "v1"},
		{ID: "doc", ParentID: "letters", Name: "offer.docx", Kind: File, Provider: "local"},
		{ID: "destination", ParentID: "root", Name: "Management", Kind: Folder, Provider: "local"},
	}}
}
func TestMovePreviewCountsDescendants(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "m1", Action: Move, TargetIDs: []string{"letters"}, DestinationParentID: "destination", Decision: Pending, Revision: 1}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 {
		t.Fatalf("unexpected findings: %+v", findings)
	}
	if len(preview) != 1 || preview[0].AffectedNodes != 2 || preview[0].Destination != "G:/Management/Letters" {
		t.Fatalf("bad preview: %+v", preview)
	}
}
func TestRejectMoveIntoOwnDescendant(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "m1", Action: Move, TargetIDs: []string{"hr"}, DestinationParentID: "letters", Revision: 1}}}
	preview, findings := PreviewPlan(s, p)
	if len(preview) != 0 || !hasCode(findings, "cycle") {
		t.Fatalf("expected cycle rejection: %+v %+v", preview, findings)
	}
}
func TestRejectStaleVersion(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "m1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Correspondence", ExpectedRevisions: map[string]string{"letters": "old"}, Revision: 1}}}
	_, findings := PreviewPlan(s, p)
	if !hasCode(findings, "stale_source") {
		t.Fatalf("expected stale rejection: %+v", findings)
	}
}
func TestRevisionRevokesApproval(t *testing.T) {
	op := Operation{ID: "m1", Action: Move, Decision: Approved, Revision: 2}
	op = ReviseOperation(op, Archive, []string{"letters"}, "destination", "")
	if op.Decision != Pending || op.Revision != 3 {
		t.Fatalf("approval not revoked: %+v", op)
	}
}
func TestRejectNestedSelection(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "s1", Action: MoveSelection, TargetIDs: []string{"letters", "doc"}, DestinationParentID: "destination", Revision: 1}}}
	_, findings := PreviewPlan(s, p)
	if !hasCode(findings, "nested_selection") {
		t.Fatalf("expected nested selection rejection: %+v", findings)
	}
}
func hasCode(f []Finding, code string) bool {
	for _, x := range f {
		if x.Code == code {
			return true
		}
	}
	return false
}
