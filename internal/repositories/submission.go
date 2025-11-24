package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"BE-intern/internal/store/dtos"

	"github.com/google/uuid"
)

type SubmissionRepository struct {
	db *sql.DB
}

func NewSubmissionRepository(db *sql.DB) *SubmissionRepository {
	return &SubmissionRepository{db: db}
}

var (
	ErrNotFound         = errors.New("submission not found")
	ErrAlreadySubmitted = errors.New("submission already submitted")
	ErrInvalidStatus    = errors.New("invalid submission status")
)

func (r *SubmissionRepository) CreateSubmission(ctx context.Context, learnerID uuid.UUID, simulationID uuid.UUID) (dtos.SubmissionDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now().UTC()
	id := uuid.New()
	status := dtos.SubmissionStatusInProgress

	// Initialize empty JSON object
	emptyJSON := json.RawMessage([]byte("{}"))

	query := `
        INSERT INTO submissions (
            id, learner_id, simulation_id, status, submission_data, created_at, updated_at
        ) VALUES ($1, $2, $3, $4, $5, $6, $7)
    `

	_, err := r.db.ExecContext(ctx, query, id, learnerID, simulationID, string(status), emptyJSON, now, now)
	if err != nil {
		return dtos.SubmissionDTO{}, err
	}

	return dtos.SubmissionDTO{
		ID:             id,
		LearnerID:      learnerID,
		SimulationID:   simulationID,
		Status:         status,
		SubmissionData: emptyJSON,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func (r *SubmissionRepository) UpdateProgress(ctx context.Context, submissionID uuid.UUID, data json.RawMessage) (dtos.SubmissionDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now().UTC()

	checkQuery := `SELECT status FROM submissions WHERE id = $1`
	var currentStatus string
	err := r.db.QueryRowContext(ctx, checkQuery, submissionID).Scan(&currentStatus)
	if err != nil {
		if err == sql.ErrNoRows {
			return dtos.SubmissionDTO{}, ErrNotFound
		}
		return dtos.SubmissionDTO{}, err
	}

	if currentStatus == string(dtos.SubmissionStatusSubmitted) {
		return dtos.SubmissionDTO{}, ErrAlreadySubmitted
	}

	query := `
        UPDATE submissions 
        SET submission_data = $1, updated_at = $2 
        WHERE id = $3 AND status = $4
        RETURNING id, learner_id, simulation_id, status, submission_data, created_at, updated_at, submitted_at
    `

	var s dtos.SubmissionDTO
	var statusStr string
	var submissionData []byte

	row := r.db.QueryRowContext(ctx, query, data, now, submissionID, string(dtos.SubmissionStatusInProgress))
	err = row.Scan(&s.ID, &s.LearnerID, &s.SimulationID, &statusStr, &submissionData, &s.CreatedAt, &s.UpdatedAt, &s.SubmittedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return dtos.SubmissionDTO{}, ErrNotFound
		}
		return dtos.SubmissionDTO{}, err
	}

	s.Status = dtos.SubmissionStatus(statusStr)
	s.SubmissionData = json.RawMessage(submissionData)

	return s, nil
}

func (r *SubmissionRepository) Submit(ctx context.Context, submissionID uuid.UUID) (dtos.SubmissionDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now().UTC()
	status := dtos.SubmissionStatusSubmitted
	query := `
        UPDATE submissions 
        SET status = $1, submitted_at = $2, updated_at = $3 
        WHERE id = $4 AND status = $5
        RETURNING id, learner_id, simulation_id, status, submission_data, created_at, updated_at, submitted_at
    `

	var s dtos.SubmissionDTO
	var statusStr string
	var submissionData []byte

	row := r.db.QueryRowContext(ctx, query, string(status), now, now, submissionID, string(dtos.SubmissionStatusInProgress))
	err := row.Scan(&s.ID, &s.LearnerID, &s.SimulationID, &statusStr, &submissionData, &s.CreatedAt, &s.UpdatedAt, &s.SubmittedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			// Check if submission exists at all
			var existingStatus string
			checkErr := r.db.QueryRowContext(ctx, "SELECT status FROM submissions WHERE id = $1", submissionID).Scan(&existingStatus)
			if checkErr == sql.ErrNoRows {
				return dtos.SubmissionDTO{}, ErrNotFound
			}
			// Submission exists but status is not IN_PROGRESS
			return dtos.SubmissionDTO{}, ErrAlreadySubmitted
		}
		return dtos.SubmissionDTO{}, err
	}

	s.Status = dtos.SubmissionStatus(statusStr)
	s.SubmissionData = json.RawMessage(submissionData)

	return s, nil
}

func (r *SubmissionRepository) GetSubmission(ctx context.Context, submissionID uuid.UUID) (dtos.SubmissionDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `
        SELECT id, learner_id, simulation_id, status, submission_data, created_at, updated_at, submitted_at
        FROM submissions 
        WHERE id = $1
    `

	var s dtos.SubmissionDTO
	var statusStr string
	var submissionData []byte

	row := r.db.QueryRowContext(ctx, query, submissionID)
	err := row.Scan(&s.ID, &s.LearnerID, &s.SimulationID, &statusStr, &submissionData, &s.CreatedAt, &s.UpdatedAt, &s.SubmittedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return dtos.SubmissionDTO{}, ErrNotFound
		}
		return dtos.SubmissionDTO{}, err
	}

	s.Status = dtos.SubmissionStatus(statusStr)
	s.SubmissionData = json.RawMessage(submissionData)

	return s, nil
}
