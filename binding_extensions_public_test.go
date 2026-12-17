package nancygx_test

import (
	"bytes"
	"context"
	n "github.com/kunjee17/nancygx"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestBindingExtensionPublicComposition(t *testing.T) {
	type SKU string
	type model struct {
		Name string
		Code SKU
	}
	app, e := n.New("/").ConfigureBinding(n.WithFieldNameConverter("snake", func(_ context.Context, s string) (string, error) {
		if s == "display_name" {
			return "Name", nil
		}
		return s, nil
	}), n.WithBindingConverter[SKU]("sku", func(_ context.Context, in n.BindingValueInput) (SKU, error) {
		return SKU(strings.ToUpper(in.Value.(string))), nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	app = app.Post("/", func(c *n.Context) (n.Response, error) {
		v, e := n.Bind[model](c)
		return n.Text(v.Name + ":" + string(v.Code)), e
	})
	request := httptest.NewRequest("POST", "/", strings.NewReader("display_name=Ada&Code=ab"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	app.ServeHTTP(response, request)
	if response.Code != 200 || response.Body.String() != "Ada:AB" {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
}
func TestBindingModelPublicUnknownDerivation(t *testing.T) {
	type model struct{ Name string }
	app, e := n.New("/").ConfigureBinding(n.WithModelBinder[model]("name", func(_ context.Context, in n.ModelBindingInput) (n.BindingResult[model], error) {
		return n.BindingResult[model]{Value: model{Name: in.Values["FirstName"].(string) + " " + in.Values["LastName"].(string)}, Present: true}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	app = app.Post("/", func(c *n.Context) (n.Response, error) { v, e := n.Bind[model](c); return n.Text(v.Name), e })
	for _, tc := range []struct{ media, body string }{{"application/json", `{"FirstName":"Ada","LastName":"Lovelace"}`}, {"application/x-www-form-urlencoded", "FirstName=Ada&LastName=Lovelace"}} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != "Ada Lovelace" {
			t.Fatalf("%s: %d %s", tc.media, w.Code, w.Body.String())
		}
	}
}

func TestBindingExtensionsNativeMiddleware(t *testing.T) {
	for _, multipartBody := range []bool{false, true} {
		t.Run(map[bool]string{false: "form", true: "multipart"}[multipartBody], func(t *testing.T) {
			type model struct {
				Name string
				File n.UploadedFile
			}
			var held io.ReadCloser
			var hostFile *multipart.FileHeader
			var hostForm *multipart.Form
			var mu sync.Mutex
			app := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
				v, e := n.Bind[model](c, n.BindingOptions{BodyOnly: true})
				if e != nil {
					return n.Status(500), e
				}
				if multipartBody {
					r, e := v.File.Open()
					if e != nil {
						return n.Status(500), e
					}
					mu.Lock()
					held = r
					mu.Unlock()
				}
				return n.Text(v.Name), nil
			})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if multipartBody {
					if e := r.ParseMultipartForm(0); e != nil {
						t.Error(e)
						return
					}
					mu.Lock()
					hostFile = r.MultipartForm.File["File"][0]
					hostForm = r.MultipartForm
					mu.Unlock()
				} else {
					if e := r.ParseForm(); e != nil {
						t.Error(e)
						return
					}
				}
				app.ServeHTTP(w, r)
				if multipartBody {
					reader, e := r.MultipartForm.File["File"][0].Open()
					if e != nil {
						t.Errorf("Nancy removed host storage: %v", e)
					} else {
						reader.Close()
					}
				}
			}))
			defer server.Close()
			var body bytes.Buffer
			media := "application/x-www-form-urlencoded"
			if multipartBody {
				writer := multipart.NewWriter(&body)
				writer.WriteField("Name", "body")
				part, _ := writer.CreateFormFile("File", "file.txt")
				io.WriteString(part, "payload")
				writer.Close()
				media = writer.FormDataContentType()
			} else {
				body.WriteString("Name=body")
			}
			response, e := http.Post(server.URL+"/?Name=query", media, &body)
			if e != nil {
				t.Fatal(e)
			}
			data, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if response.StatusCode != 200 || string(data) != "body" {
				t.Fatalf("%d %s", response.StatusCode, data)
			}
			mu.Lock()
			defer mu.Unlock()
			if multipartBody {
				if _, e = held.Read(make([]byte, 1)); e == nil {
					t.Fatal("framework reader survived response")
				}
				if hostFile == nil || hostForm == nil {
					t.Fatal("host metadata lost")
				}
				hostForm.RemoveAll()
				hostFile = nil
			}
		})
	}
}
