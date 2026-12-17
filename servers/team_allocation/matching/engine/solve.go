package engine

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
)

const (
	defaultTimeLimit = 20 * time.Second
	progressInterval = 250 * time.Millisecond
	// The search runs a fixed number of iterations instead of until the clock stops, so the same
	// problem and seed give the same result. The time limit only cuts runs on slow machines.
	iterationsPerStudent = 4000
	minIterations        = 300_000
	maxIterations        = 40_000_000
)

// Solve assigns students to teams: greedy construction, simulated annealing over moves and swaps,
// then cyclic exchanges. On cancellation it returns the best assignment found so far together with
// ctx.Err().
func Solve(ctx context.Context, p Problem, progress func(fraction float64)) (Result, error) {
	var lastReport time.Time
	reported := 0.0
	report := func(fraction float64) {
		now := time.Now()
		if progress == nil || (fraction > 0 && fraction < 1 && now.Sub(lastReport) < progressInterval) {
			return
		}
		lastReport, reported = now, max(reported, fraction)
		progress(reported)
	}
	report(0)
	limit := p.TimeLimit
	if limit <= 0 {
		limit = defaultTimeLimit
	}
	deadline := time.Now().Add(limit)
	md := newModel(&p)
	md.construct()
	err := md.search(ctx, deadline, report)
	md.improveByCycles(ctx, deadline, report)

	res := Result{Assignment: make(map[uuid.UUID]uuid.UUID, md.n), Waitlist: []uuid.UUID{}, Unplaced: []uuid.UUID{}}
	for s, t := range md.team {
		if t >= 0 {
			res.Assignment[p.Students[s].ID] = p.Teams[t].ID
		}
	}
	for _, s := range md.order {
		if md.team[s] >= 0 {
			continue
		}
		if p.WaitlistAllowed {
			res.Waitlist = append(res.Waitlist, p.Students[s].ID)
		} else {
			res.Unplaced = append(res.Unplaced, p.Students[s].ID)
		}
	}
	res.Violations, res.Stats = md.report()
	res.Diagnosis = md.diagnosis()
	report(1)
	return res, err
}

// construct places locked students, then fills hard minimums starting with the scarcest rule, then
// seats everyone else by priority in the team with the best marginal cost.
func (md *model) construct() {
	for s, t := range md.lockedTo {
		if t >= 0 {
			md.move(s, t)
		}
	}

	var minimums []int
	for ri, r := range md.rules {
		if r.hard && r.min > 0 {
			minimums = append(minimums, ri)
		}
	}
	slices.SortStableFunc(minimums, func(a, b int) int {
		return cmp.Compare(len(md.candidates(&md.rules[a])), len(md.candidates(&md.rules[b])))
	})
	for _, ri := range minimums {
		r := &md.rules[ri]
		for md.counts[ri] < r.min {
			best, bestCost := -1, cost{}
			for _, s := range md.candidates(r) {
				if md.lockedTo[s] >= 0 || md.team[s] == r.team || !md.isAllowed(s, r.team) {
					continue
				}
				d := md.delta(s, -1, r.team)
				if d.hard < 0 && (best < 0 || d.less(bestCost)) {
					best, bestCost = s, d
				}
			}
			if best < 0 {
				break
			}
			md.move(best, r.team)
		}
	}

	for _, s := range md.order {
		if md.team[s] >= 0 || md.lockedTo[s] >= 0 {
			continue
		}
		best, bestCost := -1, cost{}
		for t := range md.m {
			if !md.isAllowed(s, t) {
				continue
			}
			d := md.delta(s, -1, t)
			if d.hard <= 0 && (best < 0 || d.less(bestCost)) {
				best, bestCost = t, d
			}
		}
		if best >= 0 {
			md.move(s, best)
		}
	}
}

func (md *model) candidates(r *rule) []int {
	if r.constraint < 0 {
		return md.movable
	}
	return md.matching[r.constraint]
}

// search improves the assignment and leaves the best one found in the model.
func (md *model) search(ctx context.Context, deadline time.Time, report func(float64)) error {
	if len(md.movable) == 0 || md.m == 0 {
		return nil
	}
	budget := min(max(md.n*iterationsPerStudent, minIterations), maxIterations)
	r := newRNG(md.p.Seed)
	start := md.initialTemperature(&r)
	temperature := start

	best := slices.Clone(md.team)
	bestCost := md.cur
	currentIsBest := true
	var err error
	for it := 0; it < budget; it++ {
		if it&1023 == 0 {
			if err = ctx.Err(); err != nil {
				break
			}
			if time.Now().After(deadline) || md.isOptimal() {
				break
			}
			report(float64(it) / float64(budget))
			temperature = start * math.Pow(1e-4, float64(it)/float64(budget))
		}
		s1, s2, to, ok := md.propose(&r)
		if !ok {
			continue
		}
		d := md.delta(s1, s2, to)
		if !accept(d, temperature, &r) {
			continue
		}
		// Copy the best state only when leaving it, not on every improvement.
		if currentIsBest && (cost{}).less(d) {
			copy(best, md.team)
			currentIsBest = false
		}
		md.apply(s1, s2, to)
		if md.cur.less(bestCost) {
			bestCost = md.cur
			currentIsBest = true
		}
	}
	if !currentIsBest {
		md.load(best)
	}
	return err
}

func accept(d cost, temperature float64, r *rng) bool {
	if d.hard != 0 {
		return d.hard < 0
	}
	if d.seat != 0 {
		return d.seat < 0
	}
	if d.soft <= epsilon {
		return true
	}
	return temperature > 0 && r.float() < math.Exp(-d.soft/temperature)
}

// isOptimal is true when nothing is broken, everyone has a team, and everyone has their best team.
func (md *model) isOptimal() bool {
	return md.cur.hard == 0 && md.cur.seat == 0 && md.cur.soft <= md.softFloor+epsilon
}

// initialTemperature accepts an average worsening move with a probability of about 5 percent.
func (md *model) initialTemperature(r *rng) float64 {
	sum, count := 0.0, 0
	for range 2000 {
		s1, s2, to, ok := md.propose(r)
		if !ok {
			continue
		}
		if d := md.delta(s1, s2, to); d.hard == 0 && d.seat == 0 && d.soft > epsilon {
			sum += d.soft
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count) / 3
}

// propose picks a random move (s2 < 0) or swap. While hard rules are broken, 30 percent of the
// proposals target one of them; otherwise it favors teams the student ranked.
func (md *model) propose(r *rng) (s1, s2, to int, ok bool) {
	k := r.intn(100)
	if md.cur.hard > 0 && k < 30 {
		return md.proposeRepair(r)
	}
	s1 = md.movable[r.intn(len(md.movable))]
	from := md.team[s1]
	switch {
	case k < 55 && len(md.prefTeams[s1]) > 0:
		to = md.prefTeams[s1][r.intn(len(md.prefTeams[s1]))]
		if to == from || !md.isAllowed(s1, to) {
			return 0, 0, 0, false
		}
		if k%2 == 0 || len(md.members[to]) == 0 {
			return s1, -1, to, true
		}
		return md.swap(s1, md.members[to][r.intn(len(md.members[to]))])
	case k < 80:
		return md.swap(s1, md.movable[r.intn(len(md.movable))])
	}
	to = r.intn(md.m+1) - 1
	if to == from || !md.isAllowed(s1, to) {
		return 0, 0, 0, false
	}
	return s1, -1, to, true
}

// proposeRepair brings a matching student into a team below a hard minimum, or sends one out of a
// team above a hard maximum, either by a move or by a swap with a student that does not match.
func (md *model) proposeRepair(r *rng) (s1, s2, to int, ok bool) {
	ri := md.violated[r.intn(len(md.violated))]
	rl := &md.rules[ri]
	t := rl.team
	if md.counts[ri] < rl.min {
		cands := md.candidates(rl)
		if len(cands) == 0 {
			return 0, 0, 0, false
		}
		s1 = cands[r.intn(len(cands))]
		if md.lockedTo[s1] >= 0 || md.team[s1] == t || !md.isAllowed(s1, t) {
			return 0, 0, 0, false
		}
		if rl.constraint < 0 || len(md.members[t]) == 0 || r.intn(2) == 0 {
			return s1, -1, t, true
		}
		s2 = md.members[t][r.intn(len(md.members[t]))]
		if md.matchesRule(rl, s2) {
			return 0, 0, 0, false
		}
		return md.swap(s1, s2)
	}
	if len(md.members[t]) == 0 {
		return 0, 0, 0, false
	}
	s1 = md.members[t][r.intn(len(md.members[t]))]
	if md.lockedTo[s1] >= 0 || !md.matchesRule(rl, s1) {
		return 0, 0, 0, false
	}
	if rl.constraint < 0 || r.intn(2) == 0 {
		to = r.intn(md.m+1) - 1
		if to == t || !md.isAllowed(s1, to) {
			return 0, 0, 0, false
		}
		return s1, -1, to, true
	}
	s2 = md.movable[r.intn(len(md.movable))]
	if md.matchesRule(rl, s2) {
		return 0, 0, 0, false
	}
	return md.swap(s1, s2)
}

func (md *model) swap(s1, s2 int) (int, int, int, bool) {
	a, b := md.team[s1], md.team[s2]
	if md.lockedTo[s2] >= 0 || a == b || !md.isAllowed(s1, b) || !md.isAllowed(s2, a) {
		return 0, 0, 0, false
	}
	return s1, s2, b, true
}
