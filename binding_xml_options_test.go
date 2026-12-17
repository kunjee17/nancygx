package nancygx

import (
	"context"
	"encoding/xml"
	"errors"
	"reflect"
	"testing"
)

type xmlOptionsFirst struct {
	ID    *int               `xml:"id,attr,omitempty"`
	Text  string             `xml:",chardata,omitempty"`
	Items []*xmlOptionsFirst `xml:"item"`
}
type xmlOptionsLast struct {
	ID    *int              `xml:"id,omitempty,attr"`
	Text  string            `xml:",omitempty,chardata"`
	Items []*xmlOptionsLast `xml:"item"`
}

func TestBindingXMLOptionOrder(t *testing.T) {
	t.Run("mode first", testXMLOptionOrder[xmlOptionsFirst])
	t.Run("mode last", testXMLOptionOrder[xmlOptionsLast])
}

func testXMLOptionOrder[T any](t *testing.T) {
	const raw = `<root id="7">hello<item id="9">child</item></root>`
	t.Run("default", func(t *testing.T) {
		// encoding/xml rejects omitempty on chardata. Compare the supported
		// binding tag permutations against its equivalent canonical mapping.
		var expected struct {
			ID    *int   `xml:"id,attr"`
			Text  string `xml:",chardata"`
			Items []struct {
				ID   *int   `xml:"id,attr"`
				Text string `xml:",chardata"`
			} `xml:"item"`
		}
		if err := xml.Unmarshal([]byte(raw), &expected); err != nil {
			t.Fatal(err)
		}
		got, err := Bind[T](bodyContext("application/xml", raw), BindingOptions{BodyOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		v := reflect.ValueOf(got)
		if v.FieldByName("ID").IsNil() || v.FieldByName("ID").Elem().Int() != int64(*expected.ID) || v.FieldByName("Text").String() != expected.Text {
			t.Fatalf("incorrect root: %#v", got)
		}
		items := v.FieldByName("Items")
		if items.Len() != 1 || items.Index(0).IsNil() {
			t.Fatalf("incorrect items: %#v", got)
		}
		item := items.Index(0).Elem()
		if item.FieldByName("ID").IsNil() || item.FieldByName("ID").Elem().Int() != int64(*expected.Items[0].ID) || item.FieldByName("Text").String() != expected.Items[0].Text {
			t.Fatalf("incorrect item: %#v", got)
		}
	})
	t.Run("raw model snapshot", func(t *testing.T) {
		calls := 0
		app, err := New("/").ConfigureBinding(WithModelBinder[T]("raw", func(_ context.Context, in ModelBindingInput) (BindingResult[T], error) {
			calls++
			want := Dictionary{"ID": "7", "Text": "hello", "Items": []any{Dictionary{"ID": "9", "Text": "child"}}}
			if !reflect.DeepEqual(in.Values, want) {
				t.Errorf("snapshot got %#v want %#v", in.Values, want)
			}
			var value T
			return BindingResult[T]{Value: value, Present: true}, nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		c := bodyContext("application/xml", raw)
		c.configuration = app
		if _, err = Bind[T](c, BindingOptions{BodyOnly: true}); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("calls %d", calls)
		}
	})
}

func TestBindingXMLOptionDiagnostics(t *testing.T) {
	t.Run("duplicate attr", func(t *testing.T) {
		testXMLOptionDiagnostic[struct {
			ID string `xml:"id,omitempty,attr,attr"`
		}](t, ErrInvalidBinding)
	})
	t.Run("duplicate chardata", func(t *testing.T) {
		testXMLOptionDiagnostic[struct {
			Text string `xml:",omitempty,chardata,chardata"`
		}](t, ErrInvalidBinding)
	})
	t.Run("conflicting modes", func(t *testing.T) {
		testXMLOptionDiagnostic[struct {
			ID string `xml:"id,attr,chardata"`
		}](t, ErrInvalidBinding)
	})
	t.Run("unsupported", func(t *testing.T) {
		testXMLOptionDiagnostic[struct {
			ID string `xml:"id,omitempty,unknown"`
		}](t, ErrUnsupportedBinding)
	})
}
func testXMLOptionDiagnostic[T any](t *testing.T, want error) {
	_, err := Bind[T](bodyContext("application/xml", `<root id="7"/>`), BindingOptions{BodyOnly: true})
	if !errors.Is(err, want) {
		t.Fatalf("got %v want %v", err, want)
	}
}
