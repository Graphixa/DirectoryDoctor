package planner

import (
	"fmt"
	"sort"
	"strings"
)

type fs struct {
	byID map[string]Node
}

func cloneFS(idx indexed) *fs {
	m := make(map[string]Node, len(idx.byID))
	for id, n := range idx.byID {
		m[id] = n
	}
	return &fs{byID: m}
}

func (f *fs) path(id string) string {
	names := []string{}
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			break
		}
		seen[id] = true
		n := f.byID[id]
		names = append(names, n.Name)
		id = n.ParentID
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, "/")
}

func (f *fs) under(ancestor, candidate string) bool {
	seen := map[string]bool{}
	for candidate != "" {
		if ancestor == candidate {
			return true
		}
		if seen[candidate] {
			return false
		}
		seen[candidate] = true
		candidate = f.byID[candidate].ParentID
	}
	return false
}

func (f *fs) folder(id string) bool {
	n, ok := f.byID[id]
	return ok && n.Kind == Folder
}

func (f *fs) cyclic(id string) bool {
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return true
		}
		seen[id] = true
		id = f.byID[id].ParentID
	}
	return false
}

func (f *fs) kidNamed(parent, name string) (Node, bool) {
	for _, n := range f.byID {
		if n.ParentID == parent && strings.EqualFold(n.Name, name) {
			return n, true
		}
	}
	return Node{}, false
}

func (f *fs) kids(parent string) []Node {
	// ponytail: O(n) child scan; index parent→kids if huge merges show up.
	out := []Node{}
	for _, n := range f.byID {
		if n.ParentID == parent {
			out = append(out, n)
		}
	}
	return out
}

func (f *fs) put(n Node) { f.byID[n.ID] = n }

func (f *fs) collision(id, parent, name string) bool {
	other, ok := f.kidNamed(parent, name)
	return ok && other.ID != id
}

func evaluate(s Snapshot, p Plan) ([]Preview, []Node, []Finding) {
	if s.ID == "" || p.SnapshotID != s.ID {
		return nil, nil, []Finding{{Severity: Error, Code: "snapshot_mismatch", Message: "plan must refer to this snapshot"}}
	}
	idx, err := index(s)
	if err != nil {
		return nil, nil, []Finding{{Severity: Error, Code: "invalid_snapshot", Message: err.Error()}}
	}
	findings := []Finding{}
	blocked := map[string]bool{}
	issue := func(id, code, msg string) {
		findings = append(findings, Finding{OperationID: id, Severity: Error, Code: code, Message: msg})
		blocked[id] = true
	}

	ids := map[string]bool{}
	touched := map[string]string{}
	creates := map[string]string{}
	for _, op := range p.Operations {
		if op.ID == "" || ids[op.ID] {
			issue(op.ID, "duplicate_operation", "operation ID missing or duplicated")
			continue
		}
		ids[op.ID] = true
		if op.Revision < 1 {
			issue(op.ID, "invalid_revision", "operation revision must be positive")
		}
		if op.Decision != "" && op.Decision != Pending && op.Decision != Approved && op.Decision != Rejected && op.Decision != ChangesRequested {
			issue(op.ID, "invalid_decision", "unknown review decision")
		}
		switch op.Action {
		case Move, Rename, Archive, MoveSelection, Create, Merge:
		default:
			issue(op.ID, "unknown_action", "action has no preview support")
		}
		if len(op.TargetIDs) == 0 {
			issue(op.ID, "missing_targets", "operation requires a target")
		}
		if op.Action != MoveSelection && len(op.TargetIDs) != 1 {
			issue(op.ID, "target_count", "operation requires exactly one target")
		}
		if (op.Action == Rename || op.Action == Create) && !validName(op.NewName) {
			issue(op.ID, "invalid_name", "operation requires a single valid name")
		}
		if op.NewName != "" && op.Action != Rename && op.Action != Create && !validName(op.NewName) {
			issue(op.ID, "invalid_name", "newName is not a single valid name")
		}
		needsDest := op.Action == Move || op.Action == Archive || op.Action == MoveSelection || op.Action == Create || op.Action == Merge
		if needsDest && op.DestinationParentID == "" {
			issue(op.ID, "missing_destination", "operation requires a destination folder")
		}
		seenTargets := map[string]bool{}
		for _, id := range op.TargetIDs {
			if seenTargets[id] {
				issue(op.ID, "duplicate_target", "target repeated in operation")
				continue
			}
			seenTargets[id] = true
			n, ok := idx.byID[id]
			if op.Action == Create {
				if ok {
					issue(op.ID, "duplicate_target", "create ID already exists in the snapshot")
				}
				if previous, exists := creates[id]; exists {
					issue(op.ID, "conflicting_operation", "target also changed by "+previous)
				} else {
					creates[id] = op.ID
				}
				continue
			}
			if !ok {
				issue(op.ID, "missing_target", fmt.Sprintf("target %q does not exist", id))
				continue
			}
			if !op.excluded() {
				if previous, exists := touched[id]; exists {
					issue(op.ID, "conflicting_operation", "target also changed by "+previous)
				} else {
					touched[id] = op.ID
				}
			}
			if expected, exists := op.ExpectedRevisions[id]; exists && expected != n.Revision {
				issue(op.ID, "stale_source", "source revision differs from approved snapshot")
			}
			if needsDest && idx.under(id, op.DestinationParentID) {
				issue(op.ID, "cycle", "cannot move a folder into itself or a descendant")
			}
		}
		if op.Action == MoveSelection {
			for i := range op.TargetIDs {
				for j := range op.TargetIDs {
					if i != j && idx.under(op.TargetIDs[i], op.TargetIDs[j]) {
						issue(op.ID, "nested_selection", "selection includes ancestor and descendant; choose only highest-level targets")
					}
				}
			}
		}
	}

	active := []Operation{}
	for _, op := range p.Operations {
		if blocked[op.ID] || op.excluded() {
			continue
		}
		active = append(active, op)
	}
	for i, a := range active {
		if !moveLike(a.Action) {
			continue
		}
		for _, b := range active[i+1:] {
			if !moveLike(b.Action) {
				continue
			}
			if circularPair(idx, a, b) {
				issue(a.ID, "cycle", "circular moves between operations")
				issue(b.ID, "cycle", "circular moves between operations")
			}
		}
	}

	tree := cloneFS(idx)
	applied := map[string]bool{}
	progress := true
	for progress {
		progress = false
		for _, op := range p.Operations {
			if blocked[op.ID] || op.excluded() || applied[op.ID] || op.Action != Create {
				continue
			}
			if !tree.folder(op.DestinationParentID) {
				continue
			}
			parent := tree.byID[op.DestinationParentID]
			id := op.TargetIDs[0]
			if _, exists := tree.byID[id]; exists || tree.collision(id, parent.ID, op.NewName) {
				issue(op.ID, "name_collision", "destination already has this name")
				continue
			}
			tree.put(Node{ID: id, ParentID: parent.ID, Name: op.NewName, Kind: Folder, Provider: parent.Provider})
			applied[op.ID] = true
			progress = true
		}
	}
	for _, op := range p.Operations {
		if op.Action != Create || blocked[op.ID] || op.excluded() || applied[op.ID] {
			continue
		}
		if creates[op.DestinationParentID] != "" {
			issue(op.ID, "cycle", "cannot move a folder into itself or a descendant")
			continue
		}
		issue(op.ID, "invalid_destination", "destination must exist and be a folder")
	}

	for _, op := range p.Operations {
		if blocked[op.ID] || op.excluded() || applied[op.ID] {
			continue
		}
		switch op.Action {
		case Move, Archive, Rename, MoveSelection:
			applyRelocate(tree, idx, op, issue)
			if !blocked[op.ID] {
				applied[op.ID] = true
			}
		case Merge:
			applyMerge(tree, op, issue)
			if !blocked[op.ID] {
				applied[op.ID] = true
			}
		}
	}

	for _, op := range p.Operations {
		if !applied[op.ID] {
			continue
		}
		for _, id := range op.TargetIDs {
			if tree.cyclic(id) {
				issue(op.ID, "cycle", "cannot move a folder into itself or a descendant")
			}
		}
	}

	nodes := make([]Node, 0, len(tree.byID))
	for _, n := range tree.byID {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })

	previews := []Preview{}
	for _, op := range p.Operations {
		if blocked[op.ID] {
			continue
		}
		previews = append(previews, previewOf(idx, tree, op))
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].OperationID < findings[j].OperationID })
	return previews, nodes, findings
}

func moveLike(a Action) bool {
	return a == Move || a == Archive || a == MoveSelection || a == Merge
}

func circularPair(idx indexed, a, b Operation) bool {
	da, db := a.DestinationParentID, b.DestinationParentID
	if da == "" || db == "" {
		return false
	}
	for _, ta := range a.TargetIDs {
		for _, tb := range b.TargetIDs {
			if idx.under(ta, db) && idx.under(tb, da) {
				return true
			}
		}
	}
	return false
}

func applyRelocate(tree *fs, idx indexed, op Operation, issue func(id, code, msg string)) {
	destID := op.DestinationParentID
	if op.Action == Rename {
		n, ok := tree.byID[op.TargetIDs[0]]
		if !ok {
			n = idx.byID[op.TargetIDs[0]]
		}
		destID = n.ParentID
	}
	dest, ok := tree.byID[destID]
	if !ok || dest.Kind != Folder {
		issue(op.ID, "invalid_destination", "destination must exist and be a folder")
		return
	}
	next := make([]Node, 0, len(op.TargetIDs))
	okApply := true
	fail := func(code, msg string) { issue(op.ID, code, msg); okApply = false }
	for _, id := range op.TargetIDs {
		n, exists := tree.byID[id]
		if !exists {
			fail("missing_target", fmt.Sprintf("target %q does not exist", id))
			continue
		}
		if n.Provider != dest.Provider {
			fail("cross_provider", "cross-provider moves require an explicit copy/verify/delete plan")
			continue
		}
		if op.Action != Rename && tree.under(id, dest.ID) {
			fail("cycle", "cannot move a folder into itself or a descendant")
			continue
		}
		name := n.Name
		if op.Action == Rename || (len(op.TargetIDs) == 1 && op.NewName != "") {
			name = leafName(op, n.Name)
		}
		if tree.collision(id, dest.ID, name) {
			fail("name_collision", "destination already has this name")
			continue
		}
		n.ParentID = dest.ID
		n.Name = name
		next = append(next, n)
	}
	if !okApply {
		return
	}
	for _, n := range next {
		tree.put(n)
	}
}

func applyMerge(tree *fs, op Operation, issue func(id, code, msg string)) {
	src, ok := tree.byID[op.TargetIDs[0]]
	if !ok || src.Kind != Folder {
		issue(op.ID, "missing_target", "merge source must be a folder")
		return
	}
	dest, ok := tree.byID[op.DestinationParentID]
	if !ok || dest.Kind != Folder {
		issue(op.ID, "invalid_destination", "destination must exist and be a folder")
		return
	}
	if src.Provider != dest.Provider {
		issue(op.ID, "cross_provider", "cross-provider moves require an explicit copy/verify/delete plan")
		return
	}
	if tree.under(src.ID, dest.ID) {
		issue(op.ID, "cycle", "cannot move a folder into itself or a descendant")
		return
	}
	unresolved := []string{}
	collectMergeConflicts(tree, src.ID, dest.ID, "", op.Choices, &unresolved)
	if len(unresolved) > 0 {
		issue(op.ID, "unresolved_conflict", "merge would overwrite "+strings.Join(unresolved, ", "))
		return
	}
	mergeFolder(tree, src.ID, dest.ID, "", op.Choices)
	if len(tree.kids(src.ID)) == 0 {
		delete(tree.byID, src.ID)
	}
}

func collectMergeConflicts(tree *fs, srcID, destID, prefix string, choices map[string]string, unresolved *[]string) {
	for _, child := range tree.kids(srcID) {
		key := prefix + child.Name
		other, ok := tree.kidNamed(destID, child.Name)
		if !ok {
			continue
		}
		if child.Kind == Folder && other.Kind == Folder {
			collectMergeConflicts(tree, child.ID, other.ID, key+"/", choices, unresolved)
			continue
		}
		switch choices[key] {
		case KeepBoth, Leave, Skip:
		default:
			*unresolved = append(*unresolved, key)
		}
	}
}

func mergeFolder(tree *fs, srcID, destID, prefix string, choices map[string]string) {
	for _, child := range tree.kids(srcID) {
		key := prefix + child.Name
		other, ok := tree.kidNamed(destID, child.Name)
		if !ok {
			child.ParentID = destID
			tree.put(child)
			continue
		}
		if child.Kind == Folder && other.Kind == Folder {
			mergeFolder(tree, child.ID, other.ID, key+"/", choices)
			if len(tree.kids(child.ID)) == 0 {
				delete(tree.byID, child.ID)
			}
			continue
		}
		switch choices[key] {
		case KeepBoth:
			child.Name = uniqueName(tree, destID, child.Name)
			child.ParentID = destID
			tree.put(child)
		case Leave:
			// incoming stays at source; dest node is untouched
		case Skip:
			// ponytail: proposed-tree omit only. Execution is off and must not delete.
			drop(tree, child.ID)
		}
	}
}

func drop(tree *fs, id string) {
	for _, kid := range tree.kids(id) {
		drop(tree, kid.ID)
	}
	delete(tree.byID, id)
}

func uniqueName(tree *fs, parent, name string) string {
	if !tree.collision("", parent, name) {
		return name
	}
	base, ext := name, ""
	if i := strings.LastIndex(name, "."); i > 0 {
		base, ext = name[:i], name[i:]
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s (%d)%s", base, n, ext)
		if !tree.collision("", parent, cand) {
			return cand
		}
	}
}

func previewOf(idx indexed, tree *fs, op Operation) Preview {
	sources := []string{}
	affected := 0
	for _, id := range op.TargetIDs {
		if op.Action == Create {
			affected = 1
			continue
		}
		if _, ok := idx.byID[id]; ok {
			sources = append(sources, idx.path(id))
			affected += idx.countSubtree(id)
		}
	}
	dest := ""
	switch op.Action {
	case Create:
		dest = tree.path(op.TargetIDs[0])
		if dest == "" {
			dest = strings.TrimPrefix(tree.path(op.DestinationParentID)+"/"+op.NewName, "/")
		}
	case Merge:
		dest = tree.path(op.DestinationParentID)
	case Rename:
		n := idx.byID[op.TargetIDs[0]]
		parent := n.ParentID
		if cur, ok := tree.byID[n.ID]; ok {
			parent = cur.ParentID
		}
		dest = tree.path(parent) + "/" + op.NewName
	default:
		dest = tree.path(op.DestinationParentID)
		if len(op.TargetIDs) == 1 {
			original := ""
			if n, ok := idx.byID[op.TargetIDs[0]]; ok {
				original = n.Name
			}
			if cur, ok := tree.byID[op.TargetIDs[0]]; ok && op.Action != MoveSelection {
				original = cur.Name
			}
			dest += "/" + leafName(op, original)
		}
	}
	return Preview{
		OperationID:   op.ID,
		Action:        op.Action,
		Sources:       sources,
		Destination:   strings.TrimPrefix(dest, "/"),
		AffectedNodes: affected,
		Decision:      op.Decision,
	}
}
