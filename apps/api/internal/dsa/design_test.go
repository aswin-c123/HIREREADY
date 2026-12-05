package dsa

import (
	"encoding/json"
	"testing"
)

func TestValidDesignInput(t *testing.T) {
	spec := Spec{Kind: "design", Class: "MinStack", Methods: []Method{
		{Name: "__init__"},
		{Name: "push", Params: []Param{{Name: "val", Type: "int"}}, Returns: "None"},
		{Name: "getMin", Returns: "int"},
	}}
	cases := map[string]bool{
		`{"ops":["MinStack","push","getMin"],"args":[[],[1],[]]}`: true,
		`{"ops":["MinStack"],"args":[[]]}`:                        true,
		`{"ops":["Other","push"],"args":[[],[1]]}`:                false, // wrong constructor
		`{"ops":["MinStack","push"],"args":[[],[]]}`:              false, // missing argument
		`{"ops":["MinStack","pop"],"args":[[],[]]}`:               false, // unknown method
		`{"ops":["MinStack","__init__"],"args":[[],[]]}`:          false, // private
		`{"ops":["MinStack","push"],"args":[[]]}`:                 false, // length mismatch
		`{"ops":[],"args":[]}`:                                    false,
		`{"ops":["MinStack"],"args":[[]],"x":1}`:                  false, // extra key
		`[1,2]`:                                                   false,
	}
	for in, want := range cases {
		if got := ValidDesignInput(json.RawMessage(in), spec); got != want {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}
