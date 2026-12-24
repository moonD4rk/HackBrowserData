package masterkey

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var v10Key = bytes.Repeat([]byte{0x10}, 32)

func TestRetrievalAdd(t *testing.T) {
	t.Run("a key is kept", func(t *testing.T) {
		var retrieval Retrieval
		retrieval.Add(V10, v10Key, nil)
		require.NoError(t, retrieval.Err)
		assert.Equal(t, Set{V10: v10Key}, retrieval.Keys)
	})

	t.Run("errNotApplicable is silent", func(t *testing.T) {
		var retrieval Retrieval
		retrieval.Add(V11, nil, errNotApplicable)
		require.NoError(t, retrieval.Err)
		assert.Empty(t, retrieval.Keys)
	})

	t.Run("another error is recorded with its version", func(t *testing.T) {
		var retrieval Retrieval
		retrieval.Add(V20, nil, errors.New("inject failed"))
		require.ErrorContains(t, retrieval.Err, "v20: inject failed")
	})

	t.Run("one version failing keeps another version's key", func(t *testing.T) {
		var retrieval Retrieval
		retrieval.Add(V10, v10Key, nil)
		retrieval.Add(V20, nil, errors.New("inject failed"))
		assert.Equal(t, v10Key, retrieval.Keys[V10], "a v20 failure keeps the v10 key")
		require.ErrorContains(t, retrieval.Err, "v20")
	})
}
