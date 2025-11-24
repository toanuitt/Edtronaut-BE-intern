package dtos

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SimulationDTO struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name" `
	Description *string         `json:"description,omitempty"`
	Rubric      json.RawMessage `json:"rubric"`

	SuccessCriteria json.RawMessage `json:"success_criteria,omitempty"`

	CreatedAt time.Time `json:"created_at" `
	UpdatedAt time.Time `json:"updated_at"`
}
