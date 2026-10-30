package api

import (
	"errors"
	"net/http"
	"strings"

	"gin-incident-api/internal/auth"
	"gin-incident-api/internal/model"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// @Summary Register an engineer
// @Tags Authentication
// @Accept json
// @Produce json
// @Param body body RegisterDTO true "Registration credentials"
// @Success 201 {object} model.User
// @Failure 400 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	var dto RegisterDTO
	if !bindJSON(c, &dto) {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		internalError(c, err)
		return
	}
	user := model.User{Email: strings.ToLower(dto.Email), PasswordHash: string(hash)}
	if err = h.db.WithContext(c.Request.Context()).Create(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.JSON(http.StatusConflict, ErrorResponse{Error: "Email is already registered"})
			return
		}
		internalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, user)
}

// @Summary Authenticate and issue a JWT
// @Tags Authentication
// @Accept json
// @Produce json
// @Param body body LoginDTO true "Login credentials"
// @Success 200 {object} TokenResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var dto LoginDTO
	if !bindJSON(c, &dto) {
		return
	}
	var user model.User
	err := h.db.WithContext(c.Request.Context()).Where("email = ?", strings.ToLower(dto.Email)).First(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		internalError(c, err)
		return
	}
	hash := []byte(user.PasswordHash)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash = h.dummyHash
	}
	passwordErr := bcrypt.CompareHashAndPassword(hash, []byte(dto.Password))
	if err != nil || passwordErr != nil {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "Invalid email or password"})
		return
	}
	token, err := auth.Issue(h.secret, user.ID, h.ttl)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, TokenResponse{Token: token})
}
