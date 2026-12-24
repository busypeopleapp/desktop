package downloads_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/downloads"
)

type fixture struct {
	dir, temp string
	saved     []string
	opened    []string
	handler   http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{dir: filepath.Join(t.TempDir(), "Downloads"), temp: filepath.Join(t.TempDir(), "open")}
	d := downloads.New(downloads.Options{
		Dir:   f.dir,
		Temp:  f.temp,
		Saved: func(path string) { f.saved = append(f.saved, path) },
		Open: func(path string) error {
			f.opened = append(f.opened, path)
			return nil
		},
	})
	f.handler = d.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("the page"))
	}))
	return f
}

func (f *fixture) send(method, name, contentType, body string, open bool) *httptest.ResponseRecorder {
	q := url.Values{"name": {name}}
	if open {
		q.Set("open", "1")
	}
	r := httptest.NewRequest(method, downloads.Path+"?"+q.Encode(), strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

func TestDownloads(t *testing.T) {
	t.Run("kept in the Downloads folder, under a free name", func(t *testing.T) {
		f := newFixture(t)
		for range 3 {
			require.Equal(
				t,
				http.StatusNoContent,
				f.send(http.MethodPost, "report.pdf", "application/pdf", "%PDF", false).Code,
			)
		}
		assert.Equal(t, []string{
			filepath.Join(f.dir, "report.pdf"),
			filepath.Join(f.dir, "report (1).pdf"),
			filepath.Join(f.dir, "report (2).pdf"),
		}, f.saved)
		data, err := os.ReadFile(filepath.Join(f.dir, "report (1).pdf"))
		require.NoError(t, err)
		assert.Equal(t, "%PDF", string(data))
		assert.Empty(t, f.opened)
	})

	t.Run("never outside the folder", func(t *testing.T) {
		f := newFixture(t)
		require.Equal(
			t,
			http.StatusNoContent,
			f.send(http.MethodPost, "../../.ssh/authorized_keys", "", "x", false).Code,
		)
		require.Len(t, f.saved, 1)
		assert.Equal(t, f.dir, filepath.Dir(f.saved[0]))
	})

	t.Run("an export shown: opened from the temporary folder", func(t *testing.T) {
		f := newFixture(t)
		require.Equal(
			t,
			http.StatusNoContent,
			f.send(http.MethodPost, "Roadmap", "text/html; charset=utf-8", "<p>", true).Code,
		)
		assert.Equal(t, []string{filepath.Join(f.temp, "Roadmap.html")}, f.opened)
		assert.Empty(t, f.saved)
	})

	t.Run("only an export is opened", func(t *testing.T) {
		f := newFixture(t)
		for _, name := range []string{"run.command", "tool.app", "setup.exe", "script.sh"} {
			assert.Equal(t, http.StatusBadRequest, f.send(http.MethodPost, name, "", "x", true).Code, name)
		}
		assert.Empty(t, f.opened)
		assert.NoDirExists(t, f.temp)
	})

	t.Run("POST only; the page's files pass", func(t *testing.T) {
		f := newFixture(t)
		assert.Equal(t, http.StatusMethodNotAllowed, f.send(http.MethodGet, "a.txt", "", "", false).Code)
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/index.html", nil))
		assert.Equal(t, "the page", w.Body.String())
	})
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":                      "report.pdf",
		"a/b\\c:d.txt":                    "a-b-c-d.txt",
		"../../etc/passwd":                "-..-etc-passwd",
		".hidden":                         "hidden",
		"  spaced .  ":                    "spaced",
		"bell\a\x00.txt":                  "bell.txt",
		"":                                "download",
		"...":                             "download",
		strings.Repeat("é", 150) + ".zip": strings.Repeat("é", 98) + ".zip",
	} {
		assert.Equal(t, want, downloads.FileName(in, ""), in)
	}
	assert.Equal(t, "Roadmap.md", downloads.FileName("Roadmap", "text/markdown"))
	assert.Equal(t, "Roadmap.pdf", downloads.FileName("Roadmap", "application/pdf"))
	assert.Equal(t, "Roadmap", downloads.FileName("Roadmap", "application/x-nothing-known"))
	assert.Equal(t, "notes.txt", downloads.FileName("notes.txt", "application/pdf"), "its own extension kept")
}
