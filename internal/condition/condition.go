package condition

import (
	"fmt"
	"strings"
	"sync"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
	"github.com/dlclark/regexp2"
)

type Environment interface {
	Lookup(name string, index int) (any, error)
	Call(function string, argument *Expression) (bool, error)
}

const NoIndex = -1

type Expression struct {
	Terms []*conjunction `parser:"@@ ( ( 'or' | '||' ) @@ )*"`
}

type conjunction struct {
	Factors []*negation `parser:"@@ ( ( 'and' | '&&' ) @@ )*"`
}

type negation struct {
	Negated    *negation   `parser:"  ( '!' | 'not' ) @@"`
	Comparison *comparison `parser:"| @@"`
}

type comparison struct {
	Left     *operand `parser:"@@"`
	Operator string   `parser:"( @( '=~' | '!~' | '==' | '!=' | '<=' | '>=' | '<' | '>' )"`
	Right    *operand `parser:"@@ )?"`
}

type operand struct {
	Call       *call       `parser:"  @@"`
	Regex      *string     `parser:"| @Regex"`
	Text       *string     `parser:"| @( DoubleQuoted | SingleQuoted )"`
	Number     *float64    `parser:"| @Number"`
	Boolean    *string     `parser:"| @( 'true' | 'false' )"`
	Variable   *variable   `parser:"| @@"`
	Expression *Expression `parser:"| '(' @@ ')'"`
}

type call struct {
	Function string      `parser:"@Ident '('"`
	Argument *Expression `parser:"@@ ')'"`
}

type variable struct {
	Name  string `parser:"@Ident"`
	Index *int   `parser:"( '[' @Number ']' )?"`
}

var parser = participle.MustBuild[Expression](
	participle.Lexer(lexer.MustSimple([]lexer.SimpleRule{
		{Name: "Regex", Pattern: `/(\\.|[^/\\])*/`},
		{Name: "DoubleQuoted", Pattern: `"(\\.|[^"\\])*"`},
		{Name: "SingleQuoted", Pattern: `'(\\.|[^'\\])*'`},
		{Name: "Number", Pattern: `-?\d+(\.\d+)?`},
		{Name: "Ident", Pattern: `[A-Za-z_][\w.]*`},
		{Name: "Operator", Pattern: `=~|!~|==|!=|<=|>=|&&|\|\||[<>!()\[\]]`},
		{Name: "Space", Pattern: `\s+`},
	})),
	participle.Elide("Space"),
	participle.UseLookahead(2),
)

var parsed, regexes sync.Map

func Parse(source string) (*Expression, error) {
	if cached, found := parsed.Load(source); found {
		return cached.(*Expression), nil
	}
	expression, err := parser.ParseString("", source)
	if err != nil {
		return nil, fmt.Errorf("parse condition %q: %w", source, err)
	}
	parsed.Store(source, expression)
	return expression, nil
}

func Evaluate(source string, environment Environment) (bool, error) {
	if strings.TrimSpace(source) == "" {
		return true, nil
	}
	expression, err := Parse(source)
	if err != nil {
		return false, err
	}
	return expression.Evaluate(environment)
}

func (e *Expression) Evaluate(environment Environment) (bool, error) {
	for _, term := range e.Terms {
		result, err := term.evaluate(environment)
		if err != nil || result {
			return result, err
		}
	}
	return false, nil
}

func (c *conjunction) evaluate(environment Environment) (bool, error) {
	for _, factor := range c.Factors {
		result, err := factor.evaluate(environment)
		if err != nil || !result {
			return false, err
		}
	}
	return true, nil
}

func (n *negation) evaluate(environment Environment) (bool, error) {
	if n.Negated != nil {
		result, err := n.Negated.evaluate(environment)
		return !result, err
	}
	return n.Comparison.evaluate(environment)
}

func (c *comparison) evaluate(environment Environment) (bool, error) {
	left, err := c.Left.value(environment)
	if err != nil {
		return false, err
	}
	if c.Operator == "" {
		return truth(left)
	}
	if c.Right.Regex != nil {
		matched, err := fullMatch(*c.Right.Regex, fmt.Sprint(left))
		return matched == (c.Operator == "=~"), err
	}
	right, err := c.Right.value(environment)
	if err != nil {
		return false, err
	}
	return compare(left, right, c.Operator)
}

func (o *operand) value(environment Environment) (any, error) {
	switch {
	case o.Call != nil:
		return environment.Call(o.Call.Function, o.Call.Argument)
	case o.Text != nil:
		return unquote(*o.Text), nil
	case o.Number != nil:
		return *o.Number, nil
	case o.Boolean != nil:
		return *o.Boolean == "true", nil
	case o.Variable != nil:
		index := NoIndex
		if o.Variable.Index != nil {
			index = *o.Variable.Index
		}
		return environment.Lookup(o.Variable.Name, index)
	case o.Expression != nil:
		return o.Expression.Evaluate(environment)
	}
	return nil, fmt.Errorf("a regular expression is only valid after =~ or !~")
}

func unquote(literal string) string {
	return strings.NewReplacer(`\"`, `"`, `\'`, `'`, `\\`, `\`).Replace(literal[1 : len(literal)-1])
}

func truth(value any) (bool, error) {
	switch typed := value.(type) {
	case bool:
		return typed, nil
	case float64:
		return typed != 0, nil
	}
	return false, fmt.Errorf("%v (%T) is not a boolean", value, value)
}

func compare(left, right any, operator string) (bool, error) {
	leftNumber, leftIsNumber := number(left)
	rightNumber, rightIsNumber := number(right)
	if leftIsNumber && rightIsNumber {
		return ordered(leftNumber, rightNumber, operator), nil
	}
	leftText, leftIsText := left.(string)
	rightText, rightIsText := right.(string)
	if leftIsText && rightIsText {
		return ordered(leftText, rightText, operator), nil
	}
	return false, fmt.Errorf("cannot compare %v (%T) with %v (%T)", left, left, right, right)
}

func number(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case bool:
		if typed {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func ordered[T float64 | string](left, right T, operator string) bool {
	switch operator {
	case "==":
		return left == right
	case "!=":
		return left != right
	case "<":
		return left < right
	case ">":
		return left > right
	case "<=":
		return left <= right
	default:
		return left >= right
	}
}

func fullMatch(literal, text string) (bool, error) {
	cached, found := regexes.Load(literal)
	if !found {
		compiled, err := regexp2.Compile(`\A(?:`+literal[1:len(literal)-1]+`)\z`, regexp2.Singleline)
		if err != nil {
			return false, fmt.Errorf("compile %s: %w", literal, err)
		}
		cached, _ = regexes.LoadOrStore(literal, compiled)
	}
	return cached.(*regexp2.Regexp).MatchString(text)
}

func MatchPattern(pattern, text string) (bool, error) { return fullMatch("/"+pattern+"/", text) }
