package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

var validationOnce sync.Once
var validationError error

func configureValidation() error {
	validationOnce.Do(func() {
		engine, ok := binding.Validator.Engine().(*validator.Validate)
		if !ok {
			validationError = fmt.Errorf("unsupported Gin validator")
			return
		}
		engine.RegisterTagNameFunc(func(field reflect.StructField) string { return strings.Split(field.Tag.Get("json"), ",")[0] })
		validationError = engine.RegisterValidation("notblank", func(field validator.FieldLevel) bool { return strings.TrimSpace(field.Field().String()) != "" })
		if validationError != nil {
			return
		}
		validationError = engine.RegisterValidation("maxbytes", func(field validator.FieldLevel) bool { return len(field.Field().String()) <= 72 })
		binding.EnableDecoderDisallowUnknownFields = true
	})
	return validationError
}

func bindJSON(c *gin.Context, target any) bool {
	body, err := io.ReadAll(c.Request.Body)
	if err == nil && !json.Valid(body) {
		err = errors.New("request body must contain exactly one JSON value")
	}
	if err == nil {
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		err = c.ShouldBindJSON(target)
	}
	if err == nil {
		if normalized, ok := target.(interface{ normalize() }); ok {
			normalized.normalize()
			err = binding.Validator.ValidateStruct(target)
		}
	}
	if err != nil {
		var fields validator.ValidationErrors
		if errors.As(err, &fields) {
			details := make([]FieldError, 0, len(fields))
			for _, field := range fields {
				message := "is invalid"
				switch field.Tag() {
				case "required", "notblank":
					message = "must not be empty"
				case "min":
					message = "must contain at least " + field.Param() + " characters"
				case "max":
					message = "must contain at most " + field.Param() + " characters"
				case "maxbytes":
					message = "must contain at most 72 bytes"
				case "email":
					message = "must be a valid email address"
				case "oneof":
					message = "must be one of: " + field.Param()
				}
				details = append(details, FieldError{Field: field.Field(), Message: message})
			}
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Validation failed", Fields: details})
			return false
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, ErrorResponse{Error: "Request body exceeds 1 MiB"})
		} else {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid JSON body or unknown field"})
		}
		return false
	}
	return true
}
