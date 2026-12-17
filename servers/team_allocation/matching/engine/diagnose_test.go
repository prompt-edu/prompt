package engine

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func plainStudents(n int) []Student {
	students := make([]Student, n)
	for i := range students {
		students[i] = Student{ID: studentID(i), LotRank: i}
	}
	return students
}

func TestDiagnose(t *testing.T) {
	macBook := Constraint{ID: testID(0xc, 1), AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(1), Hard: true, Weight: 1}
	withMacBooks := func(n, macBooks int) []Student {
		students := plainStudents(n)
		for i := range macBooks {
			students[i].Attributes = map[string][]string{"device": {"MacBook"}}
		}
		return students
	}
	lockedTo := func(students []Student, team uuid.UUID, idx ...int) []Student {
		for _, i := range idx {
			students[i].LockedTeam = &team
		}
		return students
	}

	tests := []struct {
		name       string
		p          Problem
		wantKind   string // "" = feasible
		constraint bool
		team       bool
	}{
		{
			name: "feasible",
			p:    Problem{Students: withMacBooks(4, 2), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}, {ID: teamID(1), MaxSize: ptr(2)}}, Constraints: []Constraint{macBook}},
		},
		{
			name:     "capacity without waitlist",
			p:        Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}, {ID: teamID(1), MaxSize: ptr(2)}}},
			wantKind: IssueCapacity,
		},
		{
			name: "capacity is fine with a waitlist",
			p:    Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}}, WaitlistAllowed: true},
		},
		{
			name: "a team without size rule is unbounded",
			p:    Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}, {ID: teamID(1)}}},
		},
		{
			name: "hard teamSize constraint limits capacity",
			p: Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0)}, {ID: teamID(1)}},
				Constraints: []Constraint{{ID: testID(0xc, 2), AttributeKey: TeamSizeKey, Max: ptr(2), Hard: true}}},
			wantKind: IssueCapacity,
		},
		{
			name:     "no teams",
			p:        Problem{Students: plainStudents(1)},
			wantKind: IssueCapacity,
		},
		{
			name:     "min sizes",
			p:        Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MinSize: ptr(3)}, {ID: teamID(1), MinSize: ptr(3)}}},
			wantKind: IssueMinSizes,
		},
		{
			name:       "hard constraint lacks matching students",
			p:          Problem{Students: withMacBooks(6, 2), Teams: []Team{{ID: teamID(0)}, {ID: teamID(1)}, {ID: teamID(2)}}, Constraints: []Constraint{macBook}},
			wantKind:   IssueConstraint,
			constraint: true,
		},
		{
			name: "soft constraint never blocks",
			p: Problem{Students: withMacBooks(6, 0), Teams: []Team{{ID: teamID(0)}},
				Constraints: []Constraint{{ID: macBook.ID, AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(1), Weight: 1}}},
		},
		{
			name: "lock to an excluded team",
			p: func() Problem {
				students := lockedTo(plainStudents(2), teamID(0), 0)
				students[0].Excluded = map[uuid.UUID]bool{teamID(0): true}
				return Problem{Students: students, Teams: []Team{{ID: teamID(0)}}}
			}(),
			wantKind: IssueLock,
			team:     true,
		},
		{
			name:     "lock to a missing team",
			p:        Problem{Students: lockedTo(plainStudents(2), teamID(7), 0), Teams: []Team{{ID: teamID(0)}}},
			wantKind: IssueLock,
			team:     true,
		},
		{
			name:     "more locks than seats",
			p:        Problem{Students: lockedTo(plainStudents(3), teamID(0), 0, 1, 2), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}, {ID: teamID(1)}}},
			wantKind: IssueLock,
			team:     true,
		},
		{
			name: "excluded from every team",
			p: func() Problem {
				students := plainStudents(2)
				students[1].Excluded = map[uuid.UUID]bool{teamID(0): true, teamID(1): true}
				return Problem{Students: students, Teams: []Team{{ID: teamID(0)}, {ID: teamID(1)}}}
			}(),
			wantKind: IssueExclusion,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Diagnose(tt.p)
			if tt.wantKind == "" {
				if !d.Feasible || len(d.Issues) != 0 {
					t.Fatalf("want feasible, got %+v", d)
				}
				return
			}
			if d.Feasible || len(d.Issues) != 1 {
				t.Fatalf("want one %s issue, got %+v", tt.wantKind, d)
			}
			issue := d.Issues[0]
			if issue.Kind != tt.wantKind || issue.Message == "" {
				t.Errorf("issue = %+v, want kind %s", issue, tt.wantKind)
			}
			if (issue.ConstraintID != nil) != tt.constraint || (issue.TeamID != nil) != tt.team {
				t.Errorf("issue ids = %v, %v", issue.ConstraintID, issue.TeamID)
			}
		})
	}
}

func TestDiagnoseEveryRules(t *testing.T) {
	students := plainStudents(4)
	students[0].Attributes = map[string][]string{"german": {"6"}}
	students[1].Attributes = map[string][]string{"german": {"4"}}
	students[2].Attributes = map[string][]string{"german": {"2"}}
	every := Constraint{ID: testID(0xc, 1), TeamIDs: []uuid.UUID{teamID(0)}, AttributeKey: "german", Operator: OpGte, Value: "4", Every: true, Hard: true, Weight: 1, Label: "German at least B1/B2"}

	teams := []Team{{ID: teamID(0), MinSize: ptr(2)}, {ID: teamID(1)}}
	if d := Diagnose(Problem{Students: students, Teams: teams, Constraints: []Constraint{every}}); !d.Feasible {
		t.Fatalf("two students match the two seats, got %+v", d)
	}

	teams[0].MinSize = ptr(3)
	d := Diagnose(Problem{Students: students, Teams: teams, Constraints: []Constraint{every}})
	want := `The hard constraint "German at least B1/B2" needs every member to match, so the minimum team sizes need 3 matching students, but only 2 match.`
	if d.Feasible || len(d.Issues) != 1 || d.Issues[0].Message != want {
		t.Fatalf("issues = %+v, want %q", d.Issues, want)
	}

	// Two students without a match are locked into the team, so the rule breaks and the result says how.
	locked := teamID(0)
	students[2].LockedTeam, students[3].LockedTeam = &locked, &locked
	res, err := Solve(context.Background(), Problem{Students: students, Teams: []Team{{ID: teamID(0)}}, Constraints: []Constraint{every}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, issue := range res.Diagnosis.Issues {
		found = found || issue.Message == `The hard constraint "German at least B1/B2" needs every member to match, but 2 members of this team do not.`
	}
	if !found {
		t.Errorf("issues = %+v", res.Diagnosis.Issues)
	}
}

func TestDiagnosisLabelsWithoutLabel(t *testing.T) {
	in := Constraint{AttributeKey: "studyProgram", Operator: OpIn, Values: []string{"CS", "IS"}}
	if got := constraintLabel(in); got != "studyProgram one of CS, IS" {
		t.Errorf("label = %q", got)
	}
}

func TestDiagnosisNamesTheRuleByItsLabel(t *testing.T) {
	rule := Constraint{ID: testID(0xc, 3), AttributeKey: "skill:x", Operator: OpGte, Value: "4", Min: ptr(1), Hard: true, Weight: 1, Label: "Swift at least Good"}
	d := Diagnose(Problem{Students: plainStudents(2), Teams: []Team{{ID: teamID(0)}}, Constraints: []Constraint{rule}})
	if len(d.Issues) != 1 {
		t.Fatalf("want one issue, got %+v", d)
	}
	want := `The hard constraint "Swift at least Good" needs 1 matching student across 1 team, but only 0 match.`
	if d.Issues[0].Message != want {
		t.Errorf("message = %q, want %q", d.Issues[0].Message, want)
	}
}
