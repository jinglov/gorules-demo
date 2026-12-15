// Package output contains demo implementations of engine output destinations.
package output

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	engineoutput "github.com/jinglov/gorules-engine/output"
)

// File appends one JSON object per line. The caller owns its lifecycle.
type File struct {
	mu   sync.Mutex
	file *os.File
	path string
}

var _ engineoutput.Output = (*File)(nil)

func NewFile(path string) (*File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, fmt.Errorf("open output file: %w", err)
	}
	return &File{file: file, path: path}, nil
}

// Send serializes writes from concurrent engine workers. It does not retry.
func (f *File) Send(data *engineoutput.OutputData) error {
	if data == nil {
		return fmt.Errorf("output data is nil")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.file == nil {
		return fmt.Errorf("output file is closed")
	}
	if err := json.NewEncoder(f.file).Encode(data); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

// Results returns the records written for one upload task.
func (f *File) Results(taskID string) ([]*engineoutput.OutputData, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, err := os.Open(f.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	results := make([]*engineoutput.OutputData, 0)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var result engineoutput.OutputData
		if err := json.Unmarshal(scanner.Bytes(), &result); err != nil {
			return nil, fmt.Errorf("read output: %w", err)
		}
		if result.Ext["_task_id"] == taskID {
			results = append(results, &result)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (f *File) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.file == nil {
		return nil
	}
	err := f.file.Close()
	f.file = nil
	return err
}
