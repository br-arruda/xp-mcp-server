// Package skills sits beside the skill because go:embed reaches only files under the folder of its package.
package skills

import "embed"

// With "all:", files whose names start with "." or "_" are carried too, so the binary carries the skill whole.
//
//go:embed all:xp
var XP embed.FS
