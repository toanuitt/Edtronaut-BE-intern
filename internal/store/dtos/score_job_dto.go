package dtos

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ScoreJobStatus string

const (
	ScoreJobStatusQueued  ScoreJobStatus = "QUEUED"
	ScoreJobStatusRunning ScoreJobStatus = "RUNNING"
	ScoreJobStatusDone    ScoreJobStatus = "DONE"
	ScoreJobStatusError   ScoreJobStatus = "ERROR"
)

type ScoreJobDTO struct {
	ID           uuid.UUID      `json:"id"`
	SubmissionID uuid.UUID      `json:"submission_id"`
	Status       ScoreJobStatus `json:"status"`

	Priority   int `json:"priority"`
	RetryCount int `json:"retry_count"`
	MaxRetries int `json:"max_retries"`

	ErrorMessage *string `json:"error_message,omitempty"`

	Score        *float64        `json:"score,omitempty"`
	Feedback     json.RawMessage `json:"feedback,omitempty"`
	RubricScores json.RawMessage `json:"rubric_scores,omitempty"`

	QueuedAt       time.Time  `json:"queued_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	NextRetryAt    *time.Time `json:"next_retry_at,omitempty"`
	IdempotencyKey *string    `json:"idempotency_key,omitempty" `
}
