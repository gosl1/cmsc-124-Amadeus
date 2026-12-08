package evaluator

import (
	"fmt"
	"math"

	"GoPenguin-Interpreter/parser"
	"GoPenguin-Interpreter/scanner"
)

// RuntimeError is what the evaluator returns when a valid tree can't be
// computed (wrong operand types, division by zero, undefined variable, ...).
// It carries the token responsible so the error can be reported with a line
// number. For variable errors, that token is the variable's name.
type RuntimeError struct {
	Operator scanner.Token
	Message  string
}

func (e RuntimeError) Error() string {
	return e.Message
}

// Evaluator walks expression trees and computes values. It owns the current
// environment (the variable table), which persists across Evaluate calls, so
// an assignment in one expression is visible to the next.
//
// Runtime values are: nil (null), bool, float64 (all numbers), and string.
type Evaluator struct {
	environment *Environment
}

// NewEvaluator creates an evaluator with an empty environment.
func NewEvaluator() *Evaluator {
	return &Evaluator{
		environment: NewEnvironment(),
	}
}

// Define creates a variable in the current environment.
// Nothing calls this yet; it's for when declarations are added.
func (e *Evaluator) Define(name scanner.Token, value any) {
	e.environment.Define(name, value)
}

// Evaluate computes the value of an expression tree.
//
// It works bottom-up: each node evaluates its children first, then combines
// their values. On any failure it returns (nil, error) and every caller
// passes that error straight up, so the whole evaluation stops at the first
// problem and the error surfaces at the top.
func (e *Evaluator) Evaluate(expr parser.Expr) (any, error) {

	switch expr := expr.(type) {

	case parser.Literal:
		// Leaf: the value was already computed by the scanner.
		return expr.Value, nil

	case parser.Variable:
		// Leaf: look the name up in the environment. Fails if it was never defined.
		return e.environment.Get(expr.Name)

	case parser.Assign:
		// Compute the new value first, then store it. Storing fails if the
		// variable doesn't already exist (assignment never creates variables).
		// The assigned value is also the result, so "a = b = 3" works.
		value, err := e.Evaluate(expr.Value)
		if err != nil {
			return nil, err
		}
		if err := e.environment.Assign(expr.Name, value); err != nil {
			return nil, err
		}
		return value, nil

	case parser.Grouping:
		// Parentheses have no runtime effect; just evaluate what's inside.
		return e.Evaluate(expr.Expression)

	case parser.Unary:
		// Evaluate the operand, then apply the operator to its VALUE.
		rightVal, err := e.Evaluate(expr.Right)
		if err != nil {
			return nil, err
		}

		switch expr.Operator.Type {

		case scanner.MINUS:
			// Negation: only valid on numbers.
			number, ok := rightVal.(float64)
			if !ok {
				return nil, RuntimeError{
					Operator: expr.Operator,
					Message:  "Operand must be a number.",
				}
			}
			return -number, nil

		case scanner.BANG:
			// Logical not: works on any value, using the truthiness rule below.
			return !isTruthy(rightVal), nil

		default:
			return nil, RuntimeError{
				Operator: expr.Operator,
				Message:  fmt.Sprintf("Unsupported unary operator '%s'.", expr.Operator.Lexeme),
			}
		}

	case parser.Binary:
		// Left operand is always evaluated first (left-to-right order).
		leftVal, err := e.Evaluate(expr.Left)
		if err != nil {
			return nil, err
		}

		// Step 1 - short-circuit check, for and/or only.
		// If the left value already decides the result, return it right now
		// WITHOUT evaluating the right side (so any error or side effect there
		// never happens). Otherwise do nothing and continue to step 2.
		//   and: left is falsey  -> result is left
		//   or:  left is truthy  -> result is left
		switch expr.Operator.Type {
		case scanner.AND:
			if !isTruthy(leftVal) {
				return leftVal, nil
			}

		case scanner.OR:
			if isTruthy(leftVal) {
				return leftVal, nil
			}
		}

		// Step 2 - evaluate the right operand (reached by every operator
		// except a short-circuited and/or).
		rightVal, err := e.Evaluate(expr.Right)
		if err != nil {
			return nil, err
		}

		// Step 3 - apply the operator to the two computed values.
		switch expr.Operator.Type {
		case scanner.AND, scanner.OR:
			// Left didn't decide it, so the result is the right value.
			// and/or return one of their operands, not necessarily a boolean.
			return rightVal, nil

		case scanner.PLUS:
			// Two numbers add; two strings concatenate; any other mix is an
			// error (no implicit conversion).
			leftNum, leftIsNum := leftVal.(float64)
			rightNum, rightIsNum := rightVal.(float64)

			if leftIsNum && rightIsNum {
				return leftNum + rightNum, nil
			}

			leftStr, leftIsStr := leftVal.(string)
			rightStr, rightIsStr := rightVal.(string)

			if leftIsStr && rightIsStr {
				return leftStr + rightStr, nil
			}

			return nil, RuntimeError{
				Operator: expr.Operator,
				Message:  "Operands must be two numbers or two strings.",
			}

		case scanner.MINUS, scanner.STAR, scanner.SLASH, scanner.PERCENT,
			scanner.GREATER, scanner.GREATER_EQUAL, scanner.LESS, scanner.LESS_EQUAL:

			// All of these need two numbers. The check is done on the computed
			// values, since only now do we know what a variable actually held.
			leftNum, leftIsNum := leftVal.(float64)
			rightNum, rightIsNum := rightVal.(float64)

			if !leftIsNum || !rightIsNum {
				return nil, RuntimeError{
					Operator: expr.Operator,
					Message:  "Operands must be numbers.",
				}
			}

			switch expr.Operator.Type {
			case scanner.MINUS:
				return leftNum - rightNum, nil
			case scanner.STAR:
				return leftNum * rightNum, nil
			case scanner.SLASH:
				// Division by zero is a runtime error, not Infinity.
				if rightNum == 0 {
					return nil, RuntimeError{
						Operator: expr.Operator,
						Message:  "Division by zero.",
					}
				}
				return leftNum / rightNum, nil
			case scanner.PERCENT:
				// Remainder, with the same zero check as division.
				if rightNum == 0 {
					return nil, RuntimeError{
						Operator: expr.Operator,
						Message:  "Division by zero.",
					}
				}
				return math.Mod(leftNum, rightNum), nil
			case scanner.GREATER:
				return leftNum > rightNum, nil
			case scanner.GREATER_EQUAL:
				return leftNum >= rightNum, nil
			case scanner.LESS:
				return leftNum < rightNum, nil
			case scanner.LESS_EQUAL:
				return leftNum <= rightNum, nil
			}

		case scanner.EQUAL_EQUAL:
			// Equality accepts any two values, so there is no type check.
			return isEqual(leftVal, rightVal), nil

		case scanner.BANG_EQUAL:
			return !isEqual(leftVal, rightVal), nil

		default:
			return nil, RuntimeError{
				Operator: expr.Operator,
				Message:  fmt.Sprintf("Unsupported binary operator '%s'.", expr.Operator.Lexeme),
			}
		}
	}

	// Reached only for a node type the evaluator doesn't know about.
	return nil, fmt.Errorf("Unsupported expression type %T.", expr)
}

// isTruthy is the single definition of "true-ish" for the language.
// Only null and false are falsey; everything else (including 0 and "") is truthy.
// Used by ! and by and/or.
func isTruthy(value any) bool {
	if value == nil {
		return false
	}

	if boolean, ok := value.(bool); ok {
		return boolean
	}

	return true
}

// isEqual decides whether two values are equal, comparing by value.
// null equals only null. Values of different types are never equal
// (so 1 == "1" is false, not an error).
func isEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}

	if a == nil || b == nil {
		return false
	}

	switch a := a.(type) {
	case float64:
		b, ok := b.(float64)
		return ok && a == b

	case string:
		b, ok := b.(string)
		return ok && a == b

	case bool:
		b, ok := b.(bool)
		return ok && a == b
	}

	return false
}
