package nancygx

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Decimal stores an exact decimal with a 96-bit coefficient and scale at most 28.
type Decimal struct{ text string }

func (d Decimal) String() string {
	if d.text == "" {
		return "0"
	}
	return d.text
}

// Rat returns an independent mutable rational copy.
func (d Decimal) Rat() *big.Rat { v, _ := new(big.Rat).SetString(d.String()); return v }

var decimalSyntax = regexp.MustCompile(`^[0-9]+(?:,[0-9]*)*(?:[.][0-9]*)?$|^[.][0-9]+$`)

func parseDecimal(s string) (Decimal, bool) {
	s = strings.TrimSpace(s)
	negative := false
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		negative = s[0] == '-'
		s = s[1:]
	} else if strings.HasSuffix(s, "+") || strings.HasSuffix(s, "-") {
		negative = s[len(s)-1] == '-'
		s = strings.TrimSpace(s[:len(s)-1])
	}
	if !decimalSyntax.MatchString(s) {
		return Decimal{}, false
	}
	s = strings.ReplaceAll(s, ",", "")
	whole, frac, _ := strings.Cut(s, ".")
	frac = strings.TrimRight(frac, "0")
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	coefficient, _ := new(big.Int).SetString(whole+frac, 10)
	if len(frac) > 28 || coefficient.BitLen() > 96 {
		return Decimal{}, false
	}
	s = whole
	if frac != "" {
		s += "." + frac
	}
	if negative && coefficient.Sign() != 0 {
		s = "-" + s
	}
	return Decimal{s}, true
}

// GUID holds the canonical byte order of a Guid value.
type GUID [16]byte

func (g GUID) String() string {
	s := hex.EncodeToString(g[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

var guidX = regexp.MustCompile(`(?i)^\{0x([0-9a-f]{1,8}),0x([0-9a-f]{1,4}),0x([0-9a-f]{1,4}),\{0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2}),0x([0-9a-f]{1,2})\}\}$`)

func parseGUID(s string) (GUID, bool) {
	var g GUID
	s = strings.TrimSpace(s)
	if m := guidX.FindStringSubmatch(strings.ReplaceAll(s, " ", "")); m != nil {
		s = ""
		for i, v := range m[1:] {
			width := 2
			if i == 0 {
				width = 8
			}
			if i == 1 || i == 2 {
				width = 4
			}
			s += strings.Repeat("0", width-len(v)) + v
		}
	} else {
		if len(s) == 38 && (s[0] == '{' && s[37] == '}' || s[0] == '(' && s[37] == ')') {
			s = s[1:37]
		}
		if len(s) == 36 {
			if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
				return g, false
			}
			s = strings.ReplaceAll(s, "-", "")
		}
	}
	if len(s) != 32 {
		return g, false
	}
	v, e := hex.DecodeString(s)
	if e != nil {
		return g, false
	}
	copy(g[:], v)
	return g, true
}

// Version is a System.Version value; absent Build and Revision are -1.
type Version struct{ Major, Minor, Build, Revision int32 }

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d", v.Major, v.Minor)
	if v.Build >= 0 {
		s += fmt.Sprintf(".%d", v.Build)
	}
	if v.Revision >= 0 {
		s += fmt.Sprintf(".%d", v.Revision)
	}
	return s
}
func parseVersion(s string) (Version, bool) {
	v := Version{Build: -1, Revision: -1}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return v, false
	}
	fields := []*int32{&v.Major, &v.Minor, &v.Build, &v.Revision}
	for i, p := range parts {
		n, e := strconv.ParseInt(strings.TrimSpace(p), 10, 32)
		if e != nil || n < 0 {
			return v, false
		}
		*fields[i] = int32(n)
	}
	return v, true
}
