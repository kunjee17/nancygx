package validationtags

import (
	"context"
	n "github.com/kunjee17/nancygx"
	"reflect"
)

type identity struct {
	kind   reflect.Kind
	typ    reflect.Type
	ptr    uintptr
	length int // Slice traversal identity includes its view, not only backing storage.
}
type graphWalk struct {
	ctx    context.Context
	config Config
	nodes  int
	active map[identity]bool
}

func (w *graphWalk) visit(v reflect.Value, depth int) (bool, error) {
	if e := w.ctx.Err(); e != nil {
		return false, e
	}
	w.nodes++
	if depth > w.config.MaxDepth || w.nodes > w.config.MaxNodes {
		return false, nil
	}
	if !v.IsValid() {
		return true, nil
	}
	if v.Type() == reflect.TypeFor[n.UploadedFile]() {
		return true, nil
	}
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return true, nil
		}
		return w.visit(v.Elem(), depth+1)
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if v.IsNil() {
			return true, nil
		}
		key := identity{kind: v.Kind(), typ: v.Type(), ptr: v.Pointer()}
		if v.Kind() == reflect.Slice {
			key.length = v.Len()
		}
		if w.active[key] {
			return false, nil
		}
		w.active[key] = true
		defer delete(w.active, key)
	}
	switch v.Kind() {
	case reflect.Pointer:
		return w.visit(v.Elem(), depth+1)
	case reflect.Struct:
		return w.fields(v, depth)
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			ok, e := w.visit(v.Index(i), depth+1)
			if !ok || e != nil {
				return ok, e
			}
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			ok, e := w.visit(iter.Key(), depth+1)
			if !ok || e != nil {
				return ok, e
			}
			ok, e = w.visit(iter.Value(), depth+1)
			if !ok || e != nil {
				return ok, e
			}
		}
	}
	return true, nil
}
func (w *graphWalk) fields(v reflect.Value, depth int) (bool, error) {
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		if !f.IsExported() || f.Tag.Get("validate") == "-" {
			continue
		}
		ok, e := w.visit(v.Field(i), depth+1)
		if !ok || e != nil {
			return ok, e
		}
	}
	return true, nil
}
