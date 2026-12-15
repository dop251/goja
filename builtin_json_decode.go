package goja

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dop251/goja/unistring"
)

const maxJSONParseDepth = 10000

type jsonPair struct {
	key   unistring.String
	value Value
}

type jsonParser struct {
	r *Runtime

	// Positions count bytes for UTF-8 input and code units for UTF-16.
	// All JSON syntax outside string contents is ASCII.
	data   string
	wide   []uint16
	length int
	pos    int
	depth  int
	keys   map[string]unistring.String

	// reusable scratch stacks shared across nesting levels
	pairs    []jsonPair
	elements []Value
}

// Keep imported Go strings in UTF-8. Native JS strings may contain lone
// surrogates, which would be lost if converted with String().
func (r *Runtime) parseJSON(data String) Value {
	p := jsonParser{r: r}
	if imported, ok := data.(*importedString); ok {
		p.data = imported.s
	} else {
		ascii, wide := devirtualizeString(data)
		if wide != nil {
			p.wide = wide[1:] // skip the internal BOM
		} else {
			p.data = string(ascii)
		}
	}
	p.length = len(p.data) + len(p.wide)
	v := p.parseValue()
	p.skipWS()
	if p.pos < p.length {
		p.errUnexpectedToken(p.pos)
	}
	return v
}

func (p *jsonParser) at(i int) uint16 {
	if p.wide != nil {
		return p.wide[i]
	}
	return uint16(p.data[i])
}

func (p *jsonParser) writeSpan(sb *StringBuilder, start, end int) {
	if p.wide != nil {
		for _, unit := range p.wide[start:end] {
			sb.WriteRune(rune(unit))
		}
	} else {
		sb.WriteUTF8String(p.data[start:end])
	}
}

func (p *jsonParser) error(msg string) {
	panic(p.r.newError(p.r.getSyntaxError(), msg))
}

func (p *jsonParser) errUnexpectedEnd() {
	p.error("Unexpected end of JSON input")
}

func (p *jsonParser) errUnexpectedToken(pos int) {
	p.error("Unexpected token " + string(rune(p.at(pos))) + " in JSON at position " + strconv.Itoa(pos))
}

func (p *jsonParser) skipWS() {
	for p.pos < p.length {
		switch p.at(p.pos) {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *jsonParser) parseValue() Value {
	p.skipWS()
	if p.pos >= p.length {
		p.errUnexpectedEnd()
	}
	switch c := p.at(p.pos); c {
	case '{':
		p.pos++
		return p.parseObject()
	case '[':
		p.pos++
		return p.parseArray()
	case '"':
		p.pos++
		return p.parseString()
	case 't':
		p.parseLiteral("true")
		return valueTrue
	case 'f':
		p.parseLiteral("false")
		return valueFalse
	case 'n':
		p.parseLiteral("null")
		return _null
	default:
		if c == '-' || c >= '0' && c <= '9' {
			return p.parseNumber()
		}
		p.errUnexpectedToken(p.pos)
	}
	return nil
}

func (p *jsonParser) parseLiteral(lit string) {
	if p.length-p.pos < len(lit) {
		p.errUnexpectedEnd()
	}
	for i := 0; i < len(lit); i++ {
		if p.at(p.pos+i) != uint16(lit[i]) {
			p.errUnexpectedToken(p.pos + i)
		}
	}
	p.pos += len(lit)
}

func (p *jsonParser) enter() {
	p.depth++
	if p.depth > maxJSONParseDepth {
		p.error("Maximum JSON parse depth exceeded")
	}
}

func (p *jsonParser) parseObject() *Object {
	p.enter()
	p.skipWS()
	if p.pos >= p.length {
		p.errUnexpectedEnd()
	}
	if p.at(p.pos) == '}' {
		p.pos++
		p.depth--
		return p.r.NewObject()
	}
	base := len(p.pairs)
	for {
		p.skipWS()
		if p.pos >= p.length {
			p.errUnexpectedEnd()
		}
		if p.at(p.pos) != '"' {
			p.errUnexpectedToken(p.pos)
		}
		p.pos++
		key := p.parseObjectKey()
		p.skipWS()
		if p.pos >= p.length {
			p.errUnexpectedEnd()
		}
		if p.at(p.pos) != ':' {
			p.errUnexpectedToken(p.pos)
		}
		p.pos++
		value := p.parseValue()
		p.pairs = append(p.pairs, jsonPair{key: key, value: value})
		p.skipWS()
		if p.pos >= p.length {
			p.errUnexpectedEnd()
		}
		switch p.at(p.pos) {
		case ',':
			p.pos++
		case '}':
			p.pos++
			p.depth--
			object := p.makeObject(p.pairs[base:])
			p.pairs = p.pairs[:base]
			return object
		default:
			p.errUnexpectedToken(p.pos)
		}
	}
}

func (p *jsonParser) makeObject(pairs []jsonPair) *Object {
	// Repeated keys can make the number of pairs much larger than the
	// property count. The parser's interned keys give another upper bound.
	size := min(len(pairs), len(p.keys))
	var obj *Object
	if size <= tinyObjectMaxProps {
		tiny := p.r.newTinyObject(p.r.global.ObjectPrototype)
		tiny.values = make([]Value, 0, size)
		obj = tiny.val
	} else {
		base := p.r.newBaseObject(p.r.global.ObjectPrototype, classObject)
		base.values = make(map[unistring.String]Value, size)
		base.propNames = make([]unistring.String, 0, size)
		obj = base.val
	}
	for _, pair := range pairs {
		// An indexed key can switch obj.self from tinyObject to baseObject.
		obj.self._putProp(pair.key, pair.value, true, true, true)
	}
	return obj
}

func (p *jsonParser) parseArray() *Object {
	p.enter()
	p.skipWS()
	if p.pos >= p.length {
		p.errUnexpectedEnd()
	}
	if p.at(p.pos) == ']' {
		p.pos++
		p.depth--
		return p.r.newArrayValues(nil)
	}
	base := len(p.elements)
	for {
		p.elements = append(p.elements, p.parseValue())
		p.skipWS()
		if p.pos >= p.length {
			p.errUnexpectedEnd()
		}
		switch p.at(p.pos) {
		case ',':
			p.pos++
		case ']':
			p.pos++
			p.depth--
			if p.depth == 0 && cap(p.elements)-len(p.elements) <= len(p.elements)/8 {
				// No outer array needs the scratch storage after the root closes.
				// Reuse only tightly sized buffers to limit retained spare capacity.
				values := p.elements
				clear(values[len(values):cap(values)])
				p.elements = nil
				return p.r.newArrayValues(values)
			}
			values := make([]Value, len(p.elements)-base)
			copy(values, p.elements[base:])
			p.elements = p.elements[:base]
			return p.r.newArrayValues(values)
		default:
			p.errUnexpectedToken(p.pos)
		}
	}
}

// scanString finds the end of the string literal starting at p.pos (after the
// opening quote) without decoding escapes.
func (p *jsonParser) scanString() (end int, hasEscapes, hasNonAscii bool) {
	if p.wide != nil {
		return scanJSONString(p, p.wide)
	}
	return scanJSONString(p, []byte(p.data))
}

// Select the unit width once for each token, outside the scanning loops.
func scanJSONString[T byte | uint16](p *jsonParser, data []T) (end int, hasEscapes, hasNonAscii bool) {
	for i := p.pos; i < len(data); i++ {
		switch c := data[i]; {
		case c == '"':
			return i, hasEscapes, hasNonAscii
		case c == '\\':
			hasEscapes = true
			i++ // skip the escaped char; it cannot be a closing quote
		case c < 0x20:
			p.errUnexpectedToken(i)
		case c >= utf8.RuneSelf:
			hasNonAscii = true
		}
	}
	p.errUnexpectedEnd()
	return
}

// parseObjectKey parses a string literal at p.pos (after the opening quote),
// interning the result so repeated keys are only allocated once.
func (p *jsonParser) parseObjectKey() unistring.String {
	end, hasEscapes, hasNonAscii := p.scanString()
	// A parse has only one input encoding. Compare the original bytes so
	// even escaped keys and lone surrogates need decoding only on a miss.
	var raw []byte
	if p.wide != nil {
		raw = uint16AsBytes(p.wide[p.pos:end])
	} else {
		raw = []byte(p.data[p.pos:end])
	}
	if key, ok := p.keys[string(raw)]; ok {
		p.pos = end + 1
		return key
	}
	mapKey := string(raw)
	var key unistring.String
	if p.wide == nil && !hasEscapes && !hasNonAscii {
		key = unistring.String(mapKey)
		p.pos = end + 1
	} else {
		key = p.decodeString(end, hasEscapes, hasNonAscii).string()
	}
	if p.keys == nil {
		p.keys = make(map[string]unistring.String)
	}
	p.keys[mapKey] = key
	return key
}

// parseString parses a string literal at p.pos (after the opening quote).
func (p *jsonParser) parseString() String {
	return p.decodeString(p.scanString())
}

func (p *jsonParser) decodeString(end int, hasEscapes, hasNonAscii bool) String {
	if hasEscapes {
		return p.parseStringSlow(end)
	}
	start := p.pos
	p.pos = end + 1
	if p.wide != nil {
		return StringFromUTF16(p.wide[start:end])
	}
	raw := p.data[start:end]
	if !hasNonAscii {
		return asciiString(strings.Clone(raw))
	}
	return newStringValue(raw)
}

func (p *jsonParser) parseStringSlow(approxEnd int) String {
	var sb StringBuilder
	sb.Grow(approxEnd - p.pos)
	i := p.pos
	start := i
	for i < p.length {
		switch c := p.at(i); {
		case c == '"':
			p.writeSpan(&sb, start, i)
			p.pos = i + 1
			return sb.String()
		case c == '\\':
			p.writeSpan(&sb, start, i)
			i++
			if i >= p.length {
				p.errUnexpectedEnd()
			}
			switch e := p.at(i); e {
			case '"', '\\', '/':
				sb.WriteRune(rune(e))
				i++
			case 'b':
				sb.WriteRune('\b')
				i++
			case 'f':
				sb.WriteRune('\f')
				i++
			case 'n':
				sb.WriteRune('\n')
				i++
			case 'r':
				sb.WriteRune('\r')
				i++
			case 't':
				sb.WriteRune('\t')
				i++
			case 'u':
				if i+4 >= p.length {
					p.errUnexpectedEnd()
				}
				var code rune
				for j := i + 1; j <= i+4; j++ {
					code <<= 4
					switch d := p.at(j); {
					case d >= '0' && d <= '9':
						code |= rune(d - '0')
					case d >= 'a' && d <= 'f':
						code |= rune(d-'a') + 10
					case d >= 'A' && d <= 'F':
						code |= rune(d-'A') + 10
					default:
						p.errUnexpectedToken(j)
					}
				}
				// written as a raw UTF-16 unit; lone surrogates are preserved
				sb.WriteRune(code)
				i += 5
			default:
				p.errUnexpectedToken(i)
			}
			start = i
		case c < 0x20:
			p.errUnexpectedToken(i)
		default:
			i++
		}
	}
	p.errUnexpectedEnd()
	return nil
}

func (p *jsonParser) parseNumber() Value {
	if p.wide != nil {
		return parseJSONNumber(p, p.wide)
	}
	return parseJSONNumber(p, []byte(p.data))
}

func parseJSONNumber[T byte | uint16](p *jsonParser, data []T) Value {
	start := p.pos
	i := p.pos
	neg := false
	if data[i] == '-' {
		neg = true
		i++
	}
	if i >= len(data) {
		p.errUnexpectedEnd()
	}
	var intVal int64
	digits := 0
	if data[i] == '0' {
		i++
		digits = 1
	} else if c := data[i]; c >= '1' && c <= '9' {
		for i < len(data) {
			c := data[i]
			if c < '0' || c > '9' {
				break
			}
			intVal = intVal*10 + int64(c-'0')
			digits++
			i++
		}
	} else {
		p.errUnexpectedToken(i)
	}
	isFloat := false
	if i < len(data) && data[i] == '.' {
		isFloat = true
		i++
		if i >= len(data) || data[i] < '0' || data[i] > '9' {
			p.errNumber(i)
		}
		for i < len(data) && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	}
	if i < len(data) && (data[i] == 'e' || data[i] == 'E') {
		isFloat = true
		i++
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i >= len(data) || data[i] < '0' || data[i] > '9' {
			p.errNumber(i)
		}
		for i < len(data) && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	}
	p.pos = i
	// 15 digits always fit a float64 exactly, so the int fast path matches ToNumber semantics
	if !isFloat && digits <= 15 {
		if neg {
			if intVal == 0 {
				return _negativeZero
			}
			intVal = -intVal
		}
		return intToValue(intVal)
	}
	// ParseFloat accepts a Go string. Only convert the validated ASCII
	// number, and only for UTF-16 input.
	var f float64
	var err error
	if p.wide == nil {
		f, err = strconv.ParseFloat(p.data[start:i], 64)
	} else {
		buf := make([]byte, i-start)
		for j, c := range data[start:i] {
			buf[j] = byte(c)
		}
		f, err = strconv.ParseFloat(string(buf), 64)
	}
	if err != nil {
		if numErr, ok := err.(*strconv.NumError); !ok || numErr.Err != strconv.ErrRange {
			p.errNumber(start)
		}
		// out-of-range values round to ±Inf per ToNumber semantics
	}
	return floatToValue(f)
}

func (p *jsonParser) errNumber(pos int) {
	if pos >= p.length {
		p.errUnexpectedEnd()
	}
	p.errUnexpectedToken(pos)
}
