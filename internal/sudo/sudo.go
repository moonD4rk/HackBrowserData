// Package sudo gives what a run under sudo creates to the user who ran sudo.
package sudo

import (
	"os"
	"strconv"
)

// GiveBack does nothing outside sudo. It never follows a symlink, and it tries every path before it returns the first
// failure, as one refusal rarely comes alone.
func GiveBack(paths ...string) error {
	uid, gid, ok := invoker()
	if !ok {
		return nil
	}
	var first error
	for _, path := range paths {
		if err := os.Lchown(path, uid, gid); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// invoker trusts SUDO_UID and SUDO_GID only as root: under "sudo -u other" they still name the user who ran sudo, to
// whom a process that is not root cannot give a file.
func invoker() (uid, gid int, ok bool) {
	uid, uidErr := strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, gidErr := strconv.Atoi(os.Getenv("SUDO_GID"))
	return uid, gid, os.Geteuid() == 0 && uidErr == nil && gidErr == nil
}
