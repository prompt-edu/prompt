package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestEvaluate(t *testing.T) {
	a, b := teamID(0), teamID(1)
	female := map[string][]string{"gender": {"female"}}
	male := map[string][]string{"gender": {"male"}}
	students := []Student{
		{ID: studentID(0), Attributes: female, Preferences: map[uuid.UUID]int{a: 1, b: 2}},
		{ID: studentID(1), Attributes: female, Preferences: map[uuid.UUID]int{a: 1, b: 2}},
		{ID: studentID(2), Attributes: male, Preferences: map[uuid.UUID]int{b: 1, a: 2}},
		{ID: studentID(3), Attributes: male},
		{ID: studentID(4), Attributes: male, Preferences: map[uuid.UUID]int{a: 1, b: 2}},
	}
	hardFemale := Constraint{ID: testID(0xc, 1), AttributeKey: "gender", Operator: OpEq, Value: "female", Max: ptr(1), Hard: true, Weight: 1}
	softMale := Constraint{ID: testID(0xc, 2), TeamIDs: []uuid.UUID{b}, AttributeKey: "gender", Operator: OpEq, Value: "male", Min: ptr(3), Weight: 10}
	softSize := Constraint{ID: testID(0xc, 3), AttributeKey: TeamSizeKey, Max: ptr(1), Weight: 2}
	p := Problem{
		Students:         students,
		Teams:            []Team{{ID: a, MaxSize: ptr(2)}, {ID: b, MinSize: ptr(3)}},
		Constraints:      []Constraint{hardFemale, softMale, softSize},
		PreferenceWeight: 100,
		ConstraintWeight: 50,
	}
	// a: students 0, 1, 4 (female 2 > 1, size 3 > 2); b: student 2 (size 1 < 3, male 1 < 3); 3 has no team
	assignment := map[uuid.UUID]uuid.UUID{studentID(0): a, studentID(1): a, studentID(4): a, studentID(2): b, studentID(9): a}

	tests := []struct {
		name         string
		waitlist     bool
		wantWaitlist int
		wantUnassign int
	}{
		{"without waitlist", false, 0, 1},
		{"with waitlist", true, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p.WaitlistAllowed = tt.waitlist
			violations, stats := Evaluate(p, assignment)

			type key struct {
				constraint uuid.UUID
				team       uuid.UUID
			}
			got := map[key]Violation{}
			for _, v := range violations {
				k := key{team: v.TeamID}
				if v.ConstraintID != nil {
					k.constraint = *v.ConstraintID
				}
				got[k] = v
			}
			want := map[key]struct {
				hard  bool
				count int
			}{
				{uuid.Nil, a}:      {true, 3},
				{uuid.Nil, b}:      {true, 1},
				{hardFemale.ID, a}: {true, 2},
				{softMale.ID, b}:   {false, 1},
				{softSize.ID, a}:   {false, 3},
			}
			if len(got) != len(want) {
				t.Fatalf("got %d violations, want %d: %+v", len(got), len(want), violations)
			}
			for k, w := range want {
				v, ok := got[k]
				if !ok || v.Hard != w.hard || v.Count != w.count {
					t.Errorf("violation %v = %+v, want hard=%v count=%d", k, v, w.hard, w.count)
				}
			}
			if v := got[key{uuid.Nil, a}]; v.Min != nil || v.Max == nil || *v.Max != 2 {
				t.Errorf("team size bounds = %v, %v", v.Min, v.Max)
			}

			if stats.Assigned != 4 || stats.Waitlisted != tt.wantWaitlist || stats.Unassigned != tt.wantUnassign {
				t.Errorf("counts = %d/%d/%d", stats.Assigned, stats.Waitlisted, stats.Unassigned)
			}
			if stats.HardViolations != 3 {
				t.Errorf("HardViolations = %d, want 3", stats.HardViolations)
			}
			// softMale: 50*10*2 in b, softSize: 50*2*2 in a
			if wantPenalty := 1000.0 + 200.0; stats.SoftPenalty != wantPenalty {
				t.Errorf("SoftPenalty = %v, want %v", stats.SoftPenalty, wantPenalty)
			}
			// 0, 1, 4 got their first choice (100 each), 2 got the first choice too
			if want := 400.0 - stats.SoftPenalty; math.Abs(stats.Objective-want) > 1e-9 {
				t.Errorf("Objective = %v, want %v", stats.Objective, want)
			}
			if !slices.Equal(stats.RankHistogram, []int{4, 0, 0}) {
				t.Errorf("RankHistogram = %v", stats.RankHistogram)
			}
		})
	}
}

func TestEvaluatePreferenceValueAndHistogram(t *testing.T) {
	teams := []Team{{ID: teamID(0)}, {ID: teamID(1)}, {ID: teamID(2)}, {ID: teamID(3)}}
	prefs := map[uuid.UUID]int{teamID(0): 1, teamID(1): 2, teamID(2): 4}
	p := Problem{
		Students: []Student{
			{ID: studentID(0), Preferences: prefs},
			{ID: studentID(1), Preferences: prefs},
			{ID: studentID(2), Preferences: prefs},
		},
		Teams:            teams,
		PreferenceWeight: 80,
	}
	_, stats := Evaluate(p, map[uuid.UUID]uuid.UUID{studentID(0): teamID(1), studentID(1): teamID(2), studentID(2): teamID(3)})
	// K = 4: rank 2 -> 80*3/4, rank 4 -> 80*1/4, unranked -> 0
	if want := 60.0 + 20.0; math.Abs(stats.Objective-want) > 1e-9 {
		t.Errorf("Objective = %v, want %v", stats.Objective, want)
	}
	if !slices.Equal(stats.RankHistogram, []int{0, 1, 0, 1, 1}) {
		t.Errorf("RankHistogram = %v", stats.RankHistogram)
	}
}
