package nancygen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeSource(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

const moduleSource = `package demo
//nancy:module /hello
type Demo struct{}
//nancy:get /{name}
func (d *Demo) Hello(name string) string { return name }
`

func TestGenerationIsDeterministicAndIgnoresGeneratedAndTestFiles(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, dir, "demo.go", moduleSource)
	first, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, dir, "zz_nancy.gen.go", string(first))
	writeSource(t, dir, "bad_test.go", "not valid Go")
	second, err := Generate(dir)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("regeneration differs: %v", err)
	}
	if !bytes.HasPrefix(first, []byte(Header)) {
		t.Fatal("missing ownership marker")
	}
}

func TestInvalidDeclarationsHaveSourceDiagnostics(t *testing.T) {
	cases := []struct{ name, source, want string }{
		{"unknown", strings.Replace(moduleSource, "nancy:get", "nancy:gset", 1), "unknown directive"},
		{"empty", strings.Replace(moduleSource, "nancy:get /{name}", "nancy:", 1), "empty nancy directive"},
		{"missing path", strings.Replace(moduleSource, "nancy:get /{name}", "nancy:get", 1), "invalid arguments"},
		{"not a struct", strings.Replace(moduleSource, "struct{}", "int", 1), "nongeneric struct"},
		{"alias", strings.Replace(moduleSource, "Demo struct{}", "Demo = struct{}", 1), "nongeneric struct"},
		{"generic", strings.Replace(moduleSource, "Demo struct{}", "Demo[T any] struct{}", 1), "nongeneric struct"},
		{"prefix", strings.Replace(moduleSource, "module /hello", "module relative", 1), "invalid path"},
		{"capture", strings.Replace(moduleSource, "/{name}", "/{name", 1), "invalid capture"},
		{"binding", strings.Replace(moduleSource, "Hello(name string)", "Hello(other string)", 1), "no matching capture"},
		{"typed capture", strings.Replace(moduleSource, "name string", "name int", 1), "named string captures"},
		{"return type", strings.Replace(moduleSource, ") string {", ") int {", 1), "unsupported route result"},
		{"no result", strings.Replace(moduleSource, ") string {", ") {", 1), "route must return"},
		{"wrong error", strings.Replace(moduleSource, ") string {", ") (string, bool) {", 1), "unsupported route result"},
		{"bytes error", strings.Replace(moduleSource, ") string {", ") ([]byte, error) {", 1), "unsupported route result"},
		{"missing receiver", strings.Replace(moduleSource, "(d *Demo) ", "", 1), "requires a receiver"},
		{"wrong receiver", strings.Replace(moduleSource, "(d *Demo)", "(d *Other)", 1), "requires a receiver"},
		{"module method collision", moduleSource + "\nfunc(d *Demo) Module() {}\n", "conflicts with generated"},
		{"module field collision", strings.Replace(moduleSource, "struct{}", "struct{ Module int }", 1), "conflicts with generated"},
		{"embedded module collision", strings.Replace(moduleSource, "struct{}", "struct{ Module }", 1) + "\ntype Module struct{}\n", "conflicts with generated"},
		{"embedded pointer collision", strings.Replace(moduleSource, "struct{}", "struct{ *Module }", 1) + "\ntype Module struct{}\n", "conflicts with generated"},
		{"shadowed builtin", moduleSource + "\ntype string = int\n", "must not shadow"},
		{"multiple directives", strings.Replace(moduleSource, "//nancy:get", "//nancy:before\n//nancy:get", 1), "exactly one"},
		{"before args", strings.Replace(moduleSource, "//nancy:get /{name}", "//nancy:before /wrong", 1), "invalid arguments"},
		{"before signature", strings.Replace(moduleSource, "//nancy:get /{name}", "//nancy:before", 1), "before method must"},
		{"orphan", moduleSource + "\n//nancy:get /orphan\nvar unused = 1\n", "must annotate"},
		{"duplicate route", moduleSource + "\n//nancy:get /{name}\nfunc(d *Demo) Again(name string) string {return name}\n", "duplicate GET route"},
		{"ambiguous route", moduleSource + "\n//nancy:get /{other}\nfunc(d *Demo) Again(other string) string {return other}\n", "ambiguous GET routes"},
		{"build constraint", "//go:build linux\n\n" + moduleSource, "must not use build tags"},
	}
	for _, name := range []string{"byte", "error", "nil", "panic"} {
		cases = append(cases, struct{ name, source, want string }{"shadowed " + name, moduleSource + "\nvar " + name + " int\n", "must not shadow"})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSource(t, dir, "demo.go", tc.source)
			_, err := Generate(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "demo.go:") {
				t.Fatalf("got %v, want source-position error containing %q", err, tc.want)
			}
		})
	}
}

func TestGenerationHandlesDeclarationsAcrossFilesAndSourceHookOrder(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, dir, "a_methods.go", `package demo
import n "github.com/kunjee17/nancygx"
//nancy:before
func(d *Demo) First(c *n.Context) *n.Response {return nil}
//nancy:get /{name}
func(d Demo) Hello(name string) string {return name}
`)
	writeSource(t, dir, "z_type.go", `package demo
import n "github.com/kunjee17/nancygx"
type (
 //nancy:module /hello
 Demo struct{}
)
//nancy:before
func(d *Demo) Second(c *n.Context) *n.Response {return nil}
`)
	generated, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Index(generated, []byte("module.First")) >= bytes.Index(generated, []byte("module.Second")) {
		t.Fatal("hook order must follow sorted files and source order")
	}
}

func TestGeneratedWrappersCompileAndExecuteSupportedSignatures(t *testing.T) {
	dir := t.TempDir()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, dir, "go.mod", "module generatedfixture\n\ngo 1.26.0\n\nrequire github.com/kunjee17/nancygx v0.0.0\nreplace github.com/kunjee17/nancygx => "+strconv.Quote(root)+"\n")
	writeSource(t, dir, "demo.go", `package demo
import n "github.com/kunjee17/nancygx"
//nancy:module /demo
type Demo struct{ Calls int }
//nancy:before
func(d *Demo) Guard(c *n.Context) *n.Response {
 if c.Request.Header.Get("X-Deny") != "" {return &n.Response{StatusCode:403}}
 return nil
}
//nancy:get /{first}/{last}
func(d *Demo) Hello(first, last string, c *n.Context) (string, error) {d.Calls++; return first+":"+last+":"+c.Request.Method,nil}
//nancy:post /response
func(d *Demo) Response() n.Response {return n.Text("queued").WithStatus(202)}
//nancy:put /result
func(d *Demo) Result(c *n.Context) (n.Response,error) {return n.Status(204),nil}
//nancy:patch /bytes
func(d *Demo) Bytes() []byte {return []byte{0,255,1}}
//nancy:get /state/{id}
func(d *Demo) State(c *n.Context, id string) (n.Response,error) {
 value,err:=n.Param[int](c,"id"); if err!=nil {return n.Status(400),nil}
 c.Items["id"]=value
 path,err:=n.ExpandPath("/app","~/next"); if err!=nil{return n.Response{},err}
 link,err:=n.LinkHeader(n.Link{URI:path,Rel:"next"}); if err!=nil{return n.Response{},err}
 return n.ToResponse(n.Text(c.Route.ModuleID+":"+c.ModuleState.(string)+":"+id).WithHeader("Link",link))
}
//nancy:delete /empty
func(d *Demo) Empty() string {return ""}
`)
	generated, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, dir, "zz_nancy.gen.go", string(generated))
	writeSource(t, dir, "demo_test.go", `package demo
import("testing"; "net/http/httptest"; n "github.com/kunjee17/nancygx")
func TestGenerated(t *testing.T) {
 d:= &Demo{}; app:=d.Module(); if d.Calls!=0 {t.Fatal("registration invoked handler")}
 for _,tc:=range []struct{method,path,body string; code int}{
 {"GET","/demo/a%2Fb/c","a/b:c:GET",200},
 {"POST","/demo/response","queued",202},
 {"PUT","/demo/result","",204},
 {"PATCH","/demo/bytes",string([]byte{0,255,1}),200},
 {"DELETE","/demo/empty","",200},
 } {w:=httptest.NewRecorder();app.ServeHTTP(w,httptest.NewRequest(tc.method,tc.path,nil));if w.Code!=tc.code||w.Body.String()!=tc.body {t.Fatalf("%s %s: %d %q",tc.method,tc.path,w.Code,w.Body.String())}}
 factories:=0
 generated:=d.Module().WithID("generated").WithState(func(c *n.Context)(any,error){factories++; if c.Params["id"]!="7" {t.Fatal("factory before captures")}; return "factory",nil})
 plain:=n.New("/plain").WithID("plain").Get("/",func(c *n.Context) string {if c.ModuleState!=nil || len(c.Items)!=0 {t.Fatal("state leaked")};return c.Route.ModuleID})
 mixed:=n.New("/").Include(generated).Include(plain)
 for _,tc:=range []struct{path,body,link string; override bool}{
 {"/demo/state/7","generated:factory:7","</app/next>; rel=\"next\"",false},
 {"/demo/state/7","generated:override:7","</app/next>; rel=\"next\"",true},
 {"/plain/","plain","",false},
 } {r:=httptest.NewRequest("GET",tc.path,nil); if tc.override {r=n.WithStateOverride(r,"generated","override")};w:=httptest.NewRecorder();mixed.ServeHTTP(w,r); if w.Code!=200||w.Body.String()!=tc.body||w.Header().Get("Link")!=tc.link {t.Fatalf("mixed: %d %q %q",w.Code,w.Body.String(),w.Header().Get("Link"))}}
 if factories!=1 {t.Fatalf("factory calls: %d",factories)}
 r:=httptest.NewRequest("GET","/demo/a/b",nil);r.Header.Set("X-Deny","yes");w:=httptest.NewRecorder();app.ServeHTTP(w,r);if w.Code!=403||d.Calls!=1 {t.Fatal("guard failed")}
}
`)
	command := exec.Command("go", "test", "-p", "1", "-parallel", "1", "./...")
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generated fixture failed: %v\n%s", err, output)
	}
}

func TestBasicPrefixCaptureBinding(t *testing.T) {
	dir := t.TempDir()
	source := strings.Replace(moduleSource, "module /hello", "module /hello/{owner}", 1)
	source = strings.Replace(source, "Hello(name string)", "Hello(owner, name string)", 1)
	writeSource(t, dir, "demo.go", source)
	generated, err := Generate(dir)
	if err != nil || !bytes.Contains(generated, []byte(`c.Params["owner"]`)) {
		t.Fatalf("prefix binding: %s %v", generated, err)
	}
}

func TestContextMethodsUseRuntimeGrammar(t *testing.T) {
	for _, pattern := range []string{"/{name:int}", "/{name:datetime(yyyy-MM-dd)}", "/{file:alpha}.{ext:length(3)}", "/{name?default}", "/{name*}/end", "/{file}.{ext}", "/(?<name>[a-z]+)", "/^(?<name>a/b)$"} {
		dir := t.TempDir()
		source := "package demo\nimport n \"github.com/kunjee17/nancygx\"\n//nancy:module /hello\ntype Demo struct{}\n//nancy:get " + pattern + "\nfunc(d *Demo) Hello(c *n.Context) string {return c.Params[\"name\"]}\n"
		writeSource(t, dir, "demo.go", source)
		if _, err := Generate(dir); err != nil {
			t.Errorf("%s: %v", pattern, err)
		}
	}
}
