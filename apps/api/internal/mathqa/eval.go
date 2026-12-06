// Package mathqa reads the MathQA and AQuA-RAT datasets and checks their questions.
//
// MathQA gives every problem a nested formula such as divide(multiply(const_100,36),90). We
// evaluate it with a small set of operations whose meaning is unambiguous, and keep a
// question only when the result equals the marked answer. A formula that uses any other
// operation is skipped, never guessed.
package mathqa

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ErrUntrusted means the formula uses an operation or constant we do not model.
var ErrUntrusted = errors.New("untrusted operation")

type op struct {
	arity int
	fn    func(a []float64) (float64, error)
	text  string // for describing a step, {0} {1} {2} are the operands
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func isInt(x float64) bool { return x == math.Trunc(x) && math.Abs(x) < 1e15 }

func intArgs(a []float64) ([]int64, error) {
	out := make([]int64, len(a))
	for i, v := range a {
		if !isInt(v) {
			return nil, errors.New("not an integer")
		}
		out[i] = int64(v)
	}
	return out, nil
}

var ops = map[string]op{
	"add":      {2, func(a []float64) (float64, error) { return a[0] + a[1], nil }, "{0} + {1}"},
	"subtract": {2, func(a []float64) (float64, error) { return a[0] - a[1], nil }, "{0} - {1}"},
	"multiply": {2, func(a []float64) (float64, error) { return a[0] * a[1], nil }, "{0} × {1}"},
	"divide": {2, func(a []float64) (float64, error) {
		if a[1] == 0 {
			return 0, errors.New("divide by zero")
		}
		return a[0] / a[1], nil
	}, "{0} ÷ {1}"},
	"power": {2, func(a []float64) (float64, error) { return math.Pow(a[0], a[1]), nil }, "{0} ^ {1}"},
	"sqrt": {1, func(a []float64) (float64, error) {
		if a[0] < 0 {
			return 0, errors.New("negative root")
		}
		return math.Sqrt(a[0]), nil
	}, "√{0}"},
	"max":    {2, func(a []float64) (float64, error) { return math.Max(a[0], a[1]), nil }, "larger of {0} and {1}"},
	"min":    {2, func(a []float64) (float64, error) { return math.Min(a[0], a[1]), nil }, "smaller of {0} and {1}"},
	"floor":  {1, func(a []float64) (float64, error) { return math.Floor(a[0]), nil }, "floor of {0}"},
	"negate": {1, func(a []float64) (float64, error) { return -a[0], nil }, "-{0}"},
	"inverse": {1, func(a []float64) (float64, error) {
		if a[0] == 0 {
			return 0, errors.New("divide by zero")
		}
		return 1 / a[0], nil
	}, "1 ÷ {0}"},
	"gcd": {2, func(a []float64) (float64, error) {
		n, err := intArgs(a)
		if err != nil {
			return 0, err
		}
		return float64(gcd(n[0], n[1])), nil
	}, "HCF of {0} and {1}"},
	"lcm": {2, func(a []float64) (float64, error) {
		n, err := intArgs(a)
		if err != nil || n[0] == 0 || n[1] == 0 {
			return 0, errors.New("bad lcm")
		}
		return float64(n[0] / gcd(n[0], n[1]) * n[1]), nil
	}, "LCM of {0} and {1}"},
	"factorial": {1, func(a []float64) (float64, error) {
		n, err := intArgs(a)
		if err != nil || n[0] < 0 || n[0] > 20 {
			return 0, errors.New("bad factorial")
		}
		f := int64(1)
		for i := int64(2); i <= n[0]; i++ {
			f *= i
		}
		return float64(f), nil
	}, "{0}!"},
	"circle_area":              {1, func(a []float64) (float64, error) { return math.Pi * a[0] * a[0], nil }, "area of a circle of radius {0}"},
	"rectangle_area":           {2, func(a []float64) (float64, error) { return a[0] * a[1], nil }, "area of a {0} by {1} rectangle"},
	"rectangle_perimeter":      {2, func(a []float64) (float64, error) { return 2 * (a[0] + a[1]), nil }, "perimeter of a {0} by {1} rectangle"},
	"square_area":              {1, func(a []float64) (float64, error) { return a[0] * a[0], nil }, "area of a square of side {0}"},
	"square_perimeter":         {1, func(a []float64) (float64, error) { return 4 * a[0], nil }, "perimeter of a square of side {0}"},
	"volume_cube":              {1, func(a []float64) (float64, error) { return a[0] * a[0] * a[0], nil }, "volume of a cube of side {0}"},
	"volume_rectangular_prism": {3, func(a []float64) (float64, error) { return a[0] * a[1] * a[2], nil }, "volume of a {0} by {1} by {2} box"},
	"combination": {2, func(a []float64) (float64, error) {
		n, err := intArgs(a)
		if err != nil || n[1] < 0 || n[0] < n[1] || n[0] > 60 {
			return 0, errors.New("bad combination")
		}
		r := 1.0
		for i := int64(1); i <= n[1]; i++ {
			r = r * float64(n[0]-n[1]+i) / float64(i)
		}
		return math.Round(r), nil
	}, "{0}C{1}"},
	"permutation": {2, func(a []float64) (float64, error) {
		n, err := intArgs(a)
		if err != nil || n[1] < 0 || n[0] < n[1] || n[0] > 20 {
			return 0, errors.New("bad permutation")
		}
		r := 1.0
		for i := int64(0); i < n[1]; i++ {
			r *= float64(n[0] - i)
		}
		return r, nil
	}, "{0}P{1}"},
}

var constants = map[string]float64{
	"const_100": 100, "const_2": 2, "const_3": 3, "const_4": 4, "const_5": 5, "const_6": 6, "const_10": 10, "const_12": 12,
	"const_1": 1, "const_1000": 1000, "const_60": 60, "const_360": 360, "const_180": 180, "const_pi": math.Pi,
	"const_0.5": 0.5, "const_0.25": 0.25, "const_52": 52, "const_26": 26, "const_3600": 3600, "const_3.6": 3.6,
}

// Step is one operation of a formula with its result, used to describe how an answer was reached.
type Step struct {
	Text  string
	Value float64
}

// Format prints a number without trailing zeros: 1200, 0.3333, 14.5.
func Format(x float64) string {
	if math.Abs(x-math.Round(x)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(x)), 10)
	}
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(x, 'f', 4, 64), "0"), ".")
}

type parser struct {
	toks  []string
	i     int
	steps []Step
}

func tokenize(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '(' || c == ')' || c == ',':
			out = append(out, string(c))
			i++
		case c == '-' || (c >= '0' && c <= '9'):
			j := i + 1
			for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || s[j] == '.') {
				j++
			}
			out = append(out, s[i:j])
			i = j
		case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			j := i + 1
			for j < len(s) && (s[j] == '_' || s[j] == '.' || (s[j] >= '0' && s[j] <= '9') || (s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z')) {
				j++
			}
			out = append(out, s[i:j])
			i = j
		default:
			return nil, fmt.Errorf("unexpected %q", c)
		}
	}
	return out, nil
}

type val struct {
	v float64
	s string
}

func (p *parser) node() (val, error) {
	if p.i >= len(p.toks) {
		return val{}, errors.New("unexpected end")
	}
	tok := p.toks[p.i]
	p.i++
	if p.i < len(p.toks) && p.toks[p.i] == "(" {
		p.i++
		var args []val
		for {
			a, err := p.node()
			if err != nil {
				return val{}, err
			}
			args = append(args, a)
			if p.i >= len(p.toks) {
				return val{}, errors.New("unclosed call")
			}
			if p.toks[p.i] == "," {
				p.i++
				continue
			}
			if p.toks[p.i] == ")" {
				p.i++
				break
			}
			return val{}, errors.New("syntax")
		}
		o, ok := ops[tok]
		if !ok {
			return val{}, ErrUntrusted
		}
		if len(args) != o.arity {
			return val{}, errors.New("arity")
		}
		nums := make([]float64, len(args))
		text := o.text
		for k, a := range args {
			nums[k] = a.v
			text = strings.ReplaceAll(text, fmt.Sprintf("{%d}", k), a.s)
		}
		r, err := o.fn(nums)
		if err != nil {
			return val{}, err
		}
		if math.IsNaN(r) || math.IsInf(r, 0) {
			return val{}, errors.New("not finite")
		}
		p.steps = append(p.steps, Step{Text: text, Value: r})
		return val{r, Format(r)}, nil
	}
	if strings.HasPrefix(tok, "const_") {
		c, ok := constants[tok]
		if !ok {
			return val{}, ErrUntrusted
		}
		return val{c, Format(c)}, nil
	}
	f, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return val{}, fmt.Errorf("bad number %q", tok)
	}
	return val{f, Format(f)}, nil
}

// Eval computes a MathQA annotated formula and returns its result and the steps taken.
func Eval(formula string) (float64, []Step, error) {
	toks, err := tokenize(formula)
	if err != nil {
		return 0, nil, err
	}
	p := &parser{toks: toks}
	v, err := p.node()
	if err != nil {
		return 0, nil, err
	}
	if p.i != len(toks) {
		return 0, nil, errors.New("trailing input")
	}
	return v.v, p.steps, nil
}
