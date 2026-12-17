package nancygx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestUploadZeroClosed(t *testing.T) {
	var f UploadedFile
	if _, e := f.Open(); !errors.Is(e, ErrUploadClosed) {
		t.Fatal(e)
	}
}
func TestUploadDefaults(t *testing.T) {
	v := DefaultUploadConfig()
	if v.MaxBodyBytes != 33554432 || v.MaxFileBytes != 16777216 || v.MemoryBytes != 1048576 || v.MaxParts != 1000 {
		t.Fatal(v)
	}
}

func uploadContext(raw string, cfg UploadConfig) *Context {
	c := bodyContext("multipart/form-data; boundary=b", raw)
	c.configuration, _ = New("/").Configure(WithConfig(cfg))
	return c
}
func uploadPart(name, filename, data string) string {
	return "--b\r\nContent-Disposition: form-data; name=\"" + name + "\"" + filename + "\r\n\r\n" + data + "\r\n"
}
func TestUploadMultipartLifetime(t *testing.T) {
	for _, memory := range []int64{1, 100} {
		t.Run(fmt.Sprint(memory), func(t *testing.T) {
			dir := t.TempDir()
			raw := uploadPart("Files", "; filename=\"../文.bin\"", "a\x00\xff\r\n") + uploadPart("Files", "; filename=\"\"", "") + uploadPart("Name", "", "one") + uploadPart("Name", "", "two") + "--b--\r\nepilogue"
			c := uploadContext("preamble\r\n"+raw, UploadConfig{MemoryBytes: memory, TempDir: dir})
			files, e := Uploads(c)
			if e != nil || len(files) != 2 {
				t.Fatal(files, e)
			}
			v, e := Bind[struct {
				Files []UploadedFile
				Name  []string
			}](c, BindingOptions{BodyOnly: true})
			if e != nil || len(v.Files) != 2 || strings.Join(v.Name, ",") != "one,two" {
				t.Fatal(v, e)
			}
			if files[0].Filename() != "../文.bin" || files[0].Size() != 5 || files[0].ContentType() != "" {
				t.Fatal(files[0])
			}
			r, e := files[0].Open()
			if e != nil {
				t.Fatal(e)
			}
			r2, _ := v.Files[0].Open()
			b, _ := io.ReadAll(r)
			b2, _ := io.ReadAll(r2)
			if string(b) != "a\x00\xff\r\n" || string(b2) != string(b) {
				t.Fatal(b, b2)
			}
			r.Close()
			if _, e = r.Read(make([]byte, 1)); !errors.Is(e, ErrUploadClosed) {
				t.Fatal(e)
			}
			New("/").finishRequest(c)
			if _, e = r2.Read(make([]byte, 1)); !errors.Is(e, ErrUploadClosed) {
				t.Fatal(e)
			}
			if _, e = files[0].Open(); !errors.Is(e, ErrUploadClosed) {
				t.Fatal(e)
			}
			paths, _ := os.ReadDir(dir)
			if len(paths) != 0 {
				t.Fatal(paths)
			}
			if files[0].Filename() != "../文.bin" {
				t.Fatal("metadata lost")
			}
		})
	}
}
func TestUploadLimitsAndFailureCleanup(t *testing.T) {
	raw := uploadPart("F", "; filename=\"x\"", "abc") + uploadPart("G", "; filename=\"y\"", "abc") + "--b--\r\n"
	for _, tc := range []struct {
		name string
		cfg  UploadConfig
		fail bool
	}{{"exactfile", UploadConfig{MaxFileBytes: 3}, false}, {"file+1", UploadConfig{MaxFileBytes: 2}, true}, {"bodyexact", UploadConfig{MaxBodyBytes: int64(len(raw))}, false}, {"body+1", UploadConfig{MaxBodyBytes: int64(len(raw) - 1)}, true}, {"partexact", UploadConfig{MaxParts: 2}, false}, {"part+1", UploadConfig{MaxParts: 1}, true}} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.TempDir = t.TempDir()
			tc.cfg.MemoryBytes = 1
			c := uploadContext(raw, tc.cfg)
			_, e := Uploads(c)
			if (e != nil) != tc.fail {
				t.Fatal(e)
			}
			if tc.fail {
				if !errors.Is(e, ErrBindingLimit) {
					t.Fatal(e)
				}
				if _, e = Uploads(c); e == nil {
					t.Fatal("cache failure lost")
				}
			} else {
				New("/").finishRequest(c)
			}
			paths, _ := os.ReadDir(tc.cfg.TempDir)
			if len(paths) != 0 {
				t.Fatal(paths)
			}
		})
	}
}
func TestUploadMalformed(t *testing.T) {
	for _, raw := range []string{uploadPart("", "; filename=\"x\"", "x") + "--b--\r\n", uploadPart("F", "; filename=\"x\"", "x"), uploadPart("F", "; filename=\"x\"", "x") + uploadPart("F", "", "x") + "--b--\r\n", uploadPart("F", "", "\xff") + "--b--\r\n", "--b\r\nContent-Disposition: form-data; name=F\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nx\r\n--b--\r\n"} {
		dir := t.TempDir()
		c := uploadContext(raw, UploadConfig{MemoryBytes: 1, TempDir: dir})
		_, e := Bind[struct{ F UploadedFile }](c, BindingOptions{IgnoreErrors: true})
		if e == nil {
			t.Fatal("accepted malformed", raw)
		}
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	}
}
func TestUploadConcurrentCache(t *testing.T) {
	c := uploadContext(uploadPart("F", "; filename=\"x\"", "abc")+"--b--\r\n", UploadConfig{})
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fs, e := Uploads(c)
			if e != nil {
				t.Error(e)
				return
			}
			r, e := fs[0].Open()
			if e != nil {
				t.Error(e)
				return
			}
			defer r.Close()
			b, e := io.ReadAll(r)
			if e != nil || string(b) != "abc" {
				t.Error(string(b), e)
			}
		}()
	}
	wg.Wait()
	New("/").finishRequest(c)
}
func TestUploadDiskAndCancel(t *testing.T) {
	raw := uploadPart("F", "; filename=\"x\"", "abc") + "--b--\r\n"
	c := uploadContext(raw, UploadConfig{MemoryBytes: 1, TempDir: t.TempDir() + "/missing"})
	if _, e := Uploads(c); e == nil {
		t.Fatal("disk error ignored")
	}
	c = uploadContext(raw, UploadConfig{})
	ctx, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	cancel()
	if _, e := Uploads(c); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func FuzzMultipartBinding(f *testing.F) {
	f.Add("b", "--b--\r\n")
	f.Add("b", uploadPart("F", "; filename=\"../x\"", "abc")+"--b--\r\n")
	f.Fuzz(func(t *testing.T, boundary, raw string) {
		if len(raw) > 8192 || len(boundary) > 100 {
			return
		}
		dir := t.TempDir()
		c := uploadContext(raw, UploadConfig{MaxBodyBytes: 8192, MaxFileBytes: 1024, MemoryBytes: 16, MaxParts: 8, TempDir: dir})
		c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=\""+boundary+"\"")
		Uploads(c)
		New("/").finishRequest(c)
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	})
}

func TestUploadBindingPolicies(t *testing.T) {
	raw := uploadPart("F", "; filename=\"x\"", "abc") + uploadPart("Name", "", "form") + "--b--\r\n"
	type model struct {
		F      UploadedFile
		Name   string
		Secret string `bind:"-"`
	}
	for _, opts := range []BindingOptions{{}, {BodyOnly: true}, {NoOverwrite: true}, {Exclude: []string{"F"}}} {
		c := uploadContext(raw, UploadConfig{})
		c.rawQuery = "Name=query"
		old := model{Name: "old"}
		e := BindInto(c, &old, opts)
		if e != nil {
			t.Fatal(e)
		}
		if opts.NoOverwrite {
			if old.Name != "old" {
				t.Fatal(old)
			}
		} else if old.Name != "form" {
			t.Fatal(old)
		}
		if opts.Exclude != nil {
			if old.F.Size() != 0 {
				t.Fatal(old)
			}
		} else if old.F.Size() != 3 {
			t.Fatal(old)
		}
		New("/").finishRequest(c)
	}
	c := uploadContext(raw, UploadConfig{})
	if _, e := Bind[model](c, BindingOptions{Exclude: []string{"F.Filename"}}); e == nil {
		t.Fatal("metadata guard accepted")
	}
	raw = uploadPart("F", "; filename=\"x\"", "abc") + uploadPart("F", "; filename=\"y\"", "def") + "--b--\r\n"
	c = uploadContext(raw, UploadConfig{})
	old := model{Name: "untouched"}
	if e := BindInto(c, &old); !errors.Is(e, ErrMultipleValues) || old.Name != "untouched" {
		t.Fatal(old, e)
	}
	New("/").finishRequest(c)
}
func TestUploadConfigValidation(t *testing.T) {
	for _, v := range []UploadConfig{{MaxBodyBytes: -1}, {MaxFileBytes: -1}, {MemoryBytes: -1}, {MaxParts: -1}, {MaxBodyBytes: 1073741825}, {MaxFileBytes: 1073741825}, {MemoryBytes: 1073741825}, {MaxParts: 1000001}, {TempDir: "a\x00b"}} {
		if _, e := New("/").Configure(WithConfig(v)); !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(v, e)
		}
	}
	if _, e := New("/").Configure(WithConfig(UploadConfig{TempDir: "/nonexistent/host/choice"})); e != nil {
		t.Fatal(e)
	}
}
func TestUploadAggregateMemory(t *testing.T) {
	dir := t.TempDir()
	raw := uploadPart("F", "; filename=\"x\"", "abc") + uploadPart("F", "; filename=\"y\"", "def") + "--b--\r\n"
	c := uploadContext(raw, UploadConfig{MemoryBytes: 3, TempDir: dir})
	files, e := Uploads(c)
	if e != nil {
		t.Fatal(e)
	}
	if len(files[0].data) != 3 || files[0].path != "" || files[1].path == "" || len(files[1].data) != 0 {
		t.Fatal("aggregate memory budget")
	}
	New("/").finishRequest(c)
}

type uploadInterrupt struct {
	c      *Context
	r      *strings.Reader
	cancel context.CancelFunc
	abort  bool
	dir    string
}

func (r *uploadInterrupt) Read(p []byte) (int, error) {
	paths, _ := os.ReadDir(r.dir)
	if len(paths) > 0 {
		if r.abort {
			panic(http.ErrAbortHandler)
		}
		r.cancel()
		return 0, context.Canceled
	}
	if len(p) > 32 {
		p = p[:32]
	}
	return r.r.Read(p)
}
func (*uploadInterrupt) Close() error { return nil }
func TestUploadMidStreamCleanup(t *testing.T) {
	for _, abort := range []bool{false, true} {
		dir := t.TempDir()
		raw := uploadPart("F", "; filename=\"x\"", strings.Repeat("abc", 100)) + "--b--\r\n"
		c := uploadContext(raw, UploadConfig{MemoryBytes: 1, TempDir: dir})
		ctx, cancel := context.WithCancel(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		c.Request.Body = &uploadInterrupt{c: c, r: strings.NewReader(raw), cancel: cancel, abort: abort, dir: dir}
		func() {
			defer func() {
				p := recover()
				if abort && p != http.ErrAbortHandler {
					t.Error(p)
				}
			}()
			_, e := Uploads(c)
			if abort {
				t.Error("abort swallowed")
			} else if !errors.Is(e, context.Canceled) {
				t.Error(e)
			}
		}()
		cancel()
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	}
}
func TestUploadHandlerFailureCleanup(t *testing.T) {
	for _, mode := range []string{"error", "panic", "abort", "valuepanic"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			app, e := New("/").Post("/", func(c *Context) (Response, error) {
				if _, e := Uploads(c); e != nil {
					return Response{}, e
				}
				switch mode {
				case "error":
					return Response{}, fmt.Errorf("handler")
				case "panic":
					panic(fmt.Errorf("handler"))
				case "abort":
					panic(http.ErrAbortHandler)
				default:
					panic(42)
				}
			}).Configure(WithConfig(UploadConfig{MemoryBytes: 1, TempDir: dir}))
			if e != nil {
				t.Fatal(e)
			}
			func() {
				defer func() {
					p := recover()
					if mode == "abort" && p != http.ErrAbortHandler {
						t.Error(p)
					}
				}()
				req := httptest.NewRequest("POST", "/", strings.NewReader(uploadPart("F", "; filename=\"../x\"", "abc")+"--b--\r\n"))
				req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
				app.ServeHTTP(httptest.NewRecorder(), req)
			}()
			paths, _ := os.ReadDir(dir)
			if len(paths) != 0 {
				t.Fatal(paths)
			}
		})
	}
}
func TestUploadParserIdentity(t *testing.T) {
	c := uploadContext(uploadPart("F", "; filename=\"x\"", "abc")+"--b--\r\n", UploadConfig{})
	if _, e := Uploads(c); e != nil {
		t.Fatal(e)
	}
	c.Request.Header.Set("Content-Type", "application/json")
	if _, e := Bind[struct{ F UploadedFile }](c); e == nil {
		t.Fatal("parser changed")
	}
	New("/").finishRequest(c)
}

func TestUploadTextBudgets(t *testing.T) {
	for _, cap := range []int64{6, 5} {
		raw := uploadPart("Name", "", "abc") + uploadPart("Name", "", "def") + "--b--\r\n"
		c := uploadContext(raw, UploadConfig{})
		c.configuration, _ = New("/").Configure(WithConfig(BindingConfig{MaxFormBytes: cap}))
		_, e := Uploads(c)
		if (cap == 5) != errors.Is(e, ErrBindingLimit) {
			t.Fatal(cap, e)
		}
		New("/").finishRequest(c)
	}
	for _, cfg := range []ConfigurationOption{WithConfig(RequestConfig{ParameterLimit: 1}), WithConfig(BindingConfig{MaxFields: 1}), WithConfig(BindingConfig{MaxCollectionElements: 1})} {
		c := uploadContext(uploadPart("A", "", "a")+uploadPart("B", "", "b")+"--b--\r\n", UploadConfig{})
		c.configuration, _ = New("/").Configure(cfg)
		if _, e := Uploads(c); !errors.Is(e, ErrBindingLimit) {
			t.Fatal(e)
		}
	}
}
func TestUploadMetadataAndHeaders(t *testing.T) {
	for _, name := range []string{"../x", "/absolute", "C:\\windows\\evil", "..\\evil", "文/書"} {
		raw := uploadPart("F", "; filename=\""+strings.ReplaceAll(name, "\\", "\\\\")+"\"", "abc") + "--b--\r\n"
		dir := t.TempDir()
		c := uploadContext(raw, UploadConfig{MemoryBytes: 1, TempDir: dir})
		files, e := Uploads(c)
		if e != nil || files[0].Filename() != name {
			t.Fatal(files, e)
		}
		paths, _ := os.ReadDir(dir)
		if len(paths) != 1 || !strings.HasPrefix(paths[0].Name(), "nancygx-upload-") {
			t.Fatal(paths)
		}
		New("/").finishRequest(c)
	}
	c := uploadContext(uploadPart("F", "; filename*=UTF-8''%E6%96%87.txt", "abc")+"--b--\r\n", UploadConfig{})
	fs, e := Uploads(c)
	if e != nil || fs[0].Filename() != "文.txt" {
		t.Fatal(fs, e)
	}
	New("/").finishRequest(c)
	for _, media := range []string{"multipart/form-data", "multipart/form-data; boundary=\"\"", "multipart/form-data; boundary=" + strings.Repeat("b", 71), "multipart/form-data; boundary=b; charset=latin1", "text/plain"} {
		c := uploadContext("unused", UploadConfig{})
		c.Request.Header.Set("Content-Type", media)
		if _, e := Uploads(c); e == nil {
			t.Fatal(media)
		}
	}
	c = uploadContext("--b\r\nX-Huge: "+strings.Repeat("x", 4096)+"\r\n\r\nx\r\n--b--\r\n", UploadConfig{MaxBodyBytes: 100})
	if _, e := Uploads(c); !errors.Is(e, ErrBindingLimit) {
		t.Fatal(e)
	}
}
func TestUploadEpilogueCap(t *testing.T) {
	raw := uploadPart("F", "; filename=\"x\"", "abc") + "--b--\r\n" + strings.Repeat("e", 8192)
	for _, extra := range []int64{0, -1} {
		dir := t.TempDir()
		c := uploadContext(raw, UploadConfig{MaxBodyBytes: int64(len(raw)) + extra, MemoryBytes: 1, TempDir: dir})
		_, e := Uploads(c)
		if (extra < 0) != (e != nil) {
			t.Fatal(extra, e)
		}
		New("/").finishRequest(c)
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	}
}

type uploadOneByteBody struct {
	r      *strings.Reader
	closed bool
	reads  int
}

func (r *uploadOneByteBody) Read(p []byte) (int, error) {
	r.reads++
	if len(p) > 1 {
		p = p[:1]
	}
	return r.r.Read(p)
}
func (r *uploadOneByteBody) Close() error { r.closed = true; return nil }
func TestUploadNonseekableAndCache(t *testing.T) {
	raw := uploadPart("F", "; filename=\"x\"", "abc\r\n") + "--b--\r\n"
	c := uploadContext(raw, UploadConfig{MemoryBytes: 2, TempDir: t.TempDir()})
	body := &uploadOneByteBody{r: strings.NewReader(raw)}
	c.Request.Body = body
	c.Request.ContentLength = 0
	fs, e := Uploads(c)
	if e != nil {
		t.Fatal(e)
	}
	reads := body.reads
	v, e := Bind[struct{ F *UploadedFile }](c, BindingOptions{BodyOnly: true})
	if e != nil || v.F.Size() != 5 || body.reads != reads {
		t.Fatal(v, e, body.reads, reads)
	}
	if fs[0].data != nil {
		t.Fatal("prefix retained after spill")
	}
	New("/").finishRequest(c)
	if body.closed {
		t.Fatal("host body closed")
	}
}
func TestUploadOpenCleanupRace(t *testing.T) {
	for i := 0; i < 20; i++ {
		dir := t.TempDir()
		c := uploadContext(uploadPart("F", "; filename=\"x\"", "abc")+"--b--\r\n", UploadConfig{MemoryBytes: 1, TempDir: dir})
		fs, e := Uploads(c)
		if e != nil {
			t.Fatal(e)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r, e := fs[0].Open()
			if e == nil {
				r.Close()
			}
		}()
		close(start)
		New("/").finishRequest(c)
		wg.Wait()
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	}
}
func TestUploadCleanupRecordsErrors(t *testing.T) {
	dir := t.TempDir()
	c := uploadContext(uploadPart("F", "; filename=\"x\"", "abc")+uploadPart("F", "; filename=\"y\"", "def")+"--b--\r\n", UploadConfig{MemoryBytes: 1, TempDir: dir})
	fs, e := Uploads(c)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(fs[0].path); e != nil {
		t.Fatal(e)
	}
	unrelated := dir + "/host-owned"
	os.WriteFile(unrelated, []byte("keep"), 0600)
	New("/").finishRequest(c)
	if len(c.CleanupErrors()) == 0 {
		t.Fatal("remove error swallowed")
	}
	if _, e = os.Stat(fs[1].path); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if _, e = os.Stat(unrelated); e != nil {
		t.Fatal("unrelated removed", e)
	}
}

func TestUploadMalformedExtendedMetadata(t *testing.T) {
	for _, suffix := range []string{"; filename*=UTF-8''%ZZ", "; filename*=unsupported''name", "; filename=\"fallback\"; filename*=UTF-8''%FF", "; name=F; name*=UTF-8''%ZZ"} {
		c := uploadContext(uploadPart("F", suffix, "abc")+"--b--\r\n", UploadConfig{})
		if _, e := Uploads(c); e == nil {
			t.Fatal(suffix)
		}
	}
	c := uploadContext(uploadPart("F", "; filename=\"literal; filename*=text\"", "abc")+"--b--\r\n", UploadConfig{})
	fs, e := Uploads(c)
	if e != nil || fs[0].Filename() != "literal; filename*=text" {
		t.Fatal(fs, e)
	}
	New("/").finishRequest(c)
}

func TestUploadRejectMetadataContinuations(t *testing.T) {
	for _, suffix := range []string{
		"; filename*0*=UTF-8''%ZZ", "; filename*0*=unsupported''file", "; filename*0*=UTF-8''%FF",
		"; filename*0*=UTF-8''valid; filename*1*=.txt", "; filename*0=valid; filename*1=.txt",
		"; name*0*=UTF-8''%ZZ", "; name*0*=unsupported''field", "; name*0*=UTF-8''%FF",
		"; name*0=field; name*1=name", "; filename=\"\xff\"",
		"; filename=\"fallback\"; filename*0*=UTF-8''%ZZ",
	} {
		t.Run(suffix, func(t *testing.T) {
			dir := t.TempDir()
			raw := uploadPart("First", "; filename=\"first\"", "already on disk") + uploadPart("F", suffix, "payload") + "--b--\r\n"
			c := uploadContext(raw, UploadConfig{MemoryBytes: 1, TempDir: dir})
			body := &uploadOneByteBody{r: strings.NewReader(raw)}
			c.Request.Body = body
			type model struct {
				First UploadedFile
				F     UploadedFile
				Name  string
			}
			old := model{Name: "unchanged"}
			if e := BindInto(c, &old, BindingOptions{IgnoreErrors: true}); e == nil {
				t.Error("malformed metadata accepted")
			}
			if old.Name != "unchanged" || old.First.owner != nil || old.F.owner != nil {
				t.Error("target mutated")
			}
			paths, _ := os.ReadDir(dir)
			if len(paths) != 0 {
				t.Error("failure retained spool", paths)
			}
			reads := body.reads
			if files, e := Uploads(c); e == nil || len(files) != 0 {
				t.Error("failure cache lost", files, e)
			}
			if body.reads != reads || body.closed {
				t.Error("host body reread or closed")
			}
			New("/").finishRequest(c)
		})
	}
}
func TestUploadSupportedExtendedMetadata(t *testing.T) {
	c := uploadContext(uploadPart("F", "; filename*=UTF-8''%E6%96%87.txt", "abc")+"--b--\r\n", UploadConfig{})
	files, e := Uploads(c)
	if e != nil || len(files) != 1 || files[0].Filename() != "文.txt" {
		t.Fatal(files, e)
	}
	New("/").finishRequest(c)
}
