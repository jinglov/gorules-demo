package main

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
	"github.com/jinglov/gorules-engine/processor"
	"github.com/jinglov/gorules-engine/ruler"
)

type ruleConfig struct {
	SendTo     string   `toml:"send_to" json:"send_to"`
	ReasonCode string   `toml:"reason_code" json:"reason_code"`
	ReasonExp  string   `toml:"reason_exp" json:"reason_exp,omitempty"`
	Filter     string   `toml:"filter" json:"filter"`
	Cid        string   `toml:"cid" json:"cid"`
	Data       []string `toml:"data" json:"data"`
	Output     []string `toml:"output" json:"output"`
	UniqueType string   `toml:"unique_type" json:"unique_type,omitempty"`
	Expire     int      `toml:"expire" json:"expire"`
}

type outputConfig struct {
	KeyType string `toml:"key_type" json:"key_type"`
	Exec    string `toml:"exec" json:"exec"`
}

type rulesConfig struct {
	Rules   []ruleConfig            `toml:"rules" json:"rules"`
	Outputs map[string]outputConfig `toml:"outputs" json:"outputs"`
}

func loadRules(path string) (*rulesConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	return parseRules(string(data))
}

func parseRules(text string) (*rulesConfig, error) {
	var cfg rulesConfig
	metadata, err := toml.Decode(text, &cfg)
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	if keys := metadata.Undecoded(); len(keys) != 0 {
		return nil, fmt.Errorf("unknown configuration fields: %v", keys)
	}
	if len(cfg.Rules) == 0 {
		return nil, fmt.Errorf("at least one rule is required")
	}
	for i, rule := range cfg.Rules {
		if rule.SendTo != "file" || rule.Filter == "" || rule.Cid == "" || (rule.ReasonCode == "" && rule.ReasonExp == "") {
			return nil, fmt.Errorf("rule %d requires send_to=file, filter, cid and a reason", i+1)
		}
		hasTask := false
		for _, field := range rule.Data {
			if field == "_task_id" {
				hasTask = true
			}
		}
		if !hasTask {
			return nil, fmt.Errorf("rule %d data must include _task_id", i+1)
		}
		if len(rule.Output) == 0 {
			return nil, fmt.Errorf("rule %d requires at least one output", i+1)
		}
		for _, key := range rule.Output {
			out, ok := cfg.Outputs[key]
			if !ok || out.KeyType == "" || out.Exec == "" {
				return nil, fmt.Errorf("rule %d references invalid output %q", i+1, key)
			}
		}
	}
	return &cfg, nil
}

func (c *rulesConfig) engineRules() []*ruler.Rule {
	rules := make([]*ruler.Rule, 0, len(c.Rules))
	for _, r := range c.Rules {
		rules = append(rules, &ruler.Rule{SendTo: r.SendTo, ReasonCode: r.ReasonCode, ReasonExp: r.ReasonExp, Filter: r.Filter, Cid: r.Cid, Data: r.Data, Output: r.Output, UniqueType: r.UniqueType, Expire: r.Expire})
	}
	return rules
}

func (c *rulesConfig) engineOutputs() map[string]*processor.OutputRule {
	outputs := make(map[string]*processor.OutputRule, len(c.Outputs))
	for key, out := range c.Outputs {
		outputs[key] = &processor.OutputRule{KeyType: out.KeyType, Exec: out.Exec}
	}
	return outputs
}
