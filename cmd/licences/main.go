// Package main prints the Go modules compiled into the app and their
// licenses, by system, as JSON: `go run ./cmd/licences darwin linux`, from
// the repository's root. frontend/scripts/licenses.ts makes the app's
// whole list from it.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/busypeopleapp/desktop/internal/licences"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "licences: %s\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, systems []string) error {
	lists := make(map[string][]licences.Licence, len(systems))
	for _, system := range systems {
		list, err := licences.List(ctx, ".", system)
		if err != nil {
			return err
		}
		lists[system] = list
	}
	if err := json.NewEncoder(os.Stdout).Encode(lists); err != nil {
		return fmt.Errorf("write the list: %w", err)
	}
	return nil
}
