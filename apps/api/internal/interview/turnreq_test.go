package interview

import (
	"encoding/json"
	"strings"
	"testing"
)

// The brain rejects null where it expects a list, and a first turn has no history yet.
func TestBrainReqSendsEmptyListsNotNull(t *testing.T) {
	b, _ := json.Marshal(TurnReq{Claims: nonNil(nil), History: []Msg{}, Topics: []TopicIn{}})
	if strings.Contains(string(b), "null") {
		t.Fatalf("a list was sent as null: %s", b)
	}
}
