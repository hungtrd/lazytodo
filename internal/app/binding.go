package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/gitsync"
	"github.com/hungtrd/lazytodo/internal/repository"
)

const SpaceEnv = "LAZYTODO_SPACE"

type BindingEntry struct {
	Dir   string `json:"dir"`
	Space string `json:"space"`
}

// BindingService manages machine-local directory-to-Space bindings stored in
// ~/.lazytodo/config.json.
type BindingService struct {
	configRepo repository.ConfigRepository
}

func NewBindingService(configRepo repository.ConfigRepository) *BindingService {
	return &BindingService{configRepo: configRepo}
}

// Bind associates dir (defaulting to the current git repo root, or cwd if not
// inside a git repo) with space.
func (s *BindingService) Bind(dir, space string) (BindingEntry, error) {
	normalizedSpace, err := domain.NormalizeSpace(space)
	if err != nil {
		return BindingEntry{}, err
	}
	if normalizedSpace == "" {
		return BindingEntry{}, domain.NewError(domain.ErrCodeInvalidInput, "space is required for bind", "Example: lazytodo bind work/iam")
	}
	targetDir, err := resolveBindTargetDir(dir)
	if err != nil {
		return BindingEntry{}, err
	}

	cfg, err := s.configRepo.Load()
	if err != nil {
		return BindingEntry{}, err
	}
	if cfg.Bindings == nil {
		cfg.Bindings = make(map[string]string)
	}
	cfg.Bindings[targetDir] = normalizedSpace
	if err := s.configRepo.Save(cfg); err != nil {
		return BindingEntry{}, err
	}
	return BindingEntry{Dir: targetDir, Space: normalizedSpace}, nil
}

// Unbind removes the binding for dir (defaulting to git root or cwd).
func (s *BindingService) Unbind(dir string) (string, error) {
	targetDir, err := resolveBindTargetDir(dir)
	if err != nil {
		return "", err
	}
	cfg, err := s.configRepo.Load()
	if err != nil {
		return "", err
	}
	if _, ok := cfg.Bindings[targetDir]; !ok {
		return "", domain.NewError(
			domain.ErrCodeNotFound,
			fmt.Sprintf("no binding found for %s", targetDir),
			"Run `lazytodo bindings` to inspect configured bindings.",
		)
	}
	delete(cfg.Bindings, targetDir)
	if err := s.configRepo.Save(cfg); err != nil {
		return "", err
	}
	return targetDir, nil
}

func (s *BindingService) List() ([]BindingEntry, error) {
	cfg, err := s.configRepo.Load()
	if err != nil {
		return nil, err
	}
	out := make([]BindingEntry, 0, len(cfg.Bindings))
	for dir, space := range cfg.Bindings {
		out = append(out, BindingEntry{Dir: dir, Space: space})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// ResolveHere walks up from cwd to find the nearest bound ancestor directory.
// It returns ErrCodeUnboundDirectory when nothing matches rather than guessing.
func (s *BindingService) ResolveHere(cwd string) (string, error) {
	if strings.TrimSpace(cwd) == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	abs, err := canonicalDir(cwd)
	if err != nil {
		return "", err
	}
	cfg, err := s.configRepo.Load()
	if err != nil {
		return "", err
	}
	if len(cfg.Bindings) == 0 {
		return "", domain.NewError(
			domain.ErrCodeUnboundDirectory,
			fmt.Sprintf("directory %q is not bound to any space", abs),
			"Run: lazytodo bind <space>",
		)
	}

	// Normalize stored keys so symlinked paths (like /var vs /private/var on macOS) match.
	normalized := make(map[string]string, len(cfg.Bindings))
	for k, v := range cfg.Bindings {
		if ck, err := canonicalDir(k); err == nil {
			normalized[ck] = v
		}
		normalized[filepath.Clean(k)] = v
	}

	cur := abs
	for {
		if space, ok := normalized[cur]; ok {
			return space, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", domain.NewError(
		domain.ErrCodeUnboundDirectory,
		fmt.Sprintf("directory %q is not bound to any space", abs),
		"Run: lazytodo bind <space>",
	)
}

func resolveBindTargetDir(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		// Prefer the git repository root when called with no explicit dir.
		if gitsync.Available() {
			if top, err := gitsync.NewRunner(cwd, gitsync.Auth{}).TopLevel(); err == nil && top != "" {
				return canonicalDir(top)
			}
		}
		return canonicalDir(cwd)
	}
	return canonicalDir(dir)
}

func canonicalDir(dir string) (string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(dir))
	if err != nil {
		return "", err
	}
	if realPath, err := filepath.EvalSymlinks(abs); err == nil {
		abs = realPath
	}
	return filepath.Clean(abs), nil
}
