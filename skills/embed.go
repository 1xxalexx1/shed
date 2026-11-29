// Package skills holds agent skills shipped with shed, embedded so that
// 'shed skill' can print them anywhere the binary runs.
package skills

import "embed"

// FS holds every skill directory (shed/SKILL.md, shed/example.shed/...).
//
//go:embed shed
var FS embed.FS
