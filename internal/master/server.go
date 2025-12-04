package master

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

func NewServer() *gin.Engine {
    r := gin.Default()

    r.GET("/health", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"status": "ok"})
    })

    // API stubs
    r.POST("/register", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })
    r.GET("/job", func(c *gin.Context) { c.JSON(200, gin.H{"job": nil}) })
    r.POST("/result", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

    return r
}
package master
package master

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

func NewServer() *gin.Engine {
    r := gin.Default()

    r.GET("/health", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"status": "ok"})
    })

    // API stubs
    r.POST("/register", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })
    r.GET("/job", func(c *gin.Context) { c.JSON(200, gin.H{"job": nil}) })
    r.POST("/result", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

    return r
}
