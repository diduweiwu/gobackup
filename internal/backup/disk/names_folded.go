//go:build darwin || ios || windows

package disk

import "strings"

// FoldPath writes a path in lower case, as the disks of macOS and of
// Windows tell names apart: they keep one spelling of a name, whatever its
// case, so two that differ in it alone are one.
func FoldPath(path string) string { return strings.ToLower(path) }
