package nancygx_test

import (
	"errors"
	n "github.com/kunjee17/nancygx"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestUploadsNativeRequestLifetime(t *testing.T) {
	dir := t.TempDir()
	var saved n.UploadedFile
	var reader io.ReadCloser
	app, e := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
		files, e := n.Uploads(c)
		if e != nil {
			return n.Response{}, e
		}
		saved = files[0]
		reader, e = saved.Open()
		return n.Text("ok"), e
	}).Configure(n.WithConfig(n.UploadConfig{MemoryBytes: 1, TempDir: dir}))
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(app)
	defer server.Close()
	req, e := http.NewRequest("POST", server.URL, io.NopCloser(strings.NewReader("--b\r\nContent-Disposition: form-data; name=F; filename=\"C:\\\\evil.txt\"\r\n\r\nabc\r\n--b--\r\n")))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	req.ContentLength = -1
	response, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(response.Status)
	}
	if _, e = saved.Open(); !errors.Is(e, n.ErrUploadClosed) {
		t.Fatal(e)
	}
	if _, e = reader.Read(make([]byte, 1)); !errors.Is(e, n.ErrUploadClosed) {
		t.Fatal(e)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatal(files)
	}
}
func TestUploadsReceivingConfiguration(t *testing.T) {
	childDir, parentDir := t.TempDir(), t.TempDir()
	child, e := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
		fs, e := n.Uploads(c)
		if e != nil {
			return n.Response{}, e
		}
		return n.Text(fs[0].Filename()), nil
	}).Configure(n.WithConfig(n.UploadConfig{MaxFileBytes: 2, MemoryBytes: 1, TempDir: childDir}))
	if e != nil {
		t.Fatal(e)
	}
	parent, e := n.New("/").Include(child).Configure(n.WithConfig(n.UploadConfig{MaxFileBytes: 10, MemoryBytes: 1, TempDir: parentDir}))
	if e != nil {
		t.Fatal(e)
	}
	raw := "--b\r\nContent-Disposition: form-data; name=F; filename=x\r\n\r\nabc\r\n--b--\r\n"
	for i, app := range []*n.Nancy{parent, child} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(raw))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if (i == 0) != (w.Code == 200) {
			t.Fatal(i, w.Code, w.Body.String())
		}
	}
	for _, dir := range []string{childDir, parentDir} {
		paths, _ := os.ReadDir(dir)
		if len(paths) != 0 {
			t.Fatal(paths)
		}
	}
}
