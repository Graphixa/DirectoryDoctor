// Package contract embeds the same exchange contract supplied to external assistants.
package contract

import _ "embed"

//go:embed plan.v0.2.schema.json
var Schema string

//go:embed PLANNING_SKILL.md
var PlanningSkill string
