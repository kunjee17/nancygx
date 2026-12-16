package parity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFeatureInventory validates inventory contracts, separately from feature behavior.
func TestFeatureInventory(t *testing.T) {
	root := filepath.Join("..", "..")
	b, e := os.ReadFile(filepath.Join(root, "docs/reference/nancy-v2.json"))
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	if e = Verify(m, root, ""); e != nil {
		t.Fatal(e)
	}
	treeBytes, e := os.ReadFile(filepath.Join(root, "docs/reference/tagged-tree.json"))
	if e != nil {
		t.Fatal(e)
	}
	var tree struct{ Paths []string }
	if e = json.Unmarshal(treeBytes, &tree); e != nil {
		t.Fatal(e)
	}
	paths := map[string]bool{}
	for _, p := range tree.Paths {
		paths[p] = true
	}
	for _, f := range m.Features {
		t.Run(f.ID, func(t *testing.T) {
			if e := feature(f, root, ""); e != nil {
				t.Fatal(e)
			}
			for _, a := range append(append([]string{}, f.Sources...), f.Tests...) {
				if !paths[strings.TrimPrefix(a, prefix)] {
					t.Errorf("unknown checked-in anchor %s", a)
				}
			}
		})
	}
}
