package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"BE-intern/internal/repositories"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type createSubmissionRequest struct {
	LearnerID    string `json:"learner_id" binding:"required" example:"1b4e28ba-2fa1-11d2-883f-0016d3cca427"`
	SimulationID string `json:"simulation_id" binding:"required" example:"9f3e9a8a-8c9e-4cf1-9aa0-6d4f57c5d1a2"`
}

type submissionResponse struct {
	SubmissionID string `json:"submission_id" `
	Status       string `json:"status"`
}

// createSubmissionHandler godoc
// @Summary Create a new submission
// @Description Create a submission for a learner starting a simulation
// @Tags Submissions
// @Accept json
// @Produce json
// @Param request body createSubmissionRequest true "Submission payload"
// @Success 201 {object} submissionResponse
// @Failure 400 {object}  ErrorResponse "Invalid request"
// @Failure 500 {object}  ErrorResponse "Server error"
// @Router /submissions [post]
func (app *application) createSubmissionHandler(c *gin.Context) {
	var req createSubmissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid request"))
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

	s, err := app.submissionRepo.CreateSubmission(c.Request.Context(), learnerID, simulationID)
	if err != nil {
		app.internalServerError(c, err)
		return
	}

	resp := submissionResponse{
		SubmissionID: s.ID.String(),
		Status:       string(s.Status),
	}

	c.JSON(http.StatusCreated, resp)
}

// updateSubmissionHandler godoc
// @Summary Update submission progress
// @Description Save or update submission progress (autosave/manual save). Does NOT finalize submission.
// @Tags Submissions
// @Accept json
// @Produce json
// @Param submission_id path string true "Submission ID"
// @Param data body object true "Arbitrary JSON payload"
// @Success 200 {object} submissionResponse
// @Failure 400 {object}  ErrorResponse"Invalid request"
// @Failure 404 {object}  ErrorResponse "Submission not found"
// @Failure 409 {object}  ErrorResponse "Submission already submitted"
// @Failure 500 {object}  ErrorResponse "Server error"
// @Router /submissions/{submission_id} [patch]
func (app *application) updateSubmissionHandler(c *gin.Context) {
	submissionIDStr := c.Param("submission_id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid submission_id"))
		return
	}

	// Read arbitrary JSON payload as raw message
	var raw json.RawMessage
	if err := c.ShouldBindJSON(&raw); err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid json body"))
		return
	}

	s, err := app.submissionRepo.UpdateProgress(context.Background(), submissionID, raw)
	if err != nil {
		if err == repositories.ErrNotFound {
			app.notFoundResponse(c, err)
			return
		}
		if err == repositories.ErrAlreadySubmitted {
			app.conflictResponse(c, err)
			return
		}
		app.internalServerError(c, err)
		return
	}

	resp := submissionResponse{
		SubmissionID: s.ID.String(),
		Status:       string(s.Status),
	}

	// enqueue scoring job if scoreRepo available
	if app.scoreRepo != nil {
		if _, err := app.scoreRepo.CreateandEnqueueJob(c.Request.Context(), s); err != nil {
			app.logger.Warnw("failed to enqueue scoring job", "submission_id", s.ID.String(), "error", err)
		}
	}

	c.JSON(http.StatusOK, resp)
}

// submitSubmissionHandler godoc
// @Summary Finalize submission
// @Description Mark a submission as SUBMITTED and trigger scoring job enqueue
// @Tags Submissions
// @Accept json
// @Produce json
// @Param submission_id path string true "Submission ID"
// @Success 200 {object} submissionResponse
// @Failure 400 {object}  ErrorResponse "Invalid submission_id"
// @Failure 404 {object}  ErrorResponse "Submission not found"
// @Failure 409 {object}  ErrorResponse "Submission already submitted"
// @Failure 500 {object}  ErrorResponse "Server error"
// @Router /submissions/{submission_id}/submit [post]
func (app *application) submitSubmissionHandler(c *gin.Context) {
	submissionIDStr := c.Param("submission_id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		app.badRequestResponse(c, fmt.Errorf("invalid submission_id"))
		return
	}

	s, err := app.submissionRepo.Submit(c.Request.Context(), submissionID)
	if err != nil {
		if err == repositories.ErrNotFound {
			app.notFoundResponse(c, err)
			return
		}
		if err == repositories.ErrAlreadySubmitted {
			app.conflictResponse(c, err)
			return
		}
		app.internalServerError(c, err)
		return
	}

	resp := submissionResponse{
		SubmissionID: s.ID.String(),
		Status:       string(s.Status),
	}
	// enqueue scoring job if scoreRepo available
	if app.scoreRepo != nil {
		if _, err := app.scoreRepo.CreateandEnqueueJob(c.Request.Context(), s); err != nil {
			// Log the error but still return success for submission finalization
			app.logger.Warnw("failed to enqueue scoring job", "submission_id", s.ID.String(), "error", err)
		}
	}

	c.JSON(http.StatusOK, resp)
}
