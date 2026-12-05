package dsa

import "testing"

func TestEqual(t *testing.T) {
	cases := []struct {
		e, g, mode string
		want       bool
	}{
		{`[0,1]`, `[0,1]`, "exact", true},
		{`[0,1]`, `[1,0]`, "exact", false},
		{`[0,1]`, `[1,0]`, "unordered", true},
		{`[[1,2],[3]]`, `[[3],[2,1]]`, "unordered", false},
		{`[[1,2],[3]]`, `[[3],[2,1]]`, "unordered_deep", true},
		{`3`, `3.0`, "exact", true},
		{`0.333333`, `0.3333333333`, "float", true},
		{`0.33`, `0.34`, "float", false},
		{`"abc"`, `"abc"`, "exact", true},
		{`true`, `1`, "exact", false},
		{`null`, `[]`, "exact", false},
		{`[1,2,3]`, `[1,2]`, "unordered", false},
	}
	for _, c := range cases {
		if got := Equal([]byte(c.e), []byte(c.g), c.mode); got != c.want {
			t.Errorf("Equal(%s, %s, %s) = %v, want %v", c.e, c.g, c.mode, got, c.want)
		}
	}
}
