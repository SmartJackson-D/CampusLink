package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func safeDirs() bool {
	if os.MkdirAll(ram, 0700) != nil {
		return false
	}
	for _, p := range []string{flash, ram} {
		f, e := os.Lstat(p)
		if e != nil || !f.IsDir() || f.Mode().Perm() != 0700 || f.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return false
		}
	}
	return true
}
func privateTerminal() (func(), error) {
	var old syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCGETS, uintptr(unsafe.Pointer(&old))); e != 0 {
		return nil, e
	}
	h := old
	h.Lflag &^= syscall.ECHO
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCSETS, uintptr(unsafe.Pointer(&h))); e != 0 {
		return nil, e
	}
	return func() { syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCSETS, uintptr(unsafe.Pointer(&old))) }, nil
}
func readLine(b *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	v, e := b.ReadString('\n')
	fmt.Println()
	if e != nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(v, "\n"), "\r")
}
func interactive(setup bool) bool {
	before := exchange('s', nil)
	if before.Result != "ok" {
		fmt.Println("Worker unavailable. Run campuslink status.")
		return false
	}
	if !before.Configured || !portal.valid() {
		fmt.Println("Configure your portal with campuslink configure first.")
		return false
	}
	if before.Active {
		fmt.Println("Already unlocked. To change credentials run campuslink lock first.")
		return !setup
	}
	if !setup && before.Mode != "locked" {
		fmt.Println("Run campuslink encrypted-setup first. No usable encrypted account.")
		return false
	}
	b := bufio.NewReader(os.Stdin)
	op := byte('u')
	if setup {
		fmt.Println("SRun portal. Use only on a trusted network and router.")
		fmt.Println("Saving enables auto reconnect. No credentials go into the web interface.")
		if before.Mode != "none" {
			fmt.Println("Existing account found. This replaces the saved login and removes legacy plaintext.")
			if readLine(b, "Type REPLACE to continue: ") != "REPLACE" {
				fmt.Println("Cancelled.")
				return false
			}
			op = 'r'
		} else {
			op = 'n'
		}
		code, _ := inspect()
		if code != "online" && code != "offline" && code != "missing_ip" {
			fmt.Println("Cannot verify portal. No settings changed.")
			return false
		}
	}
	restore, e := privateTerminal()
	if e != nil {
		fmt.Println("Interactive SSH terminal required.")
		return false
	}
	defer restore()
	fmt.Println("Input hidden. Use a separate unlock phrase. Do not share it.")
	var body []byte
	if setup {
		c := credential{readLine(b, "Account (1-24 letters, digits, dots, underscores or hyphens, hidden): "), readLine(b, "Campus password (hidden): ")}
		if !valid(c) || readLine(b, "Repeat campus password: ") != c.Pass {
			fmt.Println("Invalid account or campus password mismatch. Nothing saved.")
			return false
		}
		p := readLine(b, "New unlock phrase (14-128 printable ASCII characters): ")
		if p != readLine(b, "Repeat unlock phrase: ") {
			fmt.Println("Unlock phrases differ. Nothing saved.")
			return false
		}
		v, k, e := seal(c, p)
		if e != nil {
			fmt.Println("Use a different 14-128 character ASCII unlock phrase.")
			return false
		}
		defer clear(k)
		body = make([]byte, keyLen+vaultLen)
		copy(body, k)
		copy(body[keyLen:], v)
	} else {
		v, e := loadVault()
		if e != nil {
			fmt.Println("Cannot read encrypted account.")
			return false
		}
		p := readLine(b, "Unlock phrase (hidden): ")
		if len(p) < 14 || len(p) > 128 {
			fmt.Println("Invalid unlock phrase.")
			return false
		}
		body, e = derive(p, v)
		if e != nil {
			fmt.Println("Cannot read vault format.")
			return false
		}
	}
	defer clear(body)
	result := exchange(op, body)
	if result.Result == "ok" && result.Active {
		if setup {
			fmt.Println("ENCRYPTED OK")
		}
		fmt.Println("UNLOCKED - auto reconnect ON. Unlock again after a service restart or reboot.")
		return true
	}
	switch result.Result {
	case "invalid":
		fmt.Println("Incorrect unlock phrase or damaged vault. No login sent.")
	case "memory":
		fmt.Println("Key memory locking unavailable. No plaintext fallback.")
	case "legacy":
		fmt.Println("Legacy plaintext detected. Check storage and rerun setup.")
	default:
		fmt.Println("Run campuslink status. Result:", result.Result)
	}
	return false
}
func run() int {
	syscall.Umask(0077)
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	syscall.Syscall6(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0, 0, 0, 0)
	if len(os.Args) == 2 && os.Args[1] == "list" {
		fmt.Println(`{"profile":{},"gateway":{"origin":"","ac_id":"","suffix":""},"forget":{"confirm":""},"replace":{},"timing":{"interval":0,"confirm":0,"cooldown":0,"keep":0},"history":{},"clearlog":{},"status":{},"check":{},"stop":{},"prepare":{},"first":{},"unlock":{"box":""},"enroll":{"box":""}}`)
		return 0
	}
	query, text := queryArgs(os.Args[1:], terminalOutput(os.Stdout.Fd()))
	if !safeDirs() {
		if text {
			printQuery(os.Stdout, query, report{Result: "storage"})
			return 1
		}
		fmt.Println(`{"result":"storage"}`)
		return 1
	}
	portal = loadProfile()
	rpc := len(os.Args) == 3 && os.Args[1] == "call"
	var op byte
	if rpc {
		op = rpcMethod(os.Args[2])
		if op == 0 {
			fmt.Println(`{"result":"bad"}`)
			return 0
		}
	} else if query != 0 {
		op = query
	} else if len(os.Args) == 2 {
		switch os.Args[1] {
		case "profile":
			op = 'G'
		case "configure":
			if setupProfile() {
				return 0
			}
			return 1
		case "worker":
			if worker() != nil {
				return 1
			}
			return 0
		case "encrypted-setup", "setup", "unlock":
			if interactive(os.Args[1] != "unlock") {
				return 1
			}
			return 0
		case "lock", "stop":
			op = 'l'
		case "clear":
			op = 'd'
		}
	}
	if op == 0 {
		fmt.Println("campuslink: configure | profile | status | history | check | encrypted-setup | unlock | lock | clear")
		fmt.Println("check, status, history: [--text | --json]")
		return 2
	}
	payload, code := rpcPayload(op, os.Stdin)
	if code != "" {
		json.NewEncoder(os.Stdout).Encode(map[string]string{"result": code})
		return 0
	}
	r := exchange(op, payload)
	if text {
		printQuery(os.Stdout, op, r)
	} else {
		json.NewEncoder(os.Stdout).Encode(r)
	}
	if !rpc && r.Result != "ok" {
		return 1
	}
	return 0
}
func main() { os.Exit(run()) }

func rpcMethod(method string) byte {
	return map[string]byte{"profile": 'G', "gateway": 'F', "forget": 'D', "replace": 'R', "timing": 'T', "history": 'H', "clearlog": 'X', "status": 's', "check": 'c', "stop": 'l', "prepare": 'P', "first": 'Q', "unlock": 'W', "enroll": 'N'}[method]
}
