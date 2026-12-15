package datasource

import (
	"bufio"
	"fmt"
	"os"
	"sync"

	"github.com/jinglov/gorules-engine/channel"
	enginesource "github.com/jinglov/gorules-engine/datasource"
	"github.com/jinglov/gorules-engine/decode"
)

// HeaderDecoder initializes a decoder using the first line of a file.
type HeaderDecoder interface {
	decode.Decoder
	InitHeader([]byte) error
}

// File reads a header followed by one record per line.
type File struct {
	Path    string
	Decoder HeaderDecoder
	Errors  chan error
	stop    chan struct{}
	once    sync.Once
	wg      sync.WaitGroup
}

var _ enginesource.DataSource = (*File)(nil)

// Start owns and closes ch.IChan after reading the file. Call it once per File.
func (s *File) Start(ch *channel.Channel, mapping []*enginesource.DataMapping) error {
	if ch == nil || ch.IChan == nil || s.Decoder == nil {
		return fmt.Errorf("channel and decoder are required")
	}
	file, err := os.Open(s.Path)
	if err != nil {
		return err
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	if !scanner.Scan() {
		file.Close()
		if err := scanner.Err(); err != nil {
			return fmt.Errorf("read header: %w", err)
		}
		return fmt.Errorf("file has no header")
	}
	if err := s.Decoder.InitHeader(scanner.Bytes()); err != nil {
		file.Close()
		return err
	}
	s.stop = make(chan struct{})
	s.Errors = make(chan error, 1)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer file.Close()
		defer close(ch.IChan)
		defer close(s.Errors)
		line := 1
		for scanner.Scan() {
			line++
			fields := make(map[string]string)
			timestamp, err := s.Decoder.DecodeReportFromByte(fields, scanner.Bytes())
			if err != nil {
				s.Errors <- fmt.Errorf("line %d: %w", line, err)
				return
			}
			msg := ch.Pool.Get()
			if err := enginesource.DoMapping(timestamp, fields, mapping, msg); err != nil {
				ch.Pool.Put(msg)
				s.Errors <- err
				return
			}
			select {
			case ch.IChan <- msg:
			case <-s.stop:
				ch.Pool.Put(msg)
				return
			}
		}
		if err := scanner.Err(); err != nil {
			s.Errors <- fmt.Errorf("read file: %w", err)
		}
	}()
	return nil
}

func (s *File) Stop() {
	if s.stop != nil {
		s.once.Do(func() { close(s.stop) })
		s.wg.Wait()
	}
}

func (s *File) Destory() { s.Stop() }
