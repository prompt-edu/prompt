package matchingDTO

import (
	"time"

	"github.com/google/uuid"
)

const (
	RunRunning   = "running"
	RunDone      = "done"
	RunFailed    = "failed"
	RunCancelled = "cancelled"
	RunApplied   = "applied"
	RunDiscarded = "discarded"
)

type DiagnosisIssue struct {
	Kind         string     `json:"kind"`
	Message      string     `json:"message"`
	ConstraintID *uuid.UUID `json:"constraintId"`
	TeamID       *uuid.UUID `json:"teamId"`
}

type Diagnosis struct {
	Feasible bool             `json:"feasible"`
	Issues   []DiagnosisIssue `json:"issues"`
}

type RunStats struct {
	Assigned       int     `json:"assigned"`
	Unassigned     int     `json:"unassigned"`
	Waitlisted     int     `json:"waitlisted"`
	RankHistogram  []int   `json:"rankHistogram"`
	HardViolations int     `json:"hardViolations"`
	SoftPenalty    float64 `json:"softPenalty"`
}

type Violation struct {
	ConstraintID *uuid.UUID `json:"constraintId"`
	TeamID       uuid.UUID  `json:"teamId"`
	Hard         bool       `json:"hard"`
	Count        int        `json:"count"`
	Min          *int       `json:"min"`
	Max          *int       `json:"max"`
}

type RunStatus struct {
	ID           uuid.UUID   `json:"id"`
	State        string      `json:"state" enums:"running,done,failed,cancelled,applied,discarded"`
	StartedBy    Actor       `json:"startedBy"`
	StartedAt    time.Time   `json:"startedAt"`
	FinishedAt   *time.Time  `json:"finishedAt"`
	Progress     float64     `json:"progress"`
	StartVersion int64       `json:"startVersion"`
	Stale        bool        `json:"stale"`
	Diagnosis    Diagnosis   `json:"diagnosis"`
	Proposal     []Placement `json:"proposal"`
	Stats        *RunStats   `json:"stats"`
	Violations   []Violation `json:"violations"`
	Error        *string     `json:"error"`
}

type ApplyRunRequest struct {
	RunID uuid.UUID `json:"runId" binding:"required"`
	Force bool      `json:"force"`
}

type ApplyResult struct {
	Version int64       `json:"version"`
	Kept    []uuid.UUID `json:"kept"`
	Stats   RunStats    `json:"stats"`
}
