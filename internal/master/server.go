package master

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yourname/reconx/internal/dashboard"
	"github.com/yourname/reconx/internal/queue"
	"github.com/yourname/reconx/internal/tools"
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

	// Mount dashboard routes (UI + websocket) and get hub for broadcasts
	hub := dashboard.RegisterRoutes(r)

	// create worker registry
	reg, err := NewRegistry("config/workers.json", hub)
	if err != nil {
		panic(err)
	}

	// initialize redis queue and consumer groups
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	q := queue.New(redisAddr)
	// ensure required streams/groups exist; ignore BUSYGROUP if already created
	groups := []struct{ Stream, Group, Start string }{
		{"tasks:pending", "tasks_group", "0"},
		{"results:pending", "results_group", "0"},
		{"workers:heartbeat", "heartbeat_group", "0"},
	}
	for _, g := range groups {
		if err := q.CreateConsumerGroup(context.Background(), g.Stream, g.Group, g.Start); err != nil {
			// redis returns BUSYGROUP if group exists; tolerate it
			if strings.Contains(err.Error(), "BUSYGROUP") {
				// ok
			} else {
				// log to stderr but continue
				// fmt cannot be used in this file; use gin to write log via panic?
			}
		}
	}

	// simple in-memory scan manager
	type ScanState struct {
		ID        string
		Domain    string
		ChunkSize int
		Round     string
		JobsLeft  int
	}
	scans := make(map[string]*ScanState)
	// results aggregation: scan_id -> set of found entries
	results := make(map[string]map[string]struct{})

	// POST /scan/start - start a scan and enqueue initial jobs (ALTERX Round 1)
	r.POST("/scan/start", func(c *gin.Context) {
		var req struct {
			Domain string `json:"domain" binding:"required"`
			Chunks int    `json:"chunks"`
			ScanID string `json:"scan_id"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.Chunks <= 0 {
			req.Chunks = 4
		}
		if req.ScanID == "" {
			req.ScanID = "scan-" + req.Domain
		}

		// create jobs for ALTERX Round 1
		jobsCreated := 0
		for i := 0; i < req.Chunks; i++ {
			values := map[string]interface{}{"scan_id": req.ScanID, "round": "ALTERX_R1", "domain": req.Domain, "chunk": i}
			if _, err := q.Add(context.Background(), "tasks:pending", values); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			jobsCreated++
		}
		scans[req.ScanID] = &ScanState{ID: req.ScanID, Domain: req.Domain, ChunkSize: req.Chunks, Round: "ALTERX_R1", JobsLeft: jobsCreated}
		c.JSON(http.StatusOK, gin.H{"scan_id": req.ScanID, "jobs": jobsCreated})
	})

	// POST /scan/wordlist - generate subdomain candidates via goaltdns, split and enqueue chunks for resolution
	r.POST("/scan/wordlist", func(c *gin.Context) {
		var req struct {
			Domain   string `json:"domain" binding:"required"`
			Wordlist string `json:"wordlist" binding:"required"` // local path or URL
			Chunks   int    `json:"chunks"`
			ScanID   string `json:"scan_id"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.Chunks <= 0 {
			req.Chunks = 4
		}
		if req.ScanID == "" {
			req.ScanID = "scan-" + req.Domain
		}

		// ensure wordlist is available locally
		wlPath := req.Wordlist
		if strings.HasPrefix(wlPath, "http://") || strings.HasPrefix(wlPath, "https://") {
			// download
			resp, err := http.Get(wlPath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to download wordlist: " + err.Error()})
				return
			}
			defer resp.Body.Close()
			b, _ := ioutil.ReadAll(resp.Body)
			tmp := filepath.Join(os.TempDir(), filepath.Base(wlPath))
			if err := ioutil.WriteFile(tmp, b, 0644); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write wordlist: " + err.Error()})
				return
			}
			wlPath = tmp
		}

		// run goaltdns to generate candidates
		candPath := filepath.Join(os.TempDir(), req.ScanID+".candidates.txt")
		// goaltdns usage: goaltdns -d example.com -w wordlist -o out.txt
		if _, err := tools.RunGoaltDNS("-d", req.Domain, "-w", wlPath, "-o", candPath); err != nil {
			// continue even if goaltdns fails, attempt to fallback by filtering the wordlist
			// try to copy original wordlist as candidates
			data, err2 := ioutil.ReadFile(wlPath)
			if err2 != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "goaltdns failed: " + err.Error() + "; fallback failed: " + err2.Error()})
				return
			}
			if err := ioutil.WriteFile(candPath, data, 0644); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed writing candidates fallback: " + err.Error()})
				return
			}
		}

		// split candidates into chunks
		data, err := ioutil.ReadFile(candPath)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed reading candidates: " + err.Error()})
			return
		}
		lines := make([]string, 0)
		for _, l := range strings.Split(string(data), "\n") {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			lines = append(lines, l)
		}
		if len(lines) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "no candidates generated"})
			return
		}
		// compute chunk sizes
		total := len(lines)
		per := (total + req.Chunks - 1) / req.Chunks
		// build chunks and push to workers using HTTP push
		jobsCreated := 0
		workers := reg.GetWorkers()
		if len(workers) == 0 {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "no workers available"})
			return
		}

		// prepare scan state and results set
		scans[req.ScanID] = &ScanState{ID: req.ScanID, Domain: req.Domain, ChunkSize: req.Chunks, Round: "RESOLVE_CHUNK", JobsLeft: 0}
		results[req.ScanID] = make(map[string]struct{})

		client := &http.Client{Timeout: 20 * time.Second}
		assigned := 0
		for i := 0; i < req.Chunks; i++ {
			start := i * per
			if start >= total {
				break
			}
			end := start + per
			if end > total {
				end = total
			}
			chunkLines := lines[start:end]
			content := strings.Join(chunkLines, "\n")

			// pick worker round-robin
			w := workers[assigned%len(workers)]
			assigned++

			// prepare payload
			payload := map[string]interface{}{"scan_id": req.ScanID, "chunk_index": i, "domain": req.Domain, "content": content}
			jb, _ := json.Marshal(payload)
			url := fmt.Sprintf("http://%s:8085/chunks/upload", w.IP)
			resp, err := client.Post(url, "application/json", bytes.NewReader(jb))
			if err != nil || resp.StatusCode != http.StatusOK {
				// fallback: enqueue to redis if push fails
				values := map[string]interface{}{"scan_id": req.ScanID, "round": "RESOLVE_CHUNK", "domain": req.Domain, "chunk_index": i, "total_chunks": req.Chunks, "words": content}
				if _, err := q.Add(context.Background(), "tasks:pending", values); err != nil {
					// if both fail, return error
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to push chunk and enqueue: " + err.Error()})
					return
				}
			} else {
				// accepted by worker -> count as job
				jobsCreated++
				scans[req.ScanID].JobsLeft++
			}
			if resp != nil {
				resp.Body.Close()
			}
		}

		// if nothing was uploaded (all fell back to redis), read pending tasks count
		if jobsCreated == 0 {
			// fallback: count tasks that were enqueued earlier
			// set JobsLeft to req.Chunks
			scans[req.ScanID].JobsLeft = req.Chunks
			jobsCreated = req.Chunks
		}

		// start a goroutine to poll workers for results of uploaded chunks
		go func(scanID string, totalChunks int) {
			client := &http.Client{Timeout: 10 * time.Second}
			fetched := 0
			// simple polling loop
			for fetched < totalChunks {
				for _, w := range reg.GetWorkers() {
					for ci := 0; ci < totalChunks; ci++ {
						if _, ok := results[scanID]; !ok {
							results[scanID] = make(map[string]struct{})
						}
						// skip if we already have this chunk result
						key := fmt.Sprintf("%s:%d", scanID, ci)
						if _, exists := results[scanID][key]; exists {
							continue
						}
						url := fmt.Sprintf("http://%s:8085/results/%s/%d.txt", w.IP, scanID, ci)
						resp, err := client.Get(url)
						if err != nil || resp.StatusCode != http.StatusOK {
							if resp != nil {
								resp.Body.Close()
							}
							continue
						}
						body, _ := ioutil.ReadAll(resp.Body)
						resp.Body.Close()
						// aggregate lines
						for _, line := range strings.Split(string(body), "\n") {
							line = strings.TrimSpace(line)
							if line == "" {
								continue
							}
							results[scanID][line] = struct{}{}
						}
						// mark chunk as fetched using synthetic key
						results[scanID][key] = struct{}{}
						fetched++
						// decrement jobs left
						if s, ok := scans[scanID]; ok {
							s.JobsLeft--
							if s.JobsLeft <= 0 {
								// write combined results
								outDir := "results"
								_ = os.MkdirAll(outDir, 0755)
								outPath := filepath.Join(outDir, scanID+".txt")
								uniq := make([]string, 0, len(results[scanID]))
								for k := range results[scanID] {
									if strings.Contains(k, ":") {
										continue
									}
									uniq = append(uniq, k)
								}
								_ = ioutil.WriteFile(outPath, []byte(strings.Join(uniq, "\n")+"\n"), 0644)
								if jb, err := json.Marshal(map[string]interface{}{"scan_id": scanID, "event": "scan_complete", "count": len(uniq)}); err == nil {
									hub.Broadcast(jb)
								}
								return
							}
						}
					}
				}
				time.Sleep(2 * time.Second)
			}
		}(req.ScanID, jobsCreated)

		c.JSON(http.StatusOK, gin.H{"scan_id": req.ScanID, "jobs": jobsCreated, "candidates": total})
	})

	// GET /job?worker_id=... - worker requests a job; uses XREADGROUP to read one message
	r.GET("/job", func(c *gin.Context) {
		workerID := c.Query("worker_id")
		if workerID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "worker_id required"})
			return
		}
		// read one message for this consumer
		msgs, err := q.ReadGroup(context.Background(), "tasks_group", workerID, []string{"tasks:pending", ">"}, 1, 1000)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if len(msgs) == 0 {
			c.Status(http.StatusNoContent)
			return
		}
		// return first message
		m := msgs[0]
		c.JSON(http.StatusOK, gin.H{"id": m.ID, "values": m.Values})
	})

	// POST /result - worker posts result; body: {id: <stream-id>, scan_id:, result: <any>}
	r.POST("/result", func(c *gin.Context) {
		var req struct {
			ID     string      `json:"id" binding:"required"`
			ScanID string      `json:"scan_id"`
			Result interface{} `json:"result"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// push raw result to results stream
		vals := map[string]interface{}{"job_id": req.ID, "scan_id": req.ScanID, "result": req.Result}
		if _, err := q.Add(context.Background(), "results:pending", vals); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		// acknowledge the job in tasks:pending
		if _, err := q.Ack(context.Background(), "tasks:pending", "tasks_group", req.ID); err != nil {
			// log but don't fail
		}

		// aggregate result into in-memory results set if applicable
		if req.ScanID != "" {
			// initialize set
			if _, ok := results[req.ScanID]; !ok {
				results[req.ScanID] = make(map[string]struct{})
			}
			// parse result if string of lines
			switch v := req.Result.(type) {
			case string:
				for _, line := range strings.Split(v, "\n") {
					line = strings.TrimSpace(line)
					if line == "" {
						continue
					}
					results[req.ScanID][line] = struct{}{}
				}
			case []interface{}:
				for _, item := range v {
					if s, ok := item.(string); ok {
						s = strings.TrimSpace(s)
						if s != "" {
							results[req.ScanID][s] = struct{}{}
						}
					}
				}
			case map[string]interface{}:
				// maybe structured; try to find a 'hosts' or 'results' key
				if rlist, ok := v["hosts"].([]interface{}); ok {
					for _, it := range rlist {
						if s, ok := it.(string); ok {
							results[req.ScanID][strings.TrimSpace(s)] = struct{}{}
						}
					}
				}
			default:
				// unknown format; ignore aggregation
			}

			// decrement jobs left if we know this scan
			if s, ok := scans[req.ScanID]; ok {
				s.JobsLeft--
				if s.JobsLeft <= 0 {
					// write combined results to file
					outDir := "results"
					_ = os.MkdirAll(outDir, 0755)
					outPath := filepath.Join(outDir, req.ScanID+".txt")
					// collect keys
					uniq := make([]string, 0, len(results[req.ScanID]))
					for k := range results[req.ScanID] {
						uniq = append(uniq, k)
					}
					// write file
					_ = ioutil.WriteFile(outPath, []byte(strings.Join(uniq, "\n")+"\n"), 0644)
					// broadcast event
					if jb, err := json.Marshal(map[string]interface{}{"scan_id": req.ScanID, "event": "scan_complete", "count": len(uniq)}); err == nil {
						hub.Broadcast(jb)
					}
				}
			}
		}

		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Worker registration
	r.POST("/register", func(c *gin.Context) {
		var w Worker
		if err := c.BindJSON(&w); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		id, err := reg.Register(&w)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": id})
	})

	// POST /fleet/event - receive progress events from fleet bootstrapping or workers
	r.POST("/fleet/event", func(c *gin.Context) {
		var ev map[string]interface{}
		if err := c.BindJSON(&ev); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// re-marshal and broadcast to dashboard hub
		if jb, err := json.Marshal(ev); err == nil {
			hub.Broadcast(jb)
		}
		c.JSON(http.StatusOK, gin.H{"status": "received"})
	})

	// POST /fleet/push-resolvers - download resolvers list and push to all workers
	r.POST("/fleet/push-resolvers", func(c *gin.Context) {
		var req struct {
			URL string `json:"url" binding:"required"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// download
		resp, err := http.Get(req.URL)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to download: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		b, _ := ioutil.ReadAll(resp.Body)

		client := &http.Client{Timeout: 10 * time.Second}
		workers := reg.GetWorkers()
		failed := make([]string, 0)
		for _, w := range workers {
			payload := map[string]string{"content": string(b)}
			jb, _ := json.Marshal(payload)
			url := fmt.Sprintf("http://%s:8085/resolvers/upload", w.IP)
			r2, err := client.Post(url, "application/json", bytes.NewReader(jb))
			if err != nil || r2.StatusCode != http.StatusOK {
				failed = append(failed, w.ID)
			}
			if r2 != nil {
				r2.Body.Close()
			}
		}
		if len(failed) > 0 {
			c.JSON(http.StatusOK, gin.H{"status": "partial", "failed": failed})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Heartbeat endpoint
	r.POST("/heartbeat", func(c *gin.Context) {
		var req struct {
			ID         string `json:"id"`
			Uptime     int64  `json:"uptime_seconds"`
			CurrentJob string `json:"current_job"`
			Status     string `json:"status"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := reg.Heartbeat(req.ID, req.Uptime, req.CurrentJob, req.Status); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.GET("/workers", func(c *gin.Context) {
		ws := reg.GetWorkers()
		c.JSON(http.StatusOK, ws)
	})

	r.GET("/workers/:id", func(c *gin.Context) {
		id := c.Param("id")
		if w, ok := reg.GetWorker(id); ok {
			c.JSON(http.StatusOK, w)
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	})

	return r
}
