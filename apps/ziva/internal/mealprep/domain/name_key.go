package domain

import "strings"

// NameKey is the key under which two names count as the same: trimmed and
// lowered in full, so names that differ only in case share it.
func NameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
