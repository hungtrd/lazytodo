// Package skills embeds the agent skills shipped inside the lazytodo binary.
package skills

import _ "embed"

// Lazytodo is the SKILL.md that teaches coding agents to use the CLI.
//
//go:embed lazytodo/SKILL.md
var Lazytodo string
