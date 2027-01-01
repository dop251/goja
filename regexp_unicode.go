package goja

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// validateUnicodeRegExp validates an ECMAScript RegExp pattern under Unicode mode ([+U])
// according to ECMA-262 21.2.1 (without Annex B.1.4 extensions).
func validateUnicodeRegExp(pattern string) error {
	p := &unicodeRegexpValidator{
		s:          pattern,
		groupNames: make(map[string]struct{}),
	}
	if err := p.parseDisjunction(); err != nil {
		return err
	}
	if p.pos < len(p.s) {
		return fmt.Errorf("unexpected character %q in unicode RegExp", p.s[p.pos])
	}
	for _, ref := range p.decimalBackrefs {
		if ref > p.captureCount {
			return fmt.Errorf("invalid backreference \\%d in unicode RegExp", ref)
		}
	}
	for _, name := range p.namedBackrefs {
		if _, ok := p.groupNames[name]; !ok {
			return fmt.Errorf("invalid named backreference \\k<%s> in unicode RegExp", name)
		}
	}
	return nil
}

const maxUnicodeRegExpDepth = 10000

type unicodeRegexpValidator struct {
	s               string
	pos             int
	depth           int
	captureCount    int
	groupNames      map[string]struct{}
	decimalBackrefs []int
	namedBackrefs   []string
}

func (p *unicodeRegexpValidator) parseDisjunction() error {
	for {
		if err := p.parseAlternative(); err != nil {
			return err
		}
		if p.pos < len(p.s) && p.s[p.pos] == '|' {
			p.pos++
			continue
		}
		return nil
	}
}

func (p *unicodeRegexpValidator) parseAlternative() error {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c == '|' || c == ')' {
			return nil
		}
		if err := p.parseTerm(); err != nil {
			return err
		}
	}
	return nil
}

func isSyntaxChar(c byte) bool {
	switch c {
	case '^', '$', '\\', '.', '*', '+', '?', '(', ')', '[', ']', '{', '}', '|':
		return true
	}
	return false
}

func (p *unicodeRegexpValidator) parseTerm() error {
	c := p.s[p.pos]
	switch c {
	case '^', '$':
		// Assertion[+U] - not quantifiable
		p.pos++
		return p.rejectQuantifier()
	case '*', '+', '?', '{':
		return fmt.Errorf("nothing to repeat at position %d", p.pos)
	case ']', '}':
		return fmt.Errorf("lone %q in unicode RegExp", c)
	case '.':
		p.pos++
		return p.parseOptionalQuantifier()
	case '[':
		if err := p.parseCharacterClass(); err != nil {
			return err
		}
		return p.parseOptionalQuantifier()
	case '(':
		isAssertion, err := p.parseGroup()
		if err != nil {
			return err
		}
		if isAssertion {
			return p.rejectQuantifier()
		}
		return p.parseOptionalQuantifier()
	case '\\':
		isAssertion, err := p.parseAtomEscape()
		if err != nil {
			return err
		}
		if isAssertion {
			return p.rejectQuantifier()
		}
		return p.parseOptionalQuantifier()
	default:
		_, size := utf8.DecodeRuneInString(p.s[p.pos:])
		p.pos += size
		return p.parseOptionalQuantifier()
	}
}

func (p *unicodeRegexpValidator) rejectQuantifier() error {
	if p.pos >= len(p.s) {
		return nil
	}
	switch p.s[p.pos] {
	case '*', '+', '?', '{':
		return fmt.Errorf("nothing to repeat after assertion at position %d", p.pos)
	}
	return nil
}

func (p *unicodeRegexpValidator) parseOptionalQuantifier() error {
	if p.pos >= len(p.s) {
		return nil
	}
	switch p.s[p.pos] {
	case '*', '+', '?':
		p.pos++
	case '{':
		if err := p.parseBraceQuantifier(); err != nil {
			return err
		}
	default:
		return nil
	}
	if p.pos < len(p.s) && p.s[p.pos] == '?' {
		p.pos++
	}
	return nil
}

func (p *unicodeRegexpValidator) parseBraceQuantifier() error {
	p.pos++ // skip '{'
	min, ok := p.readDecimalDigits()
	if !ok {
		return fmt.Errorf("incomplete quantifier in unicode RegExp")
	}
	if p.pos >= len(p.s) {
		return fmt.Errorf("incomplete quantifier in unicode RegExp")
	}
	if p.s[p.pos] == '}' {
		p.pos++
		return nil
	}
	if p.s[p.pos] != ',' {
		return fmt.Errorf("invalid quantifier in unicode RegExp")
	}
	p.pos++ // skip ','
	if p.pos >= len(p.s) {
		return fmt.Errorf("incomplete quantifier in unicode RegExp")
	}
	if p.s[p.pos] == '}' {
		p.pos++
		return nil
	}
	max, ok := p.readDecimalDigits()
	if !ok {
		return fmt.Errorf("invalid quantifier in unicode RegExp")
	}
	if p.pos >= len(p.s) || p.s[p.pos] != '}' {
		return fmt.Errorf("incomplete quantifier in unicode RegExp")
	}
	p.pos++ // skip '}'
	if max < min {
		return fmt.Errorf("numbers out of order in {} quantifier")
	}
	return nil
}

func (p *unicodeRegexpValidator) readDecimalDigits() (uint64, bool) {
	start := p.pos
	var val uint64
	overflow := false
	for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
		d := uint64(p.s[p.pos] - '0')
		if !overflow {
			if val > (^uint64(0)-d)/10 {
				overflow = true
				val = ^uint64(0)
			} else {
				val = val*10 + d
			}
		}
		p.pos++
	}
	return val, p.pos > start
}

func (p *unicodeRegexpValidator) parseGroup() (isAssertion bool, err error) {
	p.depth++
	if p.depth > maxUnicodeRegExpDepth {
		return false, fmt.Errorf("maximum nesting depth exceeded in unicode RegExp")
	}
	defer func() { p.depth-- }()

	p.pos++ // skip '('
	if p.pos >= len(p.s) {
		return false, fmt.Errorf("unterminated group")
	}
	if p.s[p.pos] == '?' {
		p.pos++
		if p.pos >= len(p.s) {
			return false, fmt.Errorf("invalid group")
		}
		switch p.s[p.pos] {
		case ':':
			p.pos++
		case '=', '!':
			p.pos++
			isAssertion = true
		case 'i', 'm', 's', '-':
			// ES2025 RegExp modifiers: (?ims-ims:...)
			// Duplicate flags, enabling+disabling the same flag, and empty (?-:...) are invalid.
			var addFlags, removeFlags byte
			seenDash := false
			foundColon := false
			for p.pos < len(p.s) {
				ch := p.s[p.pos]
				if ch == ':' {
					p.pos++
					foundColon = true
					break
				}
				if ch == '-' {
					if seenDash {
						return false, fmt.Errorf("invalid group modifier")
					}
					seenDash = true
					p.pos++
					continue
				}
				var bit byte
				switch ch {
				case 'i':
					bit = 1
				case 'm':
					bit = 2
				case 's':
					bit = 4
				default:
					return false, fmt.Errorf("invalid group modifier")
				}
				if !seenDash {
					if addFlags&bit != 0 {
						return false, fmt.Errorf("duplicate group modifier flag %q", ch)
					}
					addFlags |= bit
				} else {
					if removeFlags&bit != 0 || addFlags&bit != 0 {
						return false, fmt.Errorf("duplicate or conflicting group modifier flag %q", ch)
					}
					removeFlags |= bit
				}
				p.pos++
			}
			if !foundColon || (addFlags == 0 && removeFlags == 0) {
				return false, fmt.Errorf("invalid group modifier")
			}
		case '<':
			p.pos++
			if p.pos >= len(p.s) {
				return false, fmt.Errorf("invalid group")
			}
			if p.s[p.pos] == '=' || p.s[p.pos] == '!' {
				p.pos++
				isAssertion = true
			} else {
				name, err := p.parseGroupName()
				if err != nil {
					return false, err
				}
				p.groupNames[name] = struct{}{}
				p.captureCount++
			}
		default:
			return false, fmt.Errorf("invalid group specifier (?%c)", p.s[p.pos])
		}
	} else {
		p.captureCount++
	}
	if err := p.parseDisjunction(); err != nil {
		return false, err
	}
	if p.pos >= len(p.s) || p.s[p.pos] != ')' {
		return false, fmt.Errorf("unterminated group")
	}
	p.pos++ // skip ')'
	return isAssertion, nil
}

func (p *unicodeRegexpValidator) parseGroupName() (string, error) {
	var sb strings.Builder
	first := true
	for p.pos < len(p.s) {
		if p.s[p.pos] == '>' {
			if first {
				return "", fmt.Errorf("empty group name")
			}
			p.pos++
			return sb.String(), nil
		}
		var r rune
		if p.s[p.pos] == '\\' {
			p.pos++
			if p.pos >= len(p.s) || p.s[p.pos] != 'u' {
				return "", fmt.Errorf("invalid escape in group name")
			}
			p.pos++
			cp, err := p.parseUnicodeEscapeValue()
			if err != nil {
				return "", err
			}
			r = cp
		} else {
			rn, size := utf8.DecodeRuneInString(p.s[p.pos:])
			p.pos += size
			r = rn
		}
		if first {
			if !isRegExpIdStart(r) {
				return "", fmt.Errorf("invalid group name start character %U", r)
			}
			first = false
		} else {
			if !isRegExpIdPart(r) {
				return "", fmt.Errorf("invalid group name part character %U", r)
			}
		}
		sb.WriteRune(r)
	}
	return "", fmt.Errorf("unterminated group name")
}

func isRegExpIdStart(r rune) bool {
	if r == '$' || r == '_' {
		return true
	}
	return unicode.Is(unicode.Other_ID_Start, r) || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r)
}

func isRegExpIdPart(r rune) bool {
	if r == '$' || r == '_' || r == 0x200C || r == 0x200D {
		return true
	}
	return isRegExpIdStart(r) || unicode.Is(unicode.Other_ID_Continue, r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) ||
		unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Pc, r)
}

func (p *unicodeRegexpValidator) parseAtomEscape() (isAssertion bool, err error) {
	p.pos++ // skip '\'
	if p.pos >= len(p.s) {
		return false, fmt.Errorf("\\ at end of pattern")
	}
	c := p.s[p.pos]
	switch c {
	case 'b', 'B':
		p.pos++
		return true, nil
	case 'd', 'D', 's', 'S', 'w', 'W':
		p.pos++
		return false, nil
	case 'f', 'n', 'r', 't', 'v':
		p.pos++
		return false, nil
	case 'c':
		p.pos++
		if p.pos >= len(p.s) || !((p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z') || (p.s[p.pos] >= 'A' && p.s[p.pos] <= 'Z')) {
			return false, fmt.Errorf("invalid control escape in unicode RegExp")
		}
		p.pos++
		return false, nil
	case '0':
		p.pos++
		if p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			return false, fmt.Errorf("invalid octal escape in unicode RegExp")
		}
		return false, nil
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		val, _ := p.readDecimalDigits()
		if val > 1<<30 {
			val = 1 << 30
		}
		p.decimalBackrefs = append(p.decimalBackrefs, int(val))
		return false, nil
	case 'x':
		p.pos++
		if _, err := p.parseHexDigits(2); err != nil {
			return false, err
		}
		return false, nil
	case 'u':
		p.pos++
		if _, err := p.parseUnicodeEscapeValue(); err != nil {
			return false, err
		}
		return false, nil
	case 'p', 'P':
		p.pos++
		if err := p.parseUnicodePropertyEscape(); err != nil {
			return false, err
		}
		return false, nil
	case 'k':
		p.pos++
		if p.pos >= len(p.s) || p.s[p.pos] != '<' {
			return false, fmt.Errorf("invalid named backreference in unicode RegExp")
		}
		p.pos++
		name, err := p.parseGroupName()
		if err != nil {
			return false, err
		}
		p.namedBackrefs = append(p.namedBackrefs, name)
		return false, nil
	case '/':
		p.pos++
		return false, nil
	default:
		if isSyntaxChar(c) {
			p.pos++
			return false, nil
		}
		return false, fmt.Errorf("invalid escape \\%c in unicode RegExp", c)
	}
}

func (p *unicodeRegexpValidator) parseUnicodePropertyEscape() error {
	if p.pos >= len(p.s) || p.s[p.pos] != '{' {
		return fmt.Errorf("invalid unicode property escape")
	}
	p.pos++ // skip '{'
	start := p.pos
	for p.pos < len(p.s) && p.s[p.pos] != '}' {
		c := p.s[p.pos]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '=') {
			return fmt.Errorf("invalid character in unicode property escape")
		}
		p.pos++
	}
	if p.pos == start || p.pos >= len(p.s) || p.s[p.pos] != '}' {
		return fmt.Errorf("unterminated unicode property escape")
	}
	p.pos++ // skip '}'
	return nil
}

func (p *unicodeRegexpValidator) parseHexDigits(n int) (rune, error) {
	if p.pos+n > len(p.s) {
		return 0, fmt.Errorf("incomplete hex escape in unicode RegExp")
	}
	v, ok := decodeHex(p.s[p.pos : p.pos+n])
	if !ok {
		return 0, fmt.Errorf("invalid hex escape in unicode RegExp")
	}
	p.pos += n
	return rune(v), nil
}

func (p *unicodeRegexpValidator) parseUnicodeEscapeValue() (rune, error) {
	if p.pos >= len(p.s) {
		return 0, fmt.Errorf("incomplete unicode escape")
	}
	if p.s[p.pos] == '{' {
		p.pos++
		start := p.pos
		var val int
		for p.pos < len(p.s) && p.s[p.pos] != '}' {
			ch := p.s[p.pos]
			var d int
			switch {
			case '0' <= ch && ch <= '9':
				d = int(ch - '0')
			case 'a' <= ch && ch <= 'f':
				d = int(ch-'a') + 10
			case 'A' <= ch && ch <= 'F':
				d = int(ch-'A') + 10
			default:
				return 0, fmt.Errorf("invalid unicode escape sequence")
			}
			val = val*16 + d
			if val > 0x10FFFF {
				return 0, fmt.Errorf("unicode escape out of range")
			}
			p.pos++
		}
		if p.pos == start || p.pos >= len(p.s) || p.s[p.pos] != '}' {
			return 0, fmt.Errorf("invalid unicode escape sequence")
		}
		p.pos++ // skip '}'
		return rune(val), nil
	}
	r1, err := p.parseHexDigits(4)
	if err != nil {
		return 0, err
	}
	if isUTF16FirstSurrogate(uint16(r1)) && p.pos+6 <= len(p.s) && p.s[p.pos] == '\\' && p.s[p.pos+1] == 'u' {
		if r2, ok := decodeHex(p.s[p.pos+2 : p.pos+6]); ok && isUTF16SecondSurrogate(uint16(r2)) {
			p.pos += 6
			return utf16.DecodeRune(r1, rune(r2)), nil
		}
	}
	return r1, nil
}

func (p *unicodeRegexpValidator) parseCharacterClass() error {
	p.pos++ // skip '['
	if p.pos < len(p.s) && p.s[p.pos] == '^' {
		p.pos++
	}
	for p.pos < len(p.s) {
		if p.s[p.pos] == ']' {
			p.pos++
			return nil
		}
		cp1, isClass1, err := p.parseClassAtom()
		if err != nil {
			return err
		}
		if p.pos < len(p.s) && p.s[p.pos] == '-' && p.pos+1 < len(p.s) && p.s[p.pos+1] != ']' {
			p.pos++ // skip '-'
			cp2, isClass2, err := p.parseClassAtom()
			if err != nil {
				return err
			}
			if isClass1 || isClass2 {
				return fmt.Errorf("invalid character class range in unicode RegExp")
			}
			if cp1 > cp2 {
				return fmt.Errorf("range out of order in character class")
			}
		}
	}
	return fmt.Errorf("unterminated character class")
}

func (p *unicodeRegexpValidator) parseClassAtom() (cp rune, isClassEscape bool, err error) {
	if p.s[p.pos] != '\\' {
		r, size := utf8.DecodeRuneInString(p.s[p.pos:])
		p.pos += size
		return r, false, nil
	}
	p.pos++ // skip '\'
	if p.pos >= len(p.s) {
		return 0, false, fmt.Errorf("\\ at end of pattern")
	}
	c := p.s[p.pos]
	switch c {
	case 'd', 'D', 's', 'S', 'w', 'W':
		p.pos++
		return 0, true, nil
	case 'p', 'P':
		p.pos++
		if err := p.parseUnicodePropertyEscape(); err != nil {
			return 0, false, err
		}
		return 0, true, nil
	case 'b':
		p.pos++
		return '\b', false, nil
	case 'f':
		p.pos++
		return '\f', false, nil
	case 'n':
		p.pos++
		return '\n', false, nil
	case 'r':
		p.pos++
		return '\r', false, nil
	case 't':
		p.pos++
		return '\t', false, nil
	case 'v':
		p.pos++
		return '\v', false, nil
	case '-':
		p.pos++
		return '-', false, nil
	case '/':
		p.pos++
		return '/', false, nil
	case 'c':
		p.pos++
		if p.pos >= len(p.s) || !((p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z') || (p.s[p.pos] >= 'A' && p.s[p.pos] <= 'Z')) {
			return 0, false, fmt.Errorf("invalid control escape in character class")
		}
		ch := p.s[p.pos]
		p.pos++
		return rune(ch % 32), false, nil
	case '0':
		p.pos++
		if p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			return 0, false, fmt.Errorf("invalid octal escape in character class")
		}
		return 0, false, nil
	case 'x':
		p.pos++
		r, err := p.parseHexDigits(2)
		return r, false, err
	case 'u':
		p.pos++
		r, err := p.parseUnicodeEscapeValue()
		return r, false, err
	default:
		if isSyntaxChar(c) {
			p.pos++
			return rune(c), false, nil
		}
		return 0, false, fmt.Errorf("invalid class escape \\%c in unicode RegExp", c)
	}
}
