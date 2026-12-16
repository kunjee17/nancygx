// Package parity validates inventory structure without claiming implementation completeness.
package parity

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const SHA = "dbdbe9428caea06c17d34a507c9216fe35abadc4"
const prefix = "https://github.com/NancyFx/Nancy/tree/" + SHA + "/"

type Reference struct {
	SHA string `json:"sha"`
	Tag string `json:"tag"`
}
type Project struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Path     string   `json:"path"`
	Projects []string `json:"projects"`
}
type Target struct {
	File string `json:"file"`
	Name string `json:"name"`
}
type Feature struct {
	ID       string   `json:"id"`
	Owner    string   `json:"owner"`
	Issue    int      `json:"issue"`
	Status   string   `json:"status"`
	Sources  []string `json:"sources"`
	Tests    []string `json:"tests"`
	Packages []string `json:"packages"`
	Target   Target   `json:"target"`
}
type Manifest struct {
	Reference        Reference `json:"reference"`
	Projects         []Project `json:"projects"`
	Features         []Feature `json:"features"`
	ExpectedProjects []string  `json:"expected_projects"`
}

func Verify(m Manifest, root, source string) error {
	if m.Reference.SHA != SHA || m.Reference.Tag != "v2.0.0" {
		return fmt.Errorf("incorrect pinned reference")
	}
	if err := projects(m, source); err != nil {
		return err
	}
	if err := auditTree(m, root); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range m.Features {
		if seen[f.ID] || f.ID == "" {
			return fmt.Errorf("duplicate or empty feature ID %q", f.ID)
		}
		seen[f.ID] = true
		if err := feature(f, root, source); err != nil {
			return fmt.Errorf("%s: %w", f.ID, err)
		}
	}
	if len(seen) == 0 {
		return fmt.Errorf("empty inventory")
	}
	return nil
}
func projects(m Manifest, source string) error {
	paths := map[string]bool{}
	packages, tests := 0, 0
	for _, p := range m.Projects {
		if paths[p.Path] {
			return fmt.Errorf("duplicate project %s", p.Path)
		}
		paths[p.Path] = true
		switch p.Kind {
		case "package":
			packages++
		case "tests":
			tests++
		default:
			return fmt.Errorf("invalid project kind")
		}
		if len(p.Projects) == 0 {
			return fmt.Errorf("missing project file")
		}
		for _, file := range append([]string{p.Path}, p.Projects...) {
			if err := local(source, file, source != ""); err != nil {
				return err
			}
		}
	}
	if packages != 19 || tests != 18 || len(m.ExpectedProjects) != 37 {
		return fmt.Errorf("expected 19 packages and 18 test projects")
	}
	for _, p := range m.ExpectedProjects {
		if !paths[p] {
			return fmt.Errorf("missing project %s", p)
		}
	}
	for _, p := range m.Projects {
		if p.Kind == "package" && !owned(m.Features, p.Name) {
			return fmt.Errorf("unowned package %s", p.Name)
		}
	}
	return nil
}
func owned(fs []Feature, name string) bool {
	for _, f := range fs {
		for _, p := range f.Packages {
			if p == name {
				return true
			}
		}
	}
	return false
}
func feature(f Feature, root, source string) error {
	if f.Owner == "" || f.Issue < 1 || f.Issue > 84 {
		return fmt.Errorf("missing ownership")
	}
	switch f.Status {
	case "planned", "adaptation", "excluded", "implemented", "partial":
	default:
		return fmt.Errorf("invalid status")
	}
	if len(f.Sources) == 0 || len(f.Tests) == 0 {
		return fmt.Errorf("missing tagged anchors")
	}
	for _, s := range append(append([]string{}, f.Sources...), f.Tests...) {
		if !strings.HasPrefix(s, prefix) {
			return fmt.Errorf("unpinned anchor %s", s)
		}
		if err := local(source, strings.TrimPrefix(s, prefix), source != ""); err != nil {
			return err
		}
	}
	if f.Target.File == "" || !testName(f.Target.Name) {
		return fmt.Errorf("missing named test target")
	}
	if f.Status == "implemented" || f.Status == "partial" {
		return validTarget(root, f.Target)
	}
	return local(root, f.Target.File, false)
}
func local(root, path string, exists bool) error {
	if path == "" || filepath.IsAbs(path) || filepath.Clean(path) != path || path == ".." || strings.HasPrefix(path, "../") {
		return fmt.Errorf("invalid local path %q", path)
	}
	if exists {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			return err
		}
	}
	return nil
}
func validTarget(root string, t Target) error {
	if err := local(root, t.File, true); err != nil {
		return err
	}
	if !strings.HasSuffix(t.File, "_test.go") {
		return fmt.Errorf("target must be a test file")
	}
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, t.File), nil, 0)
	if err != nil {
		return err
	}
	for _, d := range file.Decls {
		f, ok := d.(*ast.FuncDecl)
		if ok && f.Name.Name == t.Name && testSignature(f, testingName(file)) {
			return nil
		}
	}
	return fmt.Errorf("executable test %s not found in %s", t.Name, t.File)
}
func testSignature(f *ast.FuncDecl, testingImport string) bool {
	if !testName(f.Name.Name) || f.Type.TypeParams.NumFields() > 0 || testingImport == "" || f.Recv != nil || f.Body == nil || f.Type.Results != nil || len(f.Type.Params.List) != 1 {
		return false
	}
	p := f.Type.Params.List[0]
	if len(p.Names) != 1 {
		return false
	}
	ptr, ok := p.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := ptr.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == testingImport && sel.Sel.Name == "T"
}

func auditTree(m Manifest, root string) error {
	b, err := os.ReadFile(filepath.Join(root, "docs/reference/tagged-tree.json"))
	if err != nil {
		return err
	}
	var tree struct {
		SHA       string
		Truncated bool
		Paths     []string
	}
	if err = json.Unmarshal(b, &tree); err != nil {
		return err
	}
	if tree.SHA != SHA || tree.Truncated {
		return fmt.Errorf("invalid tagged tree")
	}
	paths := map[string]bool{}
	projects := map[string]bool{}
	for _, p := range tree.Paths {
		paths[p] = true
		if strings.HasSuffix(p, ".csproj") && (strings.HasPrefix(p, "src/") || strings.HasPrefix(p, "test/")) {
			projects[p] = true
		}
	}
	for _, p := range m.Projects {
		for _, file := range p.Projects {
			if !projects[file] {
				return fmt.Errorf("unknown tagged project %s", file)
			}
			delete(projects, file)
		}
	}
	if len(projects) != 0 {
		return fmt.Errorf("missing tagged projects: %v", projects)
	}
	for _, f := range m.Features {
		for _, a := range append(append([]string{}, f.Sources...), f.Tests...) {
			if !paths[strings.TrimPrefix(a, prefix)] {
				return fmt.Errorf("invalid tagged link %s", a)
			}
		}
	}
	return nil
}

// testName follows cmd/go/internal/load.isTest (Go 1.26).
func testName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if name == "Test" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(r)
}
func testingName(file *ast.File) string {
	for _, i := range file.Imports {
		path, err := strconv.Unquote(i.Path.Value)
		if err != nil || path != "testing" {
			continue
		}
		if i.Name == nil {
			return "testing"
		}
		if i.Name.Name != "_" && i.Name.Name != "." {
			return i.Name.Name
		}
	}
	return ""
}
