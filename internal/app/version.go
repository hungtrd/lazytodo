package app

import (
	"runtime"
	"runtime/debug"
)

// BuildInfo carries resolved version and toolchain metadata for CLI and TUI display.
type BuildInfo struct {
	Version  string `json:"version"`
	Commit   string `json:"commit,omitempty"`
	Built    string `json:"built,omitempty"`
	Go       string `json:"go"`
	Platform string `json:"platform"`
}

// ResolveBuildInfo combines an ldflags-injected version string with Go's embedded
// module build info.
func ResolveBuildInfo(ldflagsVersion string, info *debug.BuildInfo, ok bool) BuildInfo {
	resolved := BuildInfo{
		Version:  ldflagsVersion,
		Go:       runtime.Version(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
	}
	if !ok || info == nil {
		return resolved
	}
	if resolved.Version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		resolved.Version = info.Main.Version
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.time":
			resolved.Built = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if revision != "" {
		if len(revision) > 7 {
			revision = revision[:7]
		}
		resolved.Commit = revision
		if modified == "true" {
			resolved.Commit += "-dirty"
		}
	}
	return resolved
}

// ShortLabel returns a compact display label like "v0.2.0 (1d14be3)".
func (b BuildInfo) ShortLabel() string {
	v := b.Version
	if v == "" {
		v = "dev"
	}
	if b.Commit != "" {
		return v + " (" + b.Commit + ")"
	}
	return v
}
