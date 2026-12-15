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
	"github.com/jinglov/gorules-engine/ruler"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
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
	re.StartSaver(nil, 1)
	re.StartRuler([]*ruler.Rule{{
		SendTo:     "file",
		ReasonCode: "HIGH_RISK",
		Filter:     "ishighrisk(getSrc('risk_level'))",
		Cid:        "'demo'",
		Data:       []string{"user_id", "risk_level", "_task_id"},
		Output:     []string{"user_id"},
		Expire:     -1, // Each upload can be evaluated independently.
	}}, 1)
	re.StartOutput(map[string]*processor.OutputRule{
		"user_id": {KeyType: "user", Exec: "getSrc('user_id')"},
	}, "memory", 1, &processor.PushConfig{})
	defer re.Exit()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	jobs := newJobService(re, fileOutput)
	mux.HandleFunc("/upload", jobs.upload)
	mux.HandleFunc("/jobs/", jobs.status)
	mux.HandleFunc("/", indexHandler)
	log.Print("demo listening on http://127.0.0.1:8080")
	if err := http.ListenAndServe("127.0.0.1:8080", mux); err != nil {
		log.Print(err)
	}
}
