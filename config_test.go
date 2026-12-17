package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestUnconfigured(t *testing.T) {
	initTest(t)
	portal = profile{}
	w := &engine{}
	if v := w.op('c', nil); v.Configured || v.Code != "settings" || v.Active {
		t.Fatal(v)
	}
	if w.op('Q', nil).Result != "settings" || login(demo, "172.20.0.42") != "settings" {
		t.Fatal("accepted missing config")
	}
	if _, _, err := seal(demo, phrase); err == nil {
		t.Fatal("saved without destination")
	}
	if _, e := curl(statusPath, nil); e == nil || e.Error() != "settings" {
		t.Fatal("transport should be disabled")
	}
}

func TestProfilePolicy(t *testing.T) {
	for _, origin := range []string{"https://172.20.0.1:443", "http://172.20.0.1"} {
		if !(profile{origin, "12", ""}).valid() {
			t.Fatal(origin)
		}
	}
	for _, origin := range []string{"", "https://example.org", "ftp://172.20.0.1", "http://127.0.0.1", "http://169.254.169.254", "http://203.0.113.1", "http://172.20.0.1/path", "http://172.20.0.1:0", "http://172.20.0.1:65536", "http://172.20.0.1@172.20.0.2", "http://172.20.0.1?x", "http://172.20.0.1\n", "http://172.20.0.1\""} {
		if (profile{origin, "12", "@isp"}).valid() {
			t.Fatal("accepted bad gateway", origin)
		}
	}
	for _, val := range []string{"@", "isp", "@isp&ac", "@isp\n", "@" + strings.Repeat("a", 49)} {
		if (profile{testProfile.Origin, "12", val}).valid() {
			t.Fatal(val)
		}
	}
	for _, val := range []string{"", "a", "123456789", "-1", "1&n"} {
		if (profile{testProfile.Origin, val, ""}).valid() {
			t.Fatal(val)
		}
	}
}
func TestBindAccount(t *testing.T) {
	initTest(t)
	portal = profile{}
	w := &engine{}
	defer w.lock()
	save := func(p profile) string {
		raw, _ := json.Marshal(p)
		frame := make([]byte, profileSize)
		copy(frame, raw)
		return w.op('F', frame).Result
	}
	if save(profile{}) != "settings" || save(testProfile) != "ok" || loadProfile() != testProfile {
		t.Fatal("config save")
	}
	v, k, err := seal(demo, phrase)
	if err != nil || !w.op('n', append(k, v...)).Active {
		t.Fatal("enroll")
	}
	w.lock()
	if save(profile{"http://172.20.0.5", "8", ""}) != "changed" {
		t.Fatal("reassigned stored account")
	}
	for _, p := range []profile{{"https://172.20.0.2", "7", "@isp"}, {testProfile.Origin, "8", "@isp"}, {testProfile.Origin, "7", ""}} {
		portal = p
		if w.op('u', k).Active {
			t.Fatal("unlocked on different network")
		}
	}
	portal = loadProfile()
	if !w.op('u', k).Active {
		t.Fatal("original profile rejected")
	}
	raw, _ := json.Marshal(w.op('H', nil))
	for _, s := range []string{demo.User, demo.Pass, phrase, testProfile.Origin, testProfile.Suffix} {
		if strings.Contains(string(raw), s) {
			t.Fatal("private field in response")
		}
	}
	if err := os.Chmod(flash+"/portal.json", 0644); err != nil || loadProfile().valid() {
		t.Fatal("read unsafe profile")
	}
}
