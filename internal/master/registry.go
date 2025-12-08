package master

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/yourname/reconx/internal/dashboard"
)

// Worker represents a worker node metadata tracked by master.
type Worker struct {
	ID            string    `json:"id"`
	IP            string    `json:"ip"`
	CPU           int       `json:"cpu"`
	RAM           int       `json:"ram_mb"`
	Tools         []string  `json:"tools"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	CurrentJob    string    `json:"current_job"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	Status        string    `json:"status"` // online|offline|idle|busy
}

// Registry manages worker metadata and heartbeat monitoring.
type Registry struct {
	mu       sync.Mutex
	workers  map[string]*Worker
	filePath string
	hub      *dashboard.Hub
	stop     chan struct{}
}

// NewRegistry creates a registry persisted to the given path and broadcasting to hub (may be nil).
func NewRegistry(path string, hub *dashboard.Hub) (*Registry, error) {
	r := &Registry{workers: make(map[string]*Worker), filePath: path, hub: hub, stop: make(chan struct{})}
	if err := r.load(); err != nil {
		return nil, err
	}
	go r.monitorHeartbeats()
	return r, nil
}

func (r *Registry) load() error {
	if r.filePath == "" {
		r.filePath = "config/workers.json"
	}
	if _, err := os.Stat(r.filePath); os.IsNotExist(err) {
		// ensure dir
		if err := os.MkdirAll(filepath.Dir(r.filePath), 0755); err != nil {
			return err
		}
		return r.save()
	}
	b, err := os.ReadFile(r.filePath)
	if err != nil {
		return err
	}
	var arr []*Worker
	if err := json.Unmarshal(b, &arr); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range arr {
		r.workers[w.ID] = w
	}
	return nil
}

func (r *Registry) save() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	arr := make([]*Worker, 0, len(r.workers))
	for _, w := range r.workers {
		arr = append(arr, w)
	}
	b, err := json.MarshalIndent(arr, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.filePath, b, 0644); err != nil {
		return err
	}
	return nil
}

// Register registers or updates a worker and returns its ID.
func (r *Registry) Register(w *Worker) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.ID == "" {
		w.ID = fmt.Sprintf("w-%d", time.Now().UnixNano())
	}
	w.LastHeartbeat = time.Now()
	if w.Status == "" {
		w.Status = "online"
	}
	r.workers[w.ID] = w
	_ = r.save()
	r.broadcastEvent("WORKER_JOINED", w)
	return w.ID, nil
}

// Heartbeat updates an existing worker's heartbeat and optional fields.
func (r *Registry) Heartbeat(id string, uptime int64, currentJob, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.workers[id]
	if !ok {
		return fmt.Errorf("unknown worker %s", id)
	}
	w.LastHeartbeat = time.Now()
	if uptime > 0 {
		w.UptimeSeconds = uptime
	}
	if currentJob != "" {
		w.CurrentJob = currentJob
	}
	if status != "" {
		w.Status = status
	}
	_ = r.save()
	r.broadcastEvent("WORKER_UPDATED", w)
	return nil
}

func (r *Registry) GetWorkers() []*Worker {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Worker, 0, len(r.workers))
	for _, w := range r.workers {
		out = append(out, w)
	}
	return out
}

func (r *Registry) GetWorker(id string) (*Worker, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.workers[id]
	return w, ok
}

func (r *Registry) monitorHeartbeats() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			now := time.Now()
			var left []string
			r.mu.Lock()
			for id, w := range r.workers {
				if now.Sub(w.LastHeartbeat) > 15*time.Second && w.Status != "offline" {
					w.Status = "offline"
					left = append(left, id)
					r.broadcastEvent("WORKER_LEFT", w)
				}
			}
			r.mu.Unlock()
			if len(left) > 0 {
				_ = r.save()
			}
		case <-r.stop:
			return
		}
	}
}

func (r *Registry) broadcastEvent(event string, w *Worker) {
	if r.hub == nil {
		return
	}
	m := map[string]interface{}{"type": event, "worker": w}
	b, _ := json.Marshal(m)
	r.hub.Broadcast(b)
}

func (r *Registry) Close() error {
	close(r.stop)
	return nil
}
