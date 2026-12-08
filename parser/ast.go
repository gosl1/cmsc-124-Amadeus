package parser

import (
	"GoPenguin-Interpreter/scanner"
	"fmt"
	"strconv"
)

// Expr is the common type of every node in the syntax tree.
// The parser builds these; the printer (String) and the evaluator walk them.
type Expr interface {
	isExpr()
	String() string
}

// Literal is a leaf node holding an already-converted value (number, string,
// bool, or nil). The scanner did the conversion, so nothing is computed here.
// Token is kept so the node can still point back to a source line.
type Literal struct {
	Value any
	Token scanner.Token
}

// Variable is a leaf node that reads a named variable. The name is looked up
// in the environment at evaluation time, not at parse time.
type Variable struct {
	Name scanner.Token
}

// Assign stores the result of Value into an existing variable called Name.
// It is itself an expression, so it also produces the stored value.
type Assign struct {
	Name  scanner.Token
	Value Expr
}

// Unary applies Operator to a single child (Right).
type Unary struct {
	Operator scanner.Token
	Right    Expr
}

// Binary applies Operator to two children. The same node is used for
// arithmetic, comparison, equality, and the and/or operators; the evaluator
// decides how to treat each.
type Binary struct {
	Left     Expr
	Operator scanner.Token
	Right    Expr
}

// Grouping wraps one child. It exists only so the printed tree shows where
// parentheses were written; evaluation just passes through to the child.
type Grouping struct {
	Expression Expr
}

// Marker methods so every node type counts as an Expr.
func (Literal) isExpr()  {}
func (Variable) isExpr() {}
func (Assign) isExpr()   {}
func (Unary) isExpr()    {}
func (Binary) isExpr()   {}
func (Grouping) isExpr() {}

// ---- Printing (used by --parse and the REPL) ----
// Every node prints in prefix form: operator first, then its children, all in
// parentheses. This makes the tree's shape visible without needing to know
// precedence rules. The output format is compared verbatim by the tests.

// Literal prints its value: null as "null", strings quoted (so they can't be
// confused with variable names), numbers in shortest form (2, not 2.0).
func (e Literal) String() string {
	switch value := e.Value.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

// Variable prints just its name.
func (e Variable) String() string {
	return e.Name.Lexeme
}

// Assign prints as (= name value).
func (e Assign) String() string {
	return fmt.Sprintf("(= %s %s)", e.Name.Lexeme, e.Value)
}

// Unary prints as (op child).
func (e Unary) String() string {
	return fmt.Sprintf("(%s %s)", e.Operator.Lexeme, e.Right)
}

// Binary prints as (op left right).
func (e Binary) String() string {
	return fmt.Sprintf("(%s %s %s)", e.Operator.Lexeme, e.Left, e.Right)
}

// Grouping prints as (group child) so written parentheses stay visible.
func (e Grouping) String() string {
	return fmt.Sprintf("(group %s)", e.Expression)
}
