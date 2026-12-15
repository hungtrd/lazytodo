package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/hungtrd/lazytodo/internal/domain"
)

const AgentModeEnv = "LAZYTODO_AGENT_MODE"

// IsAgentMode reports whether the binary is running under the externally
// enforced agent guardrail (ADR 0010).
func IsAgentMode() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(AgentModeEnv)))
	return v == "1" || v == "true"
}

// CheckAgentAllowed rejects forbidden operations when LAZYTODO_AGENT_MODE=1.
func CheckAgentAllowed(action string) error {
	if !IsAgentMode() {
		return nil
	}
	return domain.NewError(
		domain.ErrCodeAgentModeForbidden,
		fmt.Sprintf("%s is disabled when %s=1", action, AgentModeEnv),
		"Ask the user to run this command outside agent mode.",
	)
}
