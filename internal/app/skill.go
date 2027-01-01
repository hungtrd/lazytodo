package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.hung.rocks/lazytodo/internal/domain"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

const (
	skillDirName        = "lazytodo"
	skillFileName       = "SKILL.md"
	claudeConfigDirEnv  = "CLAUDE_CONFIG_DIR"
	skillChecksumPrefix = "<!-- lazytodo-skill sha256:"
	skillChecksumSuffix = " -->\n"
)

// SkillAgents lists the agents `skill install` supports.
var SkillAgents = []string{"claude", "codex", "opencode", "agy"}

type SkillState string

const (
	SkillNotInstalled SkillState = "not_installed"
	SkillCurrent      SkillState = "current"
	// SkillOutdated is an untouched copy written by another lazytodo version.
	SkillOutdated SkillState = "outdated"
	// SkillModified is a file lazytodo did not write, or one edited since.
	SkillModified SkillState = "modified"
)

type SkillStatus struct {
	Agents []string   `json:"agents"`
	Path   string     `json:"path"`
	State  SkillState `json:"state"`
}

type SkillInstallResult struct {
	Agents []string `json:"agents"`
	Path   string   `json:"path"`
	Action string   `json:"action"` // installed, updated, or unchanged
}

// SkillService installs the embedded agent skill into the directories coding
// agents read (ADR 0011).
type SkillService struct {
	content string
}

func NewSkillService(content string) *SkillService {
	return &SkillService{content: content}
}

func (s *SkillService) Status() ([]SkillStatus, error) {
	targets, err := skillTargets(nil)
	if err != nil {
		return nil, err
	}
	for i := range targets {
		if targets[i].State, err = s.inspect(targets[i].Path); err != nil {
			return nil, err
		}
	}
	return targets, nil
}

// Install writes the skill for agents, or for every supported agent when none
// are named. Without force it writes nothing if any target was modified.
func (s *SkillService) Install(agents []string, force bool) ([]SkillInstallResult, error) {
	targets, err := skillTargets(agents)
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		state, err := s.inspect(target.Path)
		if err != nil {
			return nil, err
		}
		if state == SkillModified && !force {
			return nil, domain.NewError(
				domain.ErrCodeConfirmationRequired,
				fmt.Sprintf("%s was not written by lazytodo or has been edited", target.Path),
				"Pass --force to replace it.",
			)
		}
	}

	results := make([]SkillInstallResult, 0, len(targets))
	for _, target := range targets {
		action, err := s.write(target.Path)
		if err != nil {
			return nil, domain.WrapError(domain.ErrCodeStorage, fmt.Sprintf("write skill %s: %v", target.Path, err), "", err)
		}
		results = append(results, SkillInstallResult{Agents: target.Agents, Path: target.Path, Action: action})
	}
	return results, nil
}

func (s *SkillService) write(path string) (string, error) {
	// Inspect again: an earlier target may be this one through a symlink.
	state, err := s.inspect(path)
	if err != nil {
		return "", err
	}
	action := "updated"
	switch state {
	case SkillCurrent:
		return "unchanged", nil
	case SkillNotInstalled:
		action = "installed"
	case SkillOutdated:
		// Our own copy: update it in place, wherever a symlink keeps it.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return "", err
		}
	case SkillModified:
		// Replace a linked directory rather than writing through the link into
		// files that belong to something else, such as a source checkout.
		dir := filepath.Dir(path)
		if isSymlink(dir) {
			if err := os.Remove(dir); err != nil {
				return "", err
			}
		}
	}
	return action, repofs.WriteFile(path, []byte(withSkillChecksum(s.content)))
}

func (s *SkillService) inspect(path string) (SkillState, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, iofs.ErrNotExist) {
		if isSymlink(path) || isSymlink(filepath.Dir(path)) {
			return SkillModified, nil // dangling link
		}
		return SkillNotInstalled, nil
	}
	if err != nil {
		return "", domain.WrapError(domain.ErrCodeStorage, fmt.Sprintf("read skill %s: %v", path, err), "", err)
	}
	installed := string(data)
	if installed == s.content || installed == withSkillChecksum(s.content) {
		return SkillCurrent, nil
	}
	if i := strings.LastIndex(installed, skillChecksumPrefix); i >= 0 && installed == withSkillChecksum(installed[:i]) {
		return SkillOutdated, nil
	}
	return SkillModified, nil
}

// withSkillChecksum appends a checksum of content, so a later version can tell
// its own outdated copy from one the user edited.
func withSkillChecksum(content string) string {
	return fmt.Sprintf("%s%s%x%s", content, skillChecksumPrefix, sha256.Sum256([]byte(content)), skillChecksumSuffix)
}

func skillTargets(agents []string) ([]SkillStatus, error) {
	for _, agent := range agents {
		if !slices.Contains(SkillAgents, agent) {
			return nil, domain.NewError(
				domain.ErrCodeInvalidInput,
				fmt.Sprintf("unknown agent %q", agent),
				"Use one of: "+strings.Join(SkillAgents, ", ")+".",
			)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home dir: %w", err)
	}
	claudeDir := strings.TrimSpace(os.Getenv(claudeConfigDirEnv))
	if claudeDir == "" {
		claudeDir = filepath.Join(home, ".claude")
	}

	var targets []SkillStatus
	for _, target := range []SkillStatus{
		{Agents: []string{"codex", "opencode", "agy"}, Path: filepath.Join(home, ".agents", "skills", skillDirName, skillFileName)},
		{Agents: []string{"claude"}, Path: filepath.Join(claudeDir, "skills", skillDirName, skillFileName)},
	} {
		if len(agents) == 0 || slices.ContainsFunc(target.Agents, func(a string) bool { return slices.Contains(agents, a) }) {
			targets = append(targets, target)
		}
	}
	return targets, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
