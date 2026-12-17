package nancygx

import (
	"bytes"
	"encoding"
	"encoding/xml"
	"io"
	"reflect"
	"strconv"
	"strings"
)

type bindingXMLElement struct {
	start    xml.StartElement
	children []*bindingXMLElement
	text     string
	raw      []byte
	tokens   []xml.Token
}

func bindingXML(c *Context, data []byte, t reflect.Type, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	root, e := bindingXMLTree(c, data, cfg)
	if e != nil {
		return nil, e
	}
	if bindingExtension(c, "model", t, "") != nil {
		return bindingRawXML(root, t, cfg, 0)
	}
	return bindingXMLModelContext(c, root, t, "", opts, cfg)
}
func bindingXMLTree(c *Context, data []byte, cfg BindingConfig) (*bindingXMLElement, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var root *bindingXMLElement
	var stack []*bindingXMLElement
	var offsets []int
	fields, elements := 0, 0
	for {
		if e := bindingActive(c); e != nil {
			return nil, e
		}
		offset := int(d.InputOffset())
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		for _, parent := range stack {
			parent.tokens = append(parent.tokens, xml.CopyToken(tok))
		}
		switch v := tok.(type) {
		case xml.Directive:
			return nil, bindingFailure(BindingErrorConfiguration, "unsafe_xml", "", ErrInvalidBinding)
		case xml.StartElement:
			fields += 1 + len(v.Attr)
			elements++
			if len(stack)+1 > cfg.MaxDepth || fields > cfg.MaxFields || elements > cfg.MaxCollectionElements {
				return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
			}
			n := &bindingXMLElement{start: xml.CopyToken(v).(xml.StartElement), tokens: []xml.Token{xml.CopyToken(v)}}
			if len(stack) == 0 {
				if root != nil {
					return nil, ErrInvalidBinding
				}
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
			offsets = append(offsets, offset)
		case xml.EndElement:
			n := stack[len(stack)-1]
			n.raw = append([]byte(nil), data[offsets[len(offsets)-1]:int(d.InputOffset())]...)
			stack = stack[:len(stack)-1]
			offsets = offsets[:len(offsets)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if strings.TrimSpace(string(v)) != "" {
					return nil, ErrInvalidBinding
				}
			} else {
				stack[len(stack)-1].text += string(v)
			}
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, ErrInvalidBinding
	}
	return root, nil
}
func bindingXMLModel(x *bindingXMLElement, t reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	return bindingXMLModelContext(nil, x, t, path, opts, cfg)
}
func bindingXMLModelContext(c *Context, x *bindingXMLElement, t reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	n := bindingNode()
	if bindingExcluded(path, opts.Exclude) {
		return n, nil
	}
	if bindingConverter(c, t) != nil {
		return bindingRawXML(x, t, cfg, 0)
	}
	base := bindingBase(t)
	if base == nil {
		return nil, ErrUnsupportedBinding
	}
	custom := reflect.PointerTo(base).Implements(reflect.TypeFor[xml.Unmarshaler]()) || reflect.PointerTo(base).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
	if custom || primitiveKind(base.Kind()) {
		v := reflect.New(t)
		raw, err := bindingXMLTokenBytes(x)
		if err != nil {
			return nil, err
		}
		e := bindingCallback(func() error { return xml.Unmarshal(raw, v.Interface()) })
		if e != nil {
			return nil, e
		}
		if custom && !bindingOpaqueScalar(base) {
			if e = bindingExpand(n, nil, v.Elem(), 0, cfg, 0); e != nil {
				return nil, e
			}
			bindingMarkDecoded(n)
			return n, nil
		}
		n.present = true
		n.decoded = true
		n.value = v.Elem().Interface()
		return n, nil
	}
	if base.Kind() != reflect.Struct {
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", path, ErrUnsupportedBinding)
	}
	return bindingXMLStruct(c, x, base, path, opts, cfg)
}
func bindingXMLStruct(c *Context, x *bindingXMLElement, base reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	n := bindingNode()
	n.whole = true
	seen := map[string]bool{}
	for i := 0; i < base.NumField(); i++ {
		f := base.Field(i)
		if !f.IsExported() || f.Tag.Get("bind") == "-" {
			continue
		}
		tag := f.Tag.Get("xml")
		if tag == "-" {
			continue
		}
		parts := strings.Split(tag, ",")
		name := parts[0]
		mode, e := bindingXMLMode(parts[1:])
		if e != nil {
			return nil, bindingFailure(BindingErrorConfiguration, "configuration", path, e)
		}
		if f.Name == "XMLName" {
			child, e := bindingXMLRootName(x, f.Type, name)
			if e != nil {
				return nil, e
			}
			n.children[f.Name] = child
			continue
		}
		if name == "" {
			name = f.Name
		}
		sig := mode + ":" + name
		if seen[sig] {
			return nil, bindingFailure(BindingErrorConfiguration, "configuration", path, ErrInvalidBinding)
		}
		seen[sig] = true
		childPath := f.Name
		if path != "" {
			childPath = path + "." + f.Name
		}
		if bindingExcluded(childPath, opts.Exclude) {
			continue
		}
		matches := bindingXMLFieldMatches(x, mode, name)
		if len(matches) == 0 {
			continue
		}
		child, e := bindingXMLFieldModel(c, matches, f.Type, childPath, opts, cfg)
		if e != nil {
			return nil, e
		}

		n.children[f.Name] = child
	}
	return n, nil
}
func bindingXMLName(actual xml.Name, tag string) bool {
	if space, local, ok := strings.Cut(tag, " "); ok {
		return actual.Space == space && actual.Local == local
	}
	return actual.Local == tag
}
func bindingXMLMatches(x *bindingXMLElement, path []string) []*bindingXMLElement {
	var result []*bindingXMLElement
	for _, child := range x.children {
		if bindingXMLName(child.start.Name, path[0]) {
			if len(path) == 1 {
				result = append(result, child)
			} else {
				result = append(result, bindingXMLMatches(child, path[1:])...)
			}
		}
	}
	return result
}

func bindingXMLFieldMatches(x *bindingXMLElement, mode, name string) []*bindingXMLElement {
	var matches []*bindingXMLElement
	switch mode {
	case "attr":
		for _, a := range x.start.Attr {
			if bindingXMLName(a.Name, name) && (strings.Contains(name, " ") || a.Name.Space == "") {
				raw, _ := xml.Marshal(struct {
					XMLName xml.Name
					Text    string `xml:",chardata"`
				}{xml.Name{Local: "value"}, a.Value})
				matches = append(matches, &bindingXMLElement{raw: raw, text: a.Value})
			}
		}
	case "chardata":
		raw, _ := xml.Marshal(struct {
			XMLName xml.Name
			Text    string `xml:",chardata"`
		}{xml.Name{Local: "value"}, x.text})
		matches = []*bindingXMLElement{{raw: raw, text: x.text}}
	default:
		matches = bindingXMLMatches(x, strings.Split(name, ">"))
	}

	return matches
}

func bindingXMLRootName(x *bindingXMLElement, t reflect.Type, name string) (*bindingInput, error) {
	if name != "" && !bindingXMLName(x.start.Name, name) {
		return nil, ErrConversion
	}
	child := bindingNode()
	if t != reflect.TypeFor[xml.Name]() {
		return nil, ErrUnsupportedBinding
	}
	if e := bindingExpand(child, nil, reflect.ValueOf(x.start.Name), 0, DefaultBindingConfig(), 0); e != nil {
		return nil, e
	}
	return child, nil
}

func bindingXMLFieldModel(c *Context, matches []*bindingXMLElement, t reflect.Type, childPath string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	ft := bindingBase(t)
	if (ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array) && bindingConverter(c, t) != nil {
		return bindingRawXMLCollection(matches, ft, cfg, 0)
	}
	child := bindingNode()
	custom := reflect.PointerTo(ft).Implements(reflect.TypeFor[xml.Unmarshaler]()) || reflect.PointerTo(ft).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
	if !custom && (ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array) {
		child.whole = true
		for j, m := range matches {
			v, e := bindingXMLModelContext(c, m, ft.Elem(), childPath+"[]", opts, cfg)
			if e != nil {
				return nil, e
			}
			child.children[strconv.Itoa(j)] = v
		}
	} else {
		if len(matches) > 1 {
			return nil, ErrMultipleValues
		}
		v, e := bindingXMLModelContext(c, matches[0], t, childPath, opts, cfg)
		if e != nil {
			return nil, e
		}
		child = v
	}
	return child, nil
}

func bindingXMLTokenBytes(x *bindingXMLElement) ([]byte, error) {
	if len(x.tokens) == 0 {
		return x.raw, nil
	}
	var buffer bytes.Buffer
	encoder := xml.NewEncoder(&buffer)
	for _, token := range x.tokens {
		if start, ok := token.(xml.StartElement); ok {
			attrs := make([]xml.Attr, 0, len(start.Attr))
			for _, attr := range start.Attr {
				if attr.Name.Space == "xmlns" || attr.Name.Space == "" && attr.Name.Local == "xmlns" {
					continue
				}
				attrs = append(attrs, attr)
			}
			start.Attr = attrs
			token = start
		}
		if e := encoder.EncodeToken(token); e != nil {
			return nil, e
		}
	}
	if e := encoder.Flush(); e != nil {
		return nil, e
	}
	return buffer.Bytes(), nil
}
