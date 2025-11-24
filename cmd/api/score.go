package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"BE-intern/internal/repositories"
	"BE-intern/internal/store/dtos"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type scoreJobRequest struct {
	LearnerID      string                 `json:"learner_id" binding:"required"`
	SimulationID   string                 `json:"simulation_id" binding:"required"`
	SubmissionData map[string]interface{} `json:"submission_data" binding:"required"`
}

type scoreJobResponse struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

// postScoreJobHandler creates a submission, finalizes it and enqueues a scoring job
// @Summary      Create a scoring job
// @Description  Create a submission, finalize it and enqueue a scoring job for async processing.
// @Tags         scoring
// @Accept       json
// @Produce      json
// @Param        body  body      scoreJobRequest  true  "Score Job Request"
// @Success      200   {object}  scoreJobResponse
// @Failure      400   {object}  ErrorResponse   "Invalid payload or IDs"
// @Failure      500   {object}  ErrorResponse    "Internal server error"
// @Router       /score-jobs [post]
func (app *application) postScoreJobHandler(c *gin.Context) {
	var req scoreJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid payload"))
		return
	}

	learnerID, err := uuid.Parse(req.LearnerID)
	if err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid learner_id"))
		return
	}
	simulationID, err := uuid.Parse(req.SimulationID)
	if err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid simulation_id"))
		return
	}

	// Create submission
	s, err := app.submissionRepo.CreateSubmission(c.Request.Context(), learnerID, simulationID)
	if err != nil {
		app.internalServerError(c, err)
		return
	}

	// Set submission data
	raw, _ := json.Marshal(req.SubmissionData)
	s, err = app.submissionRepo.UpdateProgress(c.Request.Context(), s.ID, json.RawMessage(raw))
	if err != nil {
		app.internalServerError(c, err)
		return
	}

	// Finalize submission
	s, err = app.submissionRepo.Submit(c.Request.Context(), s.ID)
	if err != nil {
		app.internalServerError(c, err)
		return
	}

	// Create score job record and enqueue
	if app.scoreRepo == nil {
		app.internalServerError(c, fmt.Errorf("scoring not configured"))
		return
	}
	job, err := app.scoreRepo.CreateandEnqueueJob(context.Background(), s)
	if err != nil {
		app.internalServerError(c, err)
		return
	}

	resp := scoreJobResponse{JobID: job.ID.String(), Status: string(job.Status)}
	c.JSON(http.StatusOK, resp)
}

// getScoreJobHandler returns job status/result
// @Summary      Get scoring job status
// @Description  Get scoring job status and result (score, feedback or error) by job ID.
// @Tags         scoring
// @Produce      json
// @Param        id   path      string  true  "Score Job ID (UUID)"
// @Success      200  {object}  map[string]interface{} "job_id, status, and optionally score, feedback, error"
// @Failure      400  {object}  ErrorResponse "Invalid job id"
// @Failure      404  {object}  ErrorResponse "Job not found"
// @Failure      500  {object}  ErrorResponse "Internal server error"
// @Router       /score-jobs/{id} [get]
func (app *application) getScoreJobHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid job id"))
		return
	}
	if app.scoreRepo == nil {
		app.internalServerError(c, fmt.Errorf("scoring not configured"))
		return
	}

	job, err := app.scoreRepo.GetJob(context.Background(), id)
	if err != nil {
		if err == repositories.ErrNotFound {
			app.notFoundResponse(c, err)
			return
		}
		app.internalServerError(c, err)
		return
	}

	out := gin.H{"job_id": job.ID.String(), "status": string(job.Status)}
	if job.Status == dtos.ScoreJobStatusDone && job.Score != nil {
		out["score"] = *job.Score
		out["feedback"] = job.Feedback
	}
	if job.Status == dtos.ScoreJobStatusError && job.ErrorMessage != nil {
		out["error"] = *job.ErrorMessage
	}

	c.JSON(http.StatusOK, out)
}
