package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/yourname/reconx/internal/dashboard"
	"github.com/yourname/reconx/internal/master"
)

func getenvOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	apiPort := getenvOr("API_PORT", ":8080")
	uiPort := getenvOr("DASHBOARD_PORT", ":8081")

	api := master.NewServer()

	// dashboard router is separate so we can run it on another port
	ui := gin.New()
	dashboard.RegisterRoutes(ui)

	log.Printf("starting API server on %s", apiPort)
	go func() {
		if err := api.Run(apiPort); err != nil {
			log.Fatalf("api server exited: %v", err)
		}
	}()

	log.Printf("starting dashboard server on %s", uiPort)
	if err := ui.Run(uiPort); err != nil {
		log.Fatalf("dashboard server exited: %v", err)
	}
}
