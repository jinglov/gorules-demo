package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jinglov/gorules-engine/datasource"
)

type captureCalculator struct{ rows []map[string]string }

func (c *captureCalculator) ASyncCalculate(_ int64, fields map[string]string) error {
	copyFields := make(map[string]string, len(fields))
	for key, value := range fields {
		copyFields[key] = value
	}
	c.rows = append(c.rows, copyFields)
	return nil
}

func TestSubmitWithMappings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.csv")
	if err := os.WriteFile(path, []byte("event_user,event_result\nu1,failed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	calc := &captureCalculator{}
	s := &jobService{calc: calc, mappings: func() []*datasource.DataMapping {
		return []*datasource.DataMapping{{Source: "event_user", Destination: "user_id"}, {Source: "event_result", Destination: "status"}}
	}}
	if err := s.submit("task-1", path); err != nil {
		t.Fatal(err)
	}
	if len(calc.rows) != 1 || calc.rows[0]["user_id"] != "u1" || calc.rows[0]["status"] != "failed" || calc.rows[0]["_task_id"] != "task-1" {
		t.Fatalf("unexpected rows: %+v", calc.rows)
	}
	if _, exists := calc.rows[0]["event_user"]; exists {
		t.Fatal("source field should not be kept when mappings are configured")
	}
}
