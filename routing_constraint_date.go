package nancygx

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

func dateConstraint(args []string) (RouteConstraint, error) {
	layouts := []string{time.RFC3339Nano, "2006-01-02", "2006-01-02 15:04:05"}
	if len(args) > 1 {
		return nil, fmt.Errorf("datetime requires zero or one format")
	}
	var exact *regexp.Regexp
	if len(args) == 1 {
		layout, pattern, e := dateLayout(args[0])
		if e != nil {
			return nil, e
		}
		layouts = []string{layout}
		exact = regexp.MustCompile(pattern)
	}
	return func(s string) (any, bool, error) {
		if exact != nil {
			var ok bool
			s, ok = normalizeFormattedDate(s, exact)
			if !ok {
				return nil, false, nil
			}
		}
		for _, layout := range layouts {
			text := s
			if exact == nil && layout == "2006-01-02 15:04:05" {
				text = strings.ReplaceAll(text, "+", " ")
			}
			v, e := time.Parse(layout, text)
			if e == nil {
				return v, true, nil
			}
		}
		return nil, false, nil
	}, nil
}
func dateLayout(format string) (string, string, error) {
	tokens := map[string]string{"yyyy": "2006", "yy": "06", "MM": "01", "dd": "02", "HH": "15", "hh": "03", "mm": "04", "ss": "05", "tt": "PM", "z": "-07", "zz": "-07", "zzz": "-07:00"}
	patterns := map[string]string{"yyyy": "[0-9]{4}", "yy": "[0-9]{2}", "MM": "[0-9]{2}", "dd": "[0-9]{2}", "HH": "[0-9]{2}", "hh": "[0-9]{2}", "mm": "[0-9]{2}", "ss": "[0-9]{2}", "tt": "(?:AM|PM)", "z": "(?P<offset>[+-][0-9]{1,2})", "zz": "[+-][0-9]{2}", "zzz": "[+-][0-9]{2}:[0-9]{2}"}
	var out, pattern strings.Builder
	literalCount := 0
	literal := func(text string) {
		out.WriteString("X")
		pattern.WriteString(fmt.Sprintf("(?P<literal%d>%s)", literalCount, regexp.QuoteMeta(text)))
		literalCount++
	}
	pattern.WriteString("^")
	for i := 0; i < len(format); {
		c := format[i]
		if c == '\\' {
			i++
			if i == len(format) {
				return "", "", fmt.Errorf("dangling date escape")
			}
			literal(string(format[i]))
			i++
			continue
		}
		if c == '\'' || c == '"' {
			quote := c
			i++
			start := i
			for i < len(format) && format[i] != quote {
				i++
			}
			if i == len(format) {
				return "", "", fmt.Errorf("unclosed date literal")
			}
			literal(format[start:i])
			i++
			continue
		}
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			j := i + 1
			for j < len(format) && format[j] == c {
				j++
			}
			token := format[i:j]
			mapped, ok := tokens[token]
			if c == 'f' && j-i <= 7 {
				mapped = strings.Repeat("0", j-i)
				patterns[token] = fmt.Sprintf("[0-9]{%d}", j-i)
				ok = true
			}
			if !ok {
				return "", "", fmt.Errorf("unsupported datetime token %q", token)
			}
			out.WriteString(mapped)
			pattern.WriteString(patterns[token])
			i = j
			continue
		}
		out.WriteByte(c)
		pattern.WriteString(regexp.QuoteMeta(string(c)))
		i++
	}
	if out.Len() == 0 {
		return "", "", fmt.Errorf("empty datetime format")
	}
	pattern.WriteString("$")
	return out.String(), pattern.String(), nil
}

// Literal groups are masked before Go parsing so even quoted Go layout words
// such as Jan, PM or 2006 remain literal data rather than accidental date tokens.
func normalizeFormattedDate(text string, re *regexp.Regexp) (string, bool) {
	indices := re.FindStringSubmatchIndex(text)
	if indices == nil {
		return "", false
	}
	var out strings.Builder
	cursor := 0
	for i, name := range re.SubexpNames() {
		if i == 0 || name == "" {
			continue
		}
		start, end := indices[2*i], indices[2*i+1]
		out.WriteString(text[cursor:start])
		value := text[start:end]
		if name == "offset" && len(value) == 2 {
			value = value[:1] + "0" + value[1:]
		}
		if strings.HasPrefix(name, "literal") {
			value = "X"
		}
		out.WriteString(value)
		cursor = end
	}
	out.WriteString(text[cursor:])
	return out.String(), true
}
