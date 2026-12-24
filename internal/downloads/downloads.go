// Package downloads saves the files the pages download. A webview saves
// nothing by itself (WKWebView needs a download delegate, which Wails
// doesn't have), so the page sends a download's bytes to Go through the
// app's asset server (Path), and Go saves them in the Downloads folder, as
// a browser does, or opens them with the system's app for their type (an
// export shown rather than kept).
package downloads

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Path is where the page sends a download: POST, the file's bytes as the
// body, its type as Content-Type, ?name= its name, and open=1 to open it
// rather than keep it.
const Path = "/_busypeople/download"

// MaxSize is the largest file taken.
const MaxSize = 4 << 30

// maxName is the longest name kept, in bytes, its extension included.
const maxName = 200

// Viewable are the extensions a file opened rather than kept may have: the
// exports a browser would show (a page as PDF, HTML or Markdown, a text).
var Viewable = []string{".pdf", ".html", ".htm", ".md", ".markdown", ".txt"}

// Options are what Downloads works with.
type Options struct {
	// Dir is where downloads are kept (DefaultDir).
	Dir string
	// Temp is where files opened rather than kept go.
	Temp string
	// Saved is told about a file kept, Open opens one shown.
	Saved func(path string)
	Open  func(path string) error
	Log   *slog.Logger
}

// Downloads saves the pages' downloads.
type Downloads struct {
	o Options
}

// New makes it.
func New(o Options) *Downloads {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Downloads{o: o}
}

// Middleware answers Path in the app's asset server, before the page's
// files.
func (d *Downloads) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != Path {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		status, err := d.save(r)
		if err != nil {
			// The name only: never where it came from.
			d.o.Log.WarnContext(r.Context(), "failed to save a download", "error", err)
			http.Error(w, err.Error(), status)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// ErrNotViewable is a file asked to be opened that isn't an export a
// browser would show.
var ErrNotViewable = errors.New("not a file to open")

// ErrTooLarge is a file over MaxSize.
var ErrTooLarge = errors.New("file too large")

// save saves a request's file and tells or opens it.
func (d *Downloads) save(r *http.Request) (int, error) {
	name := FileName(r.URL.Query().Get("name"), r.Header.Get("Content-Type"))
	open := r.URL.Query().Get("open") == "1"
	dir, perm := d.o.Dir, os.FileMode(0o644)
	if open {
		if !viewable(name) {
			return http.StatusBadRequest, fmt.Errorf("%w: %s", ErrNotViewable, name)
		}
		dir, perm = d.o.Temp, 0o600
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return http.StatusInternalServerError, err
	}
	f, err := create(dir, name, perm)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, MaxSize+1))
	if errClose := f.Close(); err == nil {
		err = errClose
	}
	if err == nil && n > MaxSize {
		err = ErrTooLarge
	}
	if err != nil {
		_ = os.Remove(f.Name())
		if errors.Is(err, ErrTooLarge) {
			return http.StatusRequestEntityTooLarge, err
		}
		return http.StatusInternalServerError, err
	}
	markDownloaded(f.Name())
	if open {
		d.o.Log.InfoContext(r.Context(), "download opened", "name", filepath.Base(f.Name()))
		if d.o.Open != nil {
			if err = d.o.Open(f.Name()); err != nil {
				return http.StatusInternalServerError, err
			}
		}
		return http.StatusNoContent, nil
	}
	d.o.Log.InfoContext(r.Context(), "download saved", "name", filepath.Base(f.Name()))
	finished(f.Name())
	if d.o.Saved != nil {
		d.o.Saved(f.Name())
	}
	return http.StatusNoContent, nil
}

// FileName is a name fit to save a download under: no folder, no control
// character, no leading dot, at most maxName bytes, "download" when
// nothing is left, with an extension from its type when it has none.
func FileName(name, contentType string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == '\\' || r == ':':
			return '-'
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	name = strings.TrimRight(name, ". ")
	if name == "" {
		name = "download"
	}
	if filepath.Ext(name) == "" {
		name += extension(contentType)
	}
	if len(name) > maxName {
		ext := filepath.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		base := name[:maxName-len(ext)]
		for !utf8.ValidString(base) {
			base = base[:len(base)-1]
		}
		name = base + ext
	}
	return name
}

// extension is a type's usual extension, empty when unknown.
func extension(contentType string) string {
	t, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	switch t {
	case "application/pdf":
		return ".pdf"
	case "text/html":
		return ".html"
	case "text/markdown":
		return ".md"
	case "text/plain":
		return ".txt"
	}
	if exts, _ := mime.ExtensionsByType(t); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

func viewable(name string) bool {
	return slices.Contains(Viewable, strings.ToLower(filepath.Ext(name)))
}

// create makes a new file in dir under name, or name (1), name (2)... when
// it is taken.
func create(dir, name string, perm os.FileMode) (*os.File, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := range 1000 {
		candidate := name
		if i > 0 {
			candidate = base + " (" + strconv.Itoa(i) + ")" + ext
		}
		// candidate is a FileName: no folder in it.
		f, err := os.OpenFile( //nolint:gosec // see above
			filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm,
		)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return f, err
	}
	return nil, fmt.Errorf("no free name for %s", name)
}
