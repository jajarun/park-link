package httpx

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIError is a service-layer error carrying an HTTP status and a stable code.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func NewAPIError(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

// Common constructors.
func BadRequest(code, msg string) *APIError   { return NewAPIError(http.StatusBadRequest, code, msg) }
func Unauthorized(code, msg string) *APIError { return NewAPIError(http.StatusUnauthorized, code, msg) }
func Forbidden(code, msg string) *APIError    { return NewAPIError(http.StatusForbidden, code, msg) }
func NotFound(code, msg string) *APIError     { return NewAPIError(http.StatusNotFound, code, msg) }
func Conflict(code, msg string) *APIError     { return NewAPIError(http.StatusConflict, code, msg) }

// Respond writes data as {"data": ...} with status 200.
func Respond(c *gin.Context, data any) { c.JSON(http.StatusOK, gin.H{"data": data}) }

// Created writes data with status 201.
func Created(c *gin.Context, data any) { c.JSON(http.StatusCreated, gin.H{"data": data}) }

// NoContent writes status 204.
func NoContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// Error maps err to a JSON error response. *APIError is honored; anything else
// becomes a 500.
func Error(c *gin.Context, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		c.JSON(apiErr.Status, gin.H{"error": gin.H{"code": apiErr.Code, "message": apiErr.Message}})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "internal", "message": "internal server error"}})
}
