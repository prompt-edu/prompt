package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func solve(t testing.TB, p Problem) Result {
	t.Helper()
	res, err := Solve(context.Background(), p, nil)
	if err != nil {
		t.Fatalf("Solve: %v", err)
	}
	checkResult(t, p, res)
	return res
}

// checkResult asserts what must hold for every result: locks and exclusions are honored, every
// student is in exactly one place, and the waitlist exists only when allowed.
func checkResult(t testing.TB, p Problem, res Result) {
	t.Helper()
	seen := map[uuid.UUID]int{}
	for id := range res.Assignment {
		seen[id]++
	}
	for _, id := range res.Waitlist {
		seen[id]++
	}
	for _, id := range res.Unplaced {
		seen[id]++
	}
	for _, s := range p.Students {
		if seen[s.ID] != 1 {
			t.Fatalf("student %v appears %d times", s.ID, seen[s.ID])
		}
		team, placed := res.Assignment[s.ID]
		if s.LockedTeam != nil && team != *s.LockedTeam {
			t.Fatalf("student %v is locked to %v but placed in %v", s.ID, *s.LockedTeam, team)
		}
		if placed && s.Excluded[team] && s.LockedTeam == nil {
			t.Fatalf("student %v is placed in excluded team %v", s.ID, team)
		}
	}
	if !p.WaitlistAllowed && len(res.Waitlist) > 0 {
		t.Fatalf("waitlist without permission: %v", res.Waitlist)
	}
	if p.WaitlistAllowed && len(res.Unplaced) > 0 {
		t.Fatalf("unplaced despite waitlist: %v", res.Unplaced)
	}
	violations, stats := Evaluate(p, res.Assignment)
	if len(violations) != len(res.Violations) || stats.HardViolations != res.Stats.HardViolations {
		t.Fatalf("result disagrees with Evaluate: %+v vs %+v", res.Violations, violations)
	}
}

func hardViolations(res Result) []Violation {
	var hard []Violation
	for _, v := range res.Violations {
		if v.Hard {
			hard = append(hard, v)
		}
	}
	return hard
}

func TestSolveHonorsLocksAndExclusions(t *testing.T) {
	a, b, c := teamID(0), teamID(1), teamID(2)
	students := plainStudents(6)
	for i := range students {
		students[i].Preferences = map[uuid.UUID]int{a: 1, b: 2, c: 3}
	}
	students[0].LockedTeam = &c
	students[1].LockedTeam = &c
	students[2].Excluded = map[uuid.UUID]bool{a: true}
	students[3].Excluded = map[uuid.UUID]bool{a: true, b: true}
	p := Problem{
		Students:         students,
		Teams:            []Team{{ID: a, MaxSize: ptr(2)}, {ID: b, MaxSize: ptr(2)}, {ID: c, MaxSize: ptr(3)}},
		PreferenceWeight: 100,
	}
	res := solve(t, p)
	if !res.Diagnosis.Feasible || len(res.Assignment) != 6 {
		t.Fatalf("want everyone placed, got %+v", res)
	}
	// c is the only team left for student 3, so the last seat there is theirs.
	if res.Assignment[students[3].ID] != c {
		t.Errorf("student 3 sits in %v, want %v", res.Assignment[students[3].ID], c)
	}
}

func TestSolveLockConflictsAreDiagnosed(t *testing.T) {
	a := teamID(0)
	students := plainStudents(3)
	for i := range students {
		students[i].LockedTeam = &a
	}
	p := Problem{Students: students, Teams: []Team{{ID: a, MaxSize: ptr(2)}, {ID: teamID(1)}}}
	res := solve(t, p)
	if res.Diagnosis.Feasible {
		t.Fatal("want infeasible")
	}
	if !slices.ContainsFunc(res.Diagnosis.Issues, func(i DiagnosisIssue) bool { return i.Kind == IssueLock }) {
		t.Errorf("want a lock issue, got %+v", res.Diagnosis.Issues)
	}
	if len(hardViolations(res)) != 1 {
		t.Errorf("want the team size violation, got %+v", res.Violations)
	}
}

func TestSolveHonorsHardRules(t *testing.T) {
	teams := []Team{
		{ID: teamID(0), MinSize: ptr(3), MaxSize: ptr(4)},
		{ID: teamID(1), MinSize: ptr(3), MaxSize: ptr(4)},
		{ID: teamID(2), MinSize: ptr(3), MaxSize: ptr(4)},
	}
	students := plainStudents(11)
	for i := range students {
		attrs := map[string][]string{"gender": {"male"}, "semester": {strconv.Itoa(i%6 + 1)}}
		if i%4 == 0 {
			attrs["gender"] = []string{"female"}
		}
		if i < 3 {
			attrs["device"] = []string{"MacBook"}
		}
		students[i].Attributes = attrs
		// Everybody wants team 0, which would break every rule if granted.
		students[i].Preferences = map[uuid.UUID]int{teamID(0): 1}
	}
	constraints := []Constraint{
		{ID: testID(0xc, 1), AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(1), Hard: true},
		{ID: testID(0xc, 2), AttributeKey: "gender", Operator: OpEq, Value: "female", Max: ptr(1), Hard: true},
		{ID: testID(0xc, 3), TeamIDs: []uuid.UUID{teamID(1)}, AttributeKey: "semester", Operator: OpGte, Value: "4", Min: ptr(2), Max: ptr(2), Hard: true},
	}
	for _, waitlist := range []bool{false, true} {
		t.Run(fmt.Sprintf("waitlist=%v", waitlist), func(t *testing.T) {
			p := Problem{Students: students, Teams: teams, Constraints: constraints, PreferenceWeight: 100, WaitlistAllowed: waitlist}
			res := solve(t, p)
			if hard := hardViolations(res); len(hard) > 0 || !res.Diagnosis.Feasible {
				t.Fatalf("hard violations %+v, diagnosis %+v", hard, res.Diagnosis)
			}
			if len(res.Assignment) != 11 {
				t.Errorf("placed %d of 11", len(res.Assignment))
			}
		})
	}
}

func TestSolveListAndEveryRules(t *testing.T) {
	a, b := teamID(0), teamID(1)
	// Students 0-3 speak German at least at B1/B2 (4), 4 and 5 below, 6 did not answer. 1 and 4 come
	// from a listed country.
	german := []string{"6", "4", "7", "4", "2", "2", ""}
	nationality := []string{"DE", "IR", "FR", "DE", "KP", "DE", ""}
	students := plainStudents(len(german))
	for i := range students {
		students[i].Attributes = map[string][]string{"german": {}, "nationality": {}}
		if german[i] != "" {
			students[i].Attributes["german"] = []string{german[i]}
			students[i].Attributes["nationality"] = []string{nationality[i]}
		}
		// Everybody prefers team a, which breaks both rules if granted.
		students[i].Preferences = map[uuid.UUID]int{a: 1, b: 2}
	}
	everyGerman := Constraint{ID: testID(0xc, 1), TeamIDs: []uuid.UUID{a}, AttributeKey: "german", Operator: OpGte, Value: "4", Every: true, Weight: 10}
	noListed := Constraint{ID: testID(0xc, 2), TeamIDs: []uuid.UUID{a}, AttributeKey: "nationality", Operator: OpInList, Value: "list", Values: []string{"IR", "KP"}, Max: ptr(0), Weight: 10}

	for _, hard := range []bool{true, false} {
		t.Run(fmt.Sprintf("hard=%v", hard), func(t *testing.T) {
			everyGerman.Hard, noListed.Hard = hard, hard
			p := Problem{
				Students: students, Teams: []Team{{ID: a}, {ID: b}}, Constraints: []Constraint{everyGerman, noListed},
				PreferenceWeight: 10, ConstraintWeight: 100,
			}
			res := solve(t, p)
			if len(res.Violations) > 0 {
				t.Fatalf("violations %+v", res.Violations)
			}
			for i, s := range students {
				inA := res.Assignment[s.ID] == a
				if want := i == 0 || i == 2 || i == 3; inA != want {
					t.Errorf("student %d in team a = %v, want %v", i, inA, want)
				}
			}
		})
	}
}

func TestEvaluateEveryCountsTheMembersThatDoNotMatch(t *testing.T) {
	a := teamID(0)
	students := plainStudents(3)
	students[0].Attributes = map[string][]string{"german": {"6"}}
	students[1].Attributes = map[string][]string{"german": {"2"}}
	every := Constraint{ID: testID(0xc, 1), AttributeKey: "german", Operator: OpGte, Value: "4", Every: true, Weight: 3}
	assignment := map[uuid.UUID]uuid.UUID{students[0].ID: a, students[1].ID: a, students[2].ID: a}

	soft := Problem{Students: students, Teams: []Team{{ID: a}}, Constraints: []Constraint{every}, ConstraintWeight: 10}
	violations, stats := Evaluate(soft, assignment)
	if len(violations) != 1 || violations[0].Count != 2 || violations[0].Max == nil || *violations[0].Max != 0 || violations[0].Min != nil {
		t.Fatalf("violations = %+v, want 2 members that do not match with at most 0", violations)
	}
	if stats.SoftPenalty != 2*10*3 {
		t.Errorf("soft penalty = %v, want one unit per member that does not match", stats.SoftPenalty)
	}

	every.Hard = true
	hard := Problem{Students: students, Teams: []Team{{ID: a}}, Constraints: []Constraint{every}}
	if _, stats := Evaluate(hard, assignment); stats.HardViolations != 1 || stats.SoftPenalty != 0 {
		t.Errorf("hard stats = %+v", stats)
	}
}

func TestSolveNeverLeavesStudentsOutForPreferences(t *testing.T) {
	a, b := teamID(0), teamID(1)
	students := plainStudents(5)
	for i := range students {
		students[i].Preferences = map[uuid.UUID]int{a: 1}
		students[i].Attributes = map[string][]string{"gender": {"male"}}
	}
	constraints := []Constraint{
		// Placing anyone in b costs soft penalty, which must still not keep them out.
		{ID: testID(0xc, 1), TeamIDs: []uuid.UUID{b}, AttributeKey: "gender", Operator: OpEq, Value: "male", Max: ptr(0), Weight: 100},
	}
	for _, priority := range []SeatPriority{SeatPriorityLevel, SeatPriorityLot} {
		t.Run(string(priority), func(t *testing.T) {
			p := Problem{
				Students: students, Teams: []Team{{ID: a, MaxSize: ptr(2)}, {ID: b, MaxSize: ptr(3)}}, Constraints: constraints,
				WaitlistAllowed: true, SeatPriority: priority, PreferenceWeight: 100, ConstraintWeight: 100,
			}
			res := solve(t, p)
			if len(res.Assignment) != 5 || len(res.Waitlist) != 0 {
				t.Fatalf("placed %d, waitlisted %d", len(res.Assignment), len(res.Waitlist))
			}
			if res.Stats.RankHistogram[0] != 2 {
				t.Errorf("first choices = %d, want 2", res.Stats.RankHistogram[0])
			}
		})
	}
}

func TestSolveSeatPriority(t *testing.T) {
	team := teamID(0)
	type spec struct{ level, lot int }
	build := func(specs []spec, ranked []bool) []Student {
		students := make([]Student, len(specs))
		for i, s := range specs {
			students[i] = Student{ID: studentID(i), Level: s.level, LotRank: s.lot}
			if ranked == nil || ranked[i] {
				students[i].Preferences = map[uuid.UUID]int{team: 1}
			}
		}
		return students
	}
	tests := []struct {
		name         string
		priority     SeatPriority
		waitlist     bool
		specs        []spec
		ranked       []bool
		wantPlaced   []int
		wantWaitlist []int
		wantUnplaced []int
	}{
		{
			name: "level decides the seats", priority: SeatPriorityLevel, waitlist: true,
			specs:      []spec{{1, 3}, {5, 2}, {3, 1}, {5, 0}},
			wantPlaced: []int{1, 3}, wantWaitlist: []int{2, 0},
		},
		{
			name: "lot breaks level ties", priority: SeatPriorityLevel, waitlist: true,
			specs:      []spec{{5, 2}, {5, 0}, {5, 1}, {1, 3}},
			wantPlaced: []int{1, 2}, wantWaitlist: []int{0, 3},
		},
		{
			name: "level ignores preferences", priority: SeatPriorityLevel, waitlist: true,
			specs: []spec{{5, 0}, {4, 1}, {1, 2}, {1, 3}}, ranked: []bool{false, false, true, true},
			wantPlaced: []int{0, 1}, wantWaitlist: []int{2, 3},
		},
		{
			name: "lot lets preferences pick and orders the waitlist by lot", priority: SeatPriorityLot, waitlist: true,
			specs: []spec{{5, 3}, {5, 0}, {1, 1}, {1, 2}}, ranked: []bool{false, false, true, true},
			wantPlaced: []int{2, 3}, wantWaitlist: []int{1, 0},
		},
		{
			name: "lot ignores level in the waitlist", priority: SeatPriorityLot, waitlist: true,
			specs: []spec{{5, 3}, {1, 0}, {5, 1}, {1, 2}}, ranked: []bool{true, true, false, false},
			wantPlaced: []int{0, 1}, wantWaitlist: []int{2, 3},
		},
		{
			name: "no waitlist leaves the rest unplaced", priority: SeatPriorityLevel, waitlist: false,
			specs:      []spec{{1, 3}, {5, 2}, {3, 1}, {5, 0}},
			wantPlaced: []int{1, 3}, wantUnplaced: []int{2, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Problem{
				Students: build(tt.specs, tt.ranked), Teams: []Team{{ID: team, MaxSize: ptr(2)}},
				WaitlistAllowed: tt.waitlist, SeatPriority: tt.priority, PreferenceWeight: 100,
			}
			res := solve(t, p)
			ids := func(idx []int) []uuid.UUID {
				out := []uuid.UUID{}
				for _, i := range idx {
					out = append(out, studentID(i))
				}
				return out
			}
			placed := slices.SortedFunc(maps.Keys(res.Assignment), func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
			if !slices.Equal(placed, ids(tt.wantPlaced)) {
				t.Errorf("placed = %v, want %v", placed, ids(tt.wantPlaced))
			}
			if !slices.Equal(res.Waitlist, ids(tt.wantWaitlist)) {
				t.Errorf("waitlist = %v, want %v", res.Waitlist, ids(tt.wantWaitlist))
			}
			if !slices.Equal(res.Unplaced, ids(tt.wantUnplaced)) {
				t.Errorf("unplaced = %v, want %v", res.Unplaced, ids(tt.wantUnplaced))
			}
			if res.Diagnosis.Feasible == (len(tt.wantUnplaced) > 0) {
				t.Errorf("Feasible = %v", res.Diagnosis.Feasible)
			}
		})
	}
}

func TestSolveDiagnosesInfeasibleProblems(t *testing.T) {
	macBook := map[string][]string{"device": {"MacBook"}}
	female := map[string][]string{"gender": {"female"}}
	tests := []struct {
		name       string
		p          Problem
		wantKind   string
		constraint uuid.UUID
		wantHard   bool
	}{
		{
			name:     "capacity",
			p:        Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MaxSize: ptr(2)}, {ID: teamID(1), MaxSize: ptr(2)}}},
			wantKind: IssueCapacity,
		},
		{
			name:     "min sizes",
			p:        Problem{Students: plainStudents(5), Teams: []Team{{ID: teamID(0), MinSize: ptr(3)}, {ID: teamID(1), MinSize: ptr(3)}}},
			wantKind: IssueMinSizes, wantHard: true,
		},
		{
			name: "hard constraint without enough matching students",
			p: func() Problem {
				students := plainStudents(6)
				students[0].Attributes = macBook
				return Problem{Students: students, Teams: []Team{{ID: teamID(0)}, {ID: teamID(1)}},
					Constraints: []Constraint{{ID: testID(0xc, 1), AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(1), Hard: true}}}
			}(),
			wantKind: IssueConstraint, constraint: testID(0xc, 1), wantHard: true,
		},
		{
			// Each rule alone is satisfiable, so only the relaxed search finds the conflict.
			name: "hard constraints that conflict",
			p: func() Problem {
				students := plainStudents(4)
				students[0].Attributes, students[1].Attributes = macBook, macBook
				students[2].Attributes, students[3].Attributes = female, female
				return Problem{Students: students, Teams: []Team{{ID: teamID(0), MinSize: ptr(2), MaxSize: ptr(2)}, {ID: teamID(1)}},
					Constraints: []Constraint{
						{ID: testID(0xc, 1), TeamIDs: []uuid.UUID{teamID(0)}, AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(2), Hard: true},
						{ID: testID(0xc, 2), TeamIDs: []uuid.UUID{teamID(0)}, AttributeKey: "gender", Operator: OpEq, Value: "female", Min: ptr(2), Hard: true},
					}}
			}(),
			wantKind: IssueConstraint, wantHard: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := solve(t, tt.p)
			if res.Diagnosis.Feasible {
				t.Fatalf("want infeasible, got %+v", res)
			}
			found := slices.ContainsFunc(res.Diagnosis.Issues, func(i DiagnosisIssue) bool {
				return i.Kind == tt.wantKind && (tt.constraint == uuid.Nil || (i.ConstraintID != nil && *i.ConstraintID == tt.constraint))
			})
			if !found {
				t.Errorf("want a %s issue, got %+v", tt.wantKind, res.Diagnosis.Issues)
			}
			if got := len(hardViolations(res)) > 0; got != tt.wantHard {
				t.Errorf("hard violations = %+v", res.Violations)
			}
		})
	}
}

func TestSolveIsDeterministic(t *testing.T) {
	p := synthetic(200, 30, 7)
	first := solve(t, p)
	second := solve(t, p)
	if !maps.Equal(first.Assignment, second.Assignment) || !slices.Equal(first.Waitlist, second.Waitlist) {
		t.Fatal("same problem and seed gave different results")
	}
}

func TestSolveGivesEveryoneTheirFirstChoiceWhenPossible(t *testing.T) {
	const n, m = 70, 10
	teams := make([]Team, m)
	for i := range teams {
		teams[i] = Team{ID: teamID(i), MinSize: ptr(6), MaxSize: ptr(7)}
	}
	r := newRNG(3)
	students := plainStudents(n)
	for i := range students {
		first := i % m
		students[i].Preferences = map[uuid.UUID]int{teamID(first): 1}
		rank := 2
		for _, t := range shuffled(&r, m) {
			if t != first {
				students[i].Preferences[teamID(t)] = rank
				rank++
			}
		}
	}
	res := solve(t, Problem{Students: students, Teams: teams, PreferenceWeight: 100, Seed: 1})
	if res.Stats.RankHistogram[0] != n {
		t.Errorf("RankHistogram = %v, want all %d first choices", res.Stats.RankHistogram, n)
	}
}

func TestSolveSmallIsFast(t *testing.T) {
	p := synthetic(70, 10, 11)
	start := time.Now()
	res := solve(t, p)
	elapsed := time.Since(start)
	t.Logf("70 x 10: %v, ranks %v, soft penalty %.0f", elapsed, res.Stats.RankHistogram, res.Stats.SoftPenalty)
	if elapsed > time.Second {
		t.Errorf("took %v", elapsed)
	}
	if hard := hardViolations(res); len(hard) > 0 || len(res.Assignment) != 70 {
		t.Errorf("hard violations %+v, placed %d", hard, len(res.Assignment))
	}
}

func TestSolveLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("large instance")
	}
	p := synthetic(1000, 150, 5)
	p.TimeLimit = 20 * time.Second
	start := time.Now()
	res := solve(t, p)
	elapsed := time.Since(start)
	t.Logf("1000 x 150: %v, ranks %v, soft penalty %.0f", elapsed, res.Stats.RankHistogram, res.Stats.SoftPenalty)
	if elapsed >= 20*time.Second {
		t.Errorf("took %v", elapsed)
	}
	if hard := hardViolations(res); len(hard) > 0 || !res.Diagnosis.Feasible || len(res.Assignment) != 1000 {
		t.Errorf("hard violations %+v, placed %d, diagnosis %+v", hard, len(res.Assignment), res.Diagnosis)
	}
}

func TestSolveRespectsContextAndReportsProgress(t *testing.T) {
	p := synthetic(200, 30, 9)
	var fractions []float64
	res, err := Solve(context.Background(), p, func(f float64) { fractions = append(fractions, f) })
	if err != nil {
		t.Fatal(err)
	}
	if len(fractions) < 2 || fractions[0] != 0 || fractions[len(fractions)-1] != 1 || !slices.IsSorted(fractions) {
		t.Errorf("progress = %v", fractions)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled, err := Solve(ctx, p, nil)
	if err == nil {
		t.Fatal("want the context error")
	}
	checkResult(t, p, cancelled)
	if len(cancelled.Assignment) == 0 || len(res.Assignment) == 0 {
		t.Error("want the best assignment so far")
	}
}

func shuffled(r *rng, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := r.intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// synthetic builds a feasible instance shaped like a large course: popular teams, top-5 rankings,
// a few locks and exclusions, hard and soft constraints on every team.
func synthetic(n, m int, seed int64) Problem {
	r := newRNG(seed)
	avg := n / m
	teams := make([]Team, m)
	for i := range teams {
		teams[i] = Team{ID: teamID(i), MinSize: ptr(avg - 1), MaxSize: ptr(avg + 1)}
	}
	nationalities := []string{"German", "German", "Indian", "Chinese", "Turkish", "Italian"}
	students := make([]Student, n)
	for i := range students {
		level := 1 + r.intn(5)
		attrs := map[string][]string{
			"gender":      {"male"},
			"nationality": {nationalities[r.intn(len(nationalities))]},
			"level":       {strconv.Itoa(level)},
			"device":      {},
		}
		if r.intn(100) < 35 {
			attrs["gender"] = []string{"female"}
		}
		if r.intn(100) < 40 {
			attrs["device"] = append(attrs["device"], "MacBook")
		}
		if r.intn(100) < 70 {
			attrs["device"] = append(attrs["device"], "IPhone")
		}
		prefs := map[uuid.UUID]int{}
		for rank := 1; rank <= min(5, m); {
			// Squaring skews the choice toward the first teams, so some teams are popular.
			t := r.intn(m) * r.intn(m) / m
			if _, ok := prefs[teamID(t)]; !ok {
				prefs[teamID(t)] = rank
				rank++
			}
		}
		students[i] = Student{ID: studentID(i), Level: level, Attributes: attrs, Preferences: prefs}
		switch r.intn(100) {
		case 0:
			team := teamID(r.intn(m))
			students[i].LockedTeam = &team
		case 1, 2:
			students[i].Excluded = map[uuid.UUID]bool{teamID(r.intn(m)): true, teamID(r.intn(m)): true}
		}
	}
	ids := make([]uuid.UUID, n)
	for i := range students {
		ids[i] = students[i].ID
	}
	lots := LotOrder(seed, ids)
	for i := range students {
		students[i].LotRank = lots[students[i].ID]
	}
	constraints := []Constraint{
		{ID: testID(0xc, 1), AttributeKey: "device", Operator: OpEq, Value: "MacBook", Min: ptr(1), Hard: true, Weight: 1},
		{ID: testID(0xc, 2), AttributeKey: "level", Operator: OpGte, Value: "4", Min: ptr(1), Hard: true, Weight: 1},
		{ID: testID(0xc, 3), AttributeKey: "gender", Operator: OpEq, Value: "female", Max: ptr(4), Hard: true, Weight: 1},
		{ID: testID(0xc, 4), AttributeKey: "gender", Operator: OpEq, Value: "female", Min: ptr(2), Weight: 50},
		{ID: testID(0xc, 5), AttributeKey: "nationality", Operator: OpEq, Value: "German", Max: ptr(3), Weight: 20},
		{ID: testID(0xc, 6), AttributeKey: "level", Operator: OpLte, Value: "2", Max: ptr(3), Weight: 10},
	}
	return Problem{
		Students: students, Teams: teams, Constraints: constraints,
		SeatPriority: SeatPriorityLevel, PreferenceWeight: 100, ConstraintWeight: 50, Seed: seed,
	}
}

func BenchmarkSolve(b *testing.B) {
	for _, size := range []struct{ n, m int }{{70, 10}, {1000, 150}} {
		p := synthetic(size.n, size.m, 1)
		b.Run(fmt.Sprintf("%dx%d", size.n, size.m), func(b *testing.B) {
			for b.Loop() {
				if _, err := Solve(context.Background(), p, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
