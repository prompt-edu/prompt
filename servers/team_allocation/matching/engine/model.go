package engine

import (
	"cmp"
	"slices"

	"github.com/google/uuid"
)

const epsilon = 1e-9

// rule is one constraint (or the team size) evaluated for one team.
type rule struct {
	constraint int // index into Problem.Constraints, -1 = team size
	team       int
	min, max   int // -1 = no bound
	hard       bool
	weight     float64 // soft cost per unit of distance
	size       bool    // counts every member, so swaps and cycles never change it
}

func (r *rule) distance(count int) int {
	d := 0
	if r.min >= 0 && count < r.min {
		d += r.min - count
	}
	if r.max >= 0 && count > r.max {
		d += count - r.max
	}
	return d
}

// cost is compared tier by tier, so no weight can ever trade a hard rule or a seat for preferences.
type cost struct {
	hard int64   // summed distance of hard rules to their bounds
	seat int64   // seat cost of every student without a team
	soft float64 // soft penalty minus preference value
}

func (a cost) less(b cost) bool {
	if a.hard != b.hard {
		return a.hard < b.hard
	}
	if a.seat != b.seat {
		return a.seat < b.seat
	}
	return a.soft < b.soft-epsilon
}

// model holds the problem in index form plus the current assignment with incremental counts.
type model struct {
	p          *Problem
	n, m       int
	teamIndex  map[uuid.UUID]int
	rules      []rule
	teamRules  [][]int
	matches    [][]bool  // per constraint and student, whether the student counts toward its rules
	matching   [][]int   // students counting toward each constraint's rules
	allowed    []bool    // per student*m+team, false when excluded
	lockedTo   []int     // team a student is locked to, -1 = free
	movable    []int     // students without a lock
	pref       []float64 // preference value per student*m+team
	prefTeams  [][]int   // teams each student ranked
	seat       []int64   // cost of leaving a student without a team
	equalSeats bool      // every student has the same seat cost
	order      []int     // students by seat priority, which is also the waitlist order
	softFloor  float64   // soft cost if everyone got their best allowed team and no soft rule broke

	team       []int // current team per student, -1 = none
	members    [][]int
	slot       []int // index of a student in the members of their team
	counts     []int // matching members per rule
	violated   []int // hard rules currently broken
	violatedAt []int // index into violated, -1 = not broken
	cur        cost
}

func newModel(p *Problem) *model {
	n, m := len(p.Students), len(p.Teams)
	md := &model{p: p, n: n, m: m, teamIndex: make(map[uuid.UUID]int, m), teamRules: make([][]int, m)}
	for t, team := range p.Teams {
		md.teamIndex[team.ID] = t
	}

	addRule := func(r rule) {
		md.teamRules[r.team] = append(md.teamRules[r.team], len(md.rules))
		md.rules = append(md.rules, r)
	}
	for t, team := range p.Teams {
		if team.MinSize != nil || team.MaxSize != nil {
			addRule(rule{constraint: -1, team: t, min: bound(team.MinSize), max: bound(team.MaxSize), hard: true, size: true})
		}
	}
	md.matches = make([][]bool, len(p.Constraints))
	md.matching = make([][]int, len(p.Constraints))
	for ci, c := range p.Constraints {
		md.matches[ci] = make([]bool, n)
		for s := range p.Students {
			// An every rule counts the members that do not match and allows none of them, so a soft
			// one costs more with every member that does not match.
			if Matches(p.Students[s], c) != c.Every {
				md.matches[ci][s] = true
				md.matching[ci] = append(md.matching[ci], s)
			}
		}
		lo, hi := bound(c.Min), bound(c.Max)
		if c.Every {
			lo, hi = -1, 0
		}
		if lo < 0 && hi < 0 {
			continue
		}
		weight := float64(p.ConstraintWeight * c.Weight)
		for _, t := range appliesTo(c, md.teamIndex, m) {
			addRule(rule{constraint: ci, team: t, min: lo, max: hi, hard: c.Hard, weight: weight, size: c.AttributeKey == TeamSizeKey})
		}
	}

	md.allowed = make([]bool, n*m)
	md.pref = make([]float64, n*m)
	md.prefTeams = make([][]int, n)
	md.lockedTo = make([]int, n)
	for s := range p.Students {
		st := &p.Students[s]
		md.lockedTo[s] = -1
		if st.LockedTeam != nil {
			if t, ok := md.teamIndex[*st.LockedTeam]; ok {
				md.lockedTo[s] = t
			}
		}
		if md.lockedTo[s] < 0 {
			md.movable = append(md.movable, s)
		}
		maxRank := 0
		for _, r := range st.Preferences {
			maxRank = max(maxRank, r)
		}
		best := 0.0
		for t, team := range p.Teams {
			i := s*m + t
			md.allowed[i] = !st.Excluded[team.ID]
			if r, ok := st.Preferences[team.ID]; ok && r >= 1 {
				md.pref[i] = float64(p.PreferenceWeight) * float64(maxRank-r+1) / float64(maxRank)
				md.prefTeams[s] = append(md.prefTeams[s], t)
			}
			if md.lockedTo[s] == t || (md.lockedTo[s] < 0 && md.allowed[i]) {
				best = max(best, md.pref[i])
			}
		}
		md.softFloor -= best
	}

	md.order = make([]int, n)
	for s := range md.order {
		md.order[s] = s
	}
	byLevel := p.SeatPriority != SeatPriorityLot
	md.equalSeats = !byLevel
	slices.SortStableFunc(md.order, func(a, b int) int {
		sa, sb := &p.Students[a], &p.Students[b]
		if byLevel && sa.Level != sb.Level {
			return cmp.Compare(sb.Level, sa.Level)
		}
		return cmp.Compare(sa.LotRank, sb.LotRank)
	})
	md.seat = make([]int64, n)
	for pos, s := range md.order {
		md.seat[s] = 1
		if byLevel {
			// n*n per seat keeps the number of placed students ahead of who gets the seats.
			md.seat[s] = int64(n)*int64(n) + int64(n-1-pos)
		}
	}

	md.team = make([]int, n)
	md.slot = make([]int, n)
	md.members = make([][]int, m)
	md.counts = make([]int, len(md.rules))
	md.violatedAt = make([]int, len(md.rules))
	md.clear()
	return md
}

func bound(v *int) int {
	if v == nil {
		return -1
	}
	return max(*v, 0)
}

func intPtr(v int) *int {
	if v < 0 {
		return nil
	}
	return &v
}

// appliesTo lists the team indexes a constraint covers; unknown team ids are ignored.
func appliesTo(c Constraint, teamIndex map[uuid.UUID]int, m int) []int {
	if len(c.TeamIDs) == 0 {
		all := make([]int, m)
		for t := range all {
			all[t] = t
		}
		return all
	}
	seen := make([]bool, m)
	var teams []int
	for _, id := range c.TeamIDs {
		if t, ok := teamIndex[id]; ok && !seen[t] {
			seen[t] = true
			teams = append(teams, t)
		}
	}
	return teams
}

// clear puts every student out of the teams and recomputes the totals from scratch.
func (md *model) clear() {
	md.cur = cost{}
	for s := range md.team {
		md.team[s] = -1
		md.cur.seat += md.seat[s]
	}
	for t := range md.members {
		md.members[t] = md.members[t][:0]
	}
	md.violated = md.violated[:0]
	for ri := range md.rules {
		md.counts[ri] = 0
		md.violatedAt[ri] = -1
		r := &md.rules[ri]
		d := r.distance(0)
		if d == 0 {
			continue
		}
		if r.hard {
			md.cur.hard += int64(d)
			md.markViolated(ri, true)
		} else {
			md.cur.soft += r.weight * float64(d)
		}
	}
}

func (md *model) load(teams []int) {
	md.clear()
	for s, t := range teams {
		if t >= 0 {
			md.move(s, t)
		}
	}
}

func (md *model) matchesRule(r *rule, s int) bool {
	return r.constraint < 0 || md.matches[r.constraint][s]
}

func (md *model) prefOf(s, t int) float64 {
	if t < 0 {
		return 0
	}
	return md.pref[s*md.m+t]
}

func (md *model) isAllowed(s, t int) bool {
	return t < 0 || md.allowed[s*md.m+t]
}

// move puts student s into team to (-1 = no team) and updates every count and total.
func (md *model) move(s, to int) {
	from := md.team[s]
	if from == to {
		return
	}
	if from >= 0 {
		md.shift(from, s, -1)
		md.cur.soft += md.pref[s*md.m+from]
		list := md.members[from]
		last := list[len(list)-1]
		list[md.slot[s]] = last
		md.slot[last] = md.slot[s]
		md.members[from] = list[:len(list)-1]
	} else {
		md.cur.seat -= md.seat[s]
	}
	if to >= 0 {
		md.shift(to, s, 1)
		md.cur.soft -= md.pref[s*md.m+to]
		md.slot[s] = len(md.members[to])
		md.members[to] = append(md.members[to], s)
	} else {
		md.cur.seat += md.seat[s]
	}
	md.team[s] = to
}

func (md *model) shift(t, s, step int) {
	for _, ri := range md.teamRules[t] {
		r := &md.rules[ri]
		if !md.matchesRule(r, s) {
			continue
		}
		before := r.distance(md.counts[ri])
		md.counts[ri] += step
		after := r.distance(md.counts[ri])
		if after == before {
			continue
		}
		if r.hard {
			md.cur.hard += int64(after - before)
			md.markViolated(ri, after > 0)
		} else {
			md.cur.soft += r.weight * float64(after-before)
		}
	}
}

func (md *model) markViolated(ri int, broken bool) {
	if broken == (md.violatedAt[ri] >= 0) {
		return
	}
	if broken {
		md.violatedAt[ri] = len(md.violated)
		md.violated = append(md.violated, ri)
		return
	}
	i := md.violatedAt[ri]
	last := md.violated[len(md.violated)-1]
	md.violated[i] = last
	md.violatedAt[last] = i
	md.violated = md.violated[:len(md.violated)-1]
	md.violatedAt[ri] = -1
}

// delta is the cost change of moving s1 to team to, or of swapping s1 and s2 when s2 >= 0 (then to
// is the team of s2).
func (md *model) delta(s1, s2, to int) cost {
	from := md.team[s1]
	var d cost
	md.teamDelta(&d, from, s1, s2, false)
	md.teamDelta(&d, to, s2, s1, false)
	d.soft += md.prefOf(s1, from) - md.prefOf(s1, to)
	d.seat += md.seatDelta(s1, from, to)
	if s2 >= 0 {
		d.soft += md.prefOf(s2, to) - md.prefOf(s2, from)
		d.seat += md.seatDelta(s2, to, from)
	}
	return d
}

func (md *model) apply(s1, s2, to int) {
	from := md.team[s1]
	md.move(s1, to)
	if s2 >= 0 {
		md.move(s2, from)
	}
}

// teamDelta adds the rule changes of team t losing student out and gaining student in (-1 = none).
func (md *model) teamDelta(d *cost, t, out, in int, skipSize bool) {
	if t < 0 {
		return
	}
	for _, ri := range md.teamRules[t] {
		r := &md.rules[ri]
		if skipSize && r.size {
			continue
		}
		step := 0
		if in >= 0 && md.matchesRule(r, in) {
			step++
		}
		if out >= 0 && md.matchesRule(r, out) {
			step--
		}
		if step == 0 {
			continue
		}
		c := md.counts[ri]
		diff := r.distance(c+step) - r.distance(c)
		if diff == 0 {
			continue
		}
		if r.hard {
			d.hard += int64(diff)
		} else {
			d.soft += r.weight * float64(diff)
		}
	}
}

func (md *model) seatDelta(s, from, to int) int64 {
	switch {
	case from < 0 && to >= 0:
		return -md.seat[s]
	case from >= 0 && to < 0:
		return md.seat[s]
	}
	return 0
}

// report lists every broken rule and the statistics of the current assignment.
func (md *model) report() ([]Violation, Stats) {
	p := md.p
	violations := []Violation{}
	var st Stats
	for ri := range md.rules {
		r := &md.rules[ri]
		d := r.distance(md.counts[ri])
		if d == 0 {
			continue
		}
		v := Violation{TeamID: p.Teams[r.team].ID, Hard: r.hard, Count: md.counts[ri], Min: intPtr(r.min), Max: intPtr(r.max)}
		if r.constraint >= 0 {
			id := p.Constraints[r.constraint].ID
			v.ConstraintID = &id
		}
		if r.hard {
			st.HardViolations++
		} else {
			st.SoftPenalty += r.weight * float64(d)
		}
		violations = append(violations, v)
	}

	maxRank := 0
	for s := range p.Students {
		for _, r := range p.Students[s].Preferences {
			maxRank = max(maxRank, r)
		}
	}
	st.RankHistogram = make([]int, maxRank+1)
	prefValue := 0.0
	for s, t := range md.team {
		if t < 0 {
			continue
		}
		st.Assigned++
		prefValue += md.pref[s*md.m+t]
		if r, ok := p.Students[s].Preferences[p.Teams[t].ID]; ok && r >= 1 {
			st.RankHistogram[r-1]++
		} else {
			st.RankHistogram[maxRank]++
		}
	}
	if p.WaitlistAllowed {
		st.Waitlisted = md.n - st.Assigned
	} else {
		st.Unassigned = md.n - st.Assigned
	}
	st.Objective = prefValue - st.SoftPenalty
	return violations, st
}

// Evaluate scores a given assignment with the same rules the solver uses. Without team, a student
// counts as waitlisted when the phase allows a waitlist and as unassigned otherwise.
func Evaluate(p Problem, assignment map[uuid.UUID]uuid.UUID) ([]Violation, Stats) {
	md := newModel(&p)
	teams := make([]int, md.n)
	for s, st := range p.Students {
		teams[s] = -1
		if id, ok := assignment[st.ID]; ok {
			if t, ok := md.teamIndex[id]; ok {
				teams[s] = t
			}
		}
	}
	md.load(teams)
	return md.report()
}
