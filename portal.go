package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5" // SRun protocol requires these legacy hashes
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const callback = "jQuery_1"
const statusPath = "/cgi-bin/rad_user_info"
const challengePath = "/cgi-bin/get_challenge"
const submitPath = "/cgi-bin/srun_portal"

type credential struct {
	User string
	Pass string
}
type response struct {
	Error  string `json:"error"`
	Online string `json:"online_ip"`
	Token  string `json:"challenge"`
	Client string `json:"client_ip"`
}

var transport = curl

func curl(path string, v url.Values) ([]byte, error) {
	if !portal.valid() {
		return nil, errors.New("settings")
	}
	if path != statusPath && path != challengePath && path != submitPath && path != "/" {
		return nil, errors.New("endpoint")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	// Keep query strings out of process argv, environment, persistent files and logs.
	cmd := exec.CommandContext(ctx, "/usr/bin/curl", "-q", "--silent", "--noproxy", "*", "--proto", "=http,https", "--max-time", "3", "--connect-timeout", "2", "--max-filesize", "65536", "--output", "-", "--write-out", "\n%{http_code}", "--config", "-")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	target := portal.Origin + path
	if v != nil {
		target += "?" + v.Encode()
	}
	cmd.Stdin = strings.NewReader("url = \"" + target + "\"\n")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(pipe, 65541))
	pipe.Close()
	if cmd.Wait() != nil || err != nil || len(out) > 65540 || !bytes.HasSuffix(out, []byte("\n200")) {
		return nil, errors.New("transfer")
	}
	return out[:len(out)-4], nil
}
func request(path string, v url.Values) (response, error) {
	if v == nil {
		v = url.Values{}
	}
	v.Set("callback", callback)
	v.Set("_", strconv.FormatInt(time.Now().UnixMilli(), 10))
	data, err := transport(path, v)
	if err != nil {
		return response{}, err
	}
	buf := strings.TrimSpace(string(data))
	if strings.HasPrefix(buf, callback+"(") {
		buf = strings.TrimSpace(strings.TrimSuffix(buf, ";"))
		if !strings.HasSuffix(buf, ")") {
			return response{}, errors.New("bad jsonp")
		}
		buf = buf[len(callback)+1 : len(buf)-1]
	}
	var r response
	if json.Unmarshal([]byte(buf), &r) != nil || r.Error == "" {
		return response{}, errors.New("not portal")
	}
	return r, nil
}
func validIP(s string) bool {
	a, e := netip.ParseAddr(s)
	return e == nil && a.Is4() && a.IsPrivate() && a.String() == s && a.As4() != [4]byte{10, 0, 0, 0}
}
func inspect() (string, string) {
	if !portal.valid() {
		return "settings", ""
	}
	r, e := request(statusPath, nil)
	if e != nil {
		return "unknown", ""
	}
	switch r.Error {
	case "ok":
		if validIP(r.Online) {
			return "online", r.Online
		}
	case "not_online_error":
		if validIP(r.Online) {
			return "offline", r.Online
		}
		if validIP(r.Client) {
			return "offline", r.Client
		}
		return "missing_ip", ""
	case "speed_limit_error":
		return "limited", ""
	}
	return "unknown", ""
}

// The SRun xencode mixing function differs from standard XXTEA.
func encodeMessage(msg []byte, key string) string {
	n := (len(msg)+3)/4 + 1
	w := make([]uint32, n)
	for i, b := range msg {
		w[i/4] |= uint32(b) << uint(8*(i%4))
	}
	w[n-1] = uint32(len(msg))
	var k [4]uint32
	for i := range k {
		k[i] = binary.LittleEndian.Uint32([]byte(key[4*i : 4*i+4]))
	}
	z := w[n-1]
	var sum uint32
	for rounds := 6 + 52/n; rounds > 0; rounds-- {
		sum += 0x9e3779b9
		shift := int(sum>>2) & 3
		for j := range w {
			y := w[(j+1)%n]
			a := (z >> 5) ^ (y << 2)
			b := (y >> 3) ^ (z << 4) ^ sum ^ y
			w[j] += a + b + (k[(j&3)^shift] ^ z)
			z = w[j]
		}
	}
	result := make([]byte, n*4)
	for i, value := range w {
		binary.LittleEndian.PutUint32(result[i*4:], value)
	}
	alphabet := base64.NewEncoding("LVoJPiCN2R8G90yg+hmFHuacZ1OWMnrsSTXkYpUq/3dlbfKwv6xztjI7DeBE45QA")
	return "{SRBX1}" + alphabet.EncodeToString(result)
}
func fields(c credential, ip, token string) url.Values {
	name := c.User + portal.Suffix
	var plain bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	enc.Encode(struct {
		U string `json:"username"`
		P string `json:"password"`
		I string `json:"ip"`
		A string `json:"acid"`
		E string `json:"enc_ver"`
	}{name, c.Pass, ip, portal.AC, "srun_bx1"})
	data := encodeMessage(bytes.TrimSuffix(plain.Bytes(), []byte{10}), token)
	h := hmac.New(md5.New, []byte(token))
	h.Write([]byte(c.Pass))
	digest := hex.EncodeToString(h.Sum(nil))
	joined := token + strings.Join([]string{name, digest, portal.AC, ip, "200", "1", data}, token)
	checksum := fmt.Sprintf("%x", sha1.Sum([]byte(joined)))
	return url.Values{"username": {name}, "ip": {ip}, "ac_id": {portal.AC}, "action": {"login"}, "n": {"200"}, "type": {"1"}, "info": {data}, "password": {"{MD5}" + digest}, "chksum": {checksum}, "os": {"Linux"}, "name": {"Linux"}, "double_stack": {"0"}}
}
func login(c credential, ip string) string {
	if !portal.valid() || !validIP(ip) || !valid(c) {
		return "settings"
	}
	r, e := request(challengePath, url.Values{"username": {c.User + portal.Suffix}, "ip": {ip}})
	if e != nil || r.Error != "ok" || len(r.Token) != 64 || (r.Client != "" && r.Client != ip) {
		return "challenge"
	}
	if _, e := hex.DecodeString(r.Token); e != nil {
		return "challenge"
	}
	a, e := request(submitPath, fields(c, ip, r.Token))
	if e != nil {
		return "uncertain"
	}
	if a.Error != "ok" {
		return "rejected"
	}
	return "submitted"
}

// Optional fallback for portals that return no IP while offline.
func portalIP() string {
	b, e := transport("/", nil)
	if e != nil {
		return ""
	}
	for _, tag := range strings.Split(string(b), "<input")[1:] {
		fragment, _, _ := strings.Cut(tag, ">")
		if !strings.Contains(fragment, `id="user_ip"`) {
			continue
		}
		if _, value, ok := strings.Cut(fragment, `value="`); ok {
			ip, _, _ := strings.Cut(value, `"`)
			if validIP(ip) {
				return ip
			}
		}
	}
	return ""
}
