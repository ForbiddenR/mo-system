package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	InvalidParameter = 10001
	NotFound         = 10002
	MethodNotAllowed = 10003
	InternalError    = 10004
	Unavailable      = 10005
)

// Fail exposes only fixed public messages, never underlying errors.
func Fail(c *gin.Context, code int) {
	var status int
	var message string
	switch code {
	case InvalidParameter:
		status, message = http.StatusBadRequest, "invalid parameter"
	case NotFound:
		status, message = http.StatusNotFound, "not found"
	case MethodNotAllowed:
		status, message = http.StatusMethodNotAllowed, "method not allowed"
	case Unavailable:
		status, message = http.StatusServiceUnavailable, "service unavailable"
	default:
		code, status, message = InternalError, http.StatusInternalServerError, "internal server error"
	}
	c.AbortWithStatusJSON(status, Response[any]{Code: code, Message: message, RequestID: c.Writer.Header().Get(RequestIDHeader)})
}
