package errors

import (
	"fmt"
	"net/http"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
)

// AppError represents an application-level error.
type AppError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("[%d] %s: %s", e.Code, e.Message, e.Detail)
}

// Common errors.
var (
	ErrUnauthorized    = &AppError{Code: http.StatusUnauthorized, Message: "Unauthorized"}
	ErrForbidden       = &AppError{Code: http.StatusForbidden, Message: "Forbidden"}
	ErrNotFound        = &AppError{Code: http.StatusNotFound, Message: "Not found"}
	ErrBadRequest      = &AppError{Code: http.StatusBadRequest, Message: "Bad request"}
	ErrInternal        = &AppError{Code: http.StatusInternalServerError, Message: "Internal server error"}
	ErrConflict        = &AppError{Code: http.StatusConflict, Message: "Conflict"}
	ErrTooManyRequests = &AppError{Code: http.StatusTooManyRequests, Message: "Too many requests"}
)

// New creates a new AppError.
func New(code int, message string) *AppError {
	return &AppError{Code: code, Message: message}
}

// WithDetail adds detail to an AppError.
func (e *AppError) WithDetail(detail string) *AppError {
	return &AppError{
		Code:    e.Code,
		Message: e.Message,
		Detail:  detail,
	}
}

// RespondWithError sends an error JSON response.
func RespondWithError(c *gin.Context, err error) {
	if appErr, ok := err.(*AppError); ok {
		c.JSON(appErr.Code, models.APIResponse{
			Success: false,
			Error:   appErr.Message,
		})
		return
	}
	c.JSON(http.StatusInternalServerError, models.APIResponse{
		Success: false,
		Error:   "Internal server error",
	})
}
