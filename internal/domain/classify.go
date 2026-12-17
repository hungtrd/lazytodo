package domain

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

const (
	// SpaceNone is the reserved filter value matching unassigned tasks (Inbox).
	SpaceNone = "none"
	// SpaceAll is the reserved filter value matching tasks in any space.
	SpaceAll = "all"
)

// NormalizeSpace cleans and validates a task Space (e.g. "Work/IAM/" -> "work/iam").
// Empty string is valid and represents an unassigned task.
func NormalizeSpace(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(s, "//") {
		return "", NewError(
			ErrCodeInvalidInput,
			fmt.Sprintf("invalid space %q (consecutive slashes are not allowed)", raw),
			"Use lowercase letters, digits, '-', '_', and single '/' separators (e.g. work/iam).",
		)
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	if first, _, _ := strings.Cut(s, "/"); first == SpaceNone || first == SpaceAll {
		return "", NewError(
			ErrCodeInvalidInput,
			fmt.Sprintf("space name %q uses reserved root %q", s, first),
			"Choose a different space name (e.g. work, personal, home).",
		)
	}
	if err := validateSpaceSegments(s); err != nil {
		return "", err
	}
	return s, nil
}

// NormalizeSpaceFilter cleans and validates a --space filter value, allowing
// the reserved tokens "none" (unassigned) and "all" (unfiltered).
func NormalizeSpaceFilter(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(s, "//") {
		return "", NewError(
			ErrCodeInvalidInput,
			fmt.Sprintf("invalid space filter %q (consecutive slashes are not allowed)", raw),
			"Use lowercase letters, digits, '-', '_', and single '/' separators (e.g. work/iam).",
		)
	}
	s = strings.Trim(s, "/")
	if s == "" || s == SpaceAll {
		return "", nil
	}
	if s == SpaceNone {
		return SpaceNone, nil
	}
	if err := validateSpaceSegments(s); err != nil {
		return "", err
	}
	return s, nil
}

func validateSpaceSegments(s string) error {
	segments := strings.Split(s, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return NewError(
				ErrCodeInvalidInput,
				fmt.Sprintf("invalid space %q (empty or relative path segment)", s),
				"Use lowercase letters, digits, '-', '_', and '/' (e.g. work/iam).",
			)
		}
		if !isValidIdent(seg) {
			return NewError(
				ErrCodeInvalidInput,
				fmt.Sprintf("invalid space %q (allowed characters: a-z, 0-9, -, _, /)", s),
				"Use lowercase letters, digits, '-', '_', and '/' (e.g. work/iam).",
			)
		}
	}
	return nil
}

// MatchSpace reports whether taskSpace satisfies a normalized space filter.
// Prefix matching respects '/' boundaries: "work" matches "work" and "work/iam",
// but never "workshop".
func MatchSpace(taskSpace, filter string) bool {
	if filter == "" || filter == SpaceAll {
		return true
	}
	if filter == SpaceNone {
		return taskSpace == ""
	}
	return taskSpace == filter || strings.HasPrefix(taskSpace, filter+"/")
}

// NormalizeTag cleans and validates a single Tag (e.g. "#Bug" -> "bug").
func NormalizeTag(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	t = strings.TrimPrefix(t, "#")
	if t == "" || !isValidIdent(t) {
		return "", NewError(
			ErrCodeInvalidInput,
			fmt.Sprintf("invalid tag %q (allowed characters: a-z, 0-9, -, _)", raw),
			"Use lowercase letters, digits, '-', and '_' (e.g. bug, urgent).",
		)
	}
	return t, nil
}

// ParseTags splits comma-separated inputs, normalizes each tag, removes
// duplicates, and returns them sorted alphabetically.
func ParseTags(inputs []string) ([]string, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, len(inputs))
	for _, item := range inputs {
		for part := range strings.SplitSeq(item, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			tag, err := NormalizeTag(part)
			if err != nil {
				return nil, err
			}
			if _, ok := seen[tag]; ok {
				continue
			}
			seen[tag] = struct{}{}
			out = append(out, tag)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	sort.Strings(out)
	return out, nil
}

// HasAllTags reports whether taskTags contains every tag in required (AND logic).
func HasAllTags(taskTags, required []string) bool {
	for _, req := range required {
		if !slices.Contains(taskTags, req) {
			return false
		}
	}
	return true
}

func isValidIdent(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}
