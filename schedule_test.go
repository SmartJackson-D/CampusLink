package main

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTiming(t *testing.T) {
	initTest(t)
	w := &engine{}
	if loadTiming() != (timing{15, 3, 600, 50}) || w.delay() != 15*time.Second {
		t.Fatal("defaults")
	}
	for _, value := range []string{`{}`, `{"interval":1,"confirm":3}`, `{"interval":15,"confirm":0}`, `{"interval":5,"confirm":-1}`, `{"interval":3601,"confirm":1}`, `{"interval":12.1,"confirm":2}`, `{"interval":10,"confirm":301}`} {
		if _, ok := readTiming(strings.NewReader(value)); ok {
			t.Fatal(value)
		}
	}
	if w.op('T', []byte{0, 0, 0, 0}).Result != "range" {
		t.Fatal("range")
	}
	for _, tt := range []timing{{5, 1, 60, 0}, {3600, 300, 43200, 50}, {30, 4, 1800, 20}} {
		raw, _ := json.Marshal(tt)
		body, ok := readTiming(strings.NewReader(string(raw)))
		if !ok || w.op('T', body).Result != "ok" || loadTiming() != tt || w.key != nil || !w.due.IsZero() {
			t.Fatal("save failed")
		}
		w.s.Count = 1
		if w.delay() != time.Duration(tt.Confirm)*time.Second {
			t.Fatal("confirm")
		}
		w.s.Count = 0
		if w.delay() != time.Duration(tt.Interval)*time.Second {
			t.Fatal("interval")
		}
		a, _ := os.Stat(flash + "/timing.json")
		w.op('T', body)
		b, _ := os.Stat(flash + "/timing.json")
		if !os.SameFile(a, b) {
			t.Fatal("unnecessary flash write")
		}
	}
}
func TestSilentPollAndRing(t *testing.T) {
	initTest(t)
	w := &engine{}
	defer w.lock()
	v, k, _ := seal(demo, phrase)
	if !w.op('n', append(k, v...)).Active {
		t.Fatal("not active")
	}
	transport = func(path string, v url.Values) ([]byte, error) {
		if path != statusPath {
			t.Fatal("unexpected login")
		}
		return []byte(`{"error":"ok","online_ip":"172.20.0.42"}`), nil
	}
	for i := 0; i < 1000; i++ {
		w.tick()
		w.op('c', nil)
	}
	if len(w.op('H', nil).Rows) != 0 || w.journal.rev != 0 {
		t.Fatal("poll noise")
	}
	for i := 0; i < 81; i++ {
		w.journal.add(int64(i), "restored")
	}
	w.journal.add(128, "online")
	rows := w.op('H', nil).Rows
	if len(rows) != 50 || rows[0].Start != 80 || rows[49].Start != 31 {
		t.Fatal(rows)
	}
	if r := w.op('X', nil); len(r.Rows) > 0 || !r.Active {
		t.Fatal("clear changed state")
	}
	files, _ := os.ReadDir(flash)
	if len(files) != 1 || files[0].Name() != "vault" {
		t.Fatal("unexpected writes")
	}
}
func TestLiveRecheck(t *testing.T) {
	initTest(t)
	w := &engine{wake: make(chan struct{}, 1)}
	v, k, _ := seal(demo, phrase)
	done, stopped := make(chan struct{}), make(chan struct{})
	seen := make(chan time.Time, 4)
	checks := 0
	transport = func(path string, v url.Values) ([]byte, error) {
		if path != statusPath {
			t.Error("unexpected login")
		}
		seen <- time.Now()
		checks++
		if checks > 1 {
			return []byte(`{"error":"ok","online_ip":"172.20.0.42"}`), nil
		}
		return []byte(`{"error":"not_online_error","online_ip":"172.20.0.42"}`), nil
	}
	go func() { defer close(stopped); w.loop(done) }()
	defer func() { close(done); <-stopped; w.lock() }()
	if !w.op('n', append(k, v...)).Active {
		t.Fatal("activate")
	}
	select {
	case <-seen:
	case <-time.After(3 * time.Second):
		t.Fatal("no first check")
	}
	old := time.Now()
	if r := w.op('T', []byte{0, 20, 0, 1, 2, 88, 0, 50}); r.Result != "ok" || !r.Active {
		t.Fatal("save")
	}
	select {
	case at := <-seen:
		if at.Sub(old) < time.Second {
			t.Fatal("early check")
		}
	case <-time.After(2500 * time.Millisecond):
		t.Fatal("stale timer")
	}
	if r := w.op('H', nil); len(r.Rows) != 0 || r.Code != "online" {
		t.Fatal("Transient offline report")
	}
	w.op('l', nil)
}

func TestRetentionAndCooldown(t *testing.T) {
	initTest(t)
	w := &engine{}
	defer w.lock()
	for i := 0; i < 55; i++ {
		w.journal.add(int64(i), "challenge")
	}
	set := func(c, k int) string {
		b, _ := json.Marshal(timing{30, 3, c, k})
		payload, code := rpcPayload('T', strings.NewReader(string(b)))
		if code != "" {
			return code
		}
		return w.op('T', payload).Result
	}
	if set(59, 50) != "range" || set(43201, 50) != "range" || set(600, 51) != "range" || set(600, -1) != "range" {
		t.Fatal("bounds")
	}
	if set(120, 2) != "ok" || len(w.journal.copyRows()) != 2 || w.journal.copyRows()[1].Start != 53 {
		t.Fatal("trim")
	}
	if set(120, 0) != "ok" || w.journal.size != 0 {
		t.Fatal("clear")
	}
	v, k, _ := seal(demo, phrase)
	if !w.op('n', append(k, v...)).Active {
		t.Fatal("activate")
	}
	transport = func(path string, _ url.Values) ([]byte, error) {
		if path == statusPath {
			return []byte(`{"error":"not_online_error","online_ip":"172.20.0.42"}`), nil
		}
		if path == challengePath {
			return []byte(`{}`), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	}
	w.s.LastAttempt = time.Now().Unix() - 90
	w.tick()
	if w.s.Code != "waiting" {
		t.Fatal("cooldown ignored")
	}
	if set(60, 0) != "ok" {
		t.Fatal("update")
	}
	w.tick()
	w.s.Checked -= 3
	w.tick()
	if w.s.Code != "challenge" || len(w.journal.copyRows()) != 0 {
		t.Fatal("disabled history or cooldown")
	}
}
