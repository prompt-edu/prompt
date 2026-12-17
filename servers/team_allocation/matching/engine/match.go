package engine

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Matches reports whether a student counts toward a constraint. The client mirrors these rules.
func Matches(s Student, c Constraint) bool {
	if c.AttributeKey == TeamSizeKey {
		return true
	}
	values := s.Attributes[c.AttributeKey]
	if c.Every && len(values) == 0 {
		return false
	}
	switch c.Operator {
	case OpEq:
		return slices.Contains(values, c.Value)
	case OpNeq:
		return !slices.Contains(values, c.Value)
	case OpIn, OpInList:
		return slices.ContainsFunc(values, func(v string) bool { return slices.Contains(c.Values, v) })
	case OpGte, OpLte:
		if len(values) == 0 {
			return false
		}
		got, ok := parseNumber(values[0])
		want, wantOK := parseNumber(c.Value)
		if !ok || !wantOK {
			return false
		}
		if c.Operator == OpGte {
			return got >= want
		}
		return got <= want
	}
	return false
}

func parseNumber(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f, err == nil && !math.IsNaN(f)
}

// LotOrder draws the lot: position per id, 0 = first. Sorting first makes the draw independent of
// the input order, so a phase keeps its order as long as its seed stays the same.
func LotOrder(seed int64, ids []uuid.UUID) map[uuid.UUID]int {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	sorted = slices.Compact(sorted)
	r := newRNG(seed)
	for i := len(sorted) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		sorted[i], sorted[j] = sorted[j], sorted[i]
	}
	order := make(map[uuid.UUID]int, len(sorted))
	for i, id := range sorted {
		order[id] = i
	}
	return order
}

// rng is splitmix64. It is spelled out here instead of using math/rand so that lot orders and runs
// stay the same across Go releases.
type rng struct{ state uint64 }

func newRNG(seed int64) rng { return rng{state: uint64(seed)} }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) intn(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }
