package middleware

import (
	"net/http"

	"github.com/alireza0/s-ui/service"
	"github.com/gin-gonic/gin"
)

const operationKey = "runtimeOperation"

// Runtime rejects new requests while a restore waits for earlier handlers.
// Hold the operation across authentication, the handler and response writes.
func Runtime(run *service.Runtime) gin.HandlerFunc {
	return func(c *gin.Context) {
		op := run.Begin()
		if op == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		defer op.End()
		c.Set(operationKey, op)
		c.Next()
	}
}

func Operation(c *gin.Context) *service.Operation {
	return c.MustGet(operationKey).(*service.Operation)
}
