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

// Backlog is the small skill that sends one idea to the backlog, installed beside the skill and named after it.
//
//go:embed xp-backlog
var Backlog embed.FS
