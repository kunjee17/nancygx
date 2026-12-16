// Command parity checks the pinned Nancy inventory. It exits nonzero on invalid data.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kunjee17/nancygx/internal/parity"
)

func run() error {
	root := flag.String("root", ".", "repository root")
	source := flag.String("source-tree", "", "optional extracted Nancy v2.0.0 tree for offline path audit")
	flag.Parse()
	b, err := os.ReadFile(filepath.Join(*root, "docs/reference/nancy-v2.json"))
	if err != nil {
		return err
	}
	var m parity.Manifest
	if err = json.Unmarshal(b, &m); err != nil {
		return err
	}
	return parity.Verify(m, *root, *source)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Nancy inventory valid; implementation completeness is tracked separately")
}
