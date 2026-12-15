package output

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	engineoutput "github.com/jinglov/gorules-engine/output"
)

func TestFileOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.jsonl")
	f, err := NewFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Send(nil); err == nil {
		t.Fatal("nil data accepted")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f.Send(&engineoutput.OutputData{Key: "user"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Send(&engineoutput.OutputData{}); err == nil {
		t.Fatal("send after close succeeded")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	s := bufio.NewScanner(file)
	count := 0
	for s.Scan() {
		var data engineoutput.OutputData
		if err := json.Unmarshal(s.Bytes(), &data); err != nil || data.Key != "user" {
			t.Fatalf("invalid row: %s, %v", s.Text(), err)
		}
		count++
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 20 {
		t.Fatalf("got %d rows", count)
	}
}
