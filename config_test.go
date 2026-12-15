package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRules(t *testing.T) {
	cfg, err := loadRules("rules.toml")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Rules) != 1 || cfg.Rules[0].ReasonCode != "HIGH_RISK" || cfg.engineOutputs()["user_id"].KeyType != "user" {
		t.Fatalf("unexpected configuration: %+v", cfg)
	}
	w := httptest.NewRecorder()
	(&ruleService{config: cfg}).current(w, httptest.NewRequest(http.MethodGet, "/rules", nil))
	var received rulesConfig
	if err := json.Unmarshal(w.Body.Bytes(), &received); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(received.Rules) != 1 || received.Rules[0].Filter != cfg.Rules[0].Filter {
		t.Fatalf("unexpected response: %s", w.Body.String())
	}
}

func TestLoadRulesRejectsInvalidConfig(t *testing.T) {
	cases := []string{
		"[[rules]]\nsend_to='file'\nfilter='x'\ncid='x'\nreason_code='x'\ndata=['user_id']\noutput=['id']\n[outputs.id]\nkey_type='user'\nexec='x'\n",
		"[[rules]]\nsend_to='file'\nfilter='x'\ncid='x'\nreason_code='x'\ndata=['_task_id']\noutput=['missing']\n",
		"[[rules]]\nsend_to='file'\nunknown='x'\n",
	}
	for i, content := range cases {
		path := filepath.Join(t.TempDir(), "rules.toml")
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadRules(path); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}
