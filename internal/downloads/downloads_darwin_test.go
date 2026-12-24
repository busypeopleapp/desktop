//go:build darwin

package downloads_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestDownloads_Quarantined(t *testing.T) {
	f := newFixture(t)
	require.Equal(t, http.StatusNoContent, f.send(http.MethodPost, "tool.zip", "", "PK", false).Code)
	buf := make([]byte, 256)
	n, err := unix.Getxattr(filepath.Join(f.dir, "tool.zip"), "com.apple.quarantine", buf)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(buf[:n]), "0083;"))
	assert.True(t, strings.HasSuffix(string(buf[:n]), ";BusyPeople;"))
}
