// Package parser implements a hand-written recursive-descent parser for .heen
// schema files, producing a source-positioned AST and actionable diagnostics.
package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/lexer"
)

// ParseFile parses a single .heen source string into an *ast.File.
func ParseFile(filename, src string) (*ast.File, ast.Diagnostics) {
	tokens := lexer.Tokenize(filename, src)
	p := &parser{
		tokens: tokens,
	}
	file := p.parseFile(filename)
	return file, p.diags
}

// ParseFiles parses the given .heen file paths into a unified *ast.Schema.
func ParseFiles(paths []string) (*ast.Schema, ast.Diagnostics) {
	schema := &ast.Schema{}
	var allDiags ast.Diagnostics

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			allDiags = append(allDiags, ast.Diagnostic{
				Pos:     lexer.Pos{File: path},
				Message: fmt.Sprintf("read schema file: %v", err),
			})
			continue
		}
		f, diags := ParseFile(path, string(data))
		if f != nil {
			schema.Files = append(schema.Files, f)
		}
		allDiags = append(allDiags, diags...)
	}

	return schema, allDiags
}

// ParseDir parses all *.heen files in dir (sorted lexicographically) into an *ast.Schema.
func ParseDir(dir string) (*ast.Schema, ast.Diagnostics) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, ast.Diagnostics{{
			Pos:     lexer.Pos{File: dir},
			Message: fmt.Sprintf("read schema directory: %v", err),
		}}
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".heen") {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)

	if len(names) == 0 {
		return nil, ast.Diagnostics{{
			Pos:     lexer.Pos{File: dir},
			Message: "no .heen schema files found",
		}}
	}

	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(dir, name)
	}
	return ParseFiles(paths)
}

// ParsePath parses either a single .heen file or a directory of .heen files.
func ParsePath(path string) (*ast.Schema, ast.Diagnostics) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, ast.Diagnostics{{
			Pos:     lexer.Pos{File: path},
			Message: fmt.Sprintf("stat schema path: %v", err),
		}}
	}
	if info.IsDir() {
		return ParseDir(path)
	}
	return ParseFiles([]string{path})
}

type parser struct {
	tokens []lexer.Token
	pos    int
	diags  ast.Diagnostics
}

func (p *parser) cur() lexer.Token {
	return p.peek(0)
}

func (p *parser) peek(offset int) lexer.Token {
	idx := p.pos + offset
	if idx < 0 {
		idx = 0
	}
	if idx >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[idx]
}

func (p *parser) advance() lexer.Token {
	tok := p.cur()
	if tok.Kind != lexer.EOF {
		p.pos++
	}
	return tok
}

func (p *parser) addError(pos lexer.Pos, msg string) {
	p.diags = append(p.diags, ast.Diagnostic{Pos: pos, Message: msg})
}

func (p *parser) errorf(pos lexer.Pos, format string, args ...any) {
	p.addError(pos, fmt.Sprintf(format, args...))
}

func (p *parser) expect(kind lexer.Kind) (lexer.Token, bool) {
	tok := p.cur()
	if tok.Kind == lexer.Illegal {
		p.addError(tok.Pos, tok.Literal)
		p.advance()
		return tok, false
	}
	if tok.Kind != kind {
		p.errorf(tok.Pos, "expected %s, got %s", kind.String(), p.describeToken(tok))
		return tok, false
	}
	p.advance()
	return tok, true
}

func (p *parser) describeToken(tok lexer.Token) string {
	if tok.Kind == lexer.Ident || tok.Kind == lexer.String || tok.Kind == lexer.Number {
		return fmt.Sprintf("%s (%q)", tok.Kind.String(), tok.Literal)
	}
	return tok.Kind.String()
}

func (p *parser) parseFile(filename string) *ast.File {
	file := &ast.File{Path: filename}

	for p.cur().Kind != lexer.EOF {
		tok := p.cur()
		if tok.Kind == lexer.Illegal {
			p.addError(tok.Pos, tok.Literal)
			p.advance()
			continue
		}
		if tok.Kind != lexer.Ident {
			p.errorf(tok.Pos, "expected top-level declaration ('schema', 'system', or 'resource'), got %s", p.describeToken(tok))
			p.advance()
			continue
		}

		switch tok.Literal {
		case "schema":
			blk := p.parseSchemaBlock()
			if file.Schema != nil {
				p.errorf(blk.Pos, "duplicate schema block (previous declared at %s)", file.Schema.Pos.String())
			} else {
				file.Schema = blk
			}
		case "system":
			blk := p.parseSystemBlock()
			if file.System != nil {
				p.errorf(blk.Pos, "duplicate system block (previous declared at %s)", file.System.Pos.String())
			} else {
				file.System = blk
			}
		case "resource":
			res := p.parseResourceBlock()
			if res != nil {
				file.Resources = append(file.Resources, res)
			}
		default:
			p.errorf(tok.Pos, "unexpected top-level keyword %q (expected 'schema', 'system', or 'resource')", tok.Literal)
			p.advance()
			if p.cur().Kind == lexer.LBrace {
				p.skipBracedBlock()
			}
		}
	}

	return file
}

func (p *parser) skipBracedBlock() {
	if p.cur().Kind != lexer.LBrace {
		return
	}
	depth := 0
	for p.cur().Kind != lexer.EOF {
		tok := p.advance()
		if tok.Kind == lexer.LBrace {
			depth++
		} else if tok.Kind == lexer.RBrace {
			depth--
			if depth <= 0 {
				return
			}
		}
	}
}

func (p *parser) parseSchemaBlock() *ast.SchemaBlock {
	kw := p.advance() // "schema"
	blk := &ast.SchemaBlock{Pos: kw.Pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}

	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind == lexer.Illegal {
			p.addError(p.cur().Pos, p.cur().Literal)
			p.advance()
			continue
		}
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected schema directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}

		key := p.advance()
		switch key.Literal {
		case "package":
			if s, ok := p.expect(lexer.String); ok {
				blk.Package = s.Literal
			}
		case "api_prefix":
			if s, ok := p.expect(lexer.String); ok {
				blk.APIPrefix = s.Literal
			}
		case "validation_schema_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.ValidationSchemaURL = s.Literal
			}
		case "sql":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.SQL = id.Literal
			}
		default:
			p.errorf(key.Pos, "unknown schema directive %q", key.Literal)
		}
	}

	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseSystemBlock() *ast.SystemBlock {
	kw := p.advance() // "system"
	blk := &ast.SystemBlock{Pos: kw.Pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}

	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind == lexer.Illegal {
			p.addError(p.cur().Pos, p.cur().Literal)
			p.advance()
			continue
		}
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected system directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}

		key := p.advance()
		switch key.Literal {
		case "title":
			blk.Title = p.parseLocalizedStr(nil)
		case "subtitle":
			blk.Subtitle = p.parseLocalizedStr(nil)
		case "description":
			blk.Description = p.parseLocalizedStr(nil)
		case "logo_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.LogoURL = s.Literal
			}
		case "default_locale":
			if s, ok := p.expect(lexer.String); ok {
				blk.DefaultLocale = s.Literal
				blk.DefaultLocalePos = s.Pos
			}
		case "supported_locales":
			blk.SupportedLocales = p.parseStringArray()
		case "direction":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.Direction = id.Literal
				blk.DirectionPos = id.Pos
			}
		case "endpoints":
			blk.Endpoints = p.parseEndpointsBlock(key.Pos)
		case "auth":
			blk.Auth = p.parseAuthBlock(key.Pos)
		case "font":
			blk.Fonts = append(blk.Fonts, p.parseFontDecl(key.Pos))
		case "font_size":
			blk.FontSizes = append(blk.FontSizes, p.parseFontSizeDecl(key.Pos))
		default:
			p.errorf(key.Pos, "unknown system directive %q", key.Literal)
			if p.cur().Kind == lexer.LBrace {
				p.skipBracedBlock()
			}
		}
	}

	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseEndpointsBlock(pos lexer.Pos) *ast.EndpointsBlock {
	blk := &ast.EndpointsBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected endpoints directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "upload":
			if s, ok := p.expect(lexer.String); ok {
				blk.Upload = s.Literal
			}
		default:
			p.errorf(key.Pos, "unknown endpoints directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseAuthBlock(pos lexer.Pos) *ast.AuthBlock {
	blk := &ast.AuthBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected auth directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "strategy":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.Strategy = id.Literal
				blk.StrategyPos = id.Pos
			}
		case "login_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.LoginURL = s.Literal
			}
		case "me_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.MeURL = s.Literal
			}
		case "logout_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.LogoutURL = s.Literal
			}
		case "sso_redirect_url":
			if s, ok := p.expect(lexer.String); ok {
				blk.SSORedirectURL = s.Literal
			}
		case "show_demo_credentials":
			if b, ok := p.parseBoolPtr(); ok {
				blk.ShowDemoCredentials = b
			}
		case "title":
			blk.Title = p.parseLocalizedStr(nil)
		case "subtitle":
			blk.Subtitle = p.parseLocalizedStr(nil)
		case "description":
			blk.Description = p.parseLocalizedStr(nil)
		case "login_field":
			blk.LoginFields = append(blk.LoginFields, p.parseLoginFieldDecl(key.Pos))
		default:
			p.errorf(key.Pos, "unknown auth directive %q", key.Literal)
			if p.cur().Kind == lexer.LBrace {
				p.skipBracedBlock()
			}
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseLoginFieldDecl(pos lexer.Pos) *ast.LoginFieldDecl {
	decl := &ast.LoginFieldDecl{Pos: pos}
	if id, ok := p.expect(lexer.Ident); ok {
		decl.Name = id.Literal
	}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return decl
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected login_field directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "label":
			decl.Label = p.parseLocalizedStr(nil)
		case "placeholder":
			decl.Placeholder = p.parseLocalizedStr(nil)
		case "type":
			if s, ok := p.expect(lexer.String); ok {
				decl.Type = s.Literal
			}
		case "required":
			if b, ok := p.parseBoolPtr(); ok {
				decl.Required = b
			}
		default:
			p.errorf(key.Pos, "unknown login_field directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return decl
}

func (p *parser) parseFontDecl(pos lexer.Pos) *ast.FontDecl {
	decl := &ast.FontDecl{Pos: pos}
	if s, ok := p.expect(lexer.String); ok {
		decl.Name = s.Literal
	}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return decl
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected font directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "url":
			if s, ok := p.expect(lexer.String); ok {
				decl.URL = s.Literal
			}
		case "format":
			if s, ok := p.expect(lexer.String); ok {
				decl.Format = s.Literal
			}
		case "label":
			decl.Label = p.parseLocalizedStr(nil)
		default:
			p.errorf(key.Pos, "unknown font directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return decl
}

func (p *parser) parseFontSizeDecl(pos lexer.Pos) *ast.FontSizeDecl {
	decl := &ast.FontSizeDecl{Pos: pos}
	if s, ok := p.expect(lexer.String); ok {
		decl.Size = s.Literal
	}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return decl
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected font_size directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "label":
			decl.Label = p.parseLocalizedStr(nil)
		default:
			p.errorf(key.Pos, "unknown font_size directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return decl
}

func (p *parser) parseResourceBlock() *ast.ResourceBlock {
	kw := p.advance() // "resource"
	res := &ast.ResourceBlock{Pos: kw.Pos}
	if id, ok := p.expect(lexer.Ident); ok {
		res.Name = id.Literal
	}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return res
	}

	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind == lexer.Illegal {
			p.addError(p.cur().Pos, p.cur().Literal)
			p.advance()
			continue
		}
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected resource directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}

		key := p.advance()
		switch key.Literal {
		case "plural":
			if val, pos, ok := p.parseIdentOrString(); ok {
				res.Plural = val
				res.PluralPos = pos
			}
		case "table":
			if val, pos, ok := p.parseIdentOrString(); ok {
				res.Table = val
				res.TablePos = pos
			}
		case "title":
			res.Title = p.parseLocalizedStr(nil)
		case "icon":
			if s, ok := p.expect(lexer.String); ok {
				res.Icon = s.Literal
			}
		case "api_path":
			if s, ok := p.expect(lexer.String); ok {
				res.APIPath = s.Literal
				res.APIPathPos = s.Pos
			}
		case "group":
			res.Group = p.parseLocalizedStr(nil)
		case "order":
			if n, ok := p.parseIntPtr(); ok {
				res.Order = n
			}
		case "display_in_sidebar":
			if b, ok := p.parseBoolPtr(); ok {
				res.DisplayInSidebar = b
			}
		case "default_sort":
			if s, ok := p.expect(lexer.String); ok {
				res.DefaultSort = s.Literal
				res.DefaultSortPos = s.Pos
			}
		case "per_page":
			tokPos := p.cur().Pos
			if n, ok := p.parseIntPtr(); ok {
				res.PerPage = n
				res.PerPagePos = tokPos
			}
		case "searchable":
			res.Searchable = p.parseIdentArray()
		case "sortable":
			res.Sortable = p.parseIdentArray()
		case "filterable":
			res.Filterable = p.parseIdentArray()
		case "concurrency":
			if id, ok := p.expect(lexer.Ident); ok {
				res.Concurrency = &ast.IdentRef{Pos: id.Pos, Name: id.Literal}
			}
		case "audit":
			res.Audit = p.parseAuditBlock(key.Pos)
		case "permissions":
			res.Permissions = p.parsePermissionsBlock(key.Pos)
		case "field":
			res.Fields = append(res.Fields, p.parseFieldDecl(key.Pos))
		default:
			p.errorf(key.Pos, "unknown resource directive %q", key.Literal)
			if p.cur().Kind == lexer.LBrace {
				p.skipBracedBlock()
			}
		}
	}

	p.expect(lexer.RBrace)
	return res
}

func (p *parser) parseAuditBlock(pos lexer.Pos) *ast.AuditBlock {
	blk := &ast.AuditBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected audit field mapping, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		id, ok := p.expect(lexer.Ident)
		if !ok {
			continue
		}
		ref := &ast.IdentRef{Pos: id.Pos, Name: id.Literal}
		switch key.Literal {
		case "created_by":
			blk.CreatedBy = ref
		case "updated_by":
			blk.UpdatedBy = ref
		case "created_at":
			blk.CreatedAt = ref
		case "updated_at":
			blk.UpdatedAt = ref
		default:
			p.errorf(key.Pos, "unknown audit directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parsePermissionsBlock(pos lexer.Pos) *ast.PermissionsBlock {
	blk := &ast.PermissionsBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected permission flag, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		val, ok := p.parseBoolPtr()
		if !ok {
			continue
		}
		switch key.Literal {
		case "view":
			blk.View = val
		case "insert":
			blk.Insert = val
		case "edit":
			blk.Edit = val
		case "delete":
			blk.Delete = val
		case "export":
			blk.Export = val
		default:
			p.errorf(key.Pos, "unknown permission %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseFieldDecl(pos lexer.Pos) *ast.FieldDecl {
	f := &ast.FieldDecl{Pos: pos}
	if id, ok := p.expect(lexer.Ident); ok {
		f.Name = id.Literal
	}
	if typ, ok := p.expect(lexer.Ident); ok {
		f.Type = typ.Literal
		f.TypePos = typ.Pos
	}

	for p.cur().Kind == lexer.At {
		f.Attrs = append(f.Attrs, p.parseFieldAttr())
	}

	if p.cur().Kind != lexer.LBrace {
		return f
	}
	p.advance() // '{'

	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind == lexer.Illegal {
			p.addError(p.cur().Pos, p.cur().Literal)
			p.advance()
			continue
		}
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected field directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}

		key := p.advance()
		switch key.Literal {
		case "label":
			f.Label = p.parseLocalizedStr(nil)
		case "form":
			if id, ok := p.expect(lexer.Ident); ok {
				f.Form = id.Literal
				f.FormPos = id.Pos
			}
		case "display":
			if id, ok := p.expect(lexer.Ident); ok {
				f.Display = id.Literal
				f.DisplayPos = id.Pos
			}
		case "calendar":
			if id, ok := p.expect(lexer.Ident); ok {
				f.Calendar = id.Literal
				f.CalendarPos = id.Pos
			}
		case "col_width":
			tokPos := p.cur().Pos
			if n, ok := p.parseIntPtr(); ok {
				f.ColWidth = n
				f.ColWidthPos = tokPos
			}
		case "order":
			if n, ok := p.parseIntPtr(); ok {
				f.Order = n
			}
		case "rows":
			if n, ok := p.parseIntPtr(); ok {
				f.Rows = n
			}
		case "default":
			if lit, ok := p.parseLiteral(); ok {
				f.Default = lit
			}
		case "column":
			if s, ok := p.expect(lexer.String); ok {
				f.Column = s.Literal
				f.ColumnPos = s.Pos
			}
		case "go_type":
			if s, ok := p.expect(lexer.String); ok {
				f.GoType = s.Literal
				f.GoTypePos = s.Pos
			}
		case "options":
			f.Options = p.parseOptionsArray()
		case "relation":
			f.Relation = p.parseRelationBlock(key.Pos)
		case "upload":
			f.Upload = p.parseUploadBlock(key.Pos)
		case "depends_on":
			f.DependsOn = p.parseCondExpr()
		case "validate":
			f.Validate = p.parseValidateBlock(key.Pos)
		default:
			p.errorf(key.Pos, "unknown field directive %q", key.Literal)
			if p.cur().Kind == lexer.LBrace {
				p.skipBracedBlock()
			}
		}
	}

	p.expect(lexer.RBrace)
	return f
}

func (p *parser) parseFieldAttr() *ast.FieldAttr {
	atTok := p.advance() // '@'
	attr := &ast.FieldAttr{Pos: atTok.Pos}
	if id, ok := p.expect(lexer.Ident); ok {
		attr.Name = id.Literal
	}
	if p.cur().Kind != lexer.LParen {
		return attr
	}
	p.advance() // '('
	for p.cur().Kind != lexer.RParen && p.cur().Kind != lexer.EOF {
		if p.cur().Kind == lexer.Ident && p.cur().Literal != "true" && p.cur().Literal != "false" && p.cur().Literal != "null" {
			id := p.advance()
			attr.Args = append(attr.Args, &ast.AttrArg{
				Pos:     id.Pos,
				IsIdent: true,
				Ident:   id.Literal,
			})
		} else if lit, ok := p.parseLiteral(); ok {
			attr.Args = append(attr.Args, &ast.AttrArg{
				Pos: lit.Pos,
				Lit: lit,
			})
		} else {
			p.advance()
		}
		if p.cur().Kind == lexer.Comma {
			p.advance()
		} else {
			break
		}
	}
	p.expect(lexer.RParen)
	return attr
}

func (p *parser) parseOptionsArray() []*ast.OptionItem {
	if _, ok := p.expect(lexer.LBracket); !ok {
		return nil
	}
	var items []*ast.OptionItem
	for p.cur().Kind != lexer.RBracket && p.cur().Kind != lexer.EOF {
		item := p.parseOptionItem()
		if item != nil {
			items = append(items, item)
		}
		if p.cur().Kind == lexer.Comma {
			p.advance()
		} else {
			break
		}
	}
	p.expect(lexer.RBracket)
	return items
}

func (p *parser) parseOptionItem() *ast.OptionItem {
	lbrace, ok := p.expect(lexer.LBrace)
	if !ok {
		return nil
	}
	item := &ast.OptionItem{Pos: lbrace.Pos}
	stopKeys := map[string]bool{"value": true, "label": true, "color": true}

	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected option property ('value', 'label', or 'color'), got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		p.expect(lexer.Colon)
		switch key.Literal {
		case "value":
			if lit, ok := p.parseScalarLiteral(); ok {
				item.Value = *lit
			}
		case "label":
			if loc := p.parseLocalizedStr(stopKeys); loc != nil {
				item.Label = *loc
			}
		case "color":
			if s, ok := p.expect(lexer.String); ok {
				item.Color = s.Literal
			}
		default:
			p.errorf(key.Pos, "unknown option property %q", key.Literal)
		}
		if p.cur().Kind == lexer.Comma {
			p.advance()
		}
	}

	p.expect(lexer.RBrace)
	return item
}

func (p *parser) parseRelationBlock(pos lexer.Pos) *ast.RelationBlock {
	blk := &ast.RelationBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected relation directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "resource":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.Resource = ast.IdentRef{Pos: id.Pos, Name: id.Literal}
			}
		case "cardinality":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.Cardinality = id.Literal
				blk.CardinalityPos = id.Pos
			}
		case "value_field":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.ValueField = &ast.IdentRef{Pos: id.Pos, Name: id.Literal}
			}
		case "label_field":
			if id, ok := p.expect(lexer.Ident); ok {
				blk.LabelField = &ast.IdentRef{Pos: id.Pos, Name: id.Literal}
			}
		case "display_key":
			if s, ok := p.expect(lexer.String); ok {
				blk.DisplayKey = s.Literal
			}
		case "fetch_endpoint":
			if s, ok := p.expect(lexer.String); ok {
				blk.FetchEndpoint = s.Literal
			}
		case "search_param":
			if s, ok := p.expect(lexer.String); ok {
				blk.SearchParam = s.Literal
			}
		case "debounce_ms":
			if n, ok := p.parseIntPtr(); ok {
				blk.DebounceMS = n
			}
		case "per_page":
			if n, ok := p.parseIntPtr(); ok {
				blk.PerPage = n
			}
		default:
			p.errorf(key.Pos, "unknown relation directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseUploadBlock(pos lexer.Pos) *ast.UploadBlock {
	blk := &ast.UploadBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected upload directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "extensions":
			blk.Extensions = p.parseStringArray()
		case "max_size_mb":
			if f, ok := p.parseFloatPtr(); ok {
				blk.MaxSizeMB = f
			}
		default:
			p.errorf(key.Pos, "unknown upload directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseValidateBlock(pos lexer.Pos) *ast.ValidateBlock {
	blk := &ast.ValidateBlock{Pos: pos}
	if _, ok := p.expect(lexer.LBrace); !ok {
		return blk
	}
	for p.cur().Kind != lexer.RBrace && p.cur().Kind != lexer.EOF {
		if p.cur().Kind != lexer.Ident {
			p.errorf(p.cur().Pos, "expected validate directive, got %s", p.describeToken(p.cur()))
			p.advance()
			continue
		}
		key := p.advance()
		switch key.Literal {
		case "min_length":
			if n, ok := p.parseIntPtr(); ok {
				blk.MinLength = n
			}
		case "max_length":
			if n, ok := p.parseIntPtr(); ok {
				blk.MaxLength = n
			}
		case "min":
			if f, ok := p.parseFloatPtr(); ok {
				blk.Min = f
			}
		case "max":
			if f, ok := p.parseFloatPtr(); ok {
				blk.Max = f
			}
		case "pattern":
			if s, ok := p.expect(lexer.String); ok {
				blk.Pattern = s.Literal
				blk.PatternPos = s.Pos
			}
		case "unique":
			if b, ok := p.parseBoolPtr(); ok {
				blk.Unique = b
			}
		case "min_date":
			if s, ok := p.expect(lexer.String); ok {
				blk.MinDate = s.Literal
			}
		case "max_date":
			if p.cur().Kind == lexer.Ident && p.cur().Literal == "null" {
				p.advance()
				blk.MaxDateNull = true
			} else if s, ok := p.expect(lexer.String); ok {
				v := s.Literal
				blk.MaxDate = &v
			}
		case "message":
			blk.Message = p.parseLocalizedStr(nil)
		default:
			p.errorf(key.Pos, "unknown validate directive %q", key.Literal)
		}
	}
	p.expect(lexer.RBrace)
	return blk
}

func (p *parser) parseCondExpr() ast.CondExpr {
	return p.parseCondOr()
}

func (p *parser) parseCondOr() ast.CondExpr {
	left := p.parseCondAnd()
	if left == nil {
		return nil
	}
	for p.cur().Kind == lexer.OrOr {
		op := p.advance()
		right := p.parseCondAnd()
		if right == nil {
			break
		}
		left = &ast.CondBinary{Pos: op.Pos, Op: "OR", Left: left, Right: right}
	}
	return left
}

func (p *parser) parseCondAnd() ast.CondExpr {
	left := p.parseCondAtom()
	if left == nil {
		return nil
	}
	for p.cur().Kind == lexer.AndAnd {
		op := p.advance()
		right := p.parseCondAtom()
		if right == nil {
			break
		}
		left = &ast.CondBinary{Pos: op.Pos, Op: "AND", Left: left, Right: right}
	}
	return left
}

func (p *parser) parseCondAtom() ast.CondExpr {
	if p.cur().Kind == lexer.LParen {
		p.advance()
		expr := p.parseCondExpr()
		p.expect(lexer.RParen)
		return expr
	}

	fieldTok, ok := p.expect(lexer.Ident)
	if !ok {
		return nil
	}
	opTok := p.cur()
	var op string
	switch opTok.Kind {
	case lexer.EqEq:
		op = "=="
		p.advance()
	case lexer.BangEq:
		op = "!="
		p.advance()
	case lexer.GT:
		op = ">"
		p.advance()
	case lexer.LT:
		op = "<"
		p.advance()
	case lexer.Ident:
		if opTok.Literal == "in" || opTok.Literal == "contains" {
			op = opTok.Literal
			p.advance()
		} else {
			p.errorf(opTok.Pos, "expected condition operator ('==', '!=', '>', '<', 'in', or 'contains'), got %q", opTok.Literal)
			return nil
		}
	default:
		p.errorf(opTok.Pos, "expected condition operator, got %s", p.describeToken(opTok))
		return nil
	}

	atom := &ast.CondAtom{
		Pos:   fieldTok.Pos,
		Field: ast.IdentRef{Pos: fieldTok.Pos, Name: fieldTok.Literal},
		Op:    op,
	}

	if p.cur().Kind == lexer.LBracket {
		atom.Values = p.parseLiteralArray()
		return atom
	}
	if lit, ok := p.parseLiteral(); ok {
		atom.Value = lit
	}
	return atom
}

// parseLocalizedStr parses either a single string literal or a locale map
// (`en: "...", fa: "..."`). When stopKeys is non-nil (e.g. inside OptionItem),
// map parsing stops cleanly before consuming a parent property key.
func (p *parser) parseLocalizedStr(stopKeys map[string]bool) *ast.LocalizedStr {
	tok := p.cur()
	if tok.Kind == lexer.String {
		p.advance()
		return &ast.LocalizedStr{
			Pos:   tok.Pos,
			IsMap: false,
			Plain: tok.Literal,
		}
	}

	if tok.Kind == lexer.LParen {
		p.advance()
		loc := p.parseLocaleEntries(tok.Pos, nil)
		p.expect(lexer.RParen)
		return loc
	}

	if tok.Kind == lexer.Ident && p.peek(1).Kind == lexer.Colon {
		return p.parseLocaleEntries(tok.Pos, stopKeys)
	}

	p.errorf(tok.Pos, "expected localized string or locale map, got %s", p.describeToken(tok))
	return nil
}

func (p *parser) parseLocaleEntries(pos lexer.Pos, stopKeys map[string]bool) *ast.LocalizedStr {
	loc := &ast.LocalizedStr{
		Pos:     pos,
		IsMap:   true,
		Locales: make(map[string]string),
	}

	for p.cur().Kind == lexer.Ident && p.peek(1).Kind == lexer.Colon {
		if stopKeys != nil && stopKeys[p.cur().Literal] {
			break
		}
		localeTok := p.advance()
		p.advance() // ':'
		valTok, ok := p.expect(lexer.String)
		if !ok {
			break
		}
		if _, exists := loc.Locales[localeTok.Literal]; !exists {
			loc.LocaleOrder = append(loc.LocaleOrder, localeTok.Literal)
		}
		loc.Locales[localeTok.Literal] = valTok.Literal

		if p.cur().Kind == lexer.Comma {
			// Only consume comma if another locale entry follows immediately.
			if p.peek(1).Kind == lexer.Ident && p.peek(2).Kind == lexer.Colon && (stopKeys == nil || !stopKeys[p.peek(1).Literal]) {
				p.advance()
				continue
			}
			break
		}
		break
	}

	return loc
}

func (p *parser) parseStringArray() []string {
	if _, ok := p.expect(lexer.LBracket); !ok {
		return nil
	}
	var out []string
	for p.cur().Kind != lexer.RBracket && p.cur().Kind != lexer.EOF {
		s, ok := p.expect(lexer.String)
		if !ok {
			break
		}
		out = append(out, s.Literal)
		if p.cur().Kind == lexer.Comma {
			p.advance()
		} else {
			break
		}
	}
	p.expect(lexer.RBracket)
	return out
}

func (p *parser) parseIdentArray() []ast.IdentRef {
	if _, ok := p.expect(lexer.LBracket); !ok {
		return nil
	}
	var out []ast.IdentRef
	for p.cur().Kind != lexer.RBracket && p.cur().Kind != lexer.EOF {
		id, ok := p.expect(lexer.Ident)
		if !ok {
			break
		}
		out = append(out, ast.IdentRef{Pos: id.Pos, Name: id.Literal})
		if p.cur().Kind == lexer.Comma {
			p.advance()
		} else {
			break
		}
	}
	p.expect(lexer.RBracket)
	return out
}

func (p *parser) parseLiteralArray() []ast.Literal {
	if _, ok := p.expect(lexer.LBracket); !ok {
		return nil
	}
	var out []ast.Literal
	for p.cur().Kind != lexer.RBracket && p.cur().Kind != lexer.EOF {
		lit, ok := p.parseLiteral()
		if !ok {
			break
		}
		out = append(out, *lit)
		if p.cur().Kind == lexer.Comma {
			p.advance()
		} else {
			break
		}
	}
	p.expect(lexer.RBracket)
	return out
}

func (p *parser) parseIdentOrString() (string, lexer.Pos, bool) {
	tok := p.cur()
	if tok.Kind == lexer.Ident || tok.Kind == lexer.String {
		p.advance()
		return tok.Literal, tok.Pos, true
	}
	p.errorf(tok.Pos, "expected identifier or string, got %s", p.describeToken(tok))
	return "", tok.Pos, false
}

func (p *parser) parseBoolPtr() (*bool, bool) {
	tok, ok := p.expect(lexer.Ident)
	if !ok {
		return nil, false
	}
	switch tok.Literal {
	case "true":
		v := true
		return &v, true
	case "false":
		v := false
		return &v, true
	default:
		p.errorf(tok.Pos, "expected boolean ('true' or 'false'), got %q", tok.Literal)
		return nil, false
	}
}

func (p *parser) parseIntPtr() (*int, bool) {
	lit, ok := p.parseNumberLiteral()
	if !ok {
		return nil, false
	}
	if lit.Kind != ast.LitInt {
		p.errorf(lit.Pos, "expected integer, got %q", lit.Raw)
		return nil, false
	}
	v := int(lit.Int)
	return &v, true
}

func (p *parser) parseFloatPtr() (*float64, bool) {
	lit, ok := p.parseNumberLiteral()
	if !ok {
		return nil, false
	}
	v := lit.Float
	if lit.Kind == ast.LitInt {
		v = float64(lit.Int)
	}
	return &v, true
}

func (p *parser) parseScalarLiteral() (*ast.Literal, bool) {
	lit, ok := p.parseLiteral()
	if !ok {
		return nil, false
	}
	if lit.Kind == ast.LitNull {
		p.errorf(lit.Pos, "expected scalar literal, got null")
		return nil, false
	}
	return lit, true
}

func (p *parser) parseLiteral() (*ast.Literal, bool) {
	tok := p.cur()
	switch tok.Kind {
	case lexer.String:
		p.advance()
		return &ast.Literal{Pos: tok.Pos, Kind: ast.LitString, Raw: tok.Literal, Str: tok.Literal}, true
	case lexer.Minus, lexer.Number:
		return p.parseNumberLiteral()
	case lexer.Ident:
		switch tok.Literal {
		case "true":
			p.advance()
			return &ast.Literal{Pos: tok.Pos, Kind: ast.LitBool, Raw: "true", Bool: true}, true
		case "false":
			p.advance()
			return &ast.Literal{Pos: tok.Pos, Kind: ast.LitBool, Raw: "false", Bool: false}, true
		case "null":
			p.advance()
			return &ast.Literal{Pos: tok.Pos, Kind: ast.LitNull, Raw: "null"}, true
		}
	}
	p.errorf(tok.Pos, "expected literal value, got %s", p.describeToken(tok))
	return nil, false
}

func (p *parser) parseNumberLiteral() (*ast.Literal, bool) {
	startPos := p.cur().Pos
	neg := false
	if p.cur().Kind == lexer.Minus {
		neg = true
		p.advance()
	}
	numTok, ok := p.expect(lexer.Number)
	if !ok {
		return nil, false
	}
	raw := numTok.Literal
	if neg {
		raw = "-" + raw
	}
	if strings.ContainsRune(raw, '.') {
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			p.errorf(startPos, "invalid float literal %q", raw)
			return nil, false
		}
		return &ast.Literal{Pos: startPos, Kind: ast.LitFloat, Raw: raw, Float: f}, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		p.errorf(startPos, "invalid integer literal %q", raw)
		return nil, false
	}
	return &ast.Literal{Pos: startPos, Kind: ast.LitInt, Raw: raw, Int: n, Float: float64(n)}, true
}
