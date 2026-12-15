package decode

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	enginedecode "github.com/jinglov/gorules-engine/decode"
)

// CSV decodes single-line CSV records using the initialized header.
type CSV struct {
	header []string
}

var _ enginedecode.Decoder = (*CSV)(nil)

func (d *CSV) InitHeader(data []byte) error {
	header, err := readRecord(data)
	if err != nil {
		return fmt.Errorf("parse CSV header: %w", err)
	}
	seen := make(map[string]bool, len(header))
	for _, name := range header {
		if name == "" || seen[name] {
			return fmt.Errorf("empty or duplicate CSV header: %q", name)
		}
		seen[name] = true
	}
	d.header = header
	return nil
}

func (d *CSV) DecodeReportFromByte(fields map[string]string, data []byte) (int64, error) {
	if len(d.header) == 0 {
		return 0, fmt.Errorf("CSV header is not initialized")
	}
	row, err := readRecord(data)
	if err != nil {
		return 0, fmt.Errorf("parse CSV row: %w", err)
	}
	if len(row) != len(d.header) {
		return 0, fmt.Errorf("CSV row has %d fields, expected %d", len(row), len(d.header))
	}
	for i, name := range d.header {
		fields[name] = row[i]
	}
	return time.Now().Unix(), nil
}

func readRecord(data []byte) ([]string, error) {
	reader := csv.NewReader(strings.NewReader(string(data)))
	record, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if _, err := reader.Read(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple CSV records")
		}
		return nil, err
	}
	return record, nil
}
