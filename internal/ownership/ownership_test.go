package ownership

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTarget(t *testing.T) {
	lookup := func(values map[string]string) func(string) string {
		return func(key string) string {
			return values[key]
		}
	}
	tests := []struct {
		name         string
		effectiveUID int
		values       map[string]string
		wantUserID   int
		wantGroupID  int
		wantOK       bool
	}{
		{"not root", 1000, map[string]string{"SUDO_UID": "501", "SUDO_GID": "20"}, 0, 0, false},
		{"root without sudo", 0, nil, 0, 0, false},
		{"missing uid", 0, map[string]string{"SUDO_GID": "20"}, 0, 0, false},
		{"missing gid", 0, map[string]string{"SUDO_UID": "501"}, 0, 0, false},
		{"invalid uid", 0, map[string]string{"SUDO_UID": "abc", "SUDO_GID": "20"}, 0, 0, false},
		{"negative gid", 0, map[string]string{"SUDO_UID": "501", "SUDO_GID": "-1"}, 0, 0, false},
		{"overflowing uid", 0, map[string]string{"SUDO_UID": "999999999999999999999", "SUDO_GID": "20"}, 0, 0, false},
		{"sudo user", 0, map[string]string{"SUDO_UID": "501", "SUDO_GID": "20"}, 501, 20, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			userID, groupID, ok := target(test.effectiveUID, lookup(test.values))
			assert.Equal(t, test.wantUserID, userID)
			assert.Equal(t, test.wantGroupID, groupID)
			assert.Equal(t, test.wantOK, ok)
		})
	}
}

func TestAdopt(t *testing.T) {
	lookup := func(key string) string {
		return map[string]string{"SUDO_UID": "501", "SUDO_GID": "20"}[key]
	}
	t.Run("not root", func(t *testing.T) {
		called, warned := false, false
		adopt("results/history.csv", func() int { return 1000 }, lookup, func(int, int) error {
			called = true
			return nil
		}, func(string, ...any) {
			warned = true
		})
		assert.False(t, called)
		assert.False(t, warned)
	})

	t.Run("root under sudo", func(t *testing.T) {
		called, warned := false, false
		adopt("results/history.csv", func() int { return 0 }, lookup, func(userID, groupID int) error {
			called = true
			assert.Equal(t, 501, userID)
			assert.Equal(t, 20, groupID)
			return nil
		}, func(string, ...any) {
			warned = true
		})
		assert.True(t, called)
		assert.False(t, warned)
	})

	t.Run("handover failure only warns", func(t *testing.T) {
		transferErr := errors.New("operation not permitted")
		var warnings []string
		adopt("results/history.csv", func() int { return 0 }, lookup, func(userID, groupID int) error {
			assert.Equal(t, 501, userID)
			assert.Equal(t, 20, groupID)
			return transferErr
		}, func(format string, args ...any) {
			warnings = append(warnings, fmt.Sprintf(format, args...))
		})
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "results/history.csv")
		assert.Contains(t, warnings[0], "501:20")
		assert.Contains(t, warnings[0], transferErr.Error())
	})
}

func TestMkdirAllAdoptsOnlyCreatedDirectories(t *testing.T) {
	base := t.TempDir()
	existing := filepath.Join(base, "existing")
	require.NoError(t, os.Mkdir(existing, 0o750))
	path := filepath.Join(existing, "one", "two")
	var adopted []string
	require.NoError(t, mkdirAll(path, 0o750, func(dir string) {
		adopted = append(adopted, dir)
	}))
	assert.DirExists(t, path)
	assert.Equal(t, []string{filepath.Join(existing, "one"), path}, adopted)

	adopted = nil
	require.NoError(t, mkdirAll(path, 0o750, func(dir string) {
		adopted = append(adopted, dir)
	}))
	assert.Empty(t, adopted)
}

func TestMkdirAllRejectsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	for _, target := range []string{path, filepath.Join(path, "child")} {
		adopted := false
		require.Error(t, mkdirAll(target, 0o750, func(string) {
			adopted = true
		}))
		assert.False(t, adopted)
	}
}
