package models

import (
	"fmt"
	"time"

	"github.com/RobertsMJ/simc-cloud/backend/simc"
)

type Job struct {
	ID                string     `json:"id" db:"id"`
	Status            Status     `json:"status" db:"status"`
	Spec              JobSpec    `json:"spec" db:"spec"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	CompletedAt       *time.Time `json:"completed_at,omitempty" db:"completed_at"`
	SimcVersion       *string    `json:"simc_version,omitempty" db:"simc_version"`
	BaselineDPS       *float64   `json:"baseline_dps,omitempty" db:"baseline_dps"`
	BaselineDPSStdErr *float64   `json:"baseline_dps_std_err,omitempty" db:"baseline_dps_std_err"`
	Error             *string    `json:"error,omitempty" db:"error"`

	Gearsets []GearsetResult `json:"gearsets,omitempty" db:"gearsets"`
}

// Status values are constrained by the jobs.status CHECK constraint.
type Status string

const (
	StatusPending    Status = "pending"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusError      Status = "error"
)

func (s Status) IsTerminal() bool {
	return s == StatusDone || s == StatusError
}

type JobSpec struct {
	Character simc.Character `json:"character"`
	Base      simc.Loadout   `json:"base"`
	Options   Candidates     `json:"options"`
	Config    simc.Config    `json:"config"`
}

type Candidates struct {
	Items         []simc.Item          `json:"items"`
	Talents       []simc.Talent        `json:"talents"`
	OmniumTalents []simc.OmniumTalents `json:"omnium_talents"`
}

type JobResult struct {
	JobID             string          `json:"job_id"`
	SimcVersion       *string         `json:"simc_version,omitempty"`
	Status            Status          `json:"status"`
	Error             *string         `json:"error,omitempty"`
	BaselineDPS       *float64        `json:"baseline_dps,omitempty"`
	BaselineDPSStdErr *float64        `json:"baseline_dps_std_err,omitempty"`
	Gearsets          []GearsetResult `json:"gearsets,omitempty"`
}

type JobStatusChanged struct {
	JobID  string  `json:"job_id"`
	Status Status  `json:"status"`
	Error  *string `json:"error,omitempty"`
}

func (j JobStatusChanged) MessageID() string {
	return fmt.Sprintf("job-status/%s/%s", j.JobID, j.Status)
}

func (j JobStatusChanged) SubjectSuffix() string {
	return j.JobID
}
