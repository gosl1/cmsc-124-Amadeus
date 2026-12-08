package parser

import (
	"fmt"
	"os"

	"GoPenguin-Interpreter/scanner"
)

// FormatParseError builds the "[line N] Error at ..." message text.
func FormatParseError(token scanner.Token, message string) string {
	if token.Type == scanner.EOF {
		return fmt.Sprintf("[line %d] Error at end: %s", token.Line, message)
	}
	return fmt.Sprintf("[line %d] Error at '%s': %s", token.Line, token.Lexeme, message)
}

// ReportParseError prints a syntax error to stderr.
func ReportParseError(parseErr ParseError) {
	fmt.Fprintln(os.Stderr, FormatParseError(parseErr.token, parseErr.message))
}
