package main

// A small, forgiving Lua reader. It does not run Lua code: it tokenizes the
// file and parses every table constructor it can find, so item lists from
// ox_inventory, qb-core, qbox, ps/lj inventories etc. can be read even when
// they reference globals, call functions or contain function bodies.

import (
	"fmt"
	"strconv"
	"strings"
)

type tokKind int

const (
	tEOF tokKind = iota
	tName
	tString
	tNumber
	tSym
)

type token struct {
	kind  tokKind
	text  string // raw text for names/symbols/numbers, decoded value for strings
	line  int
	start int // byte offsets in the source
	end   int
}

// Value types produced by the parser:
//
//	string, float64, bool, nil, *Table, Expr (unparsed expression), Func
type Expr string
type Func struct{ Src string }

type Field struct {
	Key interface{} // string, float64 or nil (positional)
	Val interface{}
}

type Table struct {
	Fields []Field
}

func (t *Table) Get(key string) (interface{}, bool) {
	for _, f := range t.Fields {
		if s, ok := f.Key.(string); ok && s == key {
			return f.Val, true
		}
	}
	return nil, false
}

// GetFold looks a key up ignoring case.
func (t *Table) GetFold(key string) (interface{}, bool) {
	if v, ok := t.Get(key); ok {
		return v, true
	}
	for _, f := range t.Fields {
		if s, ok := f.Key.(string); ok && strings.EqualFold(s, key) {
			return f.Val, true
		}
	}
	return nil, false
}

func (t *Table) Str(key string) string {
	v, _ := t.GetFold(key)
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func (t *Table) Num(key string) (float64, bool) {
	v, _ := t.GetFold(key)
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func (t *Table) Bool(key string) (val bool, present bool) {
	v, ok := t.GetFold(key)
	if !ok {
		return false, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case float64:
		return x != 0, true
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s == "true" || s == "1" || s == "yes", true
	}
	return false, false
}

func (t *Table) Sub(key string) *Table {
	v, _ := t.GetFold(key)
	if tt, ok := v.(*Table); ok {
		return tt
	}
	return nil
}

// ---------------- tokenizer ----------------

func tokenize(src string) ([]token, error) {
	var toks []token
	i, line := 0, 1
	n := len(src)
	// skip UTF-8 BOM
	if strings.HasPrefix(src, "\xEF\xBB\xBF") {
		i = 3
	}
	longBracket := func(pos int) (level int, ok bool) {
		// src[pos] == '['
		j := pos + 1
		for j < n && src[j] == '=' {
			j++
		}
		if j < n && src[j] == '[' {
			return j - pos - 1, true
		}
		return 0, false
	}
	readLong := func(pos, level int) (string, int, error) {
		start := pos + level + 2
		closeTag := "]" + strings.Repeat("=", level) + "]"
		end := strings.Index(src[start:], closeTag)
		if end < 0 {
			return "", n, fmt.Errorf("line %d: unfinished long string/comment", line)
		}
		s := src[start : start+end]
		return s, start + end + len(closeTag), nil
	}
	st, prevLen := i, len(toks)
	fix := func() {
		if len(toks) > prevLen {
			toks[len(toks)-1].start = st
			toks[len(toks)-1].end = i
		}
	}
	for i < n {
		fix()
		st, prevLen = i, len(toks)
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case c == '-' && i+1 < n && src[i+1] == '-':
			i += 2
			if i < n && src[i] == '[' {
				if lvl, ok := longBracket(i); ok {
					s, ni, err := readLong(i, lvl)
					if err != nil {
						return nil, err
					}
					line += strings.Count(s, "\n")
					i = ni
					continue
				}
			}
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '"' || c == '\'' || c == '`':
			q := c
			i++
			var sb strings.Builder
			for {
				if i >= n {
					return nil, fmt.Errorf("line %d: unfinished string", line)
				}
				ch := src[i]
				if ch == q {
					i++
					break
				}
				if ch == '\n' {
					return nil, fmt.Errorf("line %d: unfinished string", line)
				}
				if ch == '\\' && i+1 < n {
					e := src[i+1]
					i += 2
					switch e {
					case 'n':
						sb.WriteByte('\n')
					case 't':
						sb.WriteByte('\t')
					case 'r':
						sb.WriteByte('\r')
					case 'a':
						sb.WriteByte('\a')
					case 'b':
						sb.WriteByte('\b')
					case 'f':
						sb.WriteByte('\f')
					case 'v':
						sb.WriteByte('\v')
					case '\n':
						sb.WriteByte('\n')
						line++
					case 'z':
						for i < n && (src[i] == ' ' || src[i] == '\n' || src[i] == '\t' || src[i] == '\r') {
							if src[i] == '\n' {
								line++
							}
							i++
						}
					case 'x':
						if i+2 <= n {
							if v, err := strconv.ParseUint(src[i:i+2], 16, 8); err == nil {
								sb.WriteByte(byte(v))
								i += 2
							}
						}
					default:
						if e >= '0' && e <= '9' {
							j := i - 1
							k := j
							for k < n && k < j+3 && src[k] >= '0' && src[k] <= '9' {
								k++
							}
							v, _ := strconv.Atoi(src[j:k])
							sb.WriteByte(byte(v))
							i = k
						} else {
							sb.WriteByte(e)
						}
					}
					continue
				}
				sb.WriteByte(ch)
				i++
			}
			toks = append(toks, token{kind: tString, text: sb.String(), line: line})
		case c == '[' && i+1 < n && (src[i+1] == '[' || src[i+1] == '='):
			if lvl, ok := longBracket(i); ok {
				s, ni, err := readLong(i, lvl)
				if err != nil {
					return nil, err
				}
				s = strings.TrimPrefix(s, "\r")
				s = strings.TrimPrefix(s, "\n")
				toks = append(toks, token{kind: tString, text: s, line: line})
				line += strings.Count(s, "\n")
				i = ni
				continue
			}
			toks = append(toks, token{kind: tSym, text: "[", line: line})
			i++
		case isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1])):
			j := i
			if c == '0' && i+1 < n && (src[i+1] == 'x' || src[i+1] == 'X') {
				j += 2
				for j < n && (isHex(src[j]) || src[j] == '.') {
					j++
				}
				if j < n && (src[j] == 'p' || src[j] == 'P') {
					j++
					if j < n && (src[j] == '+' || src[j] == '-') {
						j++
					}
					for j < n && isDigit(src[j]) {
						j++
					}
				}
			} else {
				for j < n && (isDigit(src[j]) || src[j] == '.') {
					j++
				}
				if j < n && (src[j] == 'e' || src[j] == 'E') {
					j++
					if j < n && (src[j] == '+' || src[j] == '-') {
						j++
					}
					for j < n && isDigit(src[j]) {
						j++
					}
				}
			}
			toks = append(toks, token{kind: tNumber, text: src[i:j], line: line})
			i = j
		case isNameStart(c):
			j := i
			for j < n && isNameChar(src[j]) {
				j++
			}
			toks = append(toks, token{kind: tName, text: src[i:j], line: line})
			i = j
		default:
			sym := string(c)
			for _, m := range []string{"...", "..", "==", "~=", "<=", ">=", "::", "//", "<<", ">>", "+=", "-=", "*=", "/=", "!="} {
				if strings.HasPrefix(src[i:], m) {
					sym = m
					break
				}
			}
			toks = append(toks, token{kind: tSym, text: sym, line: line})
			i += len(sym)
		}
	}
	fix()
	toks = append(toks, token{kind: tEOF, text: "", line: line, start: n, end: n})
	return toks, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool   { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }
func isNameStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
func isNameChar(c byte) bool { return isNameStart(c) || isDigit(c) }

func parseNumber(s string) (float64, bool) {
	ls := strings.ToLower(s)
	if strings.HasPrefix(ls, "0x") {
		if v, err := strconv.ParseInt(ls[2:], 16, 64); err == nil {
			return float64(v), true
		}
		if v, err := strconv.ParseFloat(ls, 64); err == nil {
			return v, true
		}
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// ---------------- parser ----------------

type parser struct {
	src  string
	toks []token
	pos  int
}

func (p *parser) peek(o int) token {
	if p.pos+o < len(p.toks) {
		return p.toks[p.pos+o]
	}
	return p.toks[len(p.toks)-1]
}

func (p *parser) isSym(o int, s string) bool {
	t := p.peek(o)
	return t.kind == tSym && t.text == s
}

func blockDelta(t token) int {
	if t.kind != tName {
		return 0
	}
	switch t.text {
	case "function", "if", "do", "repeat":
		return 1
	case "end", "until":
		return -1
	}
	return 0
}

// parseTable parses a table constructor; p.pos must be at '{'.
func (p *parser) parseTable() *Table {
	t := &Table{}
	p.pos++ // {
	for {
		tk := p.peek(0)
		if tk.kind == tEOF {
			return t
		}
		if tk.kind == tSym && tk.text == "}" {
			p.pos++
			return t
		}
		if tk.kind == tSym && (tk.text == "," || tk.text == ";") {
			p.pos++
			continue
		}
		var key interface{}
		if tk.kind == tSym && tk.text == "[" {
			p.pos++
			key = p.parseExpr("]")
			if p.isSym(0, "]") {
				p.pos++
			}
			if p.isSym(0, "=") {
				p.pos++
			}
		} else if tk.kind == tName && p.isSym(1, "=") {
			key = tk.text
			p.pos += 2
		}
		val := p.parseExpr("")
		switch k := key.(type) {
		case Expr:
			key = string(k)
		case *Table, bool, Func:
			key = fmt.Sprint(k)
		}
		t.Fields = append(t.Fields, Field{Key: key, Val: val})
	}
}

// parseExpr reads one expression up to a terminator (',', ';', '}' or the
// extra terminator) at nesting depth 0.
func (p *parser) parseExpr(extraTerm string) interface{} {
	start := p.pos
	first := p.peek(0)
	// a table constructor followed directly by a terminator
	if first.kind == tSym && first.text == "{" {
		tbl := p.parseTable()
		if p.atTerm(extraTerm) {
			return tbl
		}
		// something like {..}.x or {..} .. "y": fall through and keep raw
	}
	if first.kind == tName && first.text == "function" {
		p.skipToTerm(extraTerm)
		f := Func{}
		if p.pos > start && p.src != "" {
			f.Src = p.src[p.toks[start].start:p.toks[p.pos-1].end]
		}
		return f
	}
	p.pos = start
	p.skipToTerm(extraTerm)
	toks := p.toks[start:p.pos]
	return exprValue(toks)
}

func (p *parser) atTerm(extra string) bool {
	t := p.peek(0)
	if t.kind == tEOF {
		return true
	}
	if t.kind == tSym && (t.text == "," || t.text == ";" || t.text == "}" || (extra != "" && t.text == extra)) {
		return true
	}
	return false
}

func (p *parser) skipToTerm(extra string) {
	depth, block := 0, 0
	for {
		t := p.peek(0)
		if t.kind == tEOF {
			return
		}
		if depth == 0 && block == 0 && p.atTerm(extra) {
			return
		}
		if t.kind == tSym {
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth < 0 {
					return
				}
			}
		}
		block += blockDelta(t)
		if block < 0 {
			block = 0
		}
		p.pos++
	}
}

func exprValue(toks []token) interface{} {
	if len(toks) == 0 {
		return nil
	}
	if len(toks) == 1 {
		t := toks[0]
		switch t.kind {
		case tString:
			return t.text
		case tNumber:
			if v, ok := parseNumber(t.text); ok {
				return v
			}
		case tName:
			switch t.text {
			case "true":
				return true
			case "false":
				return false
			case "nil":
				return nil
			}
		}
	}
	if len(toks) == 2 && toks[0].kind == tSym && toks[0].text == "-" && toks[1].kind == tNumber {
		if v, ok := parseNumber(toks[1].text); ok {
			return -v
		}
	}
	// simple arithmetic between numbers, e.g. 1000 * 2 or 60 * 24
	if v, ok := evalArith(toks); ok {
		return v
	}
	// string concatenation of literals: 'a' .. 'b'
	if len(toks)%2 == 1 {
		var sb strings.Builder
		ok := true
		for i, t := range toks {
			if i%2 == 0 {
				if t.kind != tString && t.kind != tNumber {
					ok = false
					break
				}
				sb.WriteString(t.text)
			} else if !(t.kind == tSym && t.text == "..") {
				ok = false
				break
			}
		}
		if ok {
			return sb.String()
		}
	}
	// `name` hash keys are read as strings already; GetHashKey('x') / joaat('x') -> 'x'
	if len(toks) == 4 && toks[0].kind == tName && toks[1].kind == tSym && toks[1].text == "(" && toks[2].kind == tString && toks[3].kind == tSym && toks[3].text == ")" {
		switch strings.ToLower(toks[0].text) {
		case "gethashkey", "joaat", "tostring":
			return toks[2].text
		}
	}
	var sb strings.Builder
	for i, t := range toks {
		if i > 0 {
			sb.WriteByte(' ')
		}
		if t.kind == tString {
			sb.WriteString(strconv.Quote(t.text))
		} else {
			sb.WriteString(t.text)
		}
	}
	return Expr(sb.String())
}

func evalArith(toks []token) (float64, bool) {
	if len(toks) < 3 || len(toks)%2 == 0 {
		return 0, false
	}
	nums := []float64{}
	ops := []string{}
	for i, t := range toks {
		if i%2 == 0 {
			if t.kind != tNumber {
				return 0, false
			}
			v, ok := parseNumber(t.text)
			if !ok {
				return 0, false
			}
			nums = append(nums, v)
		} else {
			if t.kind != tSym || !strings.Contains("+-*/", t.text) || len(t.text) != 1 {
				return 0, false
			}
			ops = append(ops, t.text)
		}
	}
	// * and / first
	for i := 0; i < len(ops); {
		if ops[i] == "*" || ops[i] == "/" {
			if ops[i] == "*" {
				nums[i] *= nums[i+1]
			} else if nums[i+1] != 0 {
				nums[i] /= nums[i+1]
			}
			nums = append(nums[:i+1], nums[i+2:]...)
			ops = append(ops[:i], ops[i+1:]...)
		} else {
			i++
		}
	}
	r := nums[0]
	for i, op := range ops {
		if op == "+" {
			r += nums[i+1]
		} else {
			r -= nums[i+1]
		}
	}
	return r, true
}

// FoundTable is a table constructor found in a file together with what
// it was assigned to (if anything).
type FoundTable struct {
	Target   string // e.g. "QBCore.Shared.Items", "return", "Items['water']"
	LastKey  string // last key of the target path, e.g. "Items" or "water"
	NameHint string // first string argument of a call like AddItem('name', {...})
	Table    *Table
	Line     int
}

// FindTables returns every top-level table constructor in a Lua source.
func FindTables(src string) ([]FoundTable, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{src: src, toks: toks}
	var out []FoundTable
	for p.peek(0).kind != tEOF {
		t := p.peek(0)
		if t.kind == tSym && t.text == "{" {
			ft := FoundTable{Line: t.line}
			ft.Target, ft.LastKey = lvalueBefore(toks, p.pos)
			if ft.Target == "" {
				ft.NameHint = callNameHint(toks, p.pos)
			}
			ft.Table = p.parseTable()
			out = append(out, ft)
			continue
		}
		p.pos++
	}
	return out, nil
}

// lvalueBefore looks at the tokens before the '{' at pos and, if they are
// `target =` or `return`, describes the target.
func lvalueBefore(toks []token, pos int) (string, string) {
	if pos == 0 {
		return "", ""
	}
	prev := toks[pos-1]
	if prev.kind == tName && prev.text == "return" {
		return "return", ""
	}
	if !(prev.kind == tSym && prev.text == "=") {
		return "", ""
	}
	// walk back over Name ( . Name | [ String ] | : Name )*
	j := pos - 2
	var parts []string
	lastKey := ""
	for j >= 0 {
		t := toks[j]
		if t.kind == tName {
			if t.text == "local" {
				break
			}
			parts = append([]string{t.text}, parts...)
			if lastKey == "" {
				lastKey = t.text
			}
			j--
			if j >= 0 && toks[j].kind == tSym && (toks[j].text == "." || toks[j].text == ":") {
				parts = append([]string{"."}, parts...)
				j--
				continue
			}
			break
		}
		if t.kind == tSym && t.text == "]" && j >= 2 && toks[j-2].kind == tSym && toks[j-2].text == "[" {
			k := toks[j-1]
			parts = append([]string{"['" + k.text + "']"}, parts...)
			if lastKey == "" {
				lastKey = k.text
			}
			j -= 3
			continue
		}
		break
	}
	return strings.Join(parts, ""), lastKey
}

// callNameHint handles Fn('name', { ... }).
func callNameHint(toks []token, pos int) string {
	if pos >= 3 && toks[pos-1].kind == tSym && toks[pos-1].text == "," && toks[pos-2].kind == tString && toks[pos-3].kind == tSym && toks[pos-3].text == "(" {
		return toks[pos-2].text
	}
	return ""
}
