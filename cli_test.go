package main

import (
	"strings"
	"testing"
)

func TestQueryModes(t *testing.T) {
	for name, op := range map[string]byte{"check": 'c', "status": 's', "history": 'H'} {
		for _, tty := range []bool{false, true} {
			for flag, want := range map[string]bool{"": tty, "--text": true, "--json": false} {
				args := []string{name}
				if flag != "" {
					args = append(args, flag)
				}
				if got, text := queryArgs(args, tty); got != op || text != want {
					t.Fatalf("%v tty=%v got %c %v", args, tty, got, text)
				}
			}
		}
	}
	for _, args := range [][]string{nil, {"call", "history"}, {"call", "status"}, {"lock", "--text"}, {"check", "--bogus"}, {"check", "--json", "--text"}} {
		if op, text := queryArgs(args, true); op != 0 || text {
			t.Fatalf("bad dispatch %v", args)
		}
	}
}

func TestQueryReports(t *testing.T) {
	r := report{Result: "ok", Version: version, Timing: defaults, Mode: "unlocked", Code: "online", Configured: true, Active: true, When: 1700000000, Pub: "never-display"}
	check := func(op byte, includes, excludes []string) {
		t.Helper()
		var buf strings.Builder
		printQuery(&buf, op, r)
		s := buf.String()
		for _, word := range includes {
			if !strings.Contains(s, word) {
				t.Fatalf("%q missing in %s", word, s)
			}
		}
		for _, word := range append(excludes, "never-display", "1970-") {
			if strings.Contains(s, word) {
				t.Fatalf("%q unexpected in %s", word, s)
			}
		}
	}
	check('c', []string{"即时网络检测", "校园网已认证", "未提交", "2023-"}, []string{"自动重连", "历史"})
	check('s', []string{"运行状态", version, "已开启", "已解锁", "暂无", "15 秒", "600 秒"}, []string{"即时网络检测", "历史"})
	check('H', []string{"暂无自动登录记录"}, []string{"已认证", "已解锁"})
	r.Timing.Keep = 0
	check('H', []string{"记录已关闭"}, []string{"暂无自动登录记录"})
	r.Timing = defaults
	for _, code := range []string{"restored", "rejected", "challenge", "uncertain"} {
		r.Rows = append(r.Rows, attempt{1700000000, 1700000002, code})
	}
	check('H', []string{"共 4 条", "登录成功", "登录被拒", "未提交", "未确认", "耗时 2 秒"}, nil)
	r.Result = "worker"
	check('H', []string{"查询失败"}, []string{"暂无自动登录记录", "登录成功"})
}
