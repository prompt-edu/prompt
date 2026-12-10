package matching

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

const (
	changeSourceManual = "manual"
	changeSourceRun    = "run"
)

// draftEntry is a student's draft row while a request changes it. The waitlist position is not
// stored here: it follows from the order in draftState.waitlist, which keeps it contiguous.
type draftEntry struct {
	team           uuid.UUID
	waitlistManual bool
	locked         bool
	changedVersion int64
	changeSource   pgtype.Text
	changedBy      pgtype.Text
}

type draftState struct {
	coursePhaseID uuid.UUID
	entries       map[uuid.UUID]*draftEntry
	waitlist      []uuid.UUID
	original      map[uuid.UUID]db.MatchingDraft
}

func newDraftState(coursePhaseID uuid.UUID, rows []db.MatchingDraft) *draftState {
	state := &draftState{
		coursePhaseID: coursePhaseID,
		entries:       make(map[uuid.UUID]*draftEntry, len(rows)),
		original:      make(map[uuid.UUID]db.MatchingDraft, len(rows)),
	}
	waitlisted := make([]db.MatchingDraft, 0)
	for _, row := range rows {
		state.original[row.CourseParticipationID] = row
		state.entries[row.CourseParticipationID] = &draftEntry{
			team:           uuid.UUID(row.TeamID.Bytes),
			waitlistManual: row.WaitlistManual,
			locked:         row.Locked,
			changedVersion: row.ChangedVersion,
			changeSource:   row.ChangeSource,
			changedBy:      row.ChangedBy,
		}
		if row.WaitlistPosition.Valid {
			waitlisted = append(waitlisted, row)
		}
	}
	sort.SliceStable(waitlisted, func(i, j int) bool {
		return waitlisted[i].WaitlistPosition.Int32 < waitlisted[j].WaitlistPosition.Int32
	})
	for _, row := range waitlisted {
		state.waitlist = append(state.waitlist, row.CourseParticipationID)
	}
	return state
}

func (d *draftState) entry(id uuid.UUID) *draftEntry {
	if d.entries[id] == nil {
		d.entries[id] = &draftEntry{}
	}
	return d.entries[id]
}

func (d *draftState) waitlisted(id uuid.UUID) bool {
	return slices.Contains(d.waitlist, id)
}

func (d *draftState) removeFromWaitlist(ids ...uuid.UUID) {
	d.waitlist = slices.DeleteFunc(d.waitlist, func(id uuid.UUID) bool { return slices.Contains(ids, id) })
}

// insertWaitlist puts ids at a 0-based index of the waitlist, keeping their order.
func (d *draftState) insertWaitlist(index int, ids ...uuid.UUID) {
	d.removeFromWaitlist(ids...)
	index = max(0, min(index, len(d.waitlist)))
	d.waitlist = slices.Insert(d.waitlist, index, ids...)
}

func (d *draftState) toPool(id uuid.UUID) {
	entry := d.entry(id)
	entry.team = uuid.Nil
	entry.locked = false
	entry.waitlistManual = false
	d.removeFromWaitlist(id)
}

func (d *draftState) row(id uuid.UUID) db.MatchingDraft {
	entry := d.entry(id)
	row := db.MatchingDraft{
		CoursePhaseID:         d.coursePhaseID,
		CourseParticipationID: id,
		WaitlistManual:        entry.waitlistManual,
		Locked:                entry.locked,
		ChangedVersion:        entry.changedVersion,
		ChangeSource:          entry.changeSource,
		ChangedBy:             entry.changedBy,
	}
	if entry.team != uuid.Nil {
		row.TeamID = pgtype.UUID{Bytes: entry.team, Valid: true}
	}
	if position := slices.Index(d.waitlist, id); position >= 0 {
		row.WaitlistPosition = pgtype.Int4{Int32: int32(position + 1), Valid: true}
	} else {
		row.WaitlistManual = false
	}
	return row
}

func sameDraftRow(a, b db.MatchingDraft) bool {
	return a.TeamID == b.TeamID && a.WaitlistPosition == b.WaitlistPosition &&
		a.WaitlistManual == b.WaitlistManual && a.Locked == b.Locked
}

// persist writes the rows of the students in manual, which get the new version as their change
// version and the actor as their author, and every other row that changed. Those moved up the
// waitlist because someone above them left, or took a run proposal, so they keep their change
// version: nobody decided anything about them by hand. It returns the written rows.
func (d *draftState) persist(ctx context.Context, qtx *db.Queries, version int64, manual map[uuid.UUID]bool, actorName string) ([]db.MatchingDraft, error) {
	ids := make([]uuid.UUID, 0, len(d.entries))
	for id := range d.entries {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })

	written := make([]db.MatchingDraft, 0)
	for _, id := range ids {
		row := d.row(id)
		switch {
		case manual[id]:
			row.ChangedVersion = version
			row.ChangeSource = pgtype.Text{String: changeSourceManual, Valid: true}
			row.ChangedBy = pgtype.Text{String: actorName, Valid: true}
		case !sameDraftRow(row, d.original[id]):
		default:
			continue
		}
		stored, err := qtx.UpsertMatchingDraft(ctx, db.UpsertMatchingDraftParams{
			CoursePhaseID:         row.CoursePhaseID,
			CourseParticipationID: row.CourseParticipationID,
			TeamID:                row.TeamID,
			WaitlistPosition:      row.WaitlistPosition,
			WaitlistManual:        row.WaitlistManual,
			Locked:                row.Locked,
			ChangedVersion:        row.ChangedVersion,
			ChangeSource:          row.ChangeSource,
			ChangedBy:             row.ChangedBy,
		})
		if err != nil {
			return nil, fmt.Errorf("could not write the draft of %s: %w", id, err)
		}
		written = append(written, stored)
	}
	return written, nil
}
