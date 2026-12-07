package scanner

import (
	"fmt"
	"os"
	"strconv"
)

// Scanner turns source text into tokens by walking it one character at a time.
//
//	start    = index where the token currently being built began
//	current  = index of the next unread character
//	           (so source[start:current] is the text consumed so far for this token)
//	line     = current line number, attached to every token
//	hadError = set if any error was reported during the scan
type Scanner struct {
	source   string
	tokens   []Token
	start    int
	current  int
	line     int
	hadError bool
}

// keywords maps reserved words to their token types. Any identifier whose
// full text is in this table becomes that keyword token instead of IDENTIFIER.
var keywords = map[string]TokenType{
	"res":            RES,
	"dmail":          DMAIL,
	"div":            DIV,
	"con":            CON,
	"timeleap":       TIMELEAP,
	"operation":      OPERATION,
	"elpsy":          ELPSY,
	"readingsteiner": READINGSTEINER,
	"true":           TRUE,
	"false":          FALSE,
	"null":           NULL,
	"and":            AND,
	"or":             OR,
}

// NewScanner creates a scanner initialized with the source text.
func NewScanner(source string) *Scanner {
	return &Scanner{
		source: source,
		tokens: []Token{},
		line:   1,
	}
}

// ScanTokens runs the main loop: mark where the next token starts, scan one
// token, repeat until the source is used up. Always ends by adding an EOF
// token so the parser has a clear stopping point.
// Returns the tokens and whether any error occurred. On error the tokens are
// incomplete and callers are expected to discard them.
func (s *Scanner) ScanTokens() ([]Token, bool) {
	for !s.isAtEnd() {
		s.start = s.current
		s.scanToken()
	}
	s.tokens = append(s.tokens, Token{Type: EOF, Lexeme: "", Literal: nil, Line: s.line})
	return s.tokens, s.hadError
}

// reportError prints a message with the current line to stderr and marks the
// scan as failed. It does not stop scanning, so later errors are still found.
func (s *Scanner) reportError(message string) {
	fmt.Fprintf(os.Stderr, "[Attractor Field Violation] line %d: %s\n", s.line, message)
	s.hadError = true
}

// scanToken reads one character and decides what token (if any) it begins.
//   - Single-character tokens are emitted right away.
//   - Characters that can start a two-character operator check the next
//     character first, and take the longer operator if it matches.
//   - Whitespace and comments are consumed and emit nothing.
//   - A quote hands off to stringLiteral, a digit to number, a letter or
//     underscore to identifier.
//   - Anything else is reported as an unexpected character.
func (s *Scanner) scanToken() {
	c := s.advance()

	switch c {
	case '(':
		s.addToken(LEFT_PAREN, nil)
	case ')':
		s.addToken(RIGHT_PAREN, nil)
	case '{':
		s.addToken(LEFT_BRACE, nil)
	case '}':
		s.addToken(RIGHT_BRACE, nil)
	case '[':
		s.addToken(LEFT_BRACKET, nil)
	case ']':
		s.addToken(RIGHT_BRACKET, nil)
	case '.':
		s.addToken(DOT, nil)
	case '+':
		s.addToken(PLUS, nil)
	case '-':
		s.addToken(MINUS, nil)
	case '*':
		s.addToken(STAR, nil)
	case '%':
		s.addToken(PERCENT, nil)
	case ',':
		s.addToken(COMMA, nil)

	// "=", "!", "<", ">" each become a two-character operator if the very next
	// character is "=", otherwise the one-character version.
	case '=':
		if s.match('=') {
			s.addToken(EQUAL_EQUAL, nil)
		} else {
			s.addToken(EQUAL, nil)
		}
	case '!':
		if s.match('=') {
			s.addToken(BANG_EQUAL, nil)
		} else {
			s.addToken(BANG, nil)
		}
	case '<':
		if s.match('=') {
			s.addToken(LESS_EQUAL, nil)
		} else {
			s.addToken(LESS, nil)
		}
	case '>':
		if s.match('=') {
			s.addToken(GREATER_EQUAL, nil)
		} else {
			s.addToken(GREATER, nil)
		}
	case '/':
		if s.match('/') {
			// A second "/" starts a comment: skip to the end of the line.
			// The newline itself is left unread so the '\n' case counts it.
			for s.peek() != '\n' && !s.isAtEnd() {
				s.advance()
			}
		} else {
			s.addToken(SLASH, nil)
		}

	// Whitespace: skipped, no token. ('\r' is included so CRLF files work.)
	case ' ', '\t', '\r':

	// Newline: skipped, but this is the one place the line counter goes up.
	case '\n':
		s.line++

	case '"':
		s.stringLiteral()

	//case '/':
	default:
		if isDigit(c) {
			s.number()
		} else if isAlpha(c) {
			s.identifier()
		} else {
			s.reportError(fmt.Sprintf("Unexpected character '%c'.", c))
		}
	}
}

// ---- Character helpers ----

// isAtEnd reports whether every character has been consumed.
func (s *Scanner) isAtEnd() bool {
	return s.current >= len(s.source)
}

// advance consumes the next character and returns it.
func (s *Scanner) advance() byte {
	c := s.source[s.current]
	s.current++
	return c

}

// addToken emits a token for the text consumed since `start`, tagged with
// the current line. `literal` is the converted value for numbers/strings,
// or nil for everything else.
func (s *Scanner) addToken(tokenType TokenType, literal any) {
	text := s.source[s.start:s.current]
	s.tokens = append(s.tokens, Token{Type: tokenType, Lexeme: text, Literal: literal, Line: s.line})
}

// peek returns the next unread character without consuming it
// (or 0 if there is none).
func (s *Scanner) peek() byte {
	if s.isAtEnd() {
		return 0
	}
	return s.source[s.current]
}

// peekNext returns the character AFTER the next unread one, without consuming
// anything (or 0 if there is none). Needed to tell whether a "." after digits
// is followed by another digit.
func (s *Scanner) peekNext() byte {
	if s.current+1 >= len(s.source) {
		return 0
	}
	return s.source[s.current+1]
}

// match consumes the next character only if it equals `expected`.
// Returns whether it did. This is what separates "=" from "==".
func (s *Scanner) match(expected byte) bool {
	if s.isAtEnd() || s.source[s.current] != expected {
		return false
	}
	s.current++
	return true
}

// ---- Multi-character tokens ----

// identifier reads the entire run of letters/digits/underscores first, and
// only then checks whether that complete word is a keyword. Checking only
// after the full word is read is what keeps names like "iffy" or "variable"
// from being split into a keyword plus leftovers.
func (s *Scanner) identifier() {
	for isAlphaNumeric(s.peek()) {
		s.advance()
	}
	text := s.source[s.start:s.current]
	tokType, ok := keywords[text]
	if !ok {
		tokType = IDENTIFIER
	}
	s.addToken(tokType, nil)
}

// number reads digits, then includes a "." and more digits only if a digit
// directly follows the dot. So "3.14" is one NUMBER, while "3." is a NUMBER
// followed by a separate DOT token. The token's literal is the numeric value;
// its lexeme stays the original text.
func (s *Scanner) number() {
	for isDigit(s.peek()) {
		s.advance()
	}
	if s.peek() == '.' && isDigit(s.peekNext()) {
		s.advance()
		for isDigit(s.peek()) {
			s.advance()
		}
	}
	text := s.source[s.start:s.current]
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		s.reportError(fmt.Sprintf("Malformed number '%s'.", text))
		return
	}
	s.addToken(NUMBER, value)
}

// stringLiteral reads from just after the opening quote up to the closing one.
//
// It builds `value`, the string's real contents with escapes translated
// (\n -> newline, \" -> quote, \\ -> backslash). The token's lexeme still holds
// the raw source text including the quotes.
//
// Strings cannot span lines: a raw newline or the end of the file before the
// closing quote is an "Unterminated string" error, and no token is emitted.
// An unrecognized escape is reported, but reading continues so the rest of the
// string is still consumed normally.
func (s *Scanner) stringLiteral() {
	var value []byte

	for s.peek() != '"' && !s.isAtEnd() && s.peek() != '\n' {
		if s.peek() == '\\' {
			s.advance() // consume the backslash
			// A backslash as the last thing on the line: stop here and let the
			// unterminated check below report it.
			if s.isAtEnd() || s.peek() == '\n' {
				break
			}
			escaped := s.advance()
			switch escaped {
			case 'n':
				value = append(value, '\n')
			case '"':
				value = append(value, '"')
			case '\\':
				value = append(value, '\\')
			default:
				s.reportError(fmt.Sprintf("Invalid escape sequence '\\%c'.", escaped))
			}
			continue
		}
		value = append(value, s.advance())
	}

	// The loop stopped. If it stopped on anything but a closing quote, the
	// string was never closed. (The newline isn't consumed, so it still gets counted.)
	if s.isAtEnd() || s.peek() == '\n' {
		s.reportError("Unterminated string.")
		return
	}

	s.advance() // consume the closing "
	s.addToken(STRING, string(value))
}

// ---- Character classes ----

// isAlpha reports whether c is a letter or underscore.
func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

// isDigit reports whether c is a decimal digit.
func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// isAlphaNumeric reports whether c is a letter, underscore, or digit.
func isAlphaNumeric(c byte) bool {
	return isAlpha(c) || isDigit(c)
}
