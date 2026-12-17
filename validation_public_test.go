package nancygx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	n "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/internal/corefixture"
	"github.com/kunjee17/nancygx/validationtags"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

type validationCustomer struct {
	Name  string
	Score int
}

func TestValidationProtectedInvalidHasNoSideEffects(t *testing.T) {
	var calls atomic.Int64
	base, err := n.New("/").ConfigureValidation(n.WithValidator("customer", n.Rules[validationCustomer]().Use(n.Required("Name", func(m validationCustomer) string { return m.Name })).Use(n.Range("Score", func(m validationCustomer) int { return m.Score }, 0, 10))))
	if err != nil {
		t.Fatal(err)
	}
	app := base.Post("/", n.BindValidated(func(c *n.Context, m validationCustomer) (n.Response, error) {
		calls.Add(1)
		return n.Text("created"), nil
	}))
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"Name":"","Score":11}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	if w.Code != 422 || calls.Load() != 0 {
		t.Fatalf("invalid model entered business: status=%d calls=%d body=%s", w.Code, calls.Load(), w.Body.String())
	}
}

func validationRequest(app *n.Nancy, media, body string) (int, string) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.Header.Set("Content-Type", media)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}
func TestValidationProtectedStatusAndDirectAuthority(t *testing.T) {
	var calls atomic.Int64
	base, e := n.New("/").ConfigureValidation(n.WithValidator("customer", n.Required("Name", func(m validationCustomer) string { return m.Name })))
	if e != nil {
		t.Fatal(e)
	}
	protected := base.Post("/", n.BindValidated(func(c *n.Context, m validationCustomer) (n.Response, error) {
		calls.Add(1)
		return n.Text("created").WithStatus(201), nil
	}))
	for _, tc := range []struct {
		media, body string
		status      int
	}{{"application/json", `{"Name":"Ada"}`, 201}, {"application/json", `{"Name":"SECRET"`, 400}, {"application/json", `{}`, 422}, {"text/plain", "SECRET", 415}} {
		code, body := validationRequest(protected, tc.media, tc.body)
		if code != tc.status || strings.Contains(body, "SECRET") {
			t.Fatalf("%d %s", code, body)
		}
		if code != 201 {
			var dto n.ValidationFailure
			if e := json.Unmarshal([]byte(body), &dto); e != nil || len(dto.Errors) == 0 {
				t.Fatal(body, e)
			}
		}
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	missing := n.New("/").Post("/", n.BindValidated(func(*n.Context, validationCustomer) (n.Response, error) { calls.Add(1); return n.Text("bad"), nil }))
	if code, body := validationRequest(missing, "application/json", `{}`); code != 500 || strings.Contains(body, "SECRET") {
		t.Fatal(code, body)
	}
	// Direct helpers leave response policy to the handler.
	direct := base.Post("/", func(c *n.Context) (n.Response, error) {
		_, r, e := n.BindAndValidate[validationCustomer](c)
		if e != nil {
			return n.Response{}, e
		}
		if !r.IsValid() {
			return n.Text("custom invalid").WithStatus(409), nil
		}
		return n.Text("ok"), nil
	})
	if code, body := validationRequest(direct, "application/json", `{}`); code != 409 || body != "custom invalid" {
		t.Fatal(code, body)
	}
}
func TestValidationProtectedInfrastructureNeverBusiness(t *testing.T) {
	var calls atomic.Int64
	for _, v := range []n.Validator[validationCustomer]{n.ValidatorFunc[validationCustomer](func(context.Context, validationCustomer) (n.ValidationResult, error) {
		return n.ValidationResult{}, errors.Join(fmt.Errorf("SECRET"), context.Canceled)
	}), n.ValidatorFunc[validationCustomer](func(context.Context, validationCustomer) (n.ValidationResult, error) { panic("SECRET") }), n.ValidatorFunc[validationCustomer](func(context.Context, validationCustomer) (n.ValidationResult, error) {
		return n.ValidationResult{}, fmt.Errorf("SECRET")
	})} {
		app, e := n.New("/").ConfigureValidation(n.WithValidator("fault", v))
		if e != nil {
			t.Fatal(e)
		}
		app = app.Post("/", n.BindValidated(func(*n.Context, validationCustomer) (n.Response, error) { calls.Add(1); return n.Text("bad"), nil }))
		code, body := validationRequest(app, "application/json", `{}`)
		if code < 500 || strings.Contains(body, "SECRET") {
			t.Fatal(code, body)
		}
	}
	if calls.Load() != 0 {
		t.Fatal(calls.Load())
	}
}
func TestValidationUploadCleanupOnRejection(t *testing.T) {
	type model struct{ File n.UploadedFile }
	var held io.ReadCloser
	var file n.UploadedFile
	var calls atomic.Int64
	v := n.ValidatorFunc[model](func(_ context.Context, m model) (n.ValidationResult, error) {
		file = m.File
		var e error
		held, e = m.File.Open()
		if e != nil {
			return n.ValidationResult{}, e
		}
		return n.ValidationResult{Errors: []n.ValidationIssue{{Field: "File", Code: "policy", Message: "file rejected"}}}, nil
	})
	app, e := n.New("/").ConfigureValidation(n.WithValidator("upload", v))
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	app, e = app.Configure(n.WithConfig(n.UploadConfig{MemoryBytes: 1, TempDir: dir}))
	if e != nil {
		t.Fatal(e)
	}
	app = app.Post("/", n.BindValidated(func(*n.Context, model) (n.Response, error) { calls.Add(1); return n.Text("bad"), nil }))
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	part, _ := mw.CreateFormFile("File", "SECRET.txt")
	io.WriteString(part, "payload")
	mw.Close()
	r := httptest.NewRequest("POST", "/", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	if w.Code != 422 || calls.Load() != 0 || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String())
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatal("upload spool survived rejection", entries, e)
	}
	if held == nil {
		t.Fatal("validator not called")
	}
	if _, e := held.Read(make([]byte, 1)); e == nil {
		t.Fatal("upload reader survived rejection")
	}
	if _, e := file.Open(); e == nil {
		t.Fatal("upload scope survived")
	}
}
func TestValidationNativeProtectedRoute(t *testing.T) {
	app, e := n.New("/").ConfigureValidation(n.WithValidator("customer", n.Required("Name", func(m validationCustomer) string { return m.Name })))
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int64
	app = app.Post("/", n.BindValidated(func(*n.Context, validationCustomer) (n.Response, error) { calls.Add(1); return n.Text("ok"), nil }))
	server := httptest.NewServer(app)
	defer server.Close()
	response, e := http.Post(server.URL, "application/json", strings.NewReader(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != 422 || calls.Load() != 0 {
		t.Fatal(response.StatusCode, string(body))
	}
}

func TestValidationExplicitExternalRegistration(t *testing.T) {
	app, e := n.New("/").ConfigureValidation(n.WithValidator("external", corefixture.CustomerValidator()))
	if e != nil {
		t.Fatal(e)
	}
	app = app.Post("/", n.BindValidated(func(*n.Context, corefixture.ValidationCustomer) (n.Response, error) { return n.Text("ok"), nil }))
	for _, tc := range []struct {
		body   string
		status int
	}{{`{}`, 422}, {`{"Name":"Ada"}`, 200}} {
		if code, body := validationRequest(app, "application/json", tc.body); code != tc.status {
			t.Fatal(code, body)
		}
	}
}

func TestValidationDirectOnErrorAuthority(t *testing.T) {
	calls := 0
	app := n.New("/").WithApplicationPipelines(n.Pipelines{OnError: n.Pipeline[n.ErrorHandler]{}.Add("custom", func(c *n.Context, e *n.ExecutionError) (*n.Response, error) {
		calls++
		r := n.Text("custom failure").WithStatus(503)
		return &r, nil
	})})
	app = app.Post("/", func(c *n.Context) (n.Response, error) {
		_, e := n.Validate(c, validationCustomer{})
		return n.Response{}, e
	})
	if code, body := validationRequest(app, "application/json", `{}`); code != 503 || body != "custom failure" || calls != 1 {
		t.Fatal(code, body, calls)
	}
}

func TestValidationTagsUploadedOwnerAndComposedSources(t *testing.T) {
	type model struct {
		File n.UploadedFile
		Name string `validate:"required"`
	}
	tagged, e := validationtags.New[model]()
	if e != nil {
		t.Fatal(e)
	}
	fluent := n.Rules[model]().Check("Name", "nonblank", "name must contain text", func(_ context.Context, m model) (bool, error) { return strings.TrimSpace(m.Name) != "", nil }).Check("File", "upload", "upload required", func(_ context.Context, m model) (bool, error) {
		r, e := m.File.Open()
		if e != nil {
			return false, e
		}
		defer r.Close()
		data, e := io.ReadAll(r)
		return string(data) == "payload", e
	})
	app, e := n.New("/").ConfigureValidation(n.WithValidator("tags", tagged), n.WithValidator("fluent", fluent))
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	app = app.Post("/", n.BindValidated(func(*n.Context, model) (n.Response, error) { calls++; return n.Text("ok"), nil }))
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	part, _ := mw.CreateFormFile("File", "SECRET.txt")
	io.WriteString(part, "payload")
	mw.Close()
	r := httptest.NewRequest("POST", "/", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	var dto n.ValidationFailure
	if e := json.Unmarshal(w.Body.Bytes(), &dto); e != nil {
		t.Fatal(e, w.Body.String())
	}
	if w.Code != 422 || calls != 0 || len(dto.Errors) != 2 || dto.Errors[0].Field != "Name" || dto.Errors[1].Field != "Name" || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal(w.Code, w.Body.String(), calls)
	}
}

func TestValidationProtectedTypedNilFaults(t *testing.T) {
	var nilValidation *n.ValidationError
	var nilBinding *n.BindingError
	var nilExecution *n.ExecutionError
	for _, cause := range []error{nilValidation, fmt.Errorf("wrapped: %w", nilValidation), errors.Join(nilValidation, errors.New("SECRET")), nilBinding, nilExecution} {
		calls := 0
		handled := 0
		app, e := n.New("/").ConfigureValidation(n.WithValidator("fault", n.ValidatorFunc[validationCustomer](func(context.Context, validationCustomer) (n.ValidationResult, error) {
			return n.ValidationResult{}, cause
		})))
		if e != nil {
			t.Fatal(e)
		}
		app = app.WithApplicationPipelines(n.Pipelines{OnError: n.Pipeline[n.ErrorHandler]{}.Add("safe", func(c *n.Context, e *n.ExecutionError) (*n.Response, error) {
			handled++
			if e == nil || e.Stage != n.StageValidation || !errors.Is(e, cause) {
				t.Errorf("typed-nil cause/stage lost: %v", e)
			}
			response := n.Text("safe fault").WithStatus(503)
			return &response, nil
		})}).Post("/", n.BindValidated(func(*n.Context, validationCustomer) (n.Response, error) { calls++; return n.Text("bad"), nil }))
		if code, body := validationRequest(app, "application/json", `{}`); code != 503 || body != "safe fault" || handled != 1 || calls != 0 {
			t.Fatalf("%d %s handled=%d business=%d", code, body, handled, calls)
		}
	}
}
