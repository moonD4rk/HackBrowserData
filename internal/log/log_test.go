package log

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	SetOutput(&buffer)
	t.Cleanup(func() {
		SetOutput(os.Stderr)
		verbose.Store(false)
	})
	return &buffer
}

func TestInfofAndWarnf_LabelEachLine(t *testing.T) {
	buffer := captureLog(t)
	Infof("found %d", 2)
	Warnf("%s", "already ends its line\n")
	assert.Equal(t, "[INF] found 2\n[WRN] already ends its line\n", buffer.String())
}

func TestDebugf_LogsOnlyWhenVerbose(t *testing.T) {
	buffer := captureLog(t)
	Debugf("quiet")
	assert.Empty(t, buffer.String())

	SetVerbose()
	Debugf("row %d", 7)
	assert.Regexp(t, `^\[DBG\] log_test\.go:\d+: row 7\n$`, buffer.String(), "the line names the caller, not this package")
}

func TestWarnf_IndentsLaterLines(t *testing.T) {
	buffer := captureLog(t)
	Warnf("line1\nline2\nline3")
	assert.Equal(t, "[WRN] line1\n      line2\n      line3\n", buffer.String())
}
