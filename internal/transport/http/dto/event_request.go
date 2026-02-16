package dto

import (
	"encoding/json"
)

type CreateEventRequest struct {
	UserID  string          `json:"user_id" binding:"required"`
	Type    string          `json:"type" binding:"required"`
	Payload json.RawMessage `json:"payload" binding:"required"`
}
