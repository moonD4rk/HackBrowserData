package sudo

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestInvoker_NobodyUnlessRoot covers "sudo -u other": its SUDO_UID names a user a non-root process cannot chown to.
func TestInvoker_NobodyUnlessRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needs a process that is not root")
	}
	t.Setenv("SUDO_UID", "501")
	t.Setenv("SUDO_GID", "20")

	assert.Nil(t, Invoker())
}
