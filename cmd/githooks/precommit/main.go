// Package main runs the needed checks for a commit.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

var pathToLinters = map[string][]string{
	"cmd/**":                  {"go-lint"},
	"cmd/licences/**":         {"license-check"},
	"frontend/**":             {"frontend-lint"},
	"frontend/package.json":   {"license-check"},
	"frontend/pnpm-lock.yaml": {"license-check"},
	"frontend/scripts/**":     {"license-check"},
	"go.mod":                  {"go-lint", "license-check"},
	"go.sum":                  {"license-check"},
	"internal/**":             {"go-lint"},
	"internal/licences/**":    {"license-check"},
}

// generatedDirs are the directories `make generate` writes: the Wails
// bindings of the Go services, the compiled translations and the list of
// licenses. They are gitignored, so they must never be committed.
var generatedDirs = []string{"frontend/bindings/", "frontend/src/generated/"}

func main() {
	checkBranch()
	checkGenerated()
	runLinters()
}

func checkBranch() {
	fmt.Fprintln(os.Stdout, "\n>> Checking the branch")
	branch := strings.TrimSpace(git("rev-parse", "--abbrev-ref", "HEAD"))
	if branch == "main" || branch == "next" {
		fmt.Fprintf(
			os.Stderr,
			"⚠️  Committing on %s is not allowed: every change goes through a pull request.\n",
			branch,
		)
		fmt.Fprintln(os.Stderr, "Move your work to a branch with: git switch -c <branch>")
		os.Exit(1)
	}
	fmt.Fprintf(os.Stdout, "👍  Committing on %s\n", branch)
}

func checkGenerated() {
	fmt.Fprintln(os.Stdout, "\n>> Checking for generated files")
	// Added, copied, modified or renamed only: removing a generated file
	// from the index is allowed.
	out := git("diff", "--cached", "--name-only", "--diff-filter=ACMR")
	var found []string
	for line := range strings.SplitSeq(out, "\n") {
		file := strings.TrimSpace(line)
		if file == "" {
			continue
		}
		for _, dir := range generatedDirs {
			if strings.HasPrefix(file, dir) {
				found = append(found, file)
				break
			}
		}
	}
	if len(found) == 0 {
		fmt.Fprintln(os.Stdout, "👍  No generated files committed")
		return
	}
	fmt.Fprintln(os.Stderr, "⚠️  Generated files must not be committed, `make generate` rebuilds them:")
	for _, file := range found {
		fmt.Fprintf(os.Stderr, "    %s\n", file)
	}
	fmt.Fprintln(os.Stderr, "Unstage them with: git rm --cached <file>")
	os.Exit(1)
}

func runLinters() {
	fmt.Fprintln(os.Stdout, "\n>> Running required linters")
	neededLinters := getNeededLinters()
	if len(neededLinters) != 0 {
		runMake(neededLinters...)
	}
	fmt.Fprintf(os.Stdout, "👍  Linters [%s] success\n", strings.Join(neededLinters, ", "))
}

func getNeededLinters() []string {
	linters := make([]string, 0)
	for _, file := range getChangedFiles() {
		for glob, fileLinters := range pathToLinters {
			matches, err := doublestar.PathMatch(glob, file)
			if err != nil {
				fmt.Fprintf(
					os.Stderr,
					"⚠️  Failed matching glob pattern '%s' to file '%s': %s\n",
					glob,
					file,
					err.Error(),
				)
				os.Exit(1)
			}
			if matches {
				for _, linter := range fileLinters {
					if !slices.Contains(linters, linter) {
						linters = append(linters, linter)
					}
				}
			}
		}
	}
	return linters
}

func git(args ...string) string {
	git, err := exec.LookPath("git")
	if err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  Failed to get git path: %s\n", err.Error())
		os.Exit(1)
	}

	//nolint:noctx // It's ok for a tool.
	out, err := exec.Command(git, args...).Output()
	if err != nil {
		//nolint:errorlint // Error is not wrapped
		if exitError, ok := err.(*exec.ExitError); ok {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to run git command: %s\n%s\n", err.Error(), string(exitError.Stderr))
		} else {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to run git command: %s\n%s\n", err.Error(), string(out))
		}
		os.Exit(1)
	}
	return string(out)
}

func runMake(targets ...string) {
	cmdPath, err := exec.LookPath("make")
	if err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  Failed to get make path: %s\n", err.Error())
		os.Exit(1)
	}
	cores := runtime.NumCPU()
	if cores > 1 {
		cores--
	}
	args := []string{"-j", strconv.Itoa(cores)}
	args = append(args, targets...)

	//nolint:noctx // It's ok for a tool.
	cmd := exec.Command(cmdPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err = cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  Failed to run make command: %s\n", err.Error())
		os.Exit(1)
	}
}

func getChangedFiles() []string {
	files := make([]string, 0)
	for line := range strings.SplitSeq(git("diff", "--cached", "--name-only"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}
