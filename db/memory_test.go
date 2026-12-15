package db

import (
	"testing"
	"time"

	enginedb "github.com/jinglov/gorules-engine/db"
)

func TestMemory(t *testing.T) {
	m := &Memory{}
	m.Init(enginedb.DBConf{})
	if !m.SetNx("key", "1", 1) || m.SetNx("key", "2", 1) || m.Add("key", 2, 1) != 3 || m.Get("key") != "3" {
		t.Fatal("scalar operations failed")
	}
	if m.AppendList("list", "a", 1) != 1 || m.AppendList("list", "a", 1) != 0 || m.AppendList("list", "b", 1) != 2 || m.GetListLen("list") != 2 {
		t.Fatal("list operations failed")
	}
	if !m.UniqueOutput(1, "day", "cid", "type", "key", "reason") || m.UniqueOutput(1, "day", "cid", "type", "key", "reason") {
		t.Fatal("deduplication failed")
	}
	time.Sleep(1100 * time.Millisecond)
	if m.Get("key") != "" || m.GetListLen("list") != 0 || !m.UniqueOutput(1, "day", "cid", "type", "key", "reason") {
		t.Fatal("expiry failed")
	}
}
