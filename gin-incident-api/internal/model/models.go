package model

import "time"

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `gorm:"size:254;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"size:60;not null" json:"-" swaggerignore:"true"`
	CreatedAt    time.Time `json:"created_at"`
}

type Incident struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"size:100;not null" json:"title"`
	Description string    `gorm:"type:text;not null" json:"description"`
	Priority    string    `gorm:"size:20;not null;check:incident_priority,priority IN ('low','medium','high','critical')" json:"priority"`
	Status      string    `gorm:"size:20;not null;default:open;check:incident_status,status IN ('open','in_progress','resolved','closed')" json:"status"`
	UserID      uint      `gorm:"not null;index" json:"user_id"`
	User        User      `gorm:"constraint:OnDelete:RESTRICT;" json:"-" swaggerignore:"true"`
	CreatedAt   time.Time `json:"created_at"`
}
