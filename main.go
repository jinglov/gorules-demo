// The demo evaluates an event from a custom data source without external services.
package main

import (
	"encoding/json"
	"log"
	"os"

	demosource "github.com/jinglov/gorules-demo/datasource"
	demodb "github.com/jinglov/gorules-demo/db"
	demodecode "github.com/jinglov/gorules-demo/decode"
	"github.com/jinglov/gorules-demo/funcs"
	engine "github.com/jinglov/gorules-engine"
	"github.com/jinglov/gorules-engine/channel"
	"github.com/jinglov/gorules-engine/datasource"
	"github.com/jinglov/gorules-engine/db"
	"github.com/jinglov/gorules-engine/decode"
	"github.com/jinglov/gorules-engine/output"
	"github.com/jinglov/gorules-engine/rengine"
	"github.com/jinglov/gorules-engine/ruler"
)

func main() {
	db.RegisterDb("memory", &demodb.Memory{})
	db.InitDB(db.DBConf{ListDefault: "memory", RowDefault: "memory", DuplicateDefault: "memory"})
	defer db.Stop()
	saverFilter := rengine.NewFilterEngine("demo_saver", false, true)
	saverExec := rengine.NewExecEngine("demo_exec", true)
	ruleEngine := rengine.NewFilterEngine("demo_rule", true, true)
	ruleEngine.Register(funcs.IsHighRisk{})
	csvDecoder := &demodecode.CSV{}
	decode.RegisterDecoder("csv", csvDecoder)
	re := engine.NewRulesEngine("demo", saverFilter, saverExec, ruleEngine, 16, 16, 16)

	// An empty mapping preserves the input field names; no Kafka source is started.
	if err := re.StartSource(nil, []*datasource.DataMapping{}); err != nil {
		log.Fatal(err)
	}
	re.StartSaver(nil, 1)
	re.StartRuler([]*ruler.Rule{{
		ReasonCode: "HIGH_RISK",
		Filter:     "ishighrisk(getSrc('risk_level'))",
		Cid:        "'demo'",
		Data:       []string{"user_id", "risk_level"},
		Output:     []string{"user_id"},
		Expire:     60,
	}}, 1)
	re.StartOutput(map[string]*output.OutputRule{
		"user_id": {KeyType: "user", Exec: "getSrc('user_id')"},
	}, "memory", 1, &output.PushConfig{})
	defer re.Exit()

	// StartSource only constructs built-in Kafka sources. Until it supports
	// injection, run the custom source separately and pass its event to the engine.
	source := &demosource.File{Path: "data.csv", Decoder: csvDecoder}
	input := channel.NewChannel("demo_source", 1, 1, 1)
	if err := source.Start(input, nil); err != nil {
		log.Fatal(err)
	}
	defer source.Stop()
	defer source.Destory()
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	for msg := range input.IChan {
		results, err := re.SyncCalculate(msg.TimeStamp, msg.Data)
		input.Pool.Put(msg)
		if err != nil {
			log.Fatal(err)
		}
		if err := encoder.Encode(results); err != nil {
			log.Fatal(err)
		}
	}
	if err := <-source.Errors; err != nil {
		log.Fatal(err)
	}
}
