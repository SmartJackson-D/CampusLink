package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"regexp"
	"syscall"
)

var flash = "/etc/campuslink"
var ram = "/tmp/campuslink"

const version = "1.3.1"
const magic = "CLVAULT2"
const saltEnd = len(magic) + 16
const headLen = saltEnd + 12
const clearLen = 2 + 24 + 128
const vaultLen = headLen + clearLen + 16
const keyLen = 32

var invalid = errors.New("incorrect unlock phrase or damaged file")

func printable(v string) bool {
	for _, r := range v {
		if r < 32 || r > 126 {
			return false
		}
	}
	return true
}

var userPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,24}$`)

func valid(c credential) bool {
	return userPattern.MatchString(c.User) && len(c.Pass) > 0 && len(c.Pass) <= 128 && printable(c.Pass)
}
func derive(p string, v []byte) ([]byte, error) {
	if !portal.valid() || len(v) != vaultLen || string(v[:len(magic)]) != magic {
		return nil, invalid
	}
	return pbkdf2.Key(sha256.New, p, v[len(magic):saltEnd], 600000, keyLen)
}
func aead(k []byte) (cipher.AEAD, error) {
	if len(k) != keyLen {
		return nil, invalid
	}
	block, e := aes.NewCipher(k)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(block)
}
func seal(c credential, phrase string) ([]byte, []byte, error) {
	if !portal.valid() || !valid(c) || len(phrase) < 14 || len(phrase) > 128 || phrase == c.Pass || phrase == c.User || !printable(phrase) {
		return nil, nil, invalid
	}
	v := make([]byte, vaultLen)
	copy(v, magic)
	rand.Read(v[len(magic):headLen])
	k, e := derive(phrase, v)
	if e != nil {
		return nil, nil, e
	}
	a, e := aead(k)
	if e != nil {
		clear(k)
		return nil, nil, e
	}
	raw := make([]byte, clearLen)
	defer clear(raw)
	raw[0] = byte(len(c.User))
	raw[1] = byte(len(c.Pass))
	copy(raw[2:26], c.User)
	copy(raw[26:], c.Pass)
	a.Seal(v[:headLen], v[saltEnd:headLen], raw, associatedData(v[:headLen]))
	return v, k, nil
}
func decrypt(v, k []byte) (credential, error) {
	if !portal.valid() || len(v) != vaultLen || string(v[:len(magic)]) != magic {
		return credential{}, invalid
	}
	a, e := aead(k)
	if e != nil {
		return credential{}, invalid
	}
	b, e := a.Open(nil, v[saltEnd:headLen], v[headLen:], associatedData(v[:headLen]))
	if e != nil {
		return credential{}, invalid
	}
	defer clear(b)
	if len(b) != clearLen || b[0] > 24 || b[1] > 128 {
		return credential{}, invalid
	}
	c := credential{string(b[2 : 2+int(b[0])]), string(b[26 : 26+int(b[1])])}
	if !valid(c) {
		return credential{}, invalid
	}
	return c, nil
}
func loadVault() ([]byte, error) {
	path := flash + "/vault"
	info, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() != int64(vaultLen) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, invalid
	}
	return os.ReadFile(path)
}
func exists(path string) bool   { _, e := os.Lstat(path); return !os.IsNotExist(e) }
func legacy() bool              { return exists(flash+"/account") || exists(ram+"/account") }
func erase(path string) bool    { e := os.Remove(path); return e == nil || os.IsNotExist(e) }
func storeVault(v []byte) error { return atomicSave(flash+"/vault", v) }
func atomicSave(name string, v []byte) error {
	f, e := os.CreateTemp(flash, ".sealed-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(v)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), name); e != nil {
		return e
	}
	d, e := os.Open(flash)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}

// Only the worker holds a long-lived key. The private mapping cannot be swapped.
// On failure, leave the vault locked rather than falling back to a file.
func pin(k []byte) ([]byte, error) {
	if len(k) != keyLen {
		return nil, invalid
	}
	page, e := syscall.Mmap(-1, 0, keyLen, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if e != nil {
		return nil, e
	}
	if e = syscall.Mlock(page); e != nil {
		syscall.Munmap(page)
		return nil, e
	}
	copy(page, k)
	return page, nil
}
func release(k []byte) {
	if len(k) != 0 {
		clear(k)
		syscall.Munlock(k)
		syscall.Munmap(k)
	}
}
