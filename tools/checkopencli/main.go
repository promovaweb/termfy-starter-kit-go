// Checks that docs/opencli.json matches the command registry.
//
// Exits with 1 when the file is missing or out of date, reminding the caller
// to regenerate it with `make opencli`.
package main

import (
	"fmt"
	"os"

	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
)

func main() {
	doc := cli.GenerateOpenCLI(commands.Root())
	expected, err := cli.MarshalJSONIndent(doc)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to generate OpenCLI document: %v\n", err)
		os.Exit(1)
	}
	expected += "\n"

	currentBytes, err := os.ReadFile("docs/opencli.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "docs/opencli.json does not exist. Run: make opencli")
		os.Exit(1)
	}
	if string(currentBytes) != expected {
		fmt.Fprintln(os.Stderr, "docs/opencli.json is out of date. Run: make opencli")
		os.Exit(1)
	}
	fmt.Println("✓ docs/opencli.json matches the command registry")
}
