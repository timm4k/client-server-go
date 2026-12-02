package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type VideoTask struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	Resolution string    `json:"resolution"`
	CreatedAt  time.Time `json:"created_at"`
}

func (t VideoTask) Validate() error {
	if _, err := uuid.Parse(t.ID); err != nil {
		return fmt.Errorf("invalid task UUID: %w", err)
	}
	if t.Filename == "" || t.CreatedAt.IsZero() {
		return fmt.Errorf("filename and created_at are required")
	}
	switch t.Resolution {
	case "480p", "720p", "1080p":
		return nil
	default:
		return fmt.Errorf("unsupported resolution %q", t.Resolution)
	}
}
