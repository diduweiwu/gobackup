package model

import (
	"os"
	"path/filepath"
	"strings"
)

// Paths the app stores may start with "~": the user's home. A list that
// carries such a path to another computer names the home of the user
// there, whatever their account is called.

// ExpandHome writes a stored path as the path it is on this computer: "~"
// becomes the home of its user, the rest is left as it is. What a list
// stores is folded with "/" whatever the system, as it may be read again
// on another one; a "~" folded with "\" is taken all the same, so lists
// written before still open.
func ExpandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == "~" {
		return filepath.Clean(home)
	}
	return filepath.Join(home, path[2:])
}

// HomePath writes an absolute path that is in this computer's home below
// "~", so a list can carry it to another computer, whose user has another
// name. A path out of the home is left as it is. What follows the fold is
// written with "/", so the other computer reads it whatever system it runs.
func HomePath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	home = filepath.Clean(home)
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + strings.ReplaceAll(path[len(home):], string(filepath.Separator), "/")
	}
	return path
}
