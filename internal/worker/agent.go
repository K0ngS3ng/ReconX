package worker

import (
	"log"
	"time"
)

// RunAgent runs a minimal worker loop that logs a heartbeat periodically.
func RunAgent() {
	log.Println("worker: register with master (stub)")

	// heartbeat loop (stub)
	for {
		log.Println("worker: heartbeat")
		time.Sleep(5 * time.Second)
	}
}
