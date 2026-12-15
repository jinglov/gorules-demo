package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	demooutput "github.com/jinglov/gorules-demo/output"
	"github.com/jinglov/gorules-engine/output"
)

type testCalculator struct{ out output.Output }

func (c testCalculator) ASyncCalculate(_ int64, fields map[string]string) error {
	if fields["risk_level"] != "high" {
		return nil
	}
	return c.out.Send(&output.OutputData{Key: fields["user_id"], Ext: map[string]string{"_task_id": fields["_task_id"]}})
}

func TestUpload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.jsonl")
	file, err := demooutput.NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	s := newJobService(testCalculator{out: file}, file)
	for _, tc := range []struct{ name, csv, status string }{
		{"valid", "user_id,risk_level\nu1,high\nu2,low\n", "submitted"},
		{"invalid row", "user_id,risk_level\nu1\n", "failed"},
		{"invalid header", "user_id,user_id\nu1,u2\n", "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "test.csv")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write([]byte(tc.csv)); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/upload", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			w := httptest.NewRecorder()
			s.upload(w, req)
			if w.Code != http.StatusAccepted {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			var task job
			if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				w = httptest.NewRecorder()
				s.status(w, httptest.NewRequest(http.MethodGet, "/jobs/"+task.ID, nil))
				if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil {
					t.Fatal(err)
				}
				if task.Status == "submitted" || task.Status == "failed" {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if task.Status != tc.status {
				t.Fatalf("unexpected task: %+v", task)
			}
			if tc.status == "submitted" && (len(task.Results) != 1 || task.Results[0].Key != "u1") {
				t.Fatalf("unexpected results: %+v", task.Results)
			}
		})
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved output.OutputData
	if err := json.Unmarshal(bytes.TrimSpace(data), &saved); err != nil || saved.Key != "u1" {
		t.Fatalf("unexpected saved output %q: %v", data, err)
	}
}

func TestUploadMethodAndSize(t *testing.T) {
	file, err := demooutput.NewFile(filepath.Join(t.TempDir(), "results.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	s := newJobService(testCalculator{out: file}, file)
	w := httptest.NewRecorder()
	s.upload(w, httptest.NewRequest(http.MethodGet, "/upload", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "large.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), maxUploadSize+1)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w = httptest.NewRecorder()
	s.upload(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
}
