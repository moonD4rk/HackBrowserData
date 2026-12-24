package sudo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestGiveBack_NothingUnlessRoot covers "sudo -u other": its SUDO_UID names a user a non-root process cannot chown to.
func TestGiveBack_NothingUnlessRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needs a process that is not root")
	}
	t.Setenv("SUDO_UID", "501")
	t.Setenv("SUDO_GID", "20")

	assert.NoError(t, GiveBack(filepath.Join(t.TempDir(), "missing")), "a chown would have failed")
}
