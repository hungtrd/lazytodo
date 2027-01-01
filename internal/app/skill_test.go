package app

import (
	"os"
	"path/filepath"
	"testing"

	"go.hung.rocks/lazytodo/internal/domain"
)

func skillHome(t *testing.T) (agentsFile, claudeFile string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(claudeConfigDirEnv, "")
	return filepath.Join(home, ".agents/skills/lazytodo/SKILL.md"), filepath.Join(home, ".claude/skills/lazytodo/SKILL.md")
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestSkillInstallStates(t *testing.T) {
	testCases := []struct {
		name       string
		existing   string
		force      bool
		wantState  SkillState
		wantAction string // empty when install must refuse
	}{
		{name: "missing", wantState: SkillNotInstalled, wantAction: "installed"},
		{name: "same version", existing: withSkillChecksum("v2\n"), wantState: SkillCurrent, wantAction: "unchanged"},
		{name: "plain copy of same version", existing: "v2\n", wantState: SkillCurrent, wantAction: "unchanged"},
		{name: "older version", existing: withSkillChecksum("v1\n"), wantState: SkillOutdated, wantAction: "updated"},
		{name: "edited body", existing: "mine\n" + withSkillChecksum("v1\n"), wantState: SkillModified},
		{name: "text after checksum", existing: withSkillChecksum("v1\n") + "mine\n", wantState: SkillModified},
		{name: "unknown file", existing: "mine\n", wantState: SkillModified},
		{name: "unknown file with force", existing: "mine\n", force: true, wantState: SkillModified, wantAction: "updated"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, claudeFile := skillHome(t)
			if testCase.existing != "" {
				mustWrite(t, claudeFile, testCase.existing)
			}
			service := NewSkillService("v2\n")
			statuses, err := service.Status()
			if err != nil {
				t.Fatal(err)
			}
			if got := statuses[1]; got.Path != claudeFile || got.State != testCase.wantState {
				t.Fatalf("status = %+v, want %s at %s", got, testCase.wantState, claudeFile)
			}

			results, err := service.Install([]string{"claude"}, testCase.force)
			if testCase.wantAction == "" {
				if domain.ErrorCodeOf(err) != domain.ErrCodeConfirmationRequired {
					t.Fatalf("expected confirmation_required, got %v", err)
				}
				if got := mustRead(t, claudeFile); got != testCase.existing {
					t.Fatalf("refused install changed the file to %q", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 1 || results[0].Action != testCase.wantAction {
				t.Fatalf("results = %+v, want one %s", results, testCase.wantAction)
			}
			if state, err := service.inspect(claudeFile); err != nil || state != SkillCurrent {
				t.Fatalf("after install: state %s, err %v", state, err)
			}
		})
	}
}

func TestSkillInstallTargets(t *testing.T) {
	agentsFile, claudeFile := skillHome(t)
	service := NewSkillService("v1\n")

	if _, err := service.Install([]string{"cursor"}, false); domain.ErrorCodeOf(err) != domain.ErrCodeInvalidInput {
		t.Fatalf("expected invalid_input for unknown agent, got %v", err)
	}
	results, err := service.Install([]string{"agy", "codex"}, false)
	if err != nil || len(results) != 1 || results[0].Path != agentsFile {
		t.Fatalf("agy and codex share one file, got %+v, %v", results, err)
	}
	if _, err := os.Stat(claudeFile); !os.IsNotExist(err) {
		t.Fatalf("claude skill should not exist, stat err = %v", err)
	}

	custom := t.TempDir()
	t.Setenv(claudeConfigDirEnv, custom)
	if _, err := service.Install([]string{"claude"}, false); err != nil {
		t.Fatal(err)
	}
	mustRead(t, filepath.Join(custom, "skills/lazytodo/SKILL.md"))
}

func TestSkillInstallWritesNothingWhenOneTargetIsModified(t *testing.T) {
	agentsFile, claudeFile := skillHome(t)
	mustWrite(t, claudeFile, "mine\n")
	if _, err := NewSkillService("v1\n").Install(nil, false); err == nil {
		t.Fatal("expected install to refuse")
	}
	if _, err := os.Stat(agentsFile); !os.IsNotExist(err) {
		t.Fatalf("agents skill should not exist, stat err = %v", err)
	}
}

func TestSkillInstallSymlinks(t *testing.T) {
	t.Run("claude linked to the shared copy", func(t *testing.T) {
		agentsFile, claudeFile := skillHome(t)
		mustWrite(t, agentsFile, withSkillChecksum("v1\n"))
		mustSymlink(t, filepath.Dir(agentsFile), filepath.Dir(claudeFile))
		results, err := NewSkillService("v2\n").Install(nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Action != "updated" || results[1].Action != "unchanged" {
			t.Fatalf("results = %+v", results)
		}
		if !isSymlink(filepath.Dir(claudeFile)) {
			t.Fatal("link should be kept")
		}
	})

	t.Run("force replaces a link to a checkout, not the checkout", func(t *testing.T) {
		_, claudeFile := skillHome(t)
		source := filepath.Join(t.TempDir(), "SKILL.md")
		mustWrite(t, source, "work in progress\n")
		mustSymlink(t, filepath.Dir(source), filepath.Dir(claudeFile))
		service := NewSkillService("v2\n")
		if _, err := service.Install([]string{"claude"}, false); domain.ErrorCodeOf(err) != domain.ErrCodeConfirmationRequired {
			t.Fatalf("expected confirmation_required, got %v", err)
		}
		if _, err := service.Install([]string{"claude"}, true); err != nil {
			t.Fatal(err)
		}
		if got := mustRead(t, source); got != "work in progress\n" {
			t.Fatalf("checkout was overwritten with %q", got)
		}
		if got := mustRead(t, claudeFile); got != withSkillChecksum("v2\n") {
			t.Fatalf("installed = %q", got)
		}
	})

	t.Run("dangling link needs force", func(t *testing.T) {
		_, claudeFile := skillHome(t)
		mustSymlink(t, filepath.Join(t.TempDir(), "gone"), filepath.Dir(claudeFile))
		service := NewSkillService("v2\n")
		if _, err := service.Install([]string{"claude"}, false); err == nil {
			t.Fatal("expected install to refuse")
		}
		if _, err := service.Install([]string{"claude"}, true); err != nil {
			t.Fatal(err)
		}
		mustRead(t, claudeFile)
	})
}
