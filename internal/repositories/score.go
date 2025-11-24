package repositories

import (
	"BE-intern/internal/store/dtos"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
	"math"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type ScoreRepository struct {
	db       *sql.DB
	redis    *redis.Client
	queueKey string
}

type ScoreWorkerDTO struct {
	logger  *zap.SugaredLogger
	subRepo *SubmissionRepository
	jobRepo *ScoreRepository
	workers int
}

func NewScoreRepository(db *sql.DB, redis *redis.Client) *ScoreRepository {
	return &ScoreRepository{
		db:       db,
		redis:    redis,
		queueKey: "score_jobs_queue",
	}
}

func (r *ScoreRepository) CreateandEnqueueJob(ctx context.Context, s dtos.SubmissionDTO) (*dtos.ScoreJobDTO, error) {
	jobID := uuid.New()

	const insert = `
		INSERT INTO score_jobs (id, submission_id, status, priority, retry_count, max_retries, queued_at)
		VALUES ($1, $2, 'QUEUED', 0, 0, 3, NOW())
		RETURNING id, submission_id, status, priority, retry_count, max_retries, error_message, score, feedback, rubric_scores, queued_at, started_at, completed_at, next_retry_at, idempotency_key
	`

	var job dtos.ScoreJobDTO
	var feedbackBytes []byte
	var rubricBytes []byte

	err := r.db.QueryRowContext(ctx, insert, jobID, s.ID).Scan(
		&job.ID,
		&job.SubmissionID,
		&job.Status,
		&job.Priority,
		&job.RetryCount,
		&job.MaxRetries,
		&job.ErrorMessage,
		&job.Score,
		&feedbackBytes,
		&rubricBytes,
		&job.QueuedAt,
		&job.StartedAt,
		&job.CompletedAt,
		&job.NextRetryAt,
		&job.IdempotencyKey,
	)
	if err != nil {
		return nil, err
	}

	if feedbackBytes != nil {
		job.Feedback = json.RawMessage(feedbackBytes)
	}
	if rubricBytes != nil {
		job.RubricScores = json.RawMessage(rubricBytes)
	}

	// Push to Redis list
	if err := r.redis.LPush(ctx, r.queueKey, job.ID.String()).Err(); err != nil {
		return nil, err
	}

	return &job, nil
}

func (r *ScoreRepository) PopNextJobID(ctx context.Context) (uuid.UUID, error) {
	res, err := r.redis.BRPop(ctx, 0*time.Second, r.queueKey).Result()
	if err != nil {
		return uuid.Nil, err
	}

	if len(res) != 2 {
		return uuid.Nil, ErrNotFound
	}

	return uuid.Parse(res[1])
}

// HandleJobFailure records an error for a job, increments retry count, and schedules a retry with exponential backoff when applicable.
func (r *ScoreRepository) HandleJobFailure(ctx context.Context, jobID uuid.UUID, errMsg string, logger *zap.SugaredLogger) error {
	// Fetch current retry_count and max_retries
	const sel = `SELECT retry_count, max_retries FROM score_jobs WHERE id = $1`
	var retryCount int
	var maxRetries int
	row := r.db.QueryRowContext(ctx, sel, jobID)
	if err := row.Scan(&retryCount, &maxRetries); err != nil {
		return err
	}

	nextRetry := int(math.Pow(2, float64(retryCount)))
	if nextRetry < 1 {
		nextRetry = 1
	}
	if nextRetry > 600 {
		nextRetry = 600
	}

	// Increment retry count and set error message and next_retry_at
	const update = `
		UPDATE score_jobs
		SET retry_count = retry_count + 1, error_message = $2, next_retry_at = NOW() + ($3 || ' seconds')::interval, status = 'ERROR'
		WHERE id = $1
		RETURNING retry_count, max_retries
	`

	var newRetryCount int
	var returnedMax int
	err := r.db.QueryRowContext(ctx, update, jobID, errMsg, nextRetry).Scan(&newRetryCount, &returnedMax)
	if err != nil {
		return err
	}

	logger.Infow("job failed", "job_id", jobID.String(), "retry_count", newRetryCount, "max_retries", returnedMax, "next_retry_in_seconds", nextRetry)

	// If retries remain, schedule requeue after backoff
	if newRetryCount <= returnedMax {
		go func(job uuid.UUID, delay int) {
			logger.Infow("scheduling retry", "job_id", job.String(), "delay_seconds", delay)
			time.Sleep(time.Duration(delay) * time.Second)

			// push back to redis queue
			if err := r.redis.LPush(context.Background(), r.queueKey, job.String()).Err(); err != nil {
				logger.Errorw("failed to requeue job after backoff", "job_id", job.String(), "error", err)
				return
			}

			// update DB to mark queued
			const requeueUpdate = `
				UPDATE score_jobs
				SET status = 'QUEUED', queued_at = NOW(), next_retry_at = NULL
				WHERE id = $1
			`
			if _, err := r.db.ExecContext(context.Background(), requeueUpdate, job); err != nil {
				logger.Errorw("failed to mark job queued after requeue", "job_id", job.String(), "error", err)
				return
			}
			logger.Infow("job requeued", "job_id", job.String())
		}(jobID, nextRetry)
	} else {
		logger.Infow("job reached max retries", "job_id", jobID.String(), "retry_count", newRetryCount)
	}

	return nil
}

func (r *ScoreRepository) MarkJobRunning(ctx context.Context, jobID uuid.UUID) error {
	const query = `
		UPDATE score_jobs
		SET status = 'RUNNING', started_at = NOW()
		WHERE id = $1 AND status IN ('QUEUED','ERROR')
	`

	res, err := r.db.ExecContext(ctx, query, jobID)
	if err != nil {
		return err
	}

	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *ScoreRepository) MarkJobDone(
	ctx context.Context,
	jobID uuid.UUID,
	score float64,
	feedback json.RawMessage,
	rubricScores json.RawMessage,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const updateJob = `
		UPDATE score_jobs
		SET status = 'DONE', score = $2, feedback = $3, rubric_scores = $4, completed_at = NOW()
		WHERE id = $1
		RETURNING submission_id
	`

	var subID uuid.UUID
	err = tx.QueryRowContext(ctx, updateJob, jobID, score, feedback, rubricScores).Scan(&subID)
	if err != nil {
		return err
	}

	const updateSubmission = `
		UPDATE submissions
		SET status = 'SCORED', updated_at = NOW()
		WHERE id = $1
	`

	_, err = tx.ExecContext(ctx, updateSubmission, subID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetJob fetches a score job by id
func (r *ScoreRepository) GetJob(ctx context.Context, jobID uuid.UUID) (dtos.ScoreJobDTO, error) {
	const query = `
		SELECT id, submission_id, status, priority, retry_count, max_retries, 
		       error_message, score, feedback, rubric_scores, queued_at, 
		       started_at, completed_at, next_retry_at, idempotency_key
		FROM score_jobs
		WHERE id = $1
	`

	var job dtos.ScoreJobDTO
	var status string
	var feedback []byte
	var rubric []byte

	row := r.db.QueryRowContext(ctx, query, jobID)
	err := row.Scan(
		&job.ID,
		&job.SubmissionID,
		&status,
		&job.Priority,
		&job.RetryCount,
		&job.MaxRetries,
		&job.ErrorMessage,
		&job.Score,
		&feedback,
		&rubric,
		&job.QueuedAt,
		&job.StartedAt,
		&job.CompletedAt,
		&job.NextRetryAt,
		&job.IdempotencyKey,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return dtos.ScoreJobDTO{}, ErrNotFound
		}
		return dtos.ScoreJobDTO{}, err
	}

	job.Status = dtos.ScoreJobStatus(status)
	job.Feedback = json.RawMessage(feedback)
	job.RubricScores = json.RawMessage(rubric)

	return job, nil
}

// NewScoreWorker creates a worker DTO configured for running
func NewScoreWorker(logger *zap.SugaredLogger, subRepo *SubmissionRepository, jobRepo *ScoreRepository, workers int) *ScoreWorkerDTO {
	return &ScoreWorkerDTO{
		logger:  logger,
		subRepo: subRepo,
		jobRepo: jobRepo,
		workers: workers,
	}
}

func (w *ScoreWorkerDTO) Start(ctx context.Context) {
	for i := 0; i < w.workers; i++ {
		go w.run(ctx, i)
	}
}

func (w *ScoreWorkerDTO) run(ctx context.Context, workerID int) {
	w.logger.Infow("worker started", "worker_id", workerID)

	for {
		select {
		case <-ctx.Done():
			w.logger.Infow("worker stopping", "worker_id", workerID)
			return
		default:
		}

		// Block until a job id is available
		jobID, err := w.jobRepo.PopNextJobID(ctx)
		if err != nil {
			// if context cancelled, exit
			if ctx.Err() != nil {
				return
			}
			w.logger.Warnw("failed to pop next job id", "worker_id", workerID, "error", err)
			// small sleep to avoid tight loop on redis errors
			time.Sleep(1 * time.Second)
			continue
		}

		// Mark job running
		if err := w.jobRepo.MarkJobRunning(ctx, jobID); err != nil {
			w.logger.Warnw("failed to mark job running", "worker_id", workerID, "job_id", jobID.String(), "error", err)
			continue
		}

		w.logger.Infow("job state transition", "job_id", jobID.String(), "from", "QUEUED", "to", "RUNNING")

		// Fetch submission for the job
		job, err := w.jobRepo.GetJob(ctx, jobID)
		if err != nil {
			w.logger.Warnw("failed to fetch job", "worker_id", workerID, "job_id", jobID.String(), "error", err)
			continue
		}

		subID := job.SubmissionID
		submission, err := w.subRepo.GetSubmission(ctx, subID)
		if err != nil {
			w.logger.Warnw("failed to fetch submission", "worker_id", workerID, "submission_id", subID.String(), "error", err)
			continue
		}

			// Simple scoring logic (mocked weighted rubric)
			score := float64(len(string(submission.SubmissionData)))
			if score > 100 {
				score = 100
			}

			feedback := json.RawMessage([]byte(fmt.Sprintf("{\"message\": \"Processed submission %s\"}", submission.ID.String())))
			rubric := json.RawMessage([]byte(`{"code_quality":30,"correctness":40,"documentation":20,"performance":10}`))

			if err := w.jobRepo.MarkJobDone(ctx, jobID, score, feedback, rubric); err != nil {
				w.logger.Errorw("failed to mark job done", "worker_id", workerID, "job_id", jobID.String(), "error", err)
				// Attempt to record failure and schedule retry
				if hErr := w.jobRepo.HandleJobFailure(ctx, jobID, err.Error(), w.logger); hErr != nil {
					w.logger.Errorw("failed to handle job failure", "job_id", jobID.String(), "error", hErr)
				}
				continue
			}

			w.logger.Infow("job processed", "worker_id", workerID, "job_id", jobID.String(), "to", "DONE")
	}
}
