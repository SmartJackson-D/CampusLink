package main

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

type state struct {
	Code                         string
	Checked, LastAttempt, LastOK int64
	LastIP                       string
	Count                        int
}
type report struct {
	Timing timing    `json:"timing"`
	Rev    int64     `json:"revision"`
	Rows   []attempt `json:"rows,omitempty"`

	Profile    *profile `json:"profile,omitempty"`
	Configured bool     `json:"configured"`
	Binding    string   `json:"binding,omitempty"`
	Pub        string   `json:"pub,omitempty"`
	Salt       string   `json:"salt,omitempty"`
	Code       string   `json:"code"`
	When       int64    `json:"when"`
	LastOK     int64    `json:"lastok"`
	Mode       string   `json:"mode"`
	Active     bool     `json:"active"`
	Result     string   `json:"result"`
	Version    string   `json:"version"`
}
type engine struct {
	cfg     timing
	journal journal
	due     time.Time
	wake    chan struct{}

	ticket  *ticket
	nextWeb time.Time
	mu      sync.Mutex
	key     []byte
	s       state
}

func (w *engine) lock() {
	w.ticket = nil
	release(w.key)
	w.key = nil
	w.arm(0)
	w.s.Count = 0
}
func (w *engine) mode() string {
	if legacy() {
		return "legacy"
	}
	if !exists(flash + "/vault") {
		return "none"
	}
	if w.key != nil {
		return "unlocked"
	}
	return "locked"
}
func (w *engine) summary(r string) report {
	code := w.s.Code
	if code == "" {
		code = "new"
	}
	return report{Configured: portal.valid(), Timing: w.timing(), Rev: w.journal.rev, Code: code, When: w.s.Checked, LastOK: w.s.LastOK, Mode: w.mode(), Active: w.key != nil, Result: r, Version: version}
}
func (w *engine) activate(k, v []byte, save bool) string {
	if w.key != nil {
		return "active"
	}
	if !save && legacy() {
		return "legacy"
	}
	if _, e := decrypt(v, k); e != nil {
		return "invalid"
	}
	pinned, e := pin(k)
	if e != nil {
		return "memory"
	}
	if save {
		if storeVault(v) != nil {
			release(pinned)
			return "storage"
		}
		if !erase(flash+"/account") || !erase(ram+"/account") || !erase(flash+"/enabled") {
			release(pinned)
			return "legacy"
		}
	}
	w.ticket = nil
	w.key = pinned
	w.arm(0)
	w.s = state{LastAttempt: w.s.LastAttempt, LastOK: w.s.LastOK}
	return "ok"
}
func (w *engine) tick() {
	if w.key == nil {
		return
	}
	code, ip := inspect()
	now := time.Now().Unix()
	s := &w.s
	consecutive := s.Count == 1 && s.LastIP == ip && now-s.Checked >= int64(w.timing().Confirm) && now-s.Checked < 360
	s.Count = 0
	s.Code = code
	s.Checked = now
	s.LastIP = ip
	if code != "offline" && code != "missing_ip" {
		return
	}
	if s.LastAttempt != 0 && now-s.LastAttempt < int64(w.timing().Cooldown) {
		s.Code = "waiting"
		return
	}
	if !consecutive {
		s.Count = 1
		return
	}
	s.LastAttempt = now
	if ip == "" {
		ip = portalIP()
		if !validIP(ip) {
			s.Code = "missing_ip"
			return
		}
	}
	v, e := loadVault()
	if e != nil {
		w.lock()
		s.Code = "storage"
		return
	}
	c, e := decrypt(v, w.key)
	if e != nil {
		w.lock()
		s.Code = "storage"
		return
	}
	start := time.Now().Unix()
	defer func() {
		if w.timing().Keep > 0 {
			w.journal.add(start, s.Code)
			w.journal.trim(w.timing().Keep)
		}
	}()
	s.Code = login(c, ip)
	if s.Code == "submitted" {
		time.Sleep(2 * time.Second)
		if result, _ := inspect(); result == "online" {
			s.LastOK = time.Now().Unix()
			s.Code = "restored"
			return
		}
		s.Code = "uncertain"
	}
	if s.Code != "challenge" {
		w.lock()
	}
}
func (w *engine) op(action byte, body []byte) report {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := "ok"
	switch action {
	case 'F':
		r = w.configure(body)
	case 'G':
		out := w.summary("ok")
		p := portal
		out.Profile = &p
		return out
	case 'P', 'Q', 'R':
		return w.prepare(action)
	case 'W', 'N':
		r = w.web(body, action == 'N')
	case 'T':
		r = w.saveTiming(body)
	case 'H', 'X':
		if action == 'X' {
			w.journal.clear()
		}
		resp := w.summary("ok")
		resp.Rows = w.journal.copyRows()
		return resp
	case 's':
	case 'l':
		w.lock()
	case 'c':
		w.s.Code, w.s.LastIP = inspect()
		w.s.Checked = time.Now().Unix()
		if w.s.Count != 0 {
			w.s.Count = 0
			w.arm(w.delay())
		}
	case 'D':
		if w.mode() != "locked" {
			return w.summary("changed")
		}
		fallthrough
	case 'd':
		w.journal.clear()
		w.lock()
		if !erase(flash+"/vault") || !erase(flash+"/account") || !erase(ram+"/account") || !erase(flash+"/enabled") {
			r = "storage"
		}
		w.s = state{}
	case 'u':
		if v, e := loadVault(); e != nil {
			r = "storage"
		} else {
			r = w.activate(body, v, false)
		}
	case 'n', 'r':
		if len(body) != keyLen+vaultLen {
			r = "invalid"
		} else if action == 'n' && w.mode() != "none" {
			r = "exists"
		} else {
			r = w.activate(body[:keyLen], body[keyLen:], true)
		}
	default:
		r = "bad"
	}
	return w.summary(r)
}
func sameUID(c *net.UnixConn) bool {
	rc, e := c.SyscallConn()
	if e != nil {
		return false
	}
	ok := false
	e = rc.Control(func(fd uintptr) {
		who, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = err == nil && who.Uid == uint32(os.Geteuid())
	})
	return e == nil && ok
}
func serve(w *engine, c *net.UnixConn) {
	defer c.Close()
	if !sameUID(c) {
		return
	}
	respond(w, c)
}
func respond(w *engine, c net.Conn) {
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hdr [1]byte
	if _, e := io.ReadFull(c, hdr[:]); e != nil {
		return
	}
	n := 0
	switch hdr[0] {
	case 'F':
		n = profileSize
	case 'T':
		n = 8
	case 'W':
		n = wrapLen
	case 'N':
		n = wrapLen + vaultLen
	case 'u':
		n = keyLen
	case 'n', 'r':
		n = keyLen + vaultLen
	}
	b := make([]byte, n)
	defer clear(b)
	if _, e := io.ReadFull(c, b); e != nil {
		return
	}
	resp := w.op(hdr[0], b)
	c.SetWriteDeadline(time.Now().Add(time.Second))
	json.NewEncoder(c).Encode(resp)
}
func worker() error {
	f, e := os.OpenFile(ram+"/worker.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return e
	}
	path := ram + "/control.sock"
	if !erase(path) {
		return invalid
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if e != nil {
		return e
	}
	defer l.Close()
	w := &engine{cfg: loadTiming(), wake: make(chan struct{}, 1)}
	done := make(chan struct{})
	defer close(done)
	go w.loop(done)
	for {
		c, e := l.AcceptUnix()
		if e != nil {
			return e
		}
		go serve(w, c)
	}
}
func exchange(action byte, body []byte) report {
	fail := report{Code: "unavailable", Result: "worker", Version: version}
	conn, e := net.DialTimeout("unix", ram+"/control.sock", time.Second)
	if e != nil {
		return fail
	}
	defer conn.Close()
	if !sameUID(conn.(*net.UnixConn)) {
		return fail
	}
	return talk(conn, action, body)
}
func talk(conn net.Conn, action byte, body []byte) report {
	fail := report{Code: "unavailable", Result: "worker", Version: version}
	conn.SetDeadline(time.Now().Add(22 * time.Second))
	if _, e := conn.Write([]byte{action}); e != nil {
		return fail
	}
	if len(body) > 0 {
		if _, e := conn.Write(body); e != nil {
			return fail
		}
	}
	var r report
	if json.NewDecoder(io.LimitReader(conn, 16384)).Decode(&r) != nil || r.Version != version {
		return fail
	}
	return r
}
