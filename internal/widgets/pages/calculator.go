package pages

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	maxCalculatorInputs  = 20
	maxCalculatorOutputs = 20
)

var (
	calculatorInputTypes = []string{"range", "number", "choice"}
	formulaName          = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	formulaToken         = regexp.MustCompile(`^(?:\s+|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|\.\d+|[a-zA-Z_][a-zA-Z0-9_]*|\*\*|[<>]=?|[=!]==?|&&|\|\||[-+*/%(),?:!])`)
	formulaWord          = regexp.MustCompile(`^[a-zA-Z_]`)
	formulaBuiltins      = strings.Fields("abs ceil floor round trunc sign sqrt cbrt pow exp log log2 log10 min max hypot sin cos tan asin acos atan atan2 sinh cosh tanh PI E")
	formulaReserved      = strings.Fields("await break case catch class const continue debugger default delete do else enum eval export extends false finally for function if implements import in instanceof interface let new null package private protected public return static super switch this throw true try typeof var void while with yield arguments")
)

type CalculatorOption struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type CalculatorInput struct {
	Name    string             `json:"name"`
	Label   string             `json:"label"`
	Type    string             `json:"type"`
	Options []CalculatorOption `json:"options,omitempty"`
	Min     float64            `json:"min"`
	Max     float64            `json:"max"`
	Step    float64            `json:"step,omitempty"`
	Default float64            `json:"default"`
	Unit    string             `json:"unit,omitempty"`
}

type CalculatorOutput struct {
	Name     string `json:"name,omitempty"`
	Label    string `json:"label"`
	Formula  string `json:"formula"`
	Unit     string `json:"unit,omitempty"`
	Decimals int    `json:"decimals,omitempty"`
}

type Calculator struct {
	Title       string             `json:"title,omitempty"`
	Description string             `json:"description,omitempty"`
	Inputs      []CalculatorInput  `json:"inputs"`
	Outputs     []CalculatorOutput `json:"outputs"`
	Submit      string             `json:"submit,omitempty"`
}

func (c Calculator) Page() (string, error) {
	if err := requireCount("inputs", len(c.Inputs), 1, maxCalculatorInputs); err != nil {
		return "", err
	}
	if err := requireCount("outputs", len(c.Outputs), 1, maxCalculatorOutputs); err != nil {
		return "", err
	}
	known, functions := map[string]bool{}, map[string]bool{}
	taken := map[string]bool{}
	for _, name := range formulaBuiltins {
		taken[name] = true
		functions[name] = name != "PI" && name != "E"
		known[name] = true
	}
	for _, name := range formulaReserved {
		taken[name] = true
	}
	for i, input := range c.Inputs {
		if err := errors.Join(declareName(taken, input.Name), input.validate()); err != nil {
			return "", fmt.Errorf("input %d: %w", i+1, err)
		}
		known[input.Name] = true
	}
	for i, output := range c.Outputs {
		err := errors.Join(requireText("label", output.Label), checkFormula(output.Formula, known, functions))
		if output.Name != "" {
			err = errors.Join(err, declareName(taken, output.Name))
		}
		if output.Decimals < 0 || output.Decimals > 10 {
			err = errors.Join(err, errors.New("decimals must be 0 to 10"))
		}
		if err != nil {
			return "", fmt.Errorf("output %d: %w", i+1, err)
		}
		if output.Name != "" {
			known[output.Name] = true
		}
	}
	return render("calculator", c.Title, struct {
		Calculator
		Builtins []string `json:"builtins"`
	}{c, formulaBuiltins})
}

func (i CalculatorInput) validate() error {
	if err := errors.Join(requireText("label", i.Label), requireOneOf("type", i.Type, calculatorInputTypes)); err != nil {
		return err
	}
	if i.Type == "range" && i.Max <= i.Min {
		return errRange
	}
	if i.Type == "choice" {
		return requireCount("options", len(i.Options), 2, maxFormOptions)
	}
	return nil
}

func declareName(taken map[string]bool, name string) error {
	if !formulaName.MatchString(name) {
		return fmt.Errorf("name %q must be a letter or _ followed by letters, digits or _", name)
	}
	if taken[name] {
		return fmt.Errorf("name %q is reserved or used twice", name)
	}
	taken[name] = true
	return nil
}

func checkFormula(formula string, known, functions map[string]bool) error {
	if err := requireText("formula", formula); err != nil {
		return err
	}
	depth := 0
	for rest := formula; rest != ""; {
		token := formulaToken.FindString(rest)
		if token == "" {
			return fmt.Errorf("formula %q: unexpected %q", formula, rest[:1])
		}
		rest = rest[len(token):]
		called := strings.HasPrefix(strings.TrimLeft(rest, " "), "(")
		switch {
		case token == "(":
			depth++
		case token == ")":
			depth--
		case formulaWord.MatchString(token) && !known[token]:
			return fmt.Errorf("formula %q uses %q, which is not an input, an earlier output or a supported function", formula, token)
		case formulaWord.MatchString(token) && functions[token] != called:
			return fmt.Errorf("formula %q: %q is used the wrong way: only functions are called with parentheses", formula, token)
		}
		if depth < 0 {
			break
		}
	}
	if depth != 0 {
		return fmt.Errorf("formula %q has unbalanced parentheses", formula)
	}
	return nil
}
