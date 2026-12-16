package nancygx

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

func builtInConstraints() map[string]ConstraintFactory {
	m := map[string]ConstraintFactory{}
	for _, name := range []string{"int", "long", "bool", "alpha", "decimal", "guid", "version"} {
		m[name] = simpleConstraint(name)
	}
	for _, name := range []string{"min", "max", "range", "minlength", "maxlength", "length"} {
		m[name] = boundedConstraint(name)
	}
	m["datetime"] = dateConstraint
	return m
}
func simpleConstraint(name string) ConstraintFactory {
	return func(args []string) (RouteConstraint, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("unexpected arguments")
		}
		return func(s string) (any, bool, error) { v, ok := parseSimpleConstraint(name, s); return v, ok, nil }, nil
	}
}
func parseSimpleConstraint(name, s string) (any, bool) {
	switch name {
	case "int":
		v, e := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		return int32(v), e == nil
	case "long":
		v, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v, e == nil
	case "bool":
		v := strings.TrimSpace(s)
		return strings.EqualFold(v, "true"), strings.EqualFold(v, "true") || strings.EqualFold(v, "false")
	case "alpha":
		for _, c := range s {
			if c > 65535 || !unicode.IsLetter(c) {
				return nil, false
			}
		}
		return s, true
	case "decimal":
		return parseDecimal(s)
	case "guid":
		return parseGUID(s)
	case "version":
		return parseVersion(s)
	}
	return nil, false
}
func boundedConstraint(name string) ConstraintFactory {
	return func(args []string) (RouteConstraint, error) {
		count := 1
		if name == "range" {
			count = 2
		}
		if len(args) != count && !(name == "length" && len(args) == 2) {
			return nil, fmt.Errorf("invalid arity")
		}
		bounds := []int64{}
		for _, a := range args {
			v, e := strconv.ParseInt(strings.TrimSpace(a), 10, 32)
			if e != nil {
				return nil, e
			}
			bounds = append(bounds, v)
		}
		lo, hi := int64(-2147483648), int64(2147483647)
		length := strings.Contains(name, "length")
		if length {
			lo = 0
			for _, b := range bounds {
				if b < 0 {
					return nil, fmt.Errorf("negative length")
				}
			}
		}
		switch name {
		case "min", "minlength":
			lo = bounds[0]
		case "max", "maxlength":
			hi = bounds[0]
		case "range":
			lo, hi = bounds[0], bounds[1]
		case "length":
			hi = bounds[0]
			if len(bounds) == 2 {
				lo, hi = bounds[0], bounds[1]
			}
		}
		if lo > hi {
			return nil, fmt.Errorf("unordered bounds")
		}
		return func(s string) (any, bool, error) {
			if length {
				n := int64(len(utf16.Encode([]rune(s))))
				return s, n >= lo && n <= hi, nil
			}
			v, e := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
			return int32(v), e == nil && v >= lo && v <= hi, nil
		}, nil
	}
}
