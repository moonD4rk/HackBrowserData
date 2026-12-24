package browsertest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

// ZipDir packs every file under dir into archivePath, the way an archive carries a restore's data.
func ZipDir(t *testing.T, dir, archivePath string) {
	t.Helper()
	archive, err := zipfile.Create(archivePath)
	require.NoError(t, err)
	defer archive.Close()
	require.NoError(t, archive.AddDir(context.Background(), "", dir))
	require.NoError(t, archive.Commit(context.Background()))
}
