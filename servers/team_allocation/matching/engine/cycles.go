package engine

import (
	"context"
	"math"
	"slices"
	"time"
)

// improveByCycles applies cyclic exchanges while they pay off: every team on a cycle hands one
// student to the next team, so team sizes stay the same. This finds improvements that need several
// students to move at once (A wants B, B wants C, C wants A), which moves and swaps cannot see.
// Edge weights add up single moves, which is exact for preferences and an estimate for constraints,
// so every cycle is checked against the real cost before it is kept.
func (md *model) improveByCycles(ctx context.Context, deadline time.Time, report func(float64)) {
	nodes := md.m
	if md.equalSeats {
		nodes++ // the last node is "no team", which lets waitlisted students trade places
	}
	weight := make([]float64, nodes*nodes)
	via := make([]int, nodes*nodes)
	teamOf := func(node int) int {
		if node == md.m {
			return -1
		}
		return node
	}
	for ctx.Err() == nil && time.Now().Before(deadline) {
		report(0.99)
		for i := range weight {
			weight[i] = math.Inf(1)
		}
		for _, s := range md.movable {
			from := md.team[s]
			fromNode := from
			if from < 0 {
				if !md.equalSeats {
					continue
				}
				fromNode = md.m
			}
			for to := range nodes {
				toTeam := teamOf(to)
				if to == fromNode || !md.isAllowed(s, toTeam) {
					continue
				}
				var d cost
				md.teamDelta(&d, from, s, -1, true)
				md.teamDelta(&d, toTeam, -1, s, true)
				w := d.soft + md.prefOf(s, from) - md.prefOf(s, toTeam)
				if d.hard <= 0 && w < weight[fromNode*nodes+to] {
					weight[fromNode*nodes+to] = w
					via[fromNode*nodes+to] = s
				}
			}
		}
		cycle := negativeCycle(weight, nodes)
		if cycle == nil {
			return
		}
		before := md.cur
		moved := make([][2]int, len(cycle)) // student, original team
		for i, u := range cycle {
			v := cycle[(i+1)%len(cycle)]
			s := via[u*nodes+v]
			moved[i] = [2]int{s, md.team[s]}
			md.move(s, teamOf(v))
		}
		if !md.cur.less(before) {
			for _, mv := range slices.Backward(moved) {
				md.move(mv[0], mv[1])
			}
			return
		}
	}
}

// negativeCycle runs Bellman-Ford from a virtual source and returns the nodes of a negative cycle
// in edge order, or nil. A cycle in the predecessor graph always has negative weight, so checking
// it after every pass stops early.
func negativeCycle(weight []float64, nodes int) []int {
	dist := make([]float64, nodes)
	pred := make([]int, nodes)
	for i := range pred {
		pred[i] = -1
	}
	for range nodes {
		changed := false
		for u := range nodes {
			for v := range nodes {
				w := weight[u*nodes+v]
				if !math.IsInf(w, 1) && dist[u]+w < dist[v]-epsilon {
					dist[v] = dist[u] + w
					pred[v] = u
					changed = true
				}
			}
		}
		if !changed {
			return nil
		}
		if cycle := predecessorCycle(pred); cycle != nil {
			return cycle
		}
	}
	return nil
}

func predecessorCycle(pred []int) []int {
	walk := make([]int, len(pred)) // 0 = not visited, else start node + 1
	for start := range pred {
		if walk[start] != 0 {
			continue
		}
		v := start
		for v >= 0 && walk[v] == 0 {
			walk[v] = start + 1
			v = pred[v]
		}
		if v < 0 || walk[v] != start+1 {
			continue
		}
		cycle := []int{v}
		for u := pred[v]; u != v; u = pred[u] {
			cycle = append(cycle, u)
		}
		slices.Reverse(cycle)
		return cycle
	}
	return nil
}
