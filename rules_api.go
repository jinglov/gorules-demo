package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	engine "github.com/jinglov/gorules-engine"
	"github.com/jinglov/gorules-engine/datasource"
	"github.com/jinglov/gorules-engine/processor"
	"github.com/jinglov/gorules-engine/rengine"
)

const maxRulesSize = 1 << 20

type ruleService struct {
	mu          sync.Mutex
	path        string
	config      *rulesConfig
	engine      *engine.RulesEngine
	parser      *rengine.Engine
	saverFilter *rengine.Engine
	saverExec   *rengine.Engine
}

func (s *ruleService) parse(text string) (cfg *rulesConfig, err error) {
	// The engine parser can panic on some malformed expressions; validation
	// must report invalid input without terminating the demo server.
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("invalid expression: %v", recovered)
			cfg = nil
		}
	}()
	cfg, err = parseRules(text)
	if err != nil {
		return nil, err
	}
	for i, saver := range cfg.Savers {
		if s.saverFilter == nil || s.saverExec == nil {
			return nil, fmt.Errorf("saver engines are not configured")
		}
		if _, err := rengine.NewPrule(s.saverFilter, []byte(saver.Filter)); err != nil {
			return nil, fmt.Errorf("saver %d filter: %w", i+1, err)
		}
		if _, err := rengine.NewPrule(s.saverExec, []byte(saver.Exec)); err != nil {
			return nil, fmt.Errorf("saver %d exec: %w", i+1, err)
		}
	}
	for i, rule := range cfg.Rules {
		for _, expr := range []struct{ name, value string }{{"filter", rule.Filter}, {"cid", rule.Cid}, {"reason_exp", rule.ReasonExp}} {
			if expr.value == "" {
				continue
			}
			if _, err := rengine.NewPrule(s.parser, []byte(expr.value)); err != nil {
				return nil, fmt.Errorf("rule %d %s: %w", i+1, expr.name, err)
			}
		}
	}
	for name, out := range cfg.Outputs {
		if out.KeyType == "" || out.Exec == "" {
			return nil, fmt.Errorf("invalid output %q", name)
		}
		if _, err := rengine.NewPrule(s.parser, []byte(out.Exec)); err != nil {
			return nil, fmt.Errorf("output %q: %w", name, err)
		}
	}
	return cfg, nil
}

func (s *ruleService) mappings() []*datasource.DataMapping {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config.engineMappings()
}

func (s *ruleService) current(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", 405)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.config)
}

func (s *ruleService) source(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		defer s.mu.Unlock()
		data, err := os.ReadFile(s.path)
		if err != nil {
			http.Error(w, "cannot read rules", 500)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(data)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", 405)
		return
	}
	text, ok := readRulesBody(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.parse(text)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if err := saveRules(s.path, []byte(text)); err != nil {
		http.Error(w, "cannot save rules", 500)
		return
	}
	// Expressions have been parsed above, so the engine can load the new config.
	if n := s.engine.StartSaver(cfg.engineSavers(), 1); n != len(cfg.Savers) {
		http.Error(w, "failed to load savers", 500)
		return
	}
	if n := s.engine.StartOutput(cfg.engineOutputs(), "memory", 1, &processor.PushConfig{}); n != len(cfg.Outputs) {
		http.Error(w, "failed to load outputs", 500)
		return
	}
	if n := s.engine.StartRuler(cfg.engineRules(), 1); n != len(cfg.Rules) {
		http.Error(w, "failed to load rules", 500)
		return
	}
	s.config = cfg
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (s *ruleService) validate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", 405)
		return
	}
	text, ok := readRulesBody(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.parse(text); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"valid":true}`)
}

func readRulesBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRulesSize))
	if err != nil {
		http.Error(w, "cannot read rules or rules exceed size limit", http.StatusRequestEntityTooLarge)
		return "", false
	}
	return string(data), true
}

func saveRules(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rules-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
