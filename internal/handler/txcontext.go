package handler

import (
	"context"

	"github.com/gin-gonic/gin"
)

// txContext is the context for database transactions. database/sql reads it
// from its own goroutine, possibly after the request has ended, while gin
// reuses its Context for the next request, so the gin.Context must not be
// passed. It is not cancelled with the request either: a client that
// disconnects does not abort a write.
func txContext(c *gin.Context) context.Context {
	return context.WithoutCancel(c.Request.Context())
}
