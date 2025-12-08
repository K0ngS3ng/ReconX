package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yourname/reconx/internal/tools"
)

// scanOnce runs a simple scan pipeline for the given domain using available tools.
func scanOnce(ctx context.Context, domain string) error {
	log.Printf("worker: starting scan for %s", domain)

	workDir := "/root/reconx-work"
	_ = os.MkdirAll(workDir, 0755)

	// subfinder (enumeration)
	subfinderOutput := filepath.Join(workDir, fmt.Sprintf("subfinder_%s.txt", strings.ReplaceAll(domain, ".", "_")))
	if _, err := os.Stat(subfinderOutput); os.IsNotExist(err) {
		log.Println("worker: running subfinder (if available)")
		if res, err := tools.RunSubfinder("-d", domain, "-o", subfinderOutput); err != nil {
			log.Printf("worker: subfinder failed: %v (output: %s)", err, res.Stdout)
		} else {
			log.Printf("worker: subfinder wrote %s", subfinderOutput)
		}
	}

	// puredns (resolve)
	purednsOutput := filepath.Join(workDir, fmt.Sprintf("puredns_%s.txt", strings.ReplaceAll(domain, ".", "_")))
	if _, err := os.Stat(purednsOutput); os.IsNotExist(err) {
		// try to resolve using puredns from subfinder output if available
		if _, err := os.Stat(subfinderOutput); err == nil {
			log.Println("worker: running puredns (if available)")
			if res, err := tools.RunPureDNS("resolve", "-r", "/etc/resolv.conf", "-w", purednsOutput, "-l", subfinderOutput); err != nil {
				log.Printf("worker: puredns failed: %v (output: %s)", err, res.Stdout)
			} else {
				log.Printf("worker: puredns wrote %s", purednsOutput)
			}
		}
	}

	// massdns (fast resolution)
	massdnsOutput := filepath.Join(workDir, fmt.Sprintf("massdns_%s.txt", strings.ReplaceAll(domain, ".", "_")))
	if _, err := os.Stat(massdnsOutput); os.IsNotExist(err) {
		// massdns expects a wordlist file; use puredns output if present
		if _, err := os.Stat(purednsOutput); err == nil {
			log.Println("worker: running massdns (if available)")
			// massdns typical invocation: massdns -r resolvers.txt -o S -w out.txt list.txt
			// We don't ship resolvers.txt; attempt a basic invocation
			if res, err := tools.RunMassDNS("-o", "S", "-w", massdnsOutput, purednsOutput); err != nil {
				log.Printf("worker: massdns failed: %v (output: %s)", err, res.Stdout)
			} else {
				log.Printf("worker: massdns wrote %s", massdnsOutput)
			}
		}
	}

	log.Printf("worker: scan finished for %s", domain)
	return nil
}

// RunAgent runs the worker agent. If environment variable TARGET_DOMAIN is set,
// the agent will perform a single scan of that domain and exit. Otherwise it
// runs a heartbeat loop (previous behavior).
func RunAgent() {
	log.Println("worker: starting agent")
	ctx := context.Background()

	master := os.Getenv("MASTER_ADDR")
	if master == "" {
		master = "http://localhost:9080"
	}

	// If TARGET_DOMAIN is set, run a single scan and exit (useful for debugging)
	if d := os.Getenv("TARGET_DOMAIN"); d != "" {
		if err := scanOnce(ctx, d); err != nil {
			log.Printf("worker: scan error: %v", err)
			os.Exit(1)
		}
		return
	}

	// Register with master
	wid, err := registerWithMaster(master)
	if err != nil {
		log.Printf("worker: failed to register with master: %v", err)
	} else {
		log.Printf("worker: registered with master as %s", wid)
	}

	// start simple HTTP file server for chunk uploads / results
	go func() {
		addr := ":8085"
		http.HandleFunc("/chunks/upload", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			var req struct {
				ScanID     string `json:"scan_id"`
				ChunkIndex int    `json:"chunk_index"`
				Domain     string `json:"domain"`
				Content    string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			baseDir := "/var/reconx"
			chunksDir := filepath.Join(baseDir, "chunks", req.ScanID)
			resultsDir := filepath.Join(baseDir, "results", req.ScanID)
			_ = os.MkdirAll(chunksDir, 0755)
			_ = os.MkdirAll(resultsDir, 0755)
			chunkPath := filepath.Join(chunksDir, fmt.Sprintf("chunk_%d.txt", req.ChunkIndex))
			_ = ioutil.WriteFile(chunkPath, []byte(req.Content), 0644)

			// prepare fqdn input for resolver
			tmpIn := filepath.Join(os.TempDir(), fmt.Sprintf("chunk_in_%s_%d.txt", req.ScanID, req.ChunkIndex))
			tmpOut := filepath.Join(os.TempDir(), fmt.Sprintf("chunk_out_%s_%d.txt", req.ScanID, req.ChunkIndex))
			parts := strings.Split(req.Content, "\n")
			buf := bytes.NewBuffer(nil)
			for _, wline := range parts {
				wline = strings.TrimSpace(wline)
				if wline == "" {
					continue
				}
				if strings.Contains(wline, ".") {
					buf.WriteString(wline)
				} else {
					buf.WriteString(wline + "." + req.Domain)
				}
				buf.WriteString("\n")
			}
			_ = ioutil.WriteFile(tmpIn, buf.Bytes(), 0644)

			// run puredns to resolve
			log.Printf("worker: HTTP-upload: resolving chunk %s/%d", req.ScanID, req.ChunkIndex)
			if res, err := tools.RunPureDNS("resolve", "-r", "/etc/resolv.conf", "-w", tmpOut, tmpIn); err != nil {
				log.Printf("worker: puredns failed: %v (out: %s)", err, res.Stdout)
				http.Error(w, "puredns failed", http.StatusInternalServerError)
				return
			}
			// persist result to results dir
			outB, _ := ioutil.ReadFile(tmpOut)
			resPath := filepath.Join(resultsDir, fmt.Sprintf("%d.txt", req.ChunkIndex))
			_ = ioutil.WriteFile(resPath, outB, 0644)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		})

		http.HandleFunc("/resolvers/upload", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			var req struct {
				Content string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			path := "/etc/reconx"
			_ = os.MkdirAll(path, 0755)
			_ = ioutil.WriteFile(filepath.Join(path, "resolvers.txt"), []byte(req.Content), 0644)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		})

		http.HandleFunc("/results/", func(w http.ResponseWriter, r *http.Request) {
			// expected path: /results/<scan_id>/<chunk_index>.txt
			p := strings.TrimPrefix(r.URL.Path, "/results/")
			parts := strings.Split(p, "/")
			if len(parts) != 2 {
				http.Error(w, "bad path", http.StatusBadRequest)
				return
			}
			scanID := parts[0]
			fname := parts[1]
			fp := filepath.Join("/var/reconx/results", scanID, fname)
			if _, err := os.Stat(fp); os.IsNotExist(err) {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, fp)
		})

		log.Printf("worker: starting HTTP server %s", addr)
		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Printf("worker: http server stopped: %v", err)
		}
	}()

	// start heartbeat goroutine
	stopCh := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		start := time.Now()
		for {
			select {
			case <-ticker.C:
				uptime := int64(time.Since(start).Seconds())
				_ = sendHeartbeat(master, wid, uptime, "idle")
			case <-stopCh:
				return
			}
		}
	}()

	// Poll for jobs
	for {
		job, err := pollJob(master, wid)
		if err != nil {
			log.Printf("worker: job poll error: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		if job == nil {
			// no job
			time.Sleep(1 * time.Second)
			continue
		}

		// mark current job in heartbeat
		_ = sendHeartbeat(master, wid, 0, fmt.Sprintf("working:%s", job.ID))

		// execute job (expecting domain); if 'words' provided, resolve those
		domain, _ := job.Values["domain"].(string)
		scanID, _ := job.Values["scan_id"].(string)
		log.Printf("worker: received job %s domain=%s", job.ID, domain)

		if wordsRaw, ok := job.Values["words"].(string); ok && wordsRaw != "" {
			// write words to a temp file and resolve
			tmpIn := filepath.Join(os.TempDir(), fmt.Sprintf("chunk_%s.txt", job.ID))
			tmpOut := filepath.Join(os.TempDir(), fmt.Sprintf("chunk_%s.out.txt", job.ID))
			// prepare fqdn lines
			parts := strings.Split(wordsRaw, "\n")
			buf := bytes.NewBuffer(nil)
			for _, w := range parts {
				w = strings.TrimSpace(w)
				if w == "" {
					continue
				}
				if strings.Contains(w, ".") {
					buf.WriteString(w)
				} else {
					buf.WriteString(w + "." + domain)
				}
				buf.WriteString("\n")
			}
			_ = ioutil.WriteFile(tmpIn, buf.Bytes(), 0644)
			// run puredns to resolve the list
			log.Printf("worker: resolving chunk with puredns, input=%s output=%s", tmpIn, tmpOut)
			if res, err := tools.RunPureDNS("resolve", "-r", "/etc/resolv.conf", "-w", tmpOut, tmpIn); err != nil {
				log.Printf("worker: puredns failed: %v (output: %s)", err, res.Stdout)
			}
			// read output
			outBytes, _ := ioutil.ReadFile(tmpOut)
			resultStr := string(outBytes)
			sendResult(master, job.ID, scanID, resultStr)
		} else {
			// fallback: run a normal scanOnce for the domain
			if domain != "" {
				_ = scanOnce(ctx, domain)
			}
			// report simple completion
			res := map[string]string{"status": "ok", "note": "scan complete"}
			sendResult(master, job.ID, scanID, res)
		}

		// small delay before next poll
		time.Sleep(500 * time.Millisecond)
	}
}

// jobMessage is a simplified representation of a job from master
type jobMessage struct {
	ID     string                 `json:"id"`
	Values map[string]interface{} `json:"values"`
}

func registerWithMaster(master string) (string, error) {
	// Build minimal metadata
	h, _ := os.Hostname()
	cpu := runtime.NumCPU()
	w := map[string]interface{}{"ip": "", "id": "", "hostname": h, "cpu": cpu}
	b, _ := json.Marshal(w)
	resp, err := http.Post(fmt.Sprintf("%s/register", master), "application/json", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := ioutil.ReadAll(resp.Body)
		return "", fmt.Errorf("register failed: %s", string(body))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func sendHeartbeat(master, id string, uptime int64, status string) error {
	if id == "" {
		return nil
	}
	payload := map[string]interface{}{"id": id, "uptime_seconds": uptime, "current_job": status, "status": "ok"}
	b, _ := json.Marshal(payload)
	_, err := http.Post(fmt.Sprintf("%s/heartbeat", master), "application/json", bytes.NewReader(b))
	return err
}

func pollJob(master, workerID string) (*jobMessage, error) {
	if workerID == "" {
		return nil, nil
	}
	url := fmt.Sprintf("%s/job?worker_id=%s", master, workerID)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode != 200 {
		body, _ := ioutil.ReadAll(resp.Body)
		return nil, fmt.Errorf("job poll returned %d: %s", resp.StatusCode, string(body))
	}
	var jm jobMessage
	if err := json.NewDecoder(resp.Body).Decode(&jm); err != nil {
		return nil, err
	}
	return &jm, nil
}

func sendResult(master, jobID, scanID string, result interface{}) error {
	payload := map[string]interface{}{"id": jobID, "scan_id": scanID, "result": result}
	b, _ := json.Marshal(payload)
	_, err := http.Post(fmt.Sprintf("%s/result", master), "application/json", bytes.NewReader(b))
	return err
}
