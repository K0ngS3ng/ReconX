package master

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewServer returns a minimal Gin server with a health endpoint.
func NewServer() *gin.Engine {
	r := gin.New()
	// Root: simple welcome JSON so accessing / doesn't 404.
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"service": "ReconX Master",
			"status":  "running",
		})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return r
}
