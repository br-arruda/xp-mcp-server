// Package skills sits beside the skill because go:embed reaches only files under the folder of its package.
package skills

import "embed"

// With "all:", files whose names start with "." or "_" are carried too, so the binary carries the skill whole.
//
//go:embed all:xp
var XP embed.FS

// Agents holds the writer and the reviewer that the skill delegates to, from which the binary writes the
// agents of each assistant.
//
//go:embed agents
var Agents embed.FS

// Small holds the small skills, each a SKILL.md and, when only the person calls it, the
// file that says so to Codex, installed beside the skill and named after it.
//
//go:embed xp-backlog xp-contract xp-wave
var Small embed.FS
