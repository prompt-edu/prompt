package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

var operatorSymbols = map[Operator]string{OpEq: "=", OpNeq: "!=", OpGte: ">=", OpLte: "<=", OpIn: "one of", OpInList: "in list"}

// Diagnose finds rules that cannot all hold before any solving. Every issue it reports is a proof
// of infeasibility, never a guess.
func Diagnose(p Problem) Diagnosis {
	n, m := len(p.Students), len(p.Teams)
	teamIndex := make(map[uuid.UUID]int, m)
	minSize, maxSize := make([]int, m), make([]int, m)
	for t, team := range p.Teams {
		teamIndex[team.ID] = t
		minSize[t], maxSize[t] = bound(team.MinSize), bound(team.MaxSize)
	}
	for _, c := range p.Constraints {
		if !c.Hard || c.AttributeKey != TeamSizeKey {
			continue
		}
		for _, t := range appliesTo(c, teamIndex, m) {
			if v := bound(c.Min); v > minSize[t] {
				minSize[t] = v
			}
			if v := bound(c.Max); v >= 0 && (maxSize[t] < 0 || v < maxSize[t]) {
				maxSize[t] = v
			}
		}
	}

	var issues []DiagnosisIssue
	if !p.WaitlistAllowed {
		seats, bounded := 0, true
		for t := range m {
			if maxSize[t] < 0 {
				bounded = false
				break
			}
			seats += maxSize[t]
		}
		if bounded && seats < n {
			issues = append(issues, DiagnosisIssue{Kind: IssueCapacity, Message: fmt.Sprintf(
				"The teams have %s for %s. Allow a waitlist or raise the team sizes.", plural(seats, "seat"), plural(n, "student"))})
		}
	}

	needed := 0
	for t := range m {
		needed += max(minSize[t], 0)
	}
	if needed > n {
		issues = append(issues, DiagnosisIssue{Kind: IssueMinSizes, Message: fmt.Sprintf(
			"The minimum team sizes need %s, but the phase has only %d.", plural(needed, "student"), n)})
	}

	for _, c := range p.Constraints {
		if !c.Hard || c.AttributeKey == TeamSizeKey || (!c.Every && bound(c.Min) <= 0) {
			continue
		}
		teams := appliesTo(c, teamIndex, m)
		have := 0
		for _, s := range p.Students {
			if Matches(s, c) {
				have++
			}
		}
		if c.Every {
			// Every member of these teams must match, so their minimum sizes need that many matching students.
			need := 0
			for _, t := range teams {
				need += max(minSize[t], 0)
			}
			if need > have {
				id := c.ID
				issues = append(issues, DiagnosisIssue{Kind: IssueConstraint, ConstraintID: &id, Message: fmt.Sprintf(
					"The hard constraint %q needs every member to match, so the minimum team sizes need %s, but only %d match.",
					constraintLabel(c), plural(need, "matching student"), have)})
			}
			continue
		}
		if need := *c.Min * len(teams); need > have {
			id := c.ID
			issues = append(issues, DiagnosisIssue{Kind: IssueConstraint, ConstraintID: &id, Message: fmt.Sprintf(
				"The hard constraint %q needs %s across %s, but only %d match.",
				constraintLabel(c), plural(need, "matching student"), plural(len(teams), "team"), have)})
		}
	}

	locked := make([]int, m)
	excludedEverywhere := 0
	for _, s := range p.Students {
		if s.LockedTeam == nil {
			if !p.WaitlistAllowed && m > 0 && excludedFromAll(s, p.Teams) {
				excludedEverywhere++
			}
			continue
		}
		teamID := *s.LockedTeam
		t, ok := teamIndex[teamID]
		switch {
		case !ok:
			issues = append(issues, DiagnosisIssue{Kind: IssueLock, TeamID: &teamID,
				Message: "A student is locked to a team that does not exist."})
		case s.Excluded[teamID]:
			issues = append(issues, DiagnosisIssue{Kind: IssueLock, TeamID: &teamID,
				Message: "A student is locked to a team they are excluded from."})
		default:
			locked[t]++
		}
	}
	for t := range m {
		if maxSize[t] >= 0 && locked[t] > maxSize[t] {
			id := p.Teams[t].ID
			issues = append(issues, DiagnosisIssue{Kind: IssueLock, TeamID: &id, Message: fmt.Sprintf(
				"%s locked to this team, but it allows at most %d.", studentsAre(locked[t]), maxSize[t])})
		}
	}
	if excludedEverywhere > 0 {
		issues = append(issues, DiagnosisIssue{Kind: IssueExclusion, Message: fmt.Sprintf(
			"%s excluded from every team.", studentsAre(excludedEverywhere))})
	}
	return Diagnosis{Feasible: len(issues) == 0, Issues: issues}
}

func excludedFromAll(s Student, teams []Team) bool {
	for _, team := range teams {
		if !s.Excluded[team.ID] {
			return false
		}
	}
	return true
}

func constraintLabel(c Constraint) string {
	switch {
	case c.AttributeKey == TeamSizeKey:
		return "team size"
	case c.Label != "":
		return c.Label
	case c.Operator == OpIn:
		return fmt.Sprintf("%s %s %s", c.AttributeKey, operatorSymbols[c.Operator], strings.Join(c.Values, ", "))
	}
	return fmt.Sprintf("%s %s %s", c.AttributeKey, operatorSymbols[c.Operator], c.Value)
}

// plural returns "1 student" or "2 students".
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func studentsAre(n int) string {
	if n == 1 {
		return "1 student is"
	}
	return fmt.Sprintf("%d students are", n)
}

func membersDoNotMatch(n int) string {
	if n == 1 {
		return "1 member of this team does not"
	}
	return fmt.Sprintf("%d members of this team do not", n)
}

func boundsLabel(lo, hi int) string {
	switch {
	case lo >= 0 && hi >= 0 && lo == hi:
		return fmt.Sprintf("exactly %d", lo)
	case lo >= 0 && hi >= 0:
		return fmt.Sprintf("between %d and %d", lo, hi)
	case lo >= 0:
		return fmt.Sprintf("at least %d", lo)
	}
	return fmt.Sprintf("at most %d", hi)
}

// diagnosis combines the pre-check with what the solved assignment still breaks. The search treats
// hard rules as the top cost tier, which is the same as relaxing them to soft with a dominant
// weight, so the rules broken here are the ones that cannot hold together.
func (md *model) diagnosis() Diagnosis {
	d := Diagnose(*md.p)
	add := func(issue DiagnosisIssue) {
		for _, known := range d.Issues {
			if known.Kind == issue.Kind && samePtr(known.ConstraintID, issue.ConstraintID) && samePtr(known.TeamID, issue.TeamID) {
				return
			}
		}
		d.Issues = append(d.Issues, issue)
	}

	if !md.p.WaitlistAllowed {
		unplaced := 0
		for _, t := range md.team {
			if t < 0 {
				unplaced++
			}
		}
		if unplaced > 0 {
			add(DiagnosisIssue{Kind: IssueCapacity, Message: fmt.Sprintf(
				"%d students could not be placed without breaking a hard rule.", unplaced)})
		}
	}

	for _, ri := range slices.Sorted(slices.Values(md.violated)) {
		r := &md.rules[ri]
		teamID := md.p.Teams[r.team].ID
		count := md.counts[ri]
		if r.constraint < 0 {
			kind := IssueCapacity
			if r.min >= 0 && count < r.min {
				kind = IssueMinSizes
			}
			add(DiagnosisIssue{Kind: kind, TeamID: &teamID, Message: fmt.Sprintf(
				"The team has %s, but needs %s.", plural(count, "member"), boundsLabel(r.min, r.max))})
			continue
		}
		c := md.p.Constraints[r.constraint]
		id := c.ID
		if c.Every {
			add(DiagnosisIssue{Kind: IssueConstraint, ConstraintID: &id, TeamID: &teamID, Message: fmt.Sprintf(
				"The hard constraint %q needs every member to match, but %s.", constraintLabel(c), membersDoNotMatch(count))})
			continue
		}
		add(DiagnosisIssue{Kind: IssueConstraint, ConstraintID: &id, TeamID: &teamID, Message: fmt.Sprintf(
			"The hard constraint %q has %s in this team, but needs %s.",
			constraintLabel(c), plural(count, "matching member"), boundsLabel(r.min, r.max))})
	}
	d.Feasible = len(d.Issues) == 0
	return d
}

func samePtr(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
