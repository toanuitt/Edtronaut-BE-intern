package dtos

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SubmissionStatus string

const (
	SubmissionStatusInProgress SubmissionStatus = "IN_PROGRESS"
	SubmissionStatusSubmitted  SubmissionStatus = "SUBMITTED"
	SubmissionStatusScored     SubmissionStatus = "SCORED"
)

type SubmissionDTO struct {
	ID           uuid.UUID        `json:"id"`
	LearnerID    uuid.UUID        `json:"learner_id"`
	SimulationID uuid.UUID        `json:"simulation_id"`
	Status       SubmissionStatus `json:"status" db:"status"`

	SubmissionData json.RawMessage `json:"submission_data,omitempty"`

	CreatedAt   time.Time  `json:"created_at" `
	UpdatedAt   time.Time  `json:"updated_at" `
	SubmittedAt *time.Time `json:"submitted_at,omitempty"`
}
