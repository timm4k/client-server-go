package api

import "strings"

type CreateIncidentDTO struct {
	Title       string `json:"title" binding:"required,min=3,max=100,notblank" example:"Gateway overheating"`
	Description string `json:"description" binding:"required,max=10000,notblank" example:"Core temperature reached 85C"`
	Priority    string `json:"priority" binding:"required,oneof=low medium high critical" enums:"low,medium,high,critical" example:"critical"`
}

func (dto *CreateIncidentDTO) normalize() {
	dto.Title = strings.TrimSpace(dto.Title)
	dto.Description = strings.TrimSpace(dto.Description)
}

type UpdateStatusDTO struct {
	Status string `json:"status" binding:"required,oneof=open in_progress resolved closed" enums:"open,in_progress,resolved,closed" example:"in_progress"`
}

type RegisterDTO struct {
	Email    string `json:"email" binding:"required,email,max=254" example:"engineer@example.com"`
	Password string `json:"password" binding:"required,min=6,maxbytes=72" example:"local-demo-password"`
}

type LoginDTO struct {
	Email    string `json:"email" binding:"required,email,max=254" example:"engineer@example.com"`
	Password string `json:"password" binding:"required,maxbytes=72" example:"local-demo-password"`
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ErrorResponse struct {
	Error  string       `json:"error"`
	Fields []FieldError `json:"fields,omitempty"`
}

type TokenResponse struct {
	Token string `json:"token"`
}
