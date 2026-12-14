package lexer

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Lexer scans UTF-8 .heen source text into a stream of Tokens.
type Lexer struct {
	file   string
	input  string
	offset int
	line   int
	col    int
}

// New creates a Lexer positioned at line 1, column 1 of input.
func New(file, input string) *Lexer {
	return &Lexer{
		file:  file,
		input: input,
		line:  1,
		col:   1,
	}
}

// Tokenize scans the entire input into a slice of tokens terminated by EOF.
func Tokenize(file, input string) []Token {
	l := New(file, input)
	var tokens []Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Kind == EOF {
			return tokens
		}
	}
}

// NextToken consumes and returns the next Token from the input stream.
func (l *Lexer) NextToken() Token {
	for {
		l.skipWhitespace()
		if l.eof() {
			return Token{Kind: EOF, Pos: l.pos()}
		}

		// Skip line and block comments transparently while tracking line/col.
		if l.peekByte() == '/' {
			if l.peekByteAt(1) == '/' {
				l.skipLineComment()
				continue
			}
			if l.peekByteAt(1) == '*' {
				if errTok, ok := l.skipBlockComment(); !ok {
					return errTok
				}
				continue
			}
		}
		break
	}

	start := l.pos()
	ch := l.peekByte()

	switch ch {
	case '{':
		l.advanceByte()
		return Token{Kind: LBrace, Literal: "{", Pos: start}
	case '}':
		l.advanceByte()
		return Token{Kind: RBrace, Literal: "}", Pos: start}
	case '(':
		l.advanceByte()
		return Token{Kind: LParen, Literal: "(", Pos: start}
	case ')':
		l.advanceByte()
		return Token{Kind: RParen, Literal: ")", Pos: start}
	case '[':
		l.advanceByte()
		return Token{Kind: LBracket, Literal: "[", Pos: start}
	case ']':
		l.advanceByte()
		return Token{Kind: RBracket, Literal: "]", Pos: start}
	case ':':
		l.advanceByte()
		return Token{Kind: Colon, Literal: ":", Pos: start}
	case ',':
		l.advanceByte()
		return Token{Kind: Comma, Literal: ",", Pos: start}
	case '.':
		l.advanceByte()
		return Token{Kind: Dot, Literal: ".", Pos: start}
	case '@':
		l.advanceByte()
		return Token{Kind: At, Literal: "@", Pos: start}
	case '>':
		l.advanceByte()
		return Token{Kind: GT, Literal: ">", Pos: start}
	case '<':
		l.advanceByte()
		return Token{Kind: LT, Literal: "<", Pos: start}
	case '-':
		l.advanceByte()
		if l.peekByte() == '>' {
			l.advanceByte()
			return Token{Kind: Arrow, Literal: "->", Pos: start}
		}
		return Token{Kind: Minus, Literal: "-", Pos: start}
	case '=':
		l.advanceByte()
		if l.peekByte() == '=' {
			l.advanceByte()
			return Token{Kind: EqEq, Literal: "==", Pos: start}
		}
		return Token{Kind: Illegal, Literal: "unexpected '=' (use ':' for properties or '==' for equality)", Pos: start}
	case '!':
		l.advanceByte()
		if l.peekByte() == '=' {
			l.advanceByte()
			return Token{Kind: BangEq, Literal: "!=", Pos: start}
		}
		return Token{Kind: Illegal, Literal: "unexpected '!' (expected '!=')", Pos: start}
	case '&':
		l.advanceByte()
		if l.peekByte() == '&' {
			l.advanceByte()
			return Token{Kind: AndAnd, Literal: "&&", Pos: start}
		}
		return Token{Kind: Illegal, Literal: "unexpected '&' (expected '&&')", Pos: start}
	case '|':
		l.advanceByte()
		if l.peekByte() == '|' {
			l.advanceByte()
			return Token{Kind: OrOr, Literal: "||", Pos: start}
		}
		return Token{Kind: Illegal, Literal: "unexpected '|' (expected '||')", Pos: start}
	case '"':
		return l.scanString(start)
	}

	if isASCIIDigit(ch) {
		return l.scanNumber(start)
	}
	if isIdentStart(ch) {
		return l.scanIdent(start)
	}

	r, _ := l.nextRune()
	return Token{
		Kind:    Illegal,
		Literal: fmt.Sprintf("unexpected character %q", r),
		Pos:     start,
	}
}

func (l *Lexer) pos() Pos {
	return Pos{File: l.file, Line: l.line, Col: l.col}
}

func (l *Lexer) eof() bool {
	return l.offset >= len(l.input)
}

func (l *Lexer) peekByte() byte {
	if l.offset >= len(l.input) {
		return 0
	}
	return l.input[l.offset]
}

func (l *Lexer) peekByteAt(delta int) byte {
	idx := l.offset + delta
	if idx < 0 || idx >= len(l.input) {
		return 0
	}
	return l.input[idx]
}

func (l *Lexer) advanceByte() {
	if l.offset >= len(l.input) {
		return
	}
	b := l.input[l.offset]
	l.offset++
	if b == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
}

func (l *Lexer) nextRune() (rune, bool) {
	if l.offset >= len(l.input) {
		return 0, false
	}
	r, size := utf8.DecodeRuneInString(l.input[l.offset:])
	l.offset += size
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r, true
}

func (l *Lexer) skipWhitespace() {
	for !l.eof() {
		ch := l.peekByte()
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			l.advanceByte()
			continue
		}
		return
	}
}

func (l *Lexer) skipLineComment() {
	l.advanceByte() // '/'
	l.advanceByte() // '/'
	for !l.eof() && l.peekByte() != '\n' {
		l.nextRune()
	}
}

func (l *Lexer) skipBlockComment() (Token, bool) {
	start := l.pos()
	l.advanceByte() // '/'
	l.advanceByte() // '*'
	for !l.eof() {
		if l.peekByte() == '*' && l.peekByteAt(1) == '/' {
			l.advanceByte()
			l.advanceByte()
			return Token{}, true
		}
		l.nextRune()
	}
	return Token{Kind: Illegal, Literal: "unterminated block comment", Pos: start}, false
}

func (l *Lexer) scanString(start Pos) Token {
	l.advanceByte() // opening '"'
	var b strings.Builder

	for !l.eof() {
		ch := l.peekByte()
		if ch == '"' {
			l.advanceByte()
			return Token{Kind: String, Literal: b.String(), Pos: start}
		}
		if ch == '\n' || ch == '\r' {
			return Token{Kind: Illegal, Literal: "unterminated string literal", Pos: start}
		}
		if ch == '\\' {
			l.advanceByte()
			esc, ok := l.nextRune()
			if !ok {
				return Token{Kind: Illegal, Literal: "unterminated string escape", Pos: start}
			}
			switch esc {
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				var hex [4]byte
				for i := range 4 {
					if l.eof() {
						return Token{Kind: Illegal, Literal: "incomplete unicode escape sequence", Pos: start}
					}
					c := l.peekByte()
					if !isHexDigit(c) {
						return Token{Kind: Illegal, Literal: "invalid unicode escape sequence", Pos: start}
					}
					hex[i] = c
					l.advanceByte()
				}
				cp, err := strconv.ParseUint(string(hex[:]), 16, 32)
				if err != nil {
					return Token{Kind: Illegal, Literal: "invalid unicode escape sequence", Pos: start}
				}
				b.WriteRune(rune(cp))
			default:
				return Token{Kind: Illegal, Literal: fmt.Sprintf("invalid escape sequence \\%c", esc), Pos: start}
			}
			continue
		}
		r, _ := l.nextRune()
		b.WriteRune(r)
	}

	return Token{Kind: Illegal, Literal: "unterminated string literal", Pos: start}
}

func (l *Lexer) scanNumber(start Pos) Token {
	begin := l.offset
	for !l.eof() && isASCIIDigit(l.peekByte()) {
		l.advanceByte()
	}
	if l.peekByte() == '.' && isASCIIDigit(l.peekByteAt(1)) {
		l.advanceByte() // '.'
		for !l.eof() && isASCIIDigit(l.peekByte()) {
			l.advanceByte()
		}
	}
	return Token{Kind: Number, Literal: l.input[begin:l.offset], Pos: start}
}

func (l *Lexer) scanIdent(start Pos) Token {
	begin := l.offset
	for !l.eof() && isIdentCont(l.peekByte()) {
		l.advanceByte()
	}
	return Token{Kind: Ident, Literal: l.input[begin:l.offset], Pos: start}
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isIdentCont(b byte) bool {
	return isIdentStart(b) || isASCIIDigit(b)
}
