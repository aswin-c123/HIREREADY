package dashboard

import "testing"

func TestReadiness(t *testing.T) {
	cases := []struct {
		in   []int
		want int
	}{{nil, 0}, {[]int{72}, 72}, {[]int{40, 80}, 60}, {[]int{33, 34}, 34}, {[]int{0, 100}, 50}}
	for _, c := range cases {
		if got := Readiness(c.in); got != c.want {
			t.Errorf("Readiness(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestModuleScore(t *testing.T) {
	if ModuleScore(0, 0) != 0 || ModuleScore(1, 3) != 33 || ModuleScore(2, 3) != 67 || ModuleScore(10, 10) != 100 {
		t.Fatal("unexpected rounding")
	}
}

func TestAptModule(t *testing.T) {
	if m := practiceModule("aptitude", "Aptitude", "/aptitude", 0, 0); m.Status != "not_started" || m.Value != "" {
		t.Fatalf("%+v", m)
	}
	if m := practiceModule("aptitude", "Aptitude", "/aptitude", 40, 68); m.Status != "active" || m.Value != "68%" {
		t.Fatalf("%+v", m)
	}
}
