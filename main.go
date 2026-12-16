// The demo exposes an HTTP endpoint for evaluating CSV files and Prometheus metrics.
package main

import (
	"log"
	"net/http"

	demodb "github.com/jinglov/gorules-demo/db"
	"github.com/jinglov/gorules-demo/funcs"
	demooutput "github.com/jinglov/gorules-demo/output"
	engine "github.com/jinglov/gorules-engine"
	"github.com/jinglov/gorules-engine/datasource"
	"github.com/jinglov/gorules-engine/db"
	"github.com/jinglov/gorules-engine/output"
	"github.com/jinglov/gorules-engine/processor"
	"github.com/jinglov/gorules-engine/rengine"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	config, err := loadRules("rules.toml")
	if err != nil {
		log.Fatal(err)
	}
	fileOutput, err := demooutput.NewFile("results.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	defer fileOutput.Close()
	if err := output.Register("file", fileOutput); err != nil {
		log.Fatal(err)
	}
	db.RegisterDb("memory", &demodb.Memory{})
	db.InitDB(db.DBConf{ListDefault: "memory", RowDefault: "memory", DuplicateDefault: "memory"})
	defer db.Stop()

	saverFilter := rengine.NewFilterEngine("demo_saver", false, true)
	saverExec := rengine.NewExecEngine("demo_exec", true)
	ruleEngine := rengine.NewFilterEngine("demo_rule", true, true)
	ruleEngine.Register(funcs.IsHighRisk{})
	re := engine.NewRulesEngine("demo", saverFilter, saverExec, ruleEngine, 16, 16, 16)
	if err := re.StartSource(nil, []*datasource.DataMapping{}); err != nil {
		log.Fatal(err)
	}
	if n := re.StartSaver(config.engineSavers(), 1); n != len(config.Savers) {
		log.Fatalf("loaded %d of %d savers", n, len(config.Savers))
	}
	if n := re.StartRuler(config.engineRules(), 1); n != len(config.Rules) {
		log.Fatalf("loaded %d of %d rules", n, len(config.Rules))
	}
	if n := re.StartOutput(config.engineOutputs(), "memory", 1, &processor.PushConfig{}); n != len(config.Outputs) {
		log.Fatalf("loaded %d of %d outputs", n, len(config.Outputs))
	}
	defer re.Exit()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	rules := &ruleService{path: "rules.toml", config: config, engine: re, parser: ruleEngine, saverFilter: saverFilter, saverExec: saverExec}
	jobs := newJobService(re, fileOutput)
	jobs.mappings = rules.mappings
	mux.HandleFunc("/upload", jobs.upload)
	mux.HandleFunc("/jobs/", jobs.status)
	mux.HandleFunc("/rules", rules.current)
	mux.HandleFunc("/rules/source", rules.source)
	mux.HandleFunc("/rules/validate", rules.validate)
	mux.HandleFunc("/", indexHandler)
	log.Print("demo listening on http://127.0.0.1:8080")
	if err := http.ListenAndServe("127.0.0.1:8080", mux); err != nil {
		log.Print(err)
	}
}
