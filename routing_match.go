package nancygx

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Failed states depend only on pattern/path positions, never on captured values.
// Memoization and a hard work budget bound optional/greedy branching.
func (p routePattern) match(path []pathSegment) (routeMatch, bool, error) {
	if len(path) > 2048 {
		return routeMatch{}, false, fmt.Errorf("nancygx: route work limit")
	}
	bytes := 0
	prefixBytes := make([]int, len(path)+1)
	for i, s := range path {
		bytes += len(s.escaped) + 1
		prefixBytes[i+1] = bytes
	}
	if bytes > 65536 {
		return routeMatch{}, false, fmt.Errorf("nancygx: route work limit")
	}
	failed := map[[2]int]bool{}
	work := 0
	byteWork := 0
	var visit func(int, int) (routeMatch, bool, error)
	visit = func(i, j int) (routeMatch, bool, error) {
		work++
		if work > 32768 {
			return routeMatch{}, false, fmt.Errorf("nancygx: route work limit")
		}
		if i == len(p.segments) {
			return routeMatch{params: map[string]string{}, values: make(Dictionary)}, pathConsumed(path, j), nil
		}
		key := [2]int{i, j}
		if failed[key] {
			return routeMatch{}, false, nil
		}
		s := p.segments[i]
		max := j + 1
		if s.greedy || s.remainder {
			max = len(path)
		}
		for end := j + 1; end <= max && end <= len(path); end++ {
			if s.remainder && end != len(path) {
				continue
			}
			byteWork += prefixBytes[end] - prefixBytes[j]
			if byteWork > 4*1024*1024 {
				return routeMatch{}, false, fmt.Errorf("nancygx: route work limit")
			}
			captures, ok := s.capture(path[j:end])
			if !ok {
				continue
			}
			typedValues, ok, err := s.convertCaptures(captures)
			if err != nil {
				return routeMatch{}, false, err
			}
			if !ok {
				continue
			}
			result, ok, err := visit(i+1, end)
			if err != nil {
				return routeMatch{}, false, err
			}
			if ok {
				for k, v := range captures {
					result.params[k] = v
				}
				for k, v := range typedValues {
					result.values[k] = v
				}
				if i > 0 && s.countsAsNode() {
					result.length++
					result.score += s.score
				}
				return result, true, nil
			}
		}
		if s.optional {
			result, ok, err := visit(i+1, j)
			if ok && s.fallback != "" {
				result.params[s.name] = s.fallback
				result.values[s.name] = s.fallback
			}
			if ok || err != nil {
				return result, ok, err
			}
		}
		failed[key] = true
		return routeMatch{}, false, nil
	}
	return visit(0, 0)
}
func (s segment) capture(path []pathSegment) (map[string]string, bool) {
	if s.expression != nil {
		text := path[0].decoded
		if s.composite {
			text = path[0].escaped
			if s.ignoreCase && !s.decodedPath {
				text = unicodeLiteral(text)
			}
		}
		if s.remainder {
			text = joinDecoded(path)
		}
		indices := s.expression.FindStringSubmatchIndex(text)
		if indices == nil {
			return nil, false
		}
		params := map[string]string{}
		for i := 0; i < len(indices)/2; i++ {
			if indices[2*i] < 0 {
				continue
			}
			value := text[indices[2*i]:indices[2*i+1]]
			if s.composite {
				if i == 0 {
					continue
				}
				decoded, err := value, error(nil)
				if !s.decodedPath {
					decoded, err = url.PathUnescape(value)
				}
				if err != nil {
					return nil, false
				}
				params[s.names[i-1]] = decoded
				continue
			}
			params[strconv.Itoa(i)] = value
			if name := s.expression.SubexpNames()[i]; name != "" {
				params[name] = value
			}
		}
		return params, true
	}
	if s.name != "" {
		for _, part := range path {
			if part.escaped == "" {
				return nil, false
			}
		}
		return map[string]string{s.name: joinDecoded(path)}, true
	}
	if s.ignoreCase {
		text := path[0].escaped
		if !s.decodedPath {
			text = unicodeLiteral(text)
		}
		return nil, strings.EqualFold(s.literal, text)
	}
	return nil, s.literal == path[0].escaped
}
func joinDecoded(path []pathSegment) string {
	parts := make([]string, len(path))
	for i, s := range path {
		parts[i] = s.decoded
	}
	return strings.Join(parts, "/")
}

// A root request has one structural slash rather than a captured empty segment.
func pathConsumed(path []pathSegment, position int) bool {
	return position == len(path) || (position == 1 && len(path) == 2 && path[0].escaped == "" && path[1].escaped == "")
}
func (s segment) countsAsNode() bool { return s.name != "" || s.expression != nil || s.literal != "" }

// convertCaptures evaluates callbacks once and keeps candidate values branch local.
func (s segment) convertCaptures(captures map[string]string) (Dictionary, bool, error) {
	values := make(Dictionary, len(captures))
	for k, v := range captures {
		values[k] = v
	}
	for i, callback := range s.constraints {
		if callback == nil {
			continue
		}
		v, ok, err := callConstraint(callback, captures[s.names[i]])
		if err != nil || !ok {
			return nil, false, err
		}
		values[s.names[i]] = v
	}
	if s.constraint != nil {
		v, ok, err := callConstraint(s.constraint, captures[s.name])
		if err != nil || !ok {
			return nil, false, err
		}
		values[s.name] = v
	}
	return values, true, nil
}
