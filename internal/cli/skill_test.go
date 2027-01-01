package cli

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/skills"
)

func TestSkillCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	repo := &testConfigRepo{}

	if got := executeCLI(t, repo, "skill", "print"); got != skills.Lazytodo {
		t.Fatalf("print differs from the embedded skill: %q", got)
	}
	var results []app.SkillInstallResult
	if err := json.Unmarshal([]byte(executeCLI(t, repo, "skill", "install", "--json")), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Action != "installed" || results[1].Action != "installed" {
		t.Fatalf("install results = %+v", results)
	}
	t.Setenv(app.AgentModeEnv, "1") // status stays available in agent mode
	var statuses []app.SkillStatus
	if err := json.Unmarshal([]byte(executeCLI(t, repo, "skill", "status", "--json")), &statuses); err != nil {
		t.Fatal(err)
	}
	for _, s := range statuses {
		if s.State != app.SkillCurrent {
			t.Errorf("status after install = %+v", s)
		}
	}
}

// notInSkillTable names what SKILL.md leaves out of its command table on
// purpose. Anything else missing from the table fails TestSkillMatchesCLI.
var notInSkillTable = map[string]bool{
	"purge":             true,
	"bind":              true,
	"unbind":            true,
	"ui":                true,
	"config get":        true,
	"config set":        true,
	"config reset":      true,
	"sync init":         true,
	"sync enable":       true,
	"sync disable":      true,
	"skill install":     true,
	"skill status":      true,
	"skill print":       true,
	"version --verbose": true, // --json already includes every field
}

var (
	skillCommandSpan = regexp.MustCompile("`lazytodo ([^`]+)`")
	skillFlag        = regexp.MustCompile(`(?:^|[\s\[|])(--?[a-z][a-z-]*)`)
)

// TestSkillMatchesCLI keeps the command table in SKILL.md and the real
// commands and flags in step, in both directions.
func TestSkillMatchesCLI(t *testing.T) {
	root := NewRootCommand(Dependencies{ConfigRepo: &testConfigRepo{}})
	documented := map[string]map[string]bool{}

	for _, line := range strings.Split(skills.Lazytodo, "\n") {
		if !strings.HasPrefix(line, "| `lazytodo ") {
			continue
		}
		line = strings.ReplaceAll(line, `\|`, "|")
		firstCell := strings.Split(line, "` | ")[0] + "`"
		for _, span := range skillCommandSpan.FindAllStringSubmatch(firstCell, -1) {
			cmd, _, err := root.Find(strings.Fields(span[1]))
			if err != nil || cmd == root {
				t.Errorf("SKILL.md documents unknown command %q", span[1])
				continue
			}
			name := strings.TrimPrefix(cmd.CommandPath(), "lazytodo ")
			flags := map[string]bool{}
			for _, match := range skillFlag.FindAllStringSubmatch(span[1], -1) {
				flag := lookupFlag(cmd, match[1])
				if flag == nil {
					t.Errorf("SKILL.md documents unknown flag %s on %q", match[1], name)
					continue
				}
				flags[flag.Name] = true
			}
			documented[name] = flags
		}
	}
	if len(documented) == 0 {
		t.Fatal("no command table found in SKILL.md")
	}

	walkLeafCommands(root, func(cmd *cobra.Command) {
		name := strings.TrimPrefix(cmd.CommandPath(), "lazytodo ")
		flags, ok := documented[name]
		if !ok {
			if !notInSkillTable[name] {
				t.Errorf("command %q is missing from the SKILL.md table; document it or add it to notInSkillTable", name)
			}
			return
		}
		cmd.LocalNonPersistentFlags().VisitAll(func(flag *pflag.Flag) {
			if flag.Hidden || flag.Name == "help" || flags[flag.Name] || notInSkillTable[name+" --"+flag.Name] {
				return
			}
			t.Errorf("flag --%s of %q is missing from the SKILL.md table; document it or add it to notInSkillTable", flag.Name, name)
		})
	})
}

func lookupFlag(cmd *cobra.Command, name string) *pflag.Flag {
	if long, ok := strings.CutPrefix(name, "--"); ok {
		if flag := cmd.Flags().Lookup(long); flag != nil {
			return flag
		}
		return cmd.InheritedFlags().Lookup(long)
	}
	if len(name) != 2 {
		return nil
	}
	return cmd.Flags().ShorthandLookup(name[1:])
}

func walkLeafCommands(cmd *cobra.Command, visit func(*cobra.Command)) {
	for _, child := range cmd.Commands() {
		if child.Hidden {
			continue
		}
		if child.HasSubCommands() {
			walkLeafCommands(child, visit)
			continue
		}
		visit(child)
	}
}
