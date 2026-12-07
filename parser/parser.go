package parser

import "GoPenguin-Interpreter/scanner"

// Parser turns a list of tokens into one expression tree.
// Its only state is the token list and `current`, the index of the next
// token to look at. Everything else (how deep we are, what's half-built)
// lives in the chain of function calls.
type Parser struct {
	tokens  []scanner.Token
	current int
}

func NewParser(tokens []scanner.Token) *Parser {
	return &Parser{
		tokens:  tokens,
		current: 0,
	}
}

// ---- Token helpers: everything below is built from these ----

// peek returns the current token without consuming it.
// If the index ran past the list, it returns a made-up EOF so callers
// always get a valid token.
func (p *Parser) peek() scanner.Token {
	if p.current >= len(p.tokens) {
		return scanner.Token{Type: scanner.EOF, Line: 1}
	}
	return p.tokens[p.current]
}

// previous returns the token that was most recently consumed.
// Used after match() to get at the operator it just consumed.
func (p *Parser) previous() scanner.Token {
	if p.current == 0 {
		return scanner.Token{Type: scanner.EOF, Line: p.peek().Line}
	}
	return p.tokens[p.current-1]
}

func (p *Parser) isAtEnd() bool {
	return p.peek().Type == scanner.EOF
}

// advance consumes the current token and returns it.
// It never moves past EOF, so calling it at the end is harmless.
func (p *Parser) advance() scanner.Token {
	if !p.isAtEnd() {
		p.current++
	}
	return p.previous()
}

// check reports whether the current token is any of the given types,
// without consuming anything.
func (p *Parser) check(types ...scanner.TokenType) bool {
	for _, typ := range types {
		if p.peek().Type == typ {
			return true
		}
	}

	return false
}

// match consumes the current token only if it is one of the given types.
// Returns whether it did. This is the "is the next token an operator I
// handle?" test that drives every operator loop below.
func (p *Parser) match(types ...scanner.TokenType) bool {
	if p.check(types...) {
		p.advance()
		return true
	}

	return false
}

// ---- Syntax errors ----

// ParseError records which token caused the problem and what was expected.
type ParseError struct {
	token   scanner.Token
	message string
}

func (e ParseError) Error() string {
	return FormatParseError(e.token, e.message)
}

// fail aborts the current parse immediately. We're usually several rule
// functions deep when an error is found, so rather than passing an error back
// through each one, fail unwinds all of them at once; Parse() catches it.
func (p *Parser) fail(token scanner.Token, message string) {
	panic(ParseError{
		token:   token,
		message: message,
	})
}

// consume requires the current token to be of the given type and returns it;
// otherwise it fails with the given message. This is where "Expect ..." errors
// come from.
func (p *Parser) consume(tokenType scanner.TokenType, message string) scanner.Token {
	if p.check(tokenType) {
		return p.advance()
	}

	p.fail(p.peek(), message)
	return scanner.Token{}
}

// ---- Entry points ----

// Parse parses ONE expression from this parser's tokens and requires that it
// uses all of them. If anything calls fail(), the abort is caught here and
// returned as an error. Any other kind of abort is a bug and is passed on.
func (p *Parser) Parse() (expr Expr, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			parseErr, ok := recovered.(ParseError)
			if !ok {
				panic(recovered)
			}
			err = parseErr
		}
	}()

	expr = p.parseExpression()
	// Leftover tokens mean something like "1 2": a valid expression followed by junk.
	if !p.isAtEnd() {
		p.fail(p.peek(), "Unexpected token.")
	}
	return expr, nil
}

// ParseExpressions splits the file's tokens into lines and parses each line as
// its own expression. A new line number means a new expression.
//
// Each line gets a fresh Parser, so an error on one line cannot affect the
// others. That's how several syntax errors can be reported from one file.
// Returns the successfully parsed expressions and the errors, separately.
func ParseExpressions(tokens []scanner.Token) ([]Expr, []ParseError) {
	var expressions []Expr
	var ParseErrors []ParseError
	var lineTokens []scanner.Token

	// parseLine parses the tokens gathered so far, records either the result or
	// the error, and clears the buffer. It adds a closing EOF token (with the
	// given line number) so each line looks like a complete token stream.
	parseLine := func(eofLine int) {
		lineTokens = append(lineTokens, scanner.Token{Type: scanner.EOF, Line: eofLine})
		expr, err := NewParser(lineTokens).Parse()
		if err != nil {
			parseErr, ok := err.(ParseError)
			if !ok {
				panic(err)
			}
			ParseErrors = append(ParseErrors, parseErr)
		} else {
			expressions = append(expressions, expr)
		}
		lineTokens = nil
	}

	for _, token := range tokens {
		if token.Type == scanner.EOF {
			if len(lineTokens) > 0 {
				// Flush the final line.
				parseLine(token.Line)
			} else if len(expressions) == 0 && len(ParseErrors) == 0 {
				// Nothing at all in the file (empty or comment-only):
				// parse the empty line anyway so it fails with "Expect expression."
				parseLine(token.Line)
			}
			break
		}

		// First token of a new line: the previous line is complete, so parse it now.
		if len(lineTokens) > 0 && token.Line != lineTokens[0].Line {
			parseLine(lineTokens[0].Line)
		}
		lineTokens = append(lineTokens, token)
	}

	return expressions, ParseErrors
}

// ---- Expression rules ----
// One function per precedence level, loosest first. Each level gets its
// operands by calling the next level down, so tighter-binding operators are
// always fully built before a looser one sees them.
//
// For the left-associative levels the pattern is:
//   1. parse the first operand from the level below
//   2. while the next token is one of this level's operators: consume it,
//      parse another operand, and wrap everything built so far as the LEFT
//      child of a new Binary node
// so "1 - 2 - 3" grows as ((1 - 2) - 3).

// parseExpression is the starting point for a full expression.
func (p *Parser) parseExpression() Expr {
	return p.parseAssignment()
}

// parseAssignment first parses the left side as an ordinary expression. Only
// if an "=" follows does it check that what it parsed is a plain variable.
// The right side is parsed by calling itself, so "a = b = c" becomes
// a = (b = c). Anything else on the left (like "1 = 2") fails at the "=".
func (p *Parser) parseAssignment() Expr {
	expr := p.parseOr()
	if p.match(scanner.EQUAL) {
		equals := p.previous()
		value := p.parseAssignment()
		variable, ok := expr.(Variable)
		if !ok {
			p.fail(equals, "Invalid assignment target.")
		}
		return Assign{Name: variable.Name, Value: value}
	}
	return expr
}

// parseOr: loosest binary level, so "a or b and c" groups as "a or (b and c)".
func (p *Parser) parseOr() Expr {
	expr := p.parseAnd()
	for p.match(scanner.OR) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseAnd()}
	}
	return expr
}

func (p *Parser) parseAnd() Expr {
	expr := p.parseEquality()
	for p.match(scanner.AND) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseEquality()}
	}
	return expr
}

func (p *Parser) parseEquality() Expr {
	expr := p.parseComparison()
	for p.match(scanner.EQUAL_EQUAL, scanner.BANG_EQUAL) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseComparison()}
	}
	return expr
}

func (p *Parser) parseComparison() Expr {
	expr := p.parseTerm()
	for p.match(scanner.GREATER, scanner.GREATER_EQUAL, scanner.LESS, scanner.LESS_EQUAL) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseTerm()}
	}
	return expr
}

// parseTerm handles + and -.
func (p *Parser) parseTerm() Expr {
	expr := p.parseFactor()
	for p.match(scanner.MINUS, scanner.PLUS) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseFactor()}
	}
	return expr
}

// parseFactor handles *, / and %, which bind tighter than + and -. By the time
// parseTerm sees a product like 3 * 4, it has already been built into one node.
func (p *Parser) parseFactor() Expr {
	expr := p.parseUnary()
	for p.match(scanner.SLASH, scanner.STAR, scanner.PERCENT) {
		expr = Binary{Left: expr, Operator: p.previous(), Right: p.parseUnary()}
	}
	return expr
}

// parseUnary: if there's a prefix operator, parse what follows by calling
// itself, so chains like "!!x" or "--5" nest one Unary inside another.
func (p *Parser) parseUnary() Expr {
	if p.match(scanner.BANG, scanner.MINUS) {
		return Unary{Operator: p.previous(), Right: p.parseUnary()}
	}
	return p.parsePrimary()
}

// parsePrimary is the bottom: the only place tokens become leaf nodes.
// It tries each kind of leaf in turn. Literal values were already converted by
// the scanner and are read from the token. A "(" starts a grouped expression,
// which restarts at the top (parseExpression) and then requires the ")".
// If nothing matches, the current token can't start an expression.
func (p *Parser) parsePrimary() Expr {
	if p.match(scanner.FALSE) {
		return Literal{Value: false, Token: p.previous()}
	}
	if p.match(scanner.TRUE) {
		return Literal{Value: true, Token: p.previous()}
	}
	if p.match(scanner.NULL) {
		return Literal{Value: nil, Token: p.previous()}
	}
	if p.match(scanner.NUMBER, scanner.STRING) {
		token := p.previous()
		return Literal{Value: token.Literal, Token: token}
	}
	if p.match(scanner.IDENTIFIER) {
		return Variable{Name: p.previous()}
	}
	if p.match(scanner.LEFT_PAREN) {
		expr := p.parseExpression()
		p.consume(scanner.RIGHT_PAREN, "Expect ')' after expression.")
		return Grouping{Expression: expr}
	}

	p.fail(p.peek(), "Expect expression.")
	return nil
}
