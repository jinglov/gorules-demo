package db

import (
	"encoding/json"
	"strconv"
	"sync"
	"time"

	enginedb "github.com/jinglov/gorules-engine/db"
)

type entry struct {
	value   string
	items   map[string]struct{}
	expires time.Time
}

// Memory is a process-local store. Data is lost when the process exits.
type Memory struct {
	mu   sync.Mutex
	data map[string]*entry
}

var _ enginedb.DB = (*Memory)(nil)

func (m *Memory) Init(_ enginedb.DBConf) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = make(map[string]*entry)
	return true
}

func (m *Memory) Stop() {}

func expiry(seconds int) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Now().Add(time.Duration(seconds) * time.Second)
}

// get must be called with m.mu held.
func (m *Memory) get(key string) *entry {
	e := m.data[key]
	if e != nil && !e.expires.IsZero() && !time.Now().Before(e.expires) {
		delete(m.data, key)
		return nil
	}
	return e
}

func (m *Memory) AppendList(key, value string, exp int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		e = &entry{items: make(map[string]struct{}), expires: expiry(exp)}
		m.data[key] = e
	}
	if e.items == nil {
		return 0
	}
	if _, exists := e.items[value]; exists {
		return 0
	}
	e.items[value] = struct{}{}
	return len(e.items)
}

func (m *Memory) GetList(key string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		return nil
	}
	items := make([]string, 0, len(e.items))
	for item := range e.items {
		items = append(items, item)
	}
	return items
}

func (m *Memory) GetListLen(key string) int { return len(m.GetList(key)) }

func (m *Memory) Set(key, value string, exp int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = &entry{value: value, expires: expiry(exp)}
	return 1
}

func (m *Memory) SetNx(key, value string, exp int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.get(key) != nil {
		return false
	}
	m.data[key] = &entry{value: value, expires: expiry(exp)}
	return true
}

func (m *Memory) Add(key string, value, exp int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		e = &entry{value: "0", expires: expiry(exp)}
		m.data[key] = e
	}
	if e.items != nil {
		return 0
	}
	n, err := strconv.Atoi(e.value)
	if err != nil {
		return 0
	}
	n += value
	e.value = strconv.Itoa(n)
	return n
}

func (m *Memory) Get(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil || e.items != nil {
		return ""
	}
	return e.value
}

func reasonKey(theDate, cid, keyType, key string) string {
	b, _ := json.Marshal([]string{theDate, cid, keyType, key})
	return "reason:" + string(b)
}

func (m *Memory) UniqueOutput(exp int, theDate, cid, keyType, key, reason string) bool {
	return m.AppendList(reasonKey(theDate, cid, keyType, key), reason, exp) > 0
}

func (m *Memory) GetReasonList(theDate, cid, keyType, key string) []string {
	return m.GetList(reasonKey(theDate, cid, keyType, key))
}
