package mathqa

import (
	"math"
	"testing"
)

func TestEval(t *testing.T) {
	v, steps, err := Eval("divide(multiply(const_100,36),90)")
	if err != nil || v != 40 || len(steps) != 2 {
		t.Fatalf("%v %v %v", v, steps, err)
	}
	if steps[0].Text != "100 × 36" || Format(steps[0].Value) != "3600" {
		t.Fatalf("steps %+v", steps)
	}
	v, _, err = Eval("multiply(const_pi,power(3,2))")
	if err != nil || math.Abs(v-28.2743) > 1e-3 {
		t.Fatalf("circle: %v %v", v, err)
	}
}

func TestEvalRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, f := range []string{"stream_speed(10,2)", "add(const_999,1)", "add(1,2", "add(1)", "divide(1,0)", "lcm(2.5,3)", "add(1,2) extra"} {
		if _, _, err := Eval(f); err == nil {
			t.Errorf("%q should fail", f)
		}
	}
}

func TestOptionValue(t *testing.T) {
	cases := map[string]float64{"36": 36, "rs . 1,200": 1200, "3 / 4": 0.75, "40 km/h": 40, "25 %": 25}
	for in, want := range cases {
		if got, ok := OptionValue(in); !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("%q -> %v %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := OptionValue("5 : 3"); ok {
		t.Error("a ratio is not one number")
	}
	if _, ok := OptionValue("none of these"); ok {
		t.Error("no number")
	}
}

func TestMathQAOptions(t *testing.T) {
	m := MathQAOptions("a ) 400 , b ) 300 , c ) 1 , 200 , d ) 5 , e ) 6")
	if m["a"] != "400" || m["b"] != "300" || m["d"] != "5" || m["e"] != "6" || len(m) != 5 {
		t.Fatalf("%v", m)
	}
	if got := AquaOptions([]string{"A)21", "B) 18 km", "E)None"}); got["a"] != "21" || got["b"] != "18 km" || got["e"] != "None" {
		t.Fatalf("%v", got)
	}
}

func TestSameNumbers(t *testing.T) {
	if !SameNumbers("sold 1 , 200 items at 5.5 percent", "Sold 1,200 items at 5.5%") {
		t.Error("equal numbers should match")
	}
	if SameNumbers("23 of a book", "2/3 of a book") {
		t.Error("a corrupted fraction must not match")
	}
	if SameNumbers("a 3 b 4", "a 4 b 3") {
		t.Error("order matters")
	}
}

func TestCleanText(t *testing.T) {
	if got, ok := CleanText("The bankerâ€™s gain​ on  a bill"); !ok || got != "The banker’s gain on a bill" {
		t.Fatalf("%q %v", got, ok)
	}
	if _, ok := CleanText("broken Ã© text"); ok {
		t.Error("unrepaired damage must be rejected")
	}
}

func TestExplanation(t *testing.T) {
	got, ok := Explanation("Explanation:\nSpeed = 150/15 = 10 m/s\n10 x 18/5 = 36 km/h\nAnswer: B", "B")
	if !ok || got != "Speed = 150/15 = 10 m/s\n10 x 18/5 = 36 km/h" {
		t.Fatalf("%q %v", got, ok)
	}
	if _, ok := Explanation("Speed = 150/15 = 10 m/s so the answer is 36\nAnswer: C", "B"); ok {
		t.Error("an explanation naming a different letter must be rejected")
	}
	if got, ok := Explanation("A's 5 day work = 1/3\nRemaining = 2/3 so B takes 15 days\nAnswer: Option B", "B"); !ok || got != "A's 5 day work = 1/3\nRemaining = 2/3 so B takes 15 days" {
		t.Fatalf("option-style answer line not removed: %q %v", got, ok)
	}
	if _, ok := Explanation("B", "B"); ok {
		t.Error("a bare letter teaches nothing")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ text, cat, want string }{
		{"A cycle is bought for Rs.900 and sold for Rs.1150, find the gain percent?", "gain", ProfitLoss},
		{"A swimmer can swim in still water at 4 km/h against the current for 6 km", "physics", SpeedDistance},
		{"A can do a work in 15 days and B in 20 days. Together?", "physics", TimeWork},
		{"The simple interest on Rs.1500 is Rs.250 in 5 years", "gain", Interest},
		{"The ratio of boys to girls is 8:5. If there are 120 girls", "other", RatioProportion},
		{"What is 85% of 40?", "general", Percentages},
		{"A, B and C enter into partnership. The profit is 3300", "gain", ""},
		{"A cycle is bought and sold at a profit", "physics", ""}, // the category disagrees
		{"The area of a circle with radius 7", "geometry", ""},
		{"Each oar either works or breaks. The probability that the left oar works is 3/5", "physics", ""},
		{"The average production per day for 5 workers fell ill is", "physics", ""},
	}
	for _, c := range cases {
		if got := Classify(c.text, c.cat); got != c.want {
			t.Errorf("%q (%s) -> %q, want %q", c.text, c.cat, got, c.want)
		}
	}
}

func TestSpacing(t *testing.T) {
	cases := map[string]string{
		"10 men do a work in 10days": "10 men do a work in 10 days",
		"100hours":                   "100 hours",
		"the 2nd and 5th of May":     "the 2nd and 5th of May",
		"72 km/hr":                   "72 km/hr",
		"10km/hr":                    "10 km/hr",
		"6x + 5":                     "6x + 5",
	}
	for in, want := range cases {
		if got := Spacing(in); got != want {
			t.Errorf("Spacing(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRewriteOptionRefs(t *testing.T) {
	texts := map[string]string{"A": "12 days", "B": "15 days"}
	got, ok := RewriteOptionRefs("So B takes 10 days. Therefore, the answer is B; 15.", texts)
	if !ok || got != "So B takes 10 days. Therefore, the answer is 15 days; 15." {
		t.Fatalf("%q %v", got, ok)
	}
	if got, _ := RewriteOptionRefs("Hence Option A is wrong", texts); got != "Hence 12 days is wrong" {
		t.Fatalf("%q", got)
	}
	if _, ok := RewriteOptionRefs("the answer is E", texts); ok {
		t.Fatal("an unknown letter must be reported")
	}
	for _, s := range []string{"so answer is c) 48", "hence answer is c. 75", "answer is A=1600", "(answer is d) 10)"} {
		if _, ok := RewriteOptionRefs(s, map[string]string{"A": "1", "B": "2", "C": "3", "D": "4"}); ok {
			t.Fatalf("%q restates the value after the letter and must be rejected", s)
		}
	}
	if got, ok := RewriteOptionRefs("the answer is (B).", texts); !ok || got != "the answer is 15 days." {
		t.Fatalf("%q %v", got, ok)
	}
}
