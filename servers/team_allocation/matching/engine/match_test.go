package engine

import (
	"encoding/binary"
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func ptr(v int) *int { return &v }

func testID(kind byte, i int) uuid.UUID {
	var id uuid.UUID
	id[0] = kind
	binary.BigEndian.PutUint32(id[12:], uint32(i))
	return id
}

func studentID(i int) uuid.UUID { return testID(0xa, i) }
func teamID(i int) uuid.UUID    { return testID(0xb, i) }

func TestMatches(t *testing.T) {
	attrs := map[string][]string{
		"device":   {"IPhone", "MacBook"},
		"semester": {"4"},
		"level":    {" 3 "},
		"broken":   {"abc"},
		"multi":    {"x", "7"},
	}
	tests := []struct {
		name string
		c    Constraint
		want bool
	}{
		{"teamSize always matches", Constraint{AttributeKey: TeamSizeKey, Operator: OpEq, Value: "whatever"}, true},
		{"eq any value", Constraint{AttributeKey: "device", Operator: OpEq, Value: "MacBook"}, true},
		{"eq no value", Constraint{AttributeKey: "device", Operator: OpEq, Value: "IPad"}, false},
		{"eq missing key", Constraint{AttributeKey: "gender", Operator: OpEq, Value: "female"}, false},
		{"neq present value", Constraint{AttributeKey: "device", Operator: OpNeq, Value: "IPhone"}, false},
		{"neq absent value", Constraint{AttributeKey: "device", Operator: OpNeq, Value: "IPad"}, true},
		{"neq missing key matches", Constraint{AttributeKey: "gender", Operator: OpNeq, Value: "female"}, true},
		{"gte equal", Constraint{AttributeKey: "semester", Operator: OpGte, Value: "4"}, true},
		{"gte below", Constraint{AttributeKey: "semester", Operator: OpGte, Value: "4.5"}, false},
		{"lte above", Constraint{AttributeKey: "semester", Operator: OpLte, Value: "3"}, false},
		{"lte equal", Constraint{AttributeKey: "semester", Operator: OpLte, Value: "4"}, true},
		{"gte trims spaces", Constraint{AttributeKey: "level", Operator: OpGte, Value: "3"}, true},
		{"gte unparsable attribute", Constraint{AttributeKey: "broken", Operator: OpGte, Value: "0"}, false},
		{"lte unparsable attribute", Constraint{AttributeKey: "broken", Operator: OpLte, Value: "100"}, false},
		{"gte unparsable value", Constraint{AttributeKey: "semester", Operator: OpGte, Value: "x"}, false},
		{"gte missing key", Constraint{AttributeKey: "gender", Operator: OpGte, Value: "0"}, false},
		{"gte uses first value only", Constraint{AttributeKey: "multi", Operator: OpGte, Value: "1"}, false},
		{"unknown operator", Constraint{AttributeKey: "device", Operator: "like", Value: "MacBook"}, false},
		{"in any value", Constraint{AttributeKey: "device", Operator: OpIn, Values: []string{"IPad", "MacBook"}}, true},
		{"in no value", Constraint{AttributeKey: "device", Operator: OpIn, Values: []string{"IPad", "Pixel"}}, false},
		{"in missing key", Constraint{AttributeKey: "gender", Operator: OpIn, Values: []string{"female"}}, false},
		{"in without values", Constraint{AttributeKey: "device", Operator: OpIn}, false},
		{"inList any value", Constraint{AttributeKey: "device", Operator: OpInList, Value: "list-id", Values: []string{"IPhone"}}, true},
		{"inList ignores the list id", Constraint{AttributeKey: "device", Operator: OpInList, Value: "MacBook"}, false},
		{"every matching value", Constraint{AttributeKey: "semester", Operator: OpGte, Value: "4", Every: true}, true},
		{"every neq matches a value", Constraint{AttributeKey: "device", Operator: OpNeq, Value: "IPad", Every: true}, true},
		{"every needs a value, also for neq", Constraint{AttributeKey: "gender", Operator: OpNeq, Value: "female", Every: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Matches(Student{Attributes: attrs}, tt.c); got != tt.want {
				t.Errorf("Matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLotOrder(t *testing.T) {
	ids := make([]uuid.UUID, 50)
	for i := range ids {
		ids[i] = studentID(i)
	}
	reversed := slices.Clone(ids)
	slices.Reverse(reversed)

	order := LotOrder(42, ids)
	if !maps.Equal(order, LotOrder(42, reversed)) {
		t.Error("order depends on the input order")
	}
	if !maps.Equal(order, LotOrder(42, slices.Clone(ids))) {
		t.Error("order is not deterministic")
	}
	if maps.Equal(order, LotOrder(43, ids)) {
		t.Error("another seed gives the same order")
	}
	positions := slices.Sorted(maps.Values(order))
	for i, pos := range positions {
		if pos != i {
			t.Fatalf("positions are not 0..n-1: %v", positions)
		}
	}
	identity := 0
	for i, id := range ids {
		if order[id] == i {
			identity++
		}
	}
	if identity == len(ids) {
		t.Error("order is not shuffled")
	}

	withDuplicate := append(slices.Clone(ids), ids[3])
	if !maps.Equal(order, LotOrder(42, withDuplicate)) {
		t.Error("duplicates change the order")
	}
	if got := LotOrder(1, nil); len(got) != 0 {
		t.Errorf("empty input gives %v", got)
	}
}
