package planner

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

const SchemaV01 = "0.1"
const planLimit = 1 << 20

var importHints = map[string]string{
	"too_large":             "Keep the plan under 1 MB.",
	"invalid_json":          "Return only a v0.1 change plan with id, snapshotId and operations. Do not import the directory tree.",
	"schema_version":        "Use schemaVersion \"0.1\".",
	"missing_id":            "Set a unique plan id.",
	"empty_plan":            "Add at least one operation.",
	"snapshot_mismatch":     "Export a fresh directory tree and copy snapshotId exactly.",
	"invalid_snapshot":      "Re-scan the folder and export a new directory tree.",
	"duplicate_operation":   "Give this operation a unique id.",
	"invalid_revision":      "Set revision to a positive integer, usually 1.",
	"invalid_decision":      "Use pending. Imported decisions are ignored.",
	"unknown_action":        "Use move, move_selection, rename, archive, create, or merge.",
	"missing_targets":       "Set targetIds to node ids from the exported snapshot.",
	"target_count":          "Use one target unless action is move_selection.",
	"invalid_name":          "Use a single valid name without path separators.",
	"missing_destination":   "Set destinationParentId to an existing folder id.",
	"duplicate_target":      "Remove the repeated target or choose a new folder id for create.",
	"conflicting_operation": "Split the plan so each node is changed by only one operation.",
	"missing_target":        "Use a node id from the exported snapshot. Do not invent ids except for create.",
	"stale_source":          "Re-export the directory tree; this snapshot is out of date.",
	"cycle":                 "Pick a destination outside the source folder and remove circular moves.",
	"nested_selection":      "Keep only the highest-level targets in move_selection.",
	"name_collision":        "Choose a different newName or destination.",
	"invalid_destination":   "Set destinationParentId to an existing folder id, not a file.",
	"cross_provider":        "Keep the move inside the same workspace.",
	"unresolved_conflict":   "Choose keep both, leave, or skip for each colliding name.",
}

// ParsePlanJSON treats raw bytes as an untrusted v0.1 plan document.
func ParsePlanJSON(raw []byte) (Plan, []Finding) {
	if len(raw) > planLimit {
		return Plan{}, []Finding{importFinding("", "too_large", "Plan exceeds the size limit.")}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		msg := "Plan JSON is invalid."
		if err != io.EOF && strings.Contains(err.Error(), "unknown field") {
			msg = "Unknown field in plan JSON."
		}
		return Plan{}, []Finding{importFinding("", "invalid_json", msg)}
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF && err != nil {
		return Plan{}, []Finding{importFinding("", "invalid_json", "Plan JSON is invalid.")}
	}
	if p.SchemaVersion != SchemaV01 {
		return p, []Finding{importFinding("", "schema_version", "Unsupported schema version.")}
	}
	if strings.TrimSpace(p.ID) == "" {
		return p, []Finding{importFinding("", "missing_id", "Plan id is required.")}
	}
	if strings.TrimSpace(p.SnapshotID) == "" {
		return p, []Finding{importFinding("", "snapshot_mismatch", "Plan must refer to this snapshot.")}
	}
	if len(p.Operations) == 0 {
		return p, []Finding{importFinding("", "empty_plan", "Provide a non-empty list of operations.")}
	}
	return p, nil
}

// ResetDecisions strips imported approval. Review decisions are local only.
func ResetDecisions(p Plan) Plan {
	ops := append([]Operation(nil), p.Operations...)
	for i := range ops {
		ops[i].Decision = Pending
	}
	p.Operations = ops
	return p
}

// Import parses untrusted JSON, forces pending, then reuses PreviewPlan.
func Import(s Snapshot, raw []byte) (Plan, []Preview, []Finding) {
	p, findings := ParsePlanJSON(raw)
	if len(findings) > 0 {
		return p, nil, Annotate(findings)
	}
	p = ResetDecisions(p)
	previews, findings := PreviewPlan(s, p)
	return p, previews, Annotate(findings)
}

// ImportErrors are findings that must reject an import. Merge collisions stay reviewable.
func ImportErrors(findings []Finding) []Finding {
	out := []Finding{}
	for _, f := range findings {
		if f.Severity != Error || f.Code == "unresolved_conflict" {
			continue
		}
		out = append(out, f)
	}
	return out
}

func Annotate(findings []Finding) []Finding {
	for i := range findings {
		if findings[i].Hint == "" {
			findings[i].Hint = importHints[findings[i].Code]
		}
		if findings[i].Hint == "" {
			findings[i].Hint = "Fix this operation and re-import the plan."
		}
	}
	return findings
}

func importFinding(opID, code, msg string) Finding {
	return Finding{OperationID: opID, Severity: Error, Code: code, Message: msg, Hint: importHints[code]}
}
