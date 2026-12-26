// Package licences lists the Go modules compiled into the app, with their
// licenses' texts: the Go part of the app's Licenses page. The app itself
// doesn't use it: frontend/scripts/licenses.ts does, through cmd/licences.
package licences

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/go-licenses/v2/licenses"
)

const (
	app = "./cmd/busypeople"
	// tags are the release builds' (build/release.sh).
	tags = "production,devtools"
	// ours is the module path of BusyPeople's other Go modules.
	ours = "busypeople.tech/"

	amd64 = "amd64"
	arm64 = "arm64"
)

// ErrUnknownSystem is a system the app isn't built for.
var ErrUnknownSystem = errors.New("unknown system")

// Licence is a third-party package and its license, as the page takes it
// (ILicence of @busypeople/lib).
type Licence struct {
	// Licence is its SPDX identifier, or several joined with AND; empty
	// when no license was recognized.
	Licence      string `json:"licence"`
	Modification string `json:"modification"`
	Name         string `json:"name"`
	Source       string `json:"source"`
	// Text is its license and notice files; empty when it has none.
	Text    string `json:"text"`
	Version string `json:"version"`
}

// target is a platform the app is released for.
type target struct {
	arch string
	cgo  string
}

// module and goPackage are go list's.
type module struct {
	Dir     string `json:"Dir"`
	Main    bool   `json:"Main"`
	Path    string `json:"Path"`
	Version string `json:"Version"`
}

type goPackage struct {
	Dir   string `json:"Dir"`
	Error *struct {
		Err string `json:"Err"`
	} `json:"Error"`
	ImportPath string  `json:"ImportPath"`
	Module     *module `json:"Module"`
}

// List is what the app built for a system (GOOS) contains, on every
// architecture it is released for: Go itself (its runtime and standard
// library), then the modules, sorted by name. A folder of a module with a
// license of its own is an entry of its own. dir is the repository's root.
// It needs neither the system nor its C compiler.
func List(ctx context.Context, dir, system string) ([]Licence, error) {
	targets, ok := map[string][]target{
		"darwin":  {{arch: amd64, cgo: "1"}, {arch: arm64, cgo: "1"}},
		"linux":   {{arch: amd64, cgo: "1"}, {arch: arm64, cgo: "1"}},
		"windows": {{arch: amd64, cgo: "0"}},
	}[system]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSystem, system)
	}
	classifier, err := licenses.NewClassifier()
	if err != nil {
		return nil, fmt.Errorf("load the known licenses: %w", err)
	}

	found := map[string]Licence{}
	for _, t := range targets {
		pkgs, listErr := packages(ctx, dir, system, t)
		if listErr != nil {
			return nil, listErr
		}
		for _, pkg := range pkgs {
			if err = add(found, classifier, pkg); err != nil {
				return nil, err
			}
		}
	}

	golang, err := goItself(ctx, dir)
	if err != nil {
		return nil, err
	}
	list := []Licence{golang}
	for _, licence := range found {
		list = append(list, licence)
	}
	slices.SortFunc(list, func(a, b Licence) int { return strings.Compare(a.Name, b.Name) })
	return list, nil
}

// packages are the third-party packages compiled into the app.
func packages(ctx context.Context, dir, system string, t target) ([]goPackage, error) {
	// -e: the page's folder, which the app embeds, may not be built yet.
	out, err := goCommand(ctx, dir,
		[]string{"GOOS=" + system, "GOARCH=" + t.arch, "CGO_ENABLED=" + t.cgo},
		"list", "-e", "-deps", "-tags", tags, "-json=Dir,Error,ImportPath,Module", app)
	if err != nil {
		return nil, err
	}
	var pkgs []goPackage
	for decoder := json.NewDecoder(bytes.NewReader(out)); ; {
		var pkg goPackage
		if err = decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("read go list: %w", err)
		}
		main := pkg.Module != nil && pkg.Module.Main
		if pkg.Error != nil && !main {
			return nil, fmt.Errorf("go list %s: %s", pkg.ImportPath, pkg.Error.Err)
		}
		// No module: the standard library.
		if pkg.Module == nil || main || strings.HasPrefix(pkg.Module.Path, ours) {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
}

// add adds the license that covers a package: the nearest one, from its
// folder up to its module's.
func add(found map[string]Licence, classifier licenses.Classifier, pkg goPackage) error {
	candidates, err := licenses.FindCandidates(pkg.Dir, pkg.Module.Dir)
	if err != nil {
		return fmt.Errorf("find the license of %s: %w", pkg.ImportPath, err)
	}
	entry := Licence{
		Name:    pkg.Module.Path,
		Source:  "https://pkg.go.dev/" + pkg.Module.Path + "@" + pkg.Module.Version,
		Version: strings.TrimPrefix(pkg.Module.Version, "v"),
	}
	for _, file := range candidates {
		covered, relErr := filepath.Rel(pkg.Module.Dir, filepath.Dir(file))
		if relErr != nil {
			return fmt.Errorf("locate %s: %w", file, relErr)
		}
		name := path.Join(pkg.Module.Path, filepath.ToSlash(covered))
		if _, ok := found[name]; ok {
			return nil
		}
		identified, idErr := classifier.Identify(file)
		if idErr != nil {
			return fmt.Errorf("identify %s: %w", file, idErr)
		}
		if len(identified) == 0 {
			continue
		}
		ids := make([]string, 0, len(identified))
		for _, license := range identified {
			ids = append(ids, license.Name)
		}
		slices.Sort(ids)
		entry.Name = name
		entry.Licence = strings.Join(ids, " AND ")
		if entry.Text, err = texts(filepath.Dir(file), file); err != nil {
			return err
		}
		break
	}
	found[entry.Name] = entry
	return nil
}

// goItself is Go's runtime and standard library, in every Go program.
func goItself(ctx context.Context, dir string) (Licence, error) {
	out, err := goCommand(ctx, dir, nil, "env", "-json", "GOROOT", "GOVERSION")
	if err != nil {
		return Licence{}, err
	}
	var env struct {
		Root    string `json:"GOROOT"`
		Version string `json:"GOVERSION"`
	}
	if err = json.Unmarshal(out, &env); err != nil {
		return Licence{}, fmt.Errorf("read go env: %w", err)
	}
	text, err := texts(env.Root, filepath.Join(env.Root, "LICENSE"))
	if err != nil {
		return Licence{}, err
	}
	return Licence{
		Licence: "BSD-3-Clause",
		Name:    "Go",
		Source:  "https://go.dev",
		Text:    text,
		Version: strings.TrimPrefix(env.Version, "go"),
	}, nil
}

var legalFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|patents)([.-]|$)`)

// texts joins the license file, then the folder's others and its notices.
func texts(dir, license string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read the licenses: %w", err)
	}
	files := []string{license}
	for _, entry := range entries {
		file := filepath.Join(dir, entry.Name())
		if !entry.IsDir() && file != license && legalFile.MatchString(entry.Name()) {
			files = append(files, file)
		}
	}
	parts := make([]string, 0, len(files))
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		if readErr != nil {
			return "", fmt.Errorf("read a license: %w", readErr)
		}
		parts = append(parts, strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")))
	}
	return strings.Join(parts, "\n\n"), nil
}

func goCommand(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
