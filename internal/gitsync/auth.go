package gitsync

import (
	"fmt"
	"os"
	"strings"

	"github.com/hungtrd/lazytodo/internal/repository"
)

const (
	AuthSSH   = "ssh"
	AuthToken = "token"

	DefaultTokenEnv  = "LAZYTODO_GIT_TOKEN"
	DefaultTokenUser = "x-access-token"

	childTokenEnv = "LAZYTODO_GIT_TOKEN"
	childUserEnv  = "LAZYTODO_GIT_USER"
)

// credentialHelper feeds the token to git without ever writing it to disk or argv.
const credentialHelper = `!f() { echo "username=${` + childUserEnv + `}"; echo "password=${` + childTokenEnv + `}"; }; f`

// Auth resolves how git should authenticate for a given remote.
type Auth struct {
	Mode      string
	TokenUser string
	TokenEnv  string
	token     string
}

func NewAuth(cfg repository.GitSync, remoteURL string) Auth {
	mode := strings.TrimSpace(strings.ToLower(cfg.Auth))
	if mode == "" {
		mode = inferAuthMode(remoteURL)
	}
	tokenEnv := cfg.TokenEnv
	if tokenEnv == "" {
		tokenEnv = DefaultTokenEnv
	}
	tokenUser := cfg.TokenUser
	if tokenUser == "" {
		tokenUser = DefaultTokenUser
	}
	auth := Auth{Mode: mode, TokenUser: tokenUser, TokenEnv: tokenEnv}
	if mode == AuthToken {
		auth.token = strings.TrimSpace(os.Getenv(tokenEnv))
	}
	return auth
}

func inferAuthMode(remoteURL string) string {
	url := strings.TrimSpace(strings.ToLower(remoteURL))
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		return AuthToken
	}
	return AuthSSH
}

func (a Auth) HasToken() bool { return a.token != "" }

func (a Auth) Check() error {
	if a.Mode == AuthToken && a.token == "" {
		return fmt.Errorf(
			"%s is not set; export a personal access token before syncing over HTTPS, "+
				"or use an SSH remote instead", a.TokenEnv)
	}
	return nil
}

// Args returns the git -c flags for network commands only.
func (a Auth) Args() []string {
	if a.Mode != AuthToken || a.token == "" {
		return nil
	}
	return []string{"-c", "credential.helper=", "-c", "credential.helper=" + credentialHelper}
}

// LocalEnv returns the environment for local git commands (commit, merge, status).
// It deliberately omits the token so local hooks and merge drivers never see it.
func (a Auth) LocalEnv() []string {
	return []string{"GIT_TERMINAL_PROMPT=0"}
}

// Env returns the extra environment for network git commands (fetch, push, clone,
// ls-remote). The token travels here rather than in argv or on disk.
func (a Auth) Env() []string {
	env := []string{"GIT_TERMINAL_PROMPT=0"}
	if a.Mode == AuthToken && a.token != "" {
		env = append(env,
			childTokenEnv+"="+a.token,
			childUserEnv+"="+a.TokenUser,
		)
	}
	return env
}

// Scrub removes the token from text that is about to be logged or shown.
func (a Auth) Scrub(text string) string {
	if a.token == "" {
		return text
	}
	return strings.ReplaceAll(text, a.token, "***")
}

// Describe renders the auth mode for `sync status` without leaking the token.
func (a Auth) Describe() string {
	if a.Mode != AuthToken {
		return AuthSSH
	}
	state := "not set"
	if a.token != "" {
		state = "set"
	}
	return fmt.Sprintf("token (%s: %s)", a.TokenEnv, state)
}
