package lexer_test

import (
	"testing"

	"github.com/par-taheri/shaheen/internal/lexer"
)

func TestTokenizeValidAndUTF8CRLF(t *testing.T) {
	t.Parallel()

	src := "schema {\r\n" +
		"  // line comment\r\n" +
		"  package \"admin\"\r\n" +
		"  /* block\r\ncomment */\r\n" +
		"}\r\n" +
		"resource user {\r\n" +
		"  title en: \"Users\", fa: \"کاربران\\u0021\"\r\n" +
		"  field score number @min(-5) @default(3.14)\r\n" +
		"  depends_on a == 1 && b != \"x\" || c > 0\r\n" +
		"}\r\n"

	toks := lexer.Tokenize("test.heen", src)
	if len(toks) == 0 || toks[len(toks)-1].Kind != lexer.EOF {
		t.Fatalf("expected EOF-terminated token stream, got %+v", toks)
	}

	for _, tok := range toks {
		if tok.Kind == lexer.Illegal {
			t.Fatalf("unexpected illegal token at %s: %s", tok.Pos, tok.Literal)
		}
	}

	// Verify UTF-8 Persian string and \u0021 escape decoded cleanly, with exact line number.
	foundPersian := false
	for _, tok := range toks {
		if tok.Kind == lexer.String && tok.Literal == "کاربران!" {
			foundPersian = true
			if tok.Pos.Line != 8 {
				t.Fatalf("persian string line = %d, want 8", tok.Pos.Line)
			}
		}
	}
	if !foundPersian {
		t.Fatal("did not find decoded Persian string token")
	}
}

func TestTokenizeOperatorsAndErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		src      string
		wantKind lexer.Kind
	}{
		{"unterminated string", `title "hello`, lexer.Illegal},
		{"newline inside string", "title \"hello\nworld\"", lexer.Illegal},
		{"unterminated block comment", `/* never closed`, lexer.Illegal},
		{"bad escape", `title "\q"`, lexer.Illegal},
		{"bad unicode escape", `title "\u12zz"`, lexer.Illegal},
		{"lone equals", `title = "x"`, lexer.Illegal},
		{"lone bang", `a ! b`, lexer.Illegal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			toks := lexer.Tokenize("err.heen", tc.src)
			hasIllegal := false
			for _, tok := range toks {
				if tok.Kind == tc.wantKind {
					hasIllegal = true
					break
				}
			}
			if !hasIllegal {
				t.Fatalf("expected token kind %v in %+v", tc.wantKind, toks)
			}
		})
	}
}
