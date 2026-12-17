package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"time"
)

type timing struct {
	Interval int `json:"interval"`
	Confirm  int `json:"confirm"`
	Cooldown int `json:"cooldown"`
	Keep     int `json:"keep"`
}

var defaults = timing{Interval: 15, Confirm: 3, Cooldown: 600, Keep: 50}

func (t timing) valid() bool {
	return t.Interval >= 5 && t.Interval <= 3600 && t.Confirm >= 1 && t.Confirm <= 300 && t.Cooldown >= 60 && t.Cooldown <= 43200 && t.Keep >= 0 && t.Keep <= capacity
}
func (w *engine) timing() timing {
	if w.cfg.valid() {
		return w.cfg
	}
	return defaults
}
func loadTiming() timing {
	t := defaults
	f, e := os.Open(flash + "/timing.json")
	if e != nil {
		return defaults
	}
	defer f.Close()
	if json.NewDecoder(io.LimitReader(f, 256)).Decode(&t) != nil || !t.valid() {
		return defaults
	}
	return t
}
func readTiming(src io.Reader) ([]byte, bool) {
	var t timing
	if json.NewDecoder(io.LimitReader(src, 2048)).Decode(&t) != nil || !t.valid() {
		return nil, false
	}
	b := make([]byte, 8)
	binary.BigEndian.PutUint16(b, uint16(t.Interval))
	binary.BigEndian.PutUint16(b[2:], uint16(t.Confirm))
	binary.BigEndian.PutUint16(b[4:], uint16(t.Cooldown))
	binary.BigEndian.PutUint16(b[6:], uint16(t.Keep))
	return b, true
}
func (w *engine) saveTiming(b []byte) string {
	if len(b) != 8 {
		return "range"
	}
	t := timing{int(binary.BigEndian.Uint16(b)), int(binary.BigEndian.Uint16(b[2:])), int(binary.BigEndian.Uint16(b[4:])), int(binary.BigEndian.Uint16(b[6:]))}
	if !t.valid() {
		return "range"
	}
	if t == w.timing() {
		return "ok"
	}
	raw, _ := json.Marshal(t)
	if atomicSave(flash+"/timing.json", raw) != nil {
		return "storage"
	}
	w.cfg = t
	w.journal.trim(t.Keep)
	w.arm(w.delay())
	return "ok"
}
func (w *engine) delay() time.Duration {
	t := w.timing()
	if w.s.Count == 1 {
		return time.Duration(t.Confirm) * time.Second
	}
	return time.Duration(t.Interval) * time.Second
}

// All scheduling changes run under engine.mu. A stale timer cannot run a
// check early after a setting change, and a locked worker has no timer.
func (w *engine) arm(d time.Duration) {
	w.due = time.Time{}
	if w.key != nil {
		w.due = time.Now().Add(d)
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
}
func (w *engine) loop(done <-chan struct{}) {
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		w.mu.Lock()
		var ch <-chan time.Time
		if !w.due.IsZero() {
			timer.Reset(time.Until(w.due))
			ch = timer.C
		}
		w.mu.Unlock()
		select {
		case <-done:
			return
		case <-w.wake:
			timer.Stop()
		case <-ch:
			w.mu.Lock()
			if !w.due.IsZero() && !time.Now().Before(w.due) {
				w.tick()
				if w.key != nil {
					w.due = time.Now().Add(w.delay())
				} else {
					w.due = time.Time{}
				}
			}
			w.mu.Unlock()
		}
	}
}

const capacity = 50

type attempt struct {
	Start   int64  `json:"start"`
	End     int64  `json:"end"`
	Outcome string `json:"outcome"`
}

// A fixed-size in-memory ring, with no IPs, account values or gateway text.
type journal struct {
	rows       [capacity]attempt
	head, size int
	rev        int64
}

func (j *journal) add(start int64, outcome string) {
	switch outcome {
	case "restored", "uncertain", "rejected", "challenge":
	default:
		return
	}
	j.rows[j.head] = attempt{start, time.Now().Unix(), outcome}
	j.head = (j.head + 1) % capacity
	if j.size < capacity {
		j.size++
	}
	j.rev++
}
func (j *journal) clear() { *j = journal{rev: j.rev + 1} }
func (j *journal) copyRows() []attempt {
	rows := make([]attempt, j.size)
	for i := range rows {
		rows[i] = j.rows[(j.head+capacity-1-i)%capacity]
	}
	return rows
}

// Physically discard records beyond a reduced limit.
func (j *journal) trim(keep int) {
	if j.size <= keep {
		return
	}
	for j.size > keep {
		j.rows[(j.head+capacity-j.size)%capacity] = attempt{}
		j.size--
	}
	j.rev++
}
