package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"

	demosource "github.com/jinglov/gorules-demo/datasource"
	demodecode "github.com/jinglov/gorules-demo/decode"
	"github.com/jinglov/gorules-engine/channel"
	"github.com/jinglov/gorules-engine/datasource"
	"github.com/jinglov/gorules-engine/output"
)

const maxUploadSize = 8 << 20
const maxJobs = 100

type calculator interface {
	ASyncCalculate(int64, map[string]string) error
}

type job struct {
	ID      string               `json:"id"`
	Status  string               `json:"status"`
	Results []*output.OutputData `json:"results,omitempty"`
	Error   string               `json:"error,omitempty"`
}
type work struct{ id, path string }
type resultReader interface {
	Results(string) ([]*output.OutputData, error)
}

type jobService struct {
	calc     calculator
	out      resultReader
	mappings func() []*datasource.DataMapping
	mu       sync.Mutex
	jobs     map[string]job
	queue    chan work
}

func newJobService(calc calculator, out resultReader) *jobService {
	s := &jobService{calc: calc, out: out, jobs: make(map[string]job), queue: make(chan work, 16)}
	go s.run()
	return s
}

func (s *jobService) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid multipart upload", http.StatusBadRequest)
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file field is required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	tmp, err := os.CreateTemp("", "gorules-demo-*.csv")
	if err != nil {
		http.Error(w, "cannot create temporary file", http.StatusInternalServerError)
		return
	}
	path := tmp.Name()
	if _, err = io.Copy(tmp, file); err != nil {
		tmp.Close()
		os.Remove(path)
		http.Error(w, "cannot save upload", http.StatusInternalServerError)
		return
	}
	if err = tmp.Close(); err != nil {
		os.Remove(path)
		http.Error(w, "cannot save upload", http.StatusInternalServerError)
		return
	}
	var idBytes [16]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		os.Remove(path)
		http.Error(w, "cannot create task", http.StatusInternalServerError)
		return
	}
	id := hex.EncodeToString(idBytes[:])
	s.mu.Lock()
	if len(s.jobs) >= maxJobs {
		for key, j := range s.jobs {
			if j.Status == "submitted" || j.Status == "failed" {
				delete(s.jobs, key)
				break
			}
		}
	}
	if len(s.jobs) >= maxJobs {
		s.mu.Unlock()
		os.Remove(path)
		http.Error(w, "too many tasks", http.StatusServiceUnavailable)
		return
	}
	s.jobs[id] = job{ID: id, Status: "queued"}
	select {
	case s.queue <- work{id, path}:
		s.mu.Unlock()
	default:
		delete(s.jobs, id)
		s.mu.Unlock()
		os.Remove(path)
		http.Error(w, "task queue full", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(job{ID: id, Status: "queued"})
}

func (s *jobService) status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/jobs/")
	s.mu.Lock()
	j, ok := s.jobs[id]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	results, err := s.out.Results(id)
	if err != nil {
		http.Error(w, "cannot read output", http.StatusInternalServerError)
		return
	}
	j.Results = results
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(j)
}

func (s *jobService) run() {
	for task := range s.queue {
		s.mu.Lock()
		s.jobs[task.id] = job{ID: task.id, Status: "running"}
		s.mu.Unlock()
		err := s.submit(task.id, task.path)
		os.Remove(task.path)
		j := job{ID: task.id, Status: "submitted"}
		if err != nil {
			j.Status = "failed"
			j.Error = err.Error()
		}
		s.mu.Lock()
		s.jobs[task.id] = j
		s.mu.Unlock()
	}
}

func (s *jobService) submit(id, path string) error {
	source := &demosource.File{Path: path, Decoder: &demodecode.CSV{}}
	input := channel.NewChannel("demo_file", 16, 0, 0)
	var mapping []*datasource.DataMapping
	if s.mappings != nil {
		mapping = s.mappings()
	}
	if err := source.Start(input, mapping); err != nil {
		return fmt.Errorf("invalid file: %w", err)
	}
	defer source.Stop()
	for msg := range input.IChan {
		msg.Data["_task_id"] = id
		err := s.calc.ASyncCalculate(msg.TimeStamp, msg.Data)
		input.Pool.Put(msg)
		if err != nil {
			return fmt.Errorf("submit record: %w", err)
		}
	}
	if err := <-source.Errors; err != nil {
		return fmt.Errorf("invalid file: %w", err)
	}
	return nil
}
