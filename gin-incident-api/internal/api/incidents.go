package api

import (
	"errors"
	"net/http"
	"strconv"

	"gin-incident-api/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func incidentID(c *gin.Context) (uint, bool) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 32)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != raw {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Incident ID must be a positive integer"})
		return 0, false
	}
	return uint(id), true
}

func (h *Handler) findIncident(c *gin.Context) (model.Incident, bool) {
	var incident model.Incident
	id, ok := incidentID(c)
	if !ok {
		return incident, false
	}
	err := h.db.WithContext(c.Request.Context()).First(&incident, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "Incident not found"})
		return incident, false
	}
	if err != nil {
		internalError(c, err)
		return incident, false
	}
	return incident, true
}

// @Summary List all incidents
// @Tags Incidents
// @Produce json
// @Success 200 {array} model.Incident
// @Failure 500 {object} ErrorResponse
// @Router /incidents [get]
func (h *Handler) ListIncidents(c *gin.Context) {
	incidents := make([]model.Incident, 0)
	if err := h.db.WithContext(c.Request.Context()).Order("id ASC").Find(&incidents).Error; err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, incidents)
}

// @Summary Find an incident by ID
// @Tags Incidents
// @Produce json
// @Param id path int true "Incident ID" minimum(1)
// @Success 200 {object} model.Incident
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /incidents/{id} [get]
func (h *Handler) GetIncident(c *gin.Context) {
	incident, ok := h.findIncident(c)
	if ok {
		c.JSON(http.StatusOK, incident)
	}
}

// @Summary Create an incident as the authenticated engineer
// @Tags Incidents
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body CreateIncidentDTO true "Incident details"
// @Success 201 {object} model.Incident
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /incidents [post]
func (h *Handler) CreateIncident(c *gin.Context) {
	var dto CreateIncidentDTO
	if !bindJSON(c, &dto) {
		return
	}
	identity, exists := c.Get("userID")
	userID, valid := identity.(uint)
	if !exists || !valid || userID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, ErrorResponse{Error: "Unauthorized access"})
		return
	}
	incident := model.Incident{
		Title:       dto.Title,
		Description: dto.Description,
		Priority:    dto.Priority,
		Status:      "open",
		UserID:      userID,
	}
	if err := h.db.WithContext(c.Request.Context()).Create(&incident).Error; err != nil {
		internalError(c, err)
		return
	}
	c.Header("Location", "/api/v1/incidents/"+strconv.FormatUint(uint64(incident.ID), 10))
	c.JSON(http.StatusCreated, incident)
}

// @Summary Change incident status
// @Tags Incidents
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Incident ID" minimum(1)
// @Param body body UpdateStatusDTO true "New status"
// @Success 200 {object} model.Incident
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /incidents/{id}/status [patch]
func (h *Handler) UpdateStatus(c *gin.Context) {
	var dto UpdateStatusDTO
	if !bindJSON(c, &dto) {
		return
	}
	incident, ok := h.findIncident(c)
	if !ok {
		return
	}
	result := h.db.WithContext(c.Request.Context()).Model(&incident).Update("status", dto.Status)
	if result.Error != nil {
		internalError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "Incident not found"})
		return
	}
	c.JSON(http.StatusOK, incident)
}

// @Summary Delete an incident
// @Tags Incidents
// @Security BearerAuth
// @Param id path int true "Incident ID" minimum(1)
// @Success 204 "No Content"
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /incidents/{id} [delete]
func (h *Handler) DeleteIncident(c *gin.Context) {
	id, ok := incidentID(c)
	if !ok {
		return
	}
	result := h.db.WithContext(c.Request.Context()).Delete(&model.Incident{}, id)
	if result.Error != nil {
		internalError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "Incident not found"})
		return
	}
	c.Status(http.StatusNoContent)
}
