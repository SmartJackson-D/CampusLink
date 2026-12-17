package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"syscall"
)

// The local shell and authorized LuCI users can edit the profile. The worker serializes
// changes and authentication under the engine mutex.
type profile struct {
	Origin string `json:"origin"`
	AC     string `json:"ac_id"`
	Suffix string `json:"suffix"`
}

var portal profile

const profileSize = 256

var acPattern = regexp.MustCompile(`^[0-9]{1,8}$`)
var suffixPattern = regexp.MustCompile(`^(@[a-zA-Z0-9._-]{1,48})?$`)

func (p profile) valid() bool {
	addr := strings.TrimPrefix(p.Origin, "https://")
	if addr == p.Origin {
		addr = strings.TrimPrefix(p.Origin, "http://")
		if addr == p.Origin {
			return false
		}
	}
	if strings.Contains(addr, ":") {
		ap, err := netip.ParseAddrPort(addr)
		if err != nil || ap.Port() == 0 || ap.String() != addr {
			return false
		}
		addr = ap.Addr().String()
	}
	return validIP(addr) && acPattern.MatchString(p.AC) && suffixPattern.MatchString(p.Suffix)
}

func loadProfile() profile {
	name := flash + "/portal.json"
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > profileSize || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return profile{}
	}
	raw, err := os.ReadFile(name)
	var p profile
	if err != nil || json.Unmarshal(raw, &p) != nil || !p.valid() {
		return profile{}
	}
	return p
}

// Bind the vault to the exact configured destination, AC ID and suffix.
// A copied vault cannot silently be used with another gateway.
func binding() []byte {
	data, _ := json.Marshal(portal)
	hash := sha256.Sum256(data)
	return hash[:]
}
func associatedData(header []byte) []byte {
	return append(bytes.Clone(header), binding()...)
}
func (w *engine) configure(body []byte) string {
	if w.mode() != "none" || len(body) != profileSize {
		return "changed"
	}
	var p profile
	if json.Unmarshal(bytes.TrimRight(body, "\x00"), &p) != nil || !p.valid() {
		return "settings"
	}
	raw, _ := json.Marshal(p)
	if atomicSave(flash+"/portal.json", raw) != nil {
		return "storage"
	}
	w.ticket = nil
	w.s = state{}
	portal = p
	return "ok"
}

func setupProfile() bool {
	s := exchange('s', nil)
	if s.Result != "ok" || s.Mode != "none" {
		fmt.Println("Start the service first. Gateway changes are blocked while an account is stored.")
		return false
	}
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Use the official SRun gateway on your trusted network. HTTP does not verify the server.")
	fmt.Println("No account name or password is needed for this step.")
	p := profile{
		strings.TrimSuffix(strings.TrimSpace(readLine(reader, "Portal origin (http[s]://private-IPv4[:port], no path): ")), "/"),
		strings.TrimSpace(readLine(reader, "AC ID (digits): ")),
		strings.TrimSpace(readLine(reader, "Account suffix (e.g. @isp, or Enter for none): ")),
	}
	if !p.valid() {
		fmt.Println("Invalid private IPv4 gateway, AC ID or suffix. Nothing saved.")
		return false
	}
	fmt.Printf("Portal %s, AC ID %s, suffix %q\n", p.Origin, p.AC, p.Suffix)
	if readLine(reader, "Type SAVE to confirm: ") != "SAVE" {
		fmt.Println("Cancelled.")
		return false
	}
	raw, _ := json.Marshal(p)
	frame := make([]byte, profileSize)
	copy(frame, raw)
	if exchange('F', frame).Result != "ok" {
		fmt.Println("Unable to save portal settings.")
		return false
	}
	fmt.Println("Portal settings saved. Verify with 'campuslink check' before adding your account.")
	return true
}

func rpcPayload(op byte, r io.Reader) ([]byte, string) {
	switch op {
	case 'T':
		if data, ok := readTiming(r); ok {
			return data, ""
		}
		return nil, "range"
	case 'N', 'W':
		if data, ok := readBox(r, op); ok {
			return data, ""
		}
		return nil, "bad"
	case 'F':
		var p profile
		if json.NewDecoder(io.LimitReader(r, 2048)).Decode(&p) != nil || !p.valid() {
			return nil, "settings"
		}
		b, _ := json.Marshal(p)
		frame := make([]byte, profileSize)
		copy(frame, b)
		return frame, ""
	case 'D':
		var a struct {
			Confirm string `json:"confirm"`
		}
		if json.NewDecoder(io.LimitReader(r, 128)).Decode(&a) != nil || a.Confirm != "DELETE" {
			return nil, "bad"
		}
	}
	return nil, ""
}
