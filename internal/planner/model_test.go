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
func TestRenamePreview(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "r1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Correspondence", Revision: 1}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 || len(preview) != 1 || preview[0].Destination != "G:/HR/Correspondence" {
		t.Fatalf("rename preview: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["letters"].Name != "Correspondence" || n["letters"].ParentID != "hr" {
		t.Fatalf("rename tree: %+v", n["letters"])
	}
}
func TestCaseOnlyRename(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "r1", Action: Rename, TargetIDs: []string{"letters"}, NewName: "letters", Revision: 1}}}
	_, findings := PreviewPlan(s, p)
	if hasCode(findings, "name_collision") {
		t.Fatalf("self case-only rename collided: %+v", findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["letters"].Name != "letters" || n["letters"].ID != "letters" {
		t.Fatalf("self case-only rename tree: %+v", n["letters"])
	}

	s.Nodes = append(s.Nodes, Node{ID: "misc", ParentID: "hr", Name: "misc", Kind: Folder, Provider: "local"})
	p = Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "r2", Action: Rename, TargetIDs: []string{"letters"}, NewName: "Misc", Revision: 1}}}
	_, findings = PreviewPlan(s, p)
	if !hasCode(findings, "name_collision") {
		t.Fatalf("expected name_collision onto case-different sibling: %+v", findings)
	}
}
func TestMoveAndRenameOneOperation(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "m1", Action: Move, TargetIDs: []string{"letters"}, DestinationParentID: "destination", NewName: "Correspondence", Revision: 1}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 || len(preview) != 1 || preview[0].Destination != "G:/Management/Correspondence" {
		t.Fatalf("move+rename should be one op: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["letters"].ParentID != "destination" || n["letters"].Name != "Correspondence" {
		t.Fatalf("move+rename tree: %+v", n["letters"])
	}
}
func TestCreateFolderThenMoveIntoIt(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{
		{ID: "c1", Action: Create, TargetIDs: []string{"people"}, DestinationParentID: "root", NewName: "People", Revision: 1},
		{ID: "m1", Action: Move, TargetIDs: []string{"letters"}, DestinationParentID: "people", Revision: 1},
	}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 {
		t.Fatalf("nested create/move: %+v", findings)
	}
	if len(preview) != 2 || preview[1].Destination != "G:/People/Letters" {
		t.Fatalf("move into created folder: %+v", preview)
	}
	n := lookup(ProposedTree(s, p))
	if n["people"].ParentID != "root" || n["people"].Kind != Folder || n["letters"].ParentID != "people" {
		t.Fatalf("proposed tree: people=%+v letters=%+v", n["people"], n["letters"])
	}
}
func TestArchiveRelocatesNotDeletes(t *testing.T) {
	s := sample()
	s.Nodes = append(s.Nodes, Node{ID: "archive", ParentID: "root", Name: "Archive", Kind: Folder, Provider: "local"})
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "a1", Action: Archive, TargetIDs: []string{"letters"}, DestinationParentID: "archive", Revision: 1}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 || len(preview) != 1 || preview[0].Destination != "G:/Archive/Letters" {
		t.Fatalf("archive preview: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if _, ok := n["letters"]; !ok {
		t.Fatal("archive must not delete")
	}
	if n["letters"].ParentID != "archive" || n["doc"].ParentID != "letters" {
		t.Fatalf("archive tree: letters=%+v doc=%+v", n["letters"], n["doc"])
	}
}
func TestCircularMoves(t *testing.T) {
	s := sample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{
		{ID: "m1", Action: Move, TargetIDs: []string{"hr"}, DestinationParentID: "destination", Revision: 1},
		{ID: "m2", Action: Move, TargetIDs: []string{"destination"}, DestinationParentID: "hr", Revision: 1},
	}}
	preview, findings := PreviewPlan(s, p)
	if len(preview) != 0 || !hasCode(findings, "cycle") {
		t.Fatalf("circular moves: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["hr"].ParentID != "root" || n["destination"].ParentID != "root" {
		t.Fatalf("tree must stay acyclic: hr=%+v dest=%+v", n["hr"], n["destination"])
	}
}
func TestMergeDoesNotOverwrite(t *testing.T) {
	s := mergeSample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "g1", Action: Merge, TargetIDs: []string{"src"}, DestinationParentID: "dest", Revision: 1}}}
	_, findings := PreviewPlan(s, p)
	if !hasCode(findings, "unresolved_conflict") {
		t.Fatalf("expected unresolved merge: %+v", findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["dest-file"].Name != "Onboarding.docx" || n["dest-file"].ParentID != "dest" {
		t.Fatalf("dest file overwritten: %+v", n["dest-file"])
	}
	if n["src-file"].ParentID != "src" || n["src-extra"].ParentID != "src" {
		t.Fatalf("blocked merge still moved children: src-file=%+v extra=%+v", n["src-file"], n["src-extra"])
	}
	if n["src-nested"].ParentID != "src-sub" || n["dest-nested"].ParentID != "dest-sub" {
		t.Fatalf("nested overwrite: %+v %+v", n["src-nested"], n["dest-nested"])
	}
}
func TestMergeKeepBoth(t *testing.T) {
	s := mergeSample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "g1", Action: Merge, TargetIDs: []string{"src"}, DestinationParentID: "dest", Revision: 1, Choices: map[string]string{"Onboarding.docx": KeepBoth, "Guides/Admin.docx": KeepBoth}}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 || len(preview) != 1 || preview[0].Action != Merge {
		t.Fatalf("keep-both merge: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["dest-file"].Name != "Onboarding.docx" || n["dest-file"].ParentID != "dest" {
		t.Fatalf("dest original lost: %+v", n["dest-file"])
	}
	if n["src-file"].ParentID != "dest" || n["src-file"].Name != "Onboarding (2).docx" {
		t.Fatalf("incoming not kept-both: %+v", n["src-file"])
	}
	if n["src-extra"].ParentID != "dest" || n["dest-nested"].Name != "Admin.docx" || n["src-nested"].Name != "Admin (2).docx" {
		t.Fatalf("recursive keep-both: extra=%+v dest-nested=%+v src-nested=%+v", n["src-extra"], n["dest-nested"], n["src-nested"])
	}
	if _, ok := n["src"]; ok {
		t.Fatalf("empty source folder should disappear: %+v", n["src"])
	}
}
func TestMergeSkipVsLeave(t *testing.T) {
	s := mergeSample()
	p := Plan{SnapshotID: s.ID, Operations: []Operation{{ID: "g1", Action: Merge, TargetIDs: []string{"src"}, DestinationParentID: "dest", Revision: 1, Choices: map[string]string{"Onboarding.docx": Skip, "Guides/Admin.docx": Leave}}}}
	preview, findings := PreviewPlan(s, p)
	if len(findings) != 0 || len(preview) != 1 {
		t.Fatalf("skip/leave merge: %+v %+v", preview, findings)
	}
	n := lookup(ProposedTree(s, p))
	if n["dest-file"].Name != "Onboarding.docx" || n["dest-file"].ParentID != "dest" {
		t.Fatalf("skip overwrote dest: %+v", n["dest-file"])
	}
	if _, ok := n["src-file"]; ok {
		t.Fatalf("skip should omit incoming from proposed tree: %+v", n["src-file"])
	}
	if n["src-nested"].ParentID != "src-sub" || n["dest-nested"].ParentID != "dest-sub" {
		t.Fatalf("leave should keep incoming at source: nested=%+v dest=%+v", n["src-nested"], n["dest-nested"])
	}
	if n["src-extra"].ParentID != "dest" {
		t.Fatalf("non-conflict should merge: %+v", n["src-extra"])
	}
}
func TestExcludeRemovesFromProposedTree(t *testing.T) {
	s := sample()
	op := ExcludeOperation(Operation{ID: "m1", Action: Move, TargetIDs: []string{"letters"}, DestinationParentID: "destination", Decision: Approved, Revision: 1})
	if op.Decision != Rejected {
		t.Fatalf("exclude maps to rejected: %+v", op)
	}
	p := Plan{SnapshotID: s.ID, Operations: []Operation{op}}
	n := lookup(ProposedTree(s, p))
	if n["letters"].ParentID != "hr" {
		t.Fatalf("excluded move still applied: %+v", n["letters"])
	}
}
func mergeSample() Snapshot {
	return Snapshot{ID: "scan-1", Nodes: []Node{
		{ID: "root", Name: "G:", Kind: Folder, Provider: "local"},
		{ID: "src", ParentID: "root", Name: "Incoming", Kind: Folder, Provider: "local"},
		{ID: "dest", ParentID: "root", Name: "Checklists", Kind: Folder, Provider: "local"},
		{ID: "src-file", ParentID: "src", Name: "Onboarding.docx", Kind: File, Provider: "local"},
		{ID: "src-extra", ParentID: "src", Name: "Unique.docx", Kind: File, Provider: "local"},
		{ID: "dest-file", ParentID: "dest", Name: "Onboarding.docx", Kind: File, Provider: "local"},
		{ID: "src-sub", ParentID: "src", Name: "Guides", Kind: Folder, Provider: "local"},
		{ID: "src-nested", ParentID: "src-sub", Name: "Admin.docx", Kind: File, Provider: "local"},
		{ID: "dest-sub", ParentID: "dest", Name: "Guides", Kind: Folder, Provider: "local"},
		{ID: "dest-nested", ParentID: "dest-sub", Name: "Admin.docx", Kind: File, Provider: "local"},
	}}
}
func lookup(nodes []Node, findings []Finding) map[string]Node {
	_ = findings
	out := map[string]Node{}
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}
func hasCode(f []Finding, code string) bool {
	for _, x := range f {
		if x.Code == code {
			return true
		}
	}
	return false
}
