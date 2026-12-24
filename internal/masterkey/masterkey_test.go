package masterkey

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLookup counts its calls, so tests can tell which lookups ran.
type fakeLookup struct {
	version Version
	key     []byte
	err     error
	calls   int
}

func newLookups(fakes ...*fakeLookup) []lookup {
	lookups := make([]lookup, 0, len(fakes))
	for _, fake := range fakes {
		fake := fake
		lookups = append(lookups, lookup{version: fake.version, place: "fake", find: func() ([]byte, error) {
			fake.calls++
			return fake.key, fake.err
		}})
	}
	return lookups
}

var (
	v10Key = bytes.Repeat([]byte{0x10}, 32)
	v11Key = bytes.Repeat([]byte{0x11}, 32)
	v20Key = bytes.Repeat([]byte{0x20}, 32)
)

func TestRetrieveAll_OneKeyPerVersion(t *testing.T) {
	tests := []struct {
		name    string
		lookups []*fakeLookup
		want    Set
	}{
		{
			name:    "Windows shape: v10 and v20",
			lookups: []*fakeLookup{{version: V10, key: v10Key}, {version: V20, key: v20Key}},
			want:    Set{V10: v10Key, V20: v20Key},
		},
		{
			name:    "Linux shape: v10 and v11",
			lookups: []*fakeLookup{{version: V10, key: v10Key}, {version: V11, key: v11Key}},
			want:    Set{V10: v10Key, V11: v11Key},
		},
		{
			name:    "macOS shape: v10 only",
			lookups: []*fakeLookup{{version: V10, key: v10Key}},
			want:    Set{V10: v10Key},
		},
		{
			name:    "no lookups",
			lookups: nil,
			want:    Set{},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			retrieval := retrieveAll(newLookups(testCase.lookups...))
			require.NoError(t, retrieval.Err)
			assert.Equal(t, testCase.want, retrieval.Keys)
		})
	}
}

func TestRetrieveAll_FirstKeyWinsAndStopsTheVersion(t *testing.T) {
	failing := &fakeLookup{version: V10, err: errors.New("needs root")}
	winner := &fakeLookup{version: V10, key: v10Key}
	later := &fakeLookup{version: V10, key: bytes.Repeat([]byte{0xFF}, 16)}

	retrieval := retrieveAll(newLookups(failing, winner, later))
	require.NoError(t, retrieval.Err, "a lookup that failed before a later one succeeded is not an error")
	assert.Equal(t, Set{V10: v10Key}, retrieval.Keys)
	assert.Equal(t, []int{1, 1, 0}, []int{failing.calls, winner.calls, later.calls})
}

func TestRetrieveAll_VersionsAreIndependent(t *testing.T) {
	failedV20 := &fakeLookup{version: V20, err: errors.New("abe: inject failed")}
	retrieval := retrieveAll(newLookups(
		&fakeLookup{version: V10, key: v10Key},
		failedV20,
	))
	require.Error(t, retrieval.Err)
	assert.Contains(t, retrieval.Err.Error(), "v20: abe: inject failed")
	assert.Equal(t, Set{V10: v10Key}, retrieval.Keys, "a v20 failure keeps the v10 key")
}

func TestRetrieveAll_ErrorOnlyWhenEveryLookupFails(t *testing.T) {
	first := errors.New("keychain: not found")
	second := errors.New("security command: denied")
	retrieval := retrieveAll(newLookups(
		&fakeLookup{version: V10, err: first},
		&fakeLookup{version: V10, err: second},
	))
	require.Error(t, retrieval.Err)
	require.ErrorIs(t, retrieval.Err, first)
	require.ErrorIs(t, retrieval.Err, second)
}

func TestRetrieveAll_NotApplicableIsSilent(t *testing.T) {
	retrieval := retrieveAll(newLookups(
		&fakeLookup{version: V10, err: errNotApplicable},
		&fakeLookup{version: V20, err: errNotApplicable},
		&fakeLookup{version: V11},
	))
	require.NoError(t, retrieval.Err)
	assert.Empty(t, retrieval.Keys)
}
