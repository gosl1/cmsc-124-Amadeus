package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"GoPenguin-Interpreter/evaluator"
	"GoPenguin-Interpreter/parser"
	"GoPenguin-Interpreter/scanner"
)

// main picks a mode from the command-line arguments:
//
//	--eval/--parse/--tokenize <file>  run that pipeline stage on the file
//	(no arguments)                    start the REPL
//	<file>                            Lab 0 behavior (prints Hello World)
//
// Anything else is a usage error (exit 64).
func main() {
	args := os.Args[1:]

	if len(args) == 2 && args[0] == "--eval" {
		runFileEval(args[1])
		return
	}

	if len(args) == 2 && args[0] == "--parse" {
		runFileParse(args[1])
		return
	}

	if len(args) == 2 && args[0] == "--tokenize" {
		runFileTokenize(args[1])
		return
	}

	if len(args) == 0 {
		runREPL()
		return
	}

	// Lab 0 accepts a plain source-file argument.
	// A leading "--" is excluded so an unknown flag isn't mistaken for a filename.
	if len(args) == 1 && !strings.HasPrefix(args[0], "--") {
		runLab0(args[0])
		return
	}

	// Anything else (missing file, unknown flag) is a usage error.
	fmt.Fprintln(os.Stderr, "usage: run [--tokenize <file> | --parse <file> | --eval <file> | <file>]")
	os.Exit(64)

}

// runLab0 only checks that the file is readable, then prints a fixed greeting.
// It does not scan, parse, or run the file.
func runLab0(path string) {
	if _, err := os.ReadFile(path); err != nil {
		fmt.Fprintf(os.Stderr, "ama: cannot read '%s': %v\n", path, err)
		os.Exit(65)
	}
	fmt.Println("Hello World")
	os.Exit(0)
}

// runREPL reads one line at a time and evaluates it.
//
// Each line goes: scan -> parse -> evaluate -> print the value. A failure at
// any step prints its error and goes back to the prompt, so one bad line
// never ends the session.
//
// The evaluator is created ONCE, before the loop, so variables assigned on one
// line are still there on later lines.
func runREPL() {
	reader := bufio.NewReader(os.Stdin)
	interp := evaluator.NewEvaluator()
	for {
		fmt.Print("> ")
		// The last line of input may arrive together with the end-of-input
		// signal, so the line is handled first and the signal checked after.
		line, err := reader.ReadString('\n')
		if line != "" {
			tokens, failed := scanner.NewScanner(line).ScanTokens()
			// Only the EOF token present means the line was blank/comment-only: skip it.
			// If scanning failed, the scanner already printed its message.
			if !failed && len(tokens) > 1 {
				expr, parseErr := parser.NewParser(tokens).Parse()
				if parseErr != nil {
					// Syntax error: print it, nothing is evaluated.
					if syntaxErr, ok := parseErr.(parser.ParseError); ok {
						parser.ReportParseError(syntaxErr)
					} else {
						fmt.Fprintln(os.Stderr, parseErr)
					}
				} else {
					// Parsed fine: evaluate. A runtime error is printed and the
					// loop continues (unlike file mode, which exits 70).
					value, evalErr := interp.Evaluate(expr)
					if evalErr != nil {
						reportRuntimeError(evalErr)
					} else {
						fmt.Println(formatValue(value))
					}
				}
			}
		}
		// End of input (Ctrl-D) or a read failure ends the session.
		if err != nil {
			if err != io.EOF {
				fmt.Fprintf(os.Stderr, "ama: input error: %v\n", err)
			}
			fmt.Println() // finish the line the "> " prompt was on
			return
		}
	}
}

// runFileTokenize scans the file and prints one token per line.
// If the scanner reported any error, nothing is printed to stdout and the
// exit code is 65 (the scanner's messages are already on stderr).
func runFileTokenize(path string) {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ama: cannot read '%s': %v\n", path, err)
		os.Exit(65)
	}
	tokens, failed := scanner.NewScanner(string(source)).ScanTokens()

	if failed {
		os.Exit(65)
	}
	for _, token := range tokens {
		fmt.Println(token)
	}
	os.Exit(0)
}

// runFileEval runs the full pipeline on a file: scan -> parse -> evaluate.
//
//	scan error or syntax error  -> exit 65, nothing evaluated, nothing on stdout
//	runtime error               -> exit 70, values printed before the error stay printed
//	otherwise                   -> exit 0
func runFileEval(path string) {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ama: cannot read '%s': %v\n", path, err)
		os.Exit(65)
	}

	tokens, failed := scanner.NewScanner(string(source)).ScanTokens()
	if failed {
		os.Exit(65)
	}

	// Every line is parsed BEFORE anything is evaluated, and every syntax error
	// is reported. This is why a bad line late in the file means no output at all.
	expressions, parseErrors := parser.ParseExpressions(tokens)
	if len(parseErrors) > 0 {
		for _, parseErr := range parseErrors {
			parser.ReportParseError(parseErr)
		}
		os.Exit(65)
	}

	// All expressions share one evaluator, so an assignment on one line is
	// visible to later lines. Evaluation stops at the first runtime error.
	interp := evaluator.NewEvaluator()
	for _, expr := range expressions {
		value, err := interp.Evaluate(expr)
		if err != nil {
			reportRuntimeError(err)
			os.Exit(70)
		}
		fmt.Println(formatValue(value))
	}
	os.Exit(0)
}

// reportRuntimeError prints "[line N] Runtime error: message" to stderr.
// The line comes from the token stored in the error. If the error didn't come
// from the evaluator's own error type, there is no token, so no line is shown.
func reportRuntimeError(err error) {
	var runtimeErr evaluator.RuntimeError
	if errors.As(err, &runtimeErr) {
		fmt.Fprintf(os.Stderr, "[line %d] Runtime error: %s\n",
			runtimeErr.Operator.Line, runtimeErr.Message)
		return
	}
	fmt.Fprintf(os.Stderr, "Runtime error: %v\n", err)
}

// formatValue turns a result into the text --eval and the REPL print:
// null prints "null", strings print WITHOUT quotes, numbers print in shortest
// form (5, not 5.0), booleans print true/false.
func formatValue(value any) string {
	switch value := value.(type) {
	case nil:
		return "null"
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

// runFileParse runs scan -> parse and prints one tree per expression.
// Same all-or-nothing behavior as runFileEval: any scan or syntax error means
// exit 65 with nothing printed to stdout.
func runFileParse(path string) {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ama: cannot read '%s': %v\n", path, err)
		os.Exit(65)
	}

	tokens, failed := scanner.NewScanner(string(source)).ScanTokens()
	if failed {
		os.Exit(65)
	}

	expressions, parseErrors := parser.ParseExpressions(tokens)
	if len(parseErrors) > 0 {
		for _, parseErr := range parseErrors {
			parser.ReportParseError(parseErr)
		}
		os.Exit(65)
	}
	for _, expr := range expressions {
		fmt.Println(expr)
	}
	os.Exit(0)
}
