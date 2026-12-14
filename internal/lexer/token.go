// Package lexer tokenizes .heen schema files into UTF-8 tokens with exact
// source file, line, and column positions.
package lexer

import "fmt"

// Pos identifies a 1-based source location inside a .heen file.
type Pos struct {
	File string
	Line int
	Col  int
}

// String formats Pos as `<file>:<line>:<col>` (or `<line>:<col>` when File is empty).
func (p Pos) String() string {
	if p.File == "" {
		return fmt.Sprintf("%d:%d", p.Line, p.Col)
	}
	return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Col)
}

// Kind identifies the lexical category of a Token.
type Kind int

const (
	EOF Kind = iota
	Illegal
	Ident
	String
	Number
	LBrace   // {
	RBrace   // }
	LParen   // (
	RParen   // )
	LBracket // [
	RBracket // ]
	Colon    // :
	Comma    // ,
	Dot      // .
	At       // @
	Minus    // -
	Arrow    // ->
	EqEq     // ==
	BangEq   // !=
	GT       // >
	LT       // <
	AndAnd   // &&
	OrOr     // ||
)

// String returns a human-readable description of Kind for parser diagnostics.
func (k Kind) String() string {
	switch k {
	case EOF:
		return "EOF"
	case Illegal:
		return "illegal token"
	case Ident:
		return "identifier"
	case String:
		return "string"
	case Number:
		return "number"
	case LBrace:
		return "'{' "
	case RBrace:
		return "'}'"
	case LParen:
		return "'('"
	case RParen:
		return "')'"
	case LBracket:
		return "'['"
	case RBracket:
		return "']'"
	case Colon:
		return "':'"
	case Comma:
		return "','"
	case Dot:
		return "'.'"
	case At:
		return "'@'"
	case Minus:
		return "'-'"
	case Arrow:
		return "'->'"
	case EqEq:
		return "'=='"
	case BangEq:
		return "'!='"
	case GT:
		return "'>'"
	case LT:
		return "'<'"
	case AndAnd:
		return "'&&'"
	case OrOr:
		return "'||'"
	default:
		return "unknown"
	}
}

// Token represents a single scanned lexical unit from a .heen source file.
type Token struct {
	Kind    Kind
	Literal string
	Pos     Pos
}
