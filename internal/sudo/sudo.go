// Package sudo names the user who ran sudo, so a run as root can give them what it creates.
package sudo

import (
	"os"
	"strconv"
)

// User is the user who ran sudo; a nil User is a run outside sudo, which has nobody to give its output to.
type User struct {
	UID, GID int
}

// Invoker trusts SUDO_UID and SUDO_GID only as root: under "sudo -u other" they still name the user who ran sudo, to
// whom a process that is not root cannot give a file.
func Invoker() *User {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if err != nil {
		return nil
	}
	gid, err := strconv.Atoi(os.Getenv("SUDO_GID"))
	if err != nil {
		return nil
	}
	return &User{UID: uid, GID: gid}
}

// Chown never follows a symlink. It tries every path and returns the first failure, as one refusal rarely comes alone.
func (u *User) Chown(paths ...string) error {
	if u == nil {
		return nil
	}
	var first error
	for _, path := range paths {
		if err := os.Lchown(path, u.UID, u.GID); err != nil && first == nil {
			first = err
		}
	}
	return first
}
