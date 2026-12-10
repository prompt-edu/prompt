package privacy

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

// tease_workspace is the last TEASE state, kept so migration 0012 can be rolled back. It names
// students only inside JSON: allocations_draft is [{"projectId": ..., "students": [id, ...]}] and
// locked_students is [[id, projectId], ...]. Anything that does not have this shape is left alone.

type teaseDraftEntry struct {
	CoursePhaseID         uuid.UUID `json:"coursePhaseId"`
	ProjectID             string    `json:"projectId"`
	CourseParticipationID string    `json:"courseParticipationId"`
	Locked                bool      `json:"locked"`
}

func idSet(ids []uuid.UUID) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id.String()] = true
	}
	return set
}

// jsonID reads a JSON string as a lower-case id, the way migration 0012 compares them.
func jsonID(raw json.RawMessage) (string, bool) {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return strings.ToLower(value), true
}

// lockPair reads one [studentID, projectID] lock.
func lockPair(raw json.RawMessage) (string, string, bool) {
	var pair []json.RawMessage
	if json.Unmarshal(raw, &pair) != nil || len(pair) < 2 {
		return "", "", false
	}
	student, ok := jsonID(pair[0])
	if !ok {
		return "", "", false
	}
	project, _ := jsonID(pair[1])
	return student, project, true
}

// teaseDraftEntries lists where the TEASE drafts put the given students.
func teaseDraftEntries(rows []db.GetTeaseWorkspacesRow, ids []uuid.UUID) []teaseDraftEntry {
	wanted := idSet(ids)
	entries := []teaseDraftEntry{}
	for _, row := range rows {
		locked := map[[2]string]bool{}
		var locks []json.RawMessage
		if json.Unmarshal(row.LockedStudents, &locks) == nil {
			for _, raw := range locks {
				if student, project, ok := lockPair(raw); ok {
					locked[[2]string{student, project}] = true
				}
			}
		}
		var allocations []map[string]json.RawMessage
		if json.Unmarshal(row.AllocationsDraft, &allocations) != nil {
			continue
		}
		for _, allocation := range allocations {
			project, _ := jsonID(allocation["projectId"])
			var students []json.RawMessage
			if json.Unmarshal(allocation["students"], &students) != nil {
				continue
			}
			for _, raw := range students {
				if student, ok := jsonID(raw); ok && wanted[student] {
					entries = append(entries, teaseDraftEntry{
						CoursePhaseID:         row.CoursePhaseID,
						ProjectID:             project,
						CourseParticipationID: student,
						Locked:                locked[[2]string{student, project}],
					})
				}
			}
		}
	}
	return entries
}

// withoutTeaseStudents removes the given students from a TEASE draft and its locks. It reports
// whether anything changed, so untouched rows are not written back.
func withoutTeaseStudents(row db.GetTeaseWorkspacesRow, ids []uuid.UUID) (db.UpdateTeaseWorkspaceStudentsParams, bool, error) {
	wanted := idSet(ids)
	params := db.UpdateTeaseWorkspaceStudentsParams(row)
	changed := false

	var allocations []map[string]json.RawMessage
	if json.Unmarshal(row.AllocationsDraft, &allocations) == nil {
		draftChanged := false
		for _, allocation := range allocations {
			var students []json.RawMessage
			if json.Unmarshal(allocation["students"], &students) != nil {
				continue
			}
			kept := []json.RawMessage{}
			for _, raw := range students {
				if student, ok := jsonID(raw); ok && wanted[student] {
					continue
				}
				kept = append(kept, raw)
			}
			if len(kept) != len(students) {
				encoded, err := json.Marshal(kept)
				if err != nil {
					return params, false, err
				}
				allocation["students"] = encoded
				draftChanged = true
			}
		}
		if draftChanged {
			encoded, err := json.Marshal(allocations)
			if err != nil {
				return params, false, err
			}
			params.AllocationsDraft = encoded
			changed = true
		}
	}

	var locks []json.RawMessage
	if json.Unmarshal(row.LockedStudents, &locks) == nil {
		kept := []json.RawMessage{}
		for _, raw := range locks {
			if student, _, ok := lockPair(raw); ok && wanted[student] {
				continue
			}
			kept = append(kept, raw)
		}
		if len(kept) != len(locks) {
			encoded, err := json.Marshal(kept)
			if err != nil {
				return params, false, err
			}
			params.LockedStudents = encoded
			changed = true
		}
	}
	return params, changed, nil
}
