package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinglov/gorules-demo/funcs"
	"github.com/jinglov/gorules-engine/rengine"
)

func TestValidateRules(t *testing.T) {
	data, err := os.ReadFile("rules.toml")
	if err != nil {
		t.Fatal(err)
	}
	e := rengine.NewFilterEngine("validate_demo", false, true)
	e.Register(funcs.IsHighRisk{})
	s := &ruleService{parser: e}
	for _, tc := range []struct {
		name, text string
		status     int
	}{
		{"valid", string(data), http.StatusOK},
		{"invalid function", strings.Replace(string(data), "ishighrisk", "missing", 1), http.StatusBadRequest},
		{"invalid syntax", string(data) + "\n[[", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.validate(w, httptest.NewRequest(http.MethodPost, "/rules/validate", strings.NewReader(tc.text)))
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestInvalidSubmissionDoesNotChangeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.toml")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &ruleService{path: path}
	w := httptest.NewRecorder()
	s.source(w, httptest.NewRequest(http.MethodPut, "/rules/source", strings.NewReader("invalid TOML [")))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("file changed: %q (%v)", data, err)
	}
}
