package nancygx

import (
	"errors"
	"math"
	"reflect"
	"strconv"
)

// Dictionary stores explicit values. Maps and application objects are caller synchronized.
type Dictionary map[string]any

// Lookup preserves the difference between a missing key and a present nil.
func (d Dictionary) Lookup(key string) Value { raw, ok := d[key]; return Value{raw, ok} }

// Value distinguishes missing, null, scalar and repeated values.
type Value struct {
	raw     any
	present bool
}

// ValueOf creates a present value, including an explicit nil.
func ValueOf(raw any) Value  { return Value{raw, true} }
func (v Value) Exists() bool { return v.present }
func (v Value) IsNull() bool { return v.present && v.raw == nil }
func (v Value) Raw() any     { return v.raw }

var (
	ErrMissingValue   = errors.New("nancygx: missing value")
	ErrNullValue      = errors.New("nancygx: null value")
	ErrConversion     = errors.New("nancygx: invalid value conversion")
	ErrMultipleValues = errors.New("nancygx: multiple values require a slice")
)

// Convert converts primitive scalars and slices without truncation or submitted values in errors.
func Convert[T any](v Value) (T, error) {
	var zero T
	if !v.Exists() {
		return zero, ErrMissingValue
	}
	if v.IsNull() {
		return zero, ErrNullValue
	}
	result, err := convertValue(reflect.ValueOf(v.raw), reflect.TypeFor[T]())
	if err != nil {
		return zero, err
	}
	return result.Interface().(T), nil
}

// Only statically primitive scalars or flat primitive slices are inputs.
// Interface-element slices (including []any) and nested slices are unsupported.
func convertValue(src reflect.Value, target reflect.Type) (reflect.Value, error) {
	sourceType := src.Type()
	if sourceType.Kind() == reflect.Slice {
		sourceType = sourceType.Elem()
	}
	if !primitiveKind(sourceType.Kind()) {
		return reflect.Value{}, ErrConversion
	}

	if target.Kind() == reflect.Slice {
		return convertSlice(src, target)
	}
	if src.Kind() == reflect.Slice {
		if src.Len() > 1 {
			return reflect.Value{}, ErrMultipleValues
		}
		if src.Len() == 0 {
			return reflect.Value{}, ErrConversion
		}
		src = src.Index(0)
	}
	text, err := primitiveText(src)
	if err != nil {
		return reflect.Value{}, err
	}
	return parsePrimitive(text, target)
}
func convertSlice(src reflect.Value, target reflect.Type) (reflect.Value, error) {
	count := 1
	if src.Kind() == reflect.Slice {
		count = src.Len()
	}
	result := reflect.MakeSlice(target, count, count)
	// Validate even empty collections' element type.
	if !primitiveKind(target.Elem().Kind()) {
		return reflect.Value{}, ErrConversion
	}
	for i := 0; i < count; i++ {
		item := src
		if src.Kind() == reflect.Slice {
			item = src.Index(i)
		}
		v, err := convertValue(item, target.Elem())
		if err != nil {
			return reflect.Value{}, err
		}
		result.Index(i).Set(v)
	}
	return result, nil
}
func primitiveKind(k reflect.Kind) bool {
	return k == reflect.String || k == reflect.Bool || (k >= reflect.Int && k <= reflect.Float64 && k != reflect.Uintptr)
}
func primitiveText(v reflect.Value) (string, error) {
	switch v.Kind() {
	case reflect.String:
		return v.String(), nil
	case reflect.Bool:
		return strconv.FormatBool(v.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return "", ErrConversion
		}
		return strconv.FormatFloat(f, 'g', -1, v.Type().Bits()), nil
	}
	return "", ErrConversion
}
func parsePrimitive(text string, target reflect.Type) (reflect.Value, error) {
	v := reflect.New(target).Elem()
	var err error
	switch target.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Bool:
		var b bool
		b, err = strconv.ParseBool(text)
		v.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var i int64
		i, err = strconv.ParseInt(text, 10, target.Bits())
		v.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		var u uint64
		u, err = strconv.ParseUint(text, 10, target.Bits())
		v.SetUint(u)
	case reflect.Float32, reflect.Float64:
		var f float64
		f, err = strconv.ParseFloat(text, target.Bits())
		if math.IsInf(f, 0) || math.IsNaN(f) {
			err = ErrConversion
		}
		v.SetFloat(f)
	default:
		err = ErrConversion
	}
	if err != nil {
		return reflect.Value{}, ErrConversion
	}
	return v, nil
}
