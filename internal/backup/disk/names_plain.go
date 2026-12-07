//go:build !darwin && !ios && !windows

package disk

// FoldPath is the path as it is: the disks of the other systems, as Linux
// on its own file systems, tell a name in another case apart.
func FoldPath(path string) string { return path }
