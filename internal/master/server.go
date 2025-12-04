package master

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewServer returns a minimal Gin server with a health endpoint.
func NewServer() *gin.Engine {
	r := gin.New()
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return r
}
