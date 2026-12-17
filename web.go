package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"time"
)

// The browser derives the vault key locally. Each HTTPS request to unlock or
// enroll uses a fresh ECDH public key. Only the sealed response goes through ubus.
type ticket struct {
	secret *ecdh.PrivateKey
	issued time.Time
	salt   []byte
	enroll bool
	mode   string
}

const wrapLen = 65 + 12 + keyLen + 16

func (w *engine) prepare(op byte) report {
	enroll := op != 'P'
	if !portal.valid() {
		return w.summary("settings")
	}
	if time.Now().Before(w.nextWeb) {
		return w.summary("cooldown")
	}
	mode := w.mode()
	if op == 'Q' && mode != "none" || op != 'Q' && mode != "locked" {
		return w.summary("changed")
	}
	salt := make([]byte, 16)
	if enroll {
		code, _ := inspect()
		if code != "online" && code != "offline" && code != "missing_ip" {
			return w.summary("portal")
		}
		rand.Read(salt)
	} else {
		v, e := loadVault()
		if e != nil {
			return w.summary("storage")
		}
		copy(salt, v[len(magic):saltEnd])
	}
	priv, e := ecdh.P256().GenerateKey(rand.Reader)
	if e != nil {
		return w.summary("bad")
	}
	w.ticket = &ticket{priv, time.Now(), salt, enroll, mode}
	out := w.summary("ok")
	p := portal
	out.Profile = &p
	out.Binding = base64.StdEncoding.EncodeToString(binding())
	out.Salt = base64.StdEncoding.EncodeToString(salt)
	out.Pub = base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
	return out
}
func (w *engine) web(body []byte, enroll bool) string {
	t := w.ticket
	w.ticket = nil
	if t == nil || time.Since(t.issued) > 90*time.Second || enroll != t.enroll {
		return "expired"
	}
	size := wrapLen
	if enroll {
		size += vaultLen
	}
	if len(body) != size {
		return "bad"
	}
	if w.mode() != t.mode {
		return "changed"
	}
	peer, e := ecdh.P256().NewPublicKey(body[:65])
	if e != nil {
		return "bad"
	}
	shared, e := t.secret.ECDH(peer)
	if e != nil {
		return "bad"
	}
	defer clear(shared)
	key := sha256.Sum256(shared)
	defer clear(key[:])
	a, e := aead(key[:])
	if e != nil {
		return "bad"
	}
	plain, e := a.Open(nil, body[65:77], body[77:], t.secret.PublicKey().Bytes())
	if e != nil {
		return "expired"
	}
	defer clear(plain)
	var v []byte
	if enroll {
		v = plain[keyLen:]
	} else {
		v, e = loadVault()
		if e != nil {
			return "storage"
		}
	}
	if !bytes.Equal(v[len(magic):saltEnd], t.salt) {
		return "expired"
	}
	result := w.activate(plain[:keyLen], v, enroll)
	if result == "invalid" {
		w.nextWeb = time.Now().Add(5 * time.Second)
	}
	return result
}
func readBox(src io.Reader, op byte) ([]byte, bool) {
	var m struct {
		Box string `json:"box"`
	}
	if json.NewDecoder(io.LimitReader(src, 2048)).Decode(&m) != nil {
		return nil, false
	}
	b, e := base64.StdEncoding.DecodeString(m.Box)
	size := wrapLen
	if op == 'N' {
		size += vaultLen
	}
	return b, e == nil && len(b) == size
}
