package parser

import (
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/file"
	"github.com/dop251/goja/token"
	"github.com/dop251/goja/unistring"
)

func (self *_parser) parseModuleItems() (body []ast.Statement) {
	for self.token != token.EOF {
		self.scope.allowLet = true
		switch self.token {
		case token.IMPORT:
			body = append(body, self.parseImportDeclaration())
		case token.EXPORT:
			body = append(body, self.parseExportDeclaration())
		default:
			body = append(body, self.parseStatement())
		}
	}
	return body
}

func isWellFormedUnicodeString(s unistring.String) bool {
	b := s.AsUtf16()
	if b == nil {
		return true
	}
	// b[0] is the BOM marker in unistring UTF-16 representation
	for i := 1; i < len(b); i++ {
		c := b[i]
		if c >= 0xD800 && c <= 0xDBFF {
			if i+1 < len(b) && b[i+1] >= 0xDC00 && b[i+1] <= 0xDFFF {
				i++
			} else {
				return false
			}
		} else if c >= 0xDC00 && c <= 0xDFFF {
			return false
		}
	}
	return true
}

func (self *_parser) expectContextualKeyword(kw string) {
	if self.token == token.IDENTIFIER && self.literal == kw {
		self.next()
		return
	}
	self.errorUnexpectedToken(self.token)
}

func (self *_parser) isContextualKeyword(kw string) bool {
	return self.token == token.IDENTIFIER && self.literal == kw
}

func (self *_parser) parseModuleSpecifier() *ast.StringLiteral {
	if self.token != token.STRING {
		self.errorUnexpectedToken(self.token)
		return &ast.StringLiteral{Idx: self.idx}
	}
	lit := &ast.StringLiteral{
		Idx:     self.idx,
		Literal: self.literal,
		Value:   self.parsedLiteral,
		Sloppy:  self.sloppyLiteral,
	}
	if lit.Sloppy {
		self.error(lit.Idx, "Octal escape sequences are not allowed in strict mode.")
	}
	self.next()
	return lit
}

func (self *_parser) parseModuleExportName() (name unistring.String, idx file.Idx, isStr bool, isIdRef bool) {
	idx = self.idx
	if self.token == token.STRING {
		name = self.parsedLiteral
		if self.sloppyLiteral {
			self.error(idx, "Octal escape sequences are not allowed in strict mode.")
		}
		if !isWellFormedUnicodeString(name) {
			self.error(idx, "Module export name is not well-formed Unicode")
		}
		isStr = true
		self.next()
		return
	}
	if token.IsId(self.token) {
		isIdRef = self.isBindingId(self.token)
		name = self.parsedLiteral
		if name == "" {
			name = unistring.String(self.literal)
		}
		self.next()
		return
	}
	self.errorUnexpectedToken(self.token)
	self.next()
	return
}

func (self *_parser) parseImportedBinding() *ast.Identifier {
	self.tokenToBindingId()
	if self.token != token.IDENTIFIER {
		self.expect(token.IDENTIFIER)
		return &ast.Identifier{Idx: self.idx}
	}
	return self.parseIdentifier()
}

func (self *_parser) parseImportDeclaration() ast.Statement {
	importIdx := self.expect(token.IMPORT)
	node := &ast.ImportDeclaration{
		Import: importIdx,
	}

	// import "module-specifier";
	if self.token == token.STRING {
		node.From = self.parseModuleSpecifier()
		self.semicolon()
		node.End = self.prevTokenEnd
		return node
	}

	// ImportClause:
	//   ImportedDefaultBinding
	//   NameSpaceImport
	//   NamedImports
	//   ImportedDefaultBinding , NameSpaceImport
	//   ImportedDefaultBinding , NamedImports
	hasClause := false
	if self.token != token.MULTIPLY && self.token != token.LEFT_BRACE {
		node.DefaultBinding = self.parseImportedBinding()
		hasClause = true
		if self.token == token.COMMA {
			self.next()
			if self.token == token.MULTIPLY {
				self.next()
				self.expectContextualKeyword("as")
				node.NamespaceBinding = self.parseImportedBinding()
			} else if self.token == token.LEFT_BRACE {
				node.NamedImports = self.parseNamedImports()
			} else {
				self.errorUnexpectedToken(self.token)
			}
		}
	} else if self.token == token.MULTIPLY {
		hasClause = true
		self.next()
		self.expectContextualKeyword("as")
		node.NamespaceBinding = self.parseImportedBinding()
	} else if self.token == token.LEFT_BRACE {
		hasClause = true
		node.NamedImports = self.parseNamedImports()
	}

	if hasClause {
		self.expectContextualKeyword("from")
		node.From = self.parseModuleSpecifier()
	}

	self.semicolon()
	node.End = self.prevTokenEnd
	return node
}

func (self *_parser) parseNamedImports() []*ast.ImportSpecifier {
	self.expect(token.LEFT_BRACE)
	var specs []*ast.ImportSpecifier
	for self.token != token.RIGHT_BRACE && self.token != token.EOF {
		imported, idx, isStr, isIdRef := self.parseModuleExportName()
		spec := &ast.ImportSpecifier{
			Imported:      imported,
			ImportedIdx:   idx,
			ImportedIsStr: isStr,
		}
		if self.isContextualKeyword("as") {
			self.next()
			spec.Local = self.parseImportedBinding()
		} else {
			if isStr || !isIdRef {
				self.error(idx, "Expected 'as' after module export name")
			}
			spec.Local = &ast.Identifier{
				Name: imported,
				Idx:  idx,
			}
		}
		specs = append(specs, spec)
		if self.token == token.COMMA {
			self.next()
		} else {
			break
		}
	}
	self.expect(token.RIGHT_BRACE)
	return specs
}

func (self *_parser) parseExportDeclaration() ast.Statement {
	exportIdx := self.expect(token.EXPORT)
	node := &ast.ExportDeclaration{
		Export: exportIdx,
	}

	switch self.token {
	case token.MULTIPLY:
		// export * from "mod";
		// export * as ns from "mod";
		node.All = true
		self.next()
		if self.isContextualKeyword("as") {
			self.next()
			name, idx, isStr, _ := self.parseModuleExportName()
			node.Namespace = name
			node.NamespaceIdx = idx
			node.NamespaceIsStr = isStr
			node.HasNamespace = true
		}
		self.expectContextualKeyword("from")
		node.From = self.parseModuleSpecifier()
		self.semicolon()
		node.End = self.prevTokenEnd
		return node

	case token.LEFT_BRACE:
		// export { ... };
		// export { ... } from "mod";
		node.NamedExports = self.parseNamedExports()
		if self.isContextualKeyword("from") {
			self.next()
			node.From = self.parseModuleSpecifier()
		} else {
			// Without 'from', each LocalName must be a valid IdentifierReference (not string, not reserved word)
			for _, spec := range node.NamedExports {
				if spec.LocalIsStr {
					self.error(spec.LocalIdx, "String literal cannot be used as local export binding without 'from'")
				} else if !spec.LocalIsIdRef {
					self.error(spec.LocalIdx, "Unexpected reserved word '%s' in export", spec.Local)
				}
			}
		}
		self.semicolon()
		node.End = self.prevTokenEnd
		return node

	case token.VAR:
		node.Declaration = self.parseVariableStatement()
		node.End = node.Declaration.Idx1()
		return node

	case token.LET, token.CONST:
		node.Declaration = self.parseLexicalDeclaration(self.token)
		node.End = node.Declaration.Idx1()
		return node

	case token.FUNCTION:
		node.Declaration = &ast.FunctionDeclaration{
			Function: self.parseFunction(true, false, self.idx),
		}
		node.End = node.Declaration.Idx1()
		return node

	case token.ASYNC:
		if self.peek() == token.FUNCTION {
			idx := self.idx
			self.next()
			node.Declaration = &ast.FunctionDeclaration{
				Function: self.parseFunction(true, true, idx),
			}
			node.End = node.Declaration.Idx1()
			return node
		}
		self.errorUnexpectedToken(self.token)
		node.End = self.idx
		return node

	case token.CLASS:
		node.Declaration = &ast.ClassDeclaration{
			Class: self.parseClass(true),
		}
		node.End = node.Declaration.Idx1()
		return node

	case token.DEFAULT:
		node.Default = true
		self.next()
		switch self.token {
		case token.FUNCTION:
			node.Declaration = &ast.FunctionDeclaration{
				Function: self.parseFunctionWithOptionalName(true, false, true, self.idx),
			}
			node.End = node.Declaration.Idx1()
			return node
		case token.ASYNC:
			if self.peek() == token.FUNCTION {
				idx := self.idx
				self.next()
				node.Declaration = &ast.FunctionDeclaration{
					Function: self.parseFunctionWithOptionalName(true, true, true, idx),
				}
				node.End = node.Declaration.Idx1()
				return node
			}
		case token.CLASS:
			node.Declaration = &ast.ClassDeclaration{
				Class: self.parseClassWithOptionalName(true, true),
			}
			node.End = node.Declaration.Idx1()
			return node
		}
		node.Expression = self.parseAssignmentExpression()
		self.semicolon()
		node.End = self.prevTokenEnd
		return node

	default:
		self.errorUnexpectedToken(self.token)
		self.nextStatement()
		node.End = self.idx
		return node
	}
}

func (self *_parser) parseNamedExports() []*ast.ExportSpecifier {
	self.expect(token.LEFT_BRACE)
	var specs []*ast.ExportSpecifier
	for self.token != token.RIGHT_BRACE && self.token != token.EOF {
		local, idx, isStr, isIdRef := self.parseModuleExportName()
		spec := &ast.ExportSpecifier{
			Local:         local,
			LocalIdx:      idx,
			LocalIsStr:    isStr,
			LocalIsIdRef:  isIdRef,
			Exported:      local,
			ExportedIdx:   idx,
			ExportedIsStr: isStr,
		}
		if self.isContextualKeyword("as") {
			self.next()
			exp, expIdx, expIsStr, _ := self.parseModuleExportName()
			spec.Exported = exp
			spec.ExportedIdx = expIdx
			spec.ExportedIsStr = expIsStr
		}
		specs = append(specs, spec)
		if self.token == token.COMMA {
			self.next()
		} else {
			break
		}
	}
	self.expect(token.RIGHT_BRACE)
	return specs
}
