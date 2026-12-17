package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func initTest(t *testing.T) {
	oldFlash, oldRam, oldTransport := flash, ram, transport
	oldProfile := portal
	portal = testProfile
	t.Cleanup(func() { portal = oldProfile })
	t.Cleanup(func() { flash, ram, transport = oldFlash, oldRam, oldTransport })
	flash = t.TempDir()
	ram = t.TempDir()
	transport = func(string, url.Values) ([]byte, error) { t.Fatal("unexpected network call"); return nil, nil }
}

// All test inputs, including IP addresses and secrets, are synthetic.
var testProfile = profile{"https://172.20.0.1", "7", "@isp"}
var demo = credential{"123456", "test<>&!@88"}

const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestProtocolVector(t *testing.T) {
	initTest(t)
	v := fields(demo, "172.20.0.42", token)
	if v.Get("password") != "{MD5}6000bb5e06863e7d4a17e0314785ad38" || v.Get("chksum") != "04f244335f4b7a197ab202a6411810fc631d6819" || v.Get("username") != "123456@isp" {
		t.Fatal("protocol mismatch")
	}
}

const phrase = "testing separate phrase 250"

func TestVault(t *testing.T) {
	initTest(t)
	v, k, e := seal(demo, phrase)
	if e != nil {
		t.Fatal(e)
	}
	if len(v) != vaultLen || bytes.Contains(v, []byte(demo.Pass)) || bytes.Contains(v, []byte(demo.User)) {
		t.Fatal("vault")
	}
	other, _, _ := seal(demo, phrase)
	if bytes.Equal(v, other) {
		t.Fatal("salt")
	}
	if _, _, e := seal(demo, "short"); e == nil {
		t.Fatal("short accepted")
	}
	bad, _ := derive(phrase+"wrong", v)
	for _, i := range []int{0, 10, 29, len(v) - 1} {
		v[i] ^= 1
		if _, e := decrypt(v, k); e == nil {
			t.Fatal("tamper")
		}
		v[i] ^= 1
	}
	if _, e := decrypt(v, bad); e == nil {
		t.Fatal("wrong accepted")
	}
	w := &engine{}
	defer w.lock()
	os.WriteFile(flash+"/account", []byte("old"), 0600)
	if w.op('n', append(k, v...)).Result != "exists" {
		t.Fatal("no overwrite")
	}
	r := w.op('r', append(k, v...))
	if !r.Active || legacy() {
		t.Fatal(r)
	}
	info, _ := os.Stat(flash + "/vault")
	if info.Mode().Perm() != 0600 {
		t.Fatal("mode")
	}
	r = w.op('l', nil)
	if r.Active || w.key != nil {
		t.Fatal("lock")
	}
	w = &engine{}
	defer w.lock()
	if w.op('s', nil).Mode != "locked" || w.op('u', bad).Active {
		t.Fatal("restart")
	}
	w.tick()
	if !w.op('u', k).Active {
		t.Fatal("unable to unlock")
	}
	if w.op('d', nil).Mode != "none" {
		t.Fatal("delete")
	}
}
func TestLogin(t *testing.T) {
	for _, code := range []string{"restored", "rejected", "unknown", "challenge", "uncertain", "waiting"} {
		t.Run(code, func(t *testing.T) {
			initTest(t)
			w := &engine{}
			defer w.lock()
			v, k, _ := seal(demo, phrase)
			if !w.op('n', append(k, v...)).Active {
				t.Fatal("seal")
			}
			submitted := 0
			transport = func(path string, values url.Values) ([]byte, error) {
				body := ""
				switch path {
				case statusPath:
					body = `{"error":"not_online_error","online_ip":"172.20.0.42"}`
					if code == "unknown" {
						body = "malformed"
					}
					if submitted == 1 && code == "restored" {
						body = `{"error":"ok","online_ip":"172.20.0.42"}`
					}
				case challengePath:
					body = `{"error":"ok","challenge":"` + token + `"}`
					if code == "challenge" {
						body = "{}"
					}
				case submitPath:
					submitted++
					if values.Get("username") != demo.User+portal.Suffix {
						t.Fatal("wrong credential")
					}
					body = `{"error":"ok"}`
					if code == "rejected" {
						body = `{"error":"login_error"}`
					}
					if code == "uncertain" {
						body = "bad"
					}
				default:
					t.Fatal(path)
				}
				return []byte(callback + "(" + body + ");"), nil
			}
			w.tick()
			if submitted != 0 {
				t.Fatal("early")
			}
			w.s.Checked -= 3
			if code == "waiting" {
				w.s.LastAttempt = time.Now().Unix() - 180
			}
			w.tick()
			out := w.op('s', nil)
			rows := w.op('H', nil).Rows
			if code == "unknown" || code == "waiting" {
				if len(rows) != 0 {
					t.Fatal("logged normal poll or cooldown")
				}
			} else if len(rows) != 1 || rows[0].Outcome != code || rows[0].End < rows[0].Start {
				t.Fatal("missing outcome", rows)
			}
			if len(out.Rows) != 0 {
				t.Fatal("log in status poll")
			}
			logs, _ := json.Marshal(rows)
			for _, secret := range []string{demo.User, demo.Pass, phrase, "172.20.0.42", token} {
				if strings.Contains(string(logs), secret) {
					t.Fatal("leak")
				}
			}
			if out.Code != code || out.Active == (code == "rejected" || code == "uncertain") {
				t.Fatal(out)
			}
			if out.Active == false {
				w.tick()
				if submitted != 1 {
					t.Fatal("retry")
				}
			}
			statusText, _ := json.Marshal(out)
			if strings.Contains(string(statusText), demo.User) || strings.Contains(string(statusText), demo.Pass) {
				t.Fatal("leak")
			}
		})
	}
}

// Test-only RPC adapter for browser integration tests. Never in release builds.
func TestBrowserHelper(t *testing.T) {
	if os.Getenv("CL_TEST_HELPER") != "yes" {
		t.SkipNow()
	}
	portal = testProfile
	root := os.Getenv("CL_TEST_DIR")
	flash = root + "/cfg"
	ram = root + "/tmp"
	if !safeDirs() {
		t.Fatal("bad dirs")
	}
	transport = func(path string, v url.Values) ([]byte, error) {
		if path != statusPath {
			panic("no auth")
		}
		return []byte(`{"error":"ok","online_ip":"172.20.0.42"}`), nil
	}
	w := &engine{cfg: loadTiming()}
	defer w.lock()
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var req struct {
			Method  string
			Payload string
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil {
			t.Fatal("bad request")
		}
		if req.Method == "shell-seal" {
			v, k, err := seal(demo, phrase)
			if err != nil || w.op('n', append(k, v...)).Result != "ok" {
				panic("setup")
			}
			json.NewEncoder(os.Stdout).Encode(w.op('l', nil))
			continue
		}
		if req.Method == "verify-fixture" {
			v, e := loadVault()
			k, _ := derive(phrase, v)
			c, err := decrypt(v, k)
			if e != nil || err != nil || c != demo {
				panic("fixture failed")
			}
			fmt.Println("verified")
			continue
		}
		if req.Method == "fake-events" {
			w.journal.add(1234500000, "rejected")
			w.journal.add(1234500001, "restored")
			fmt.Println("ready")
			continue
		}
		op := rpcMethod(req.Method)
		body, code := rpcPayload(op, strings.NewReader(req.Payload))
		if code != "" {
			json.NewEncoder(os.Stdout).Encode(map[string]string{"result": code})
			continue
		}
		client, server := net.Pipe()
		go func() { defer server.Close(); respond(w, server) }()
		json.NewEncoder(os.Stdout).Encode(talk(client, op, body))
		client.Close()
	}
}

func TestWorkerFrames(t *testing.T) {
	initTest(t)
	w := &engine{}
	defer w.lock()
	call := func(action byte, data []byte) report {
		client, server := net.Pipe()
		defer client.Close()
		go func() { defer server.Close(); respond(w, server) }()
		return talk(client, action, data)
	}
	v, k, e := seal(demo, phrase)
	if e != nil {
		t.Fatal(e)
	}
	if call('s', nil).Mode != "none" || !call('n', append(k, v...)).Active {
		t.Fatal("create")
	}
	if call('l', nil).Active || call('P', nil).Pub == "" {
		t.Fatal("lock")
	}
	if call('W', make([]byte, wrapLen)).Active {
		t.Fatal("bogus packet accepted")
	}
	if !call('u', k).Active {
		t.Fatal("unlock")
	}
	if call('d', nil).Mode != "none" {
		t.Fatal("remove")
	}
}
