package main

import (
	"fmt"
	"io"
	"syscall"
	"time"
	"unsafe"
)

// Piped CLI output stays machine-readable. rpcd always uses "call METHOD".
func terminalOutput(fd uintptr) bool {
	var term syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&term)))
	return errno == 0
}
func queryArgs(args []string, tty bool) (byte, bool) {
	if len(args) < 1 || len(args) > 2 {
		return 0, false
	}
	switch args[0] {
	case "check", "status", "history":
	default:
		return 0, false
	}
	if len(args) == 2 {
		switch args[1] {
		case "--text":
			tty = true
		case "--json":
			tty = false
		default:
			return 0, false
		}
	}
	return rpcMethod(args[0]), tty
}
func stamp(seconds int64) string {
	if seconds <= 0 {
		return "暂无"
	}
	return time.Unix(seconds, 0).Format("2006-01-02 15:04:05 -07:00")
}
func networkLabel(code string) string {
	label := map[string]string{
		"new": "等待检测", "settings": "请先配置认证网关", "online": "校园网已认证", "offline": "校园网未认证",
		"missing_ip": "等待获取校园网 IP", "unknown": "无法确认网络状态", "limited": "网关限制查询频率",
		"waiting": "重试冷却中", "challenge": "认证握手失败", "restored": "已重新认证", "rejected": "认证被拒，已锁定",
		"uncertain": "结果未确认，已锁定", "storage": "请检查加密文件", "unavailable": "后台进程未响应",
	}[code]
	if label == "" {
		return "状态未知"
	}
	return label + " (" + code + ")"
}
func printQuery(out io.Writer, op byte, r report) {
	fmt.Fprintln(out, map[byte]string{'c': "【即时网络检测】", 's': "【运行状态】", 'H': "【自动登录历史】"}[op])
	if r.Result != "ok" {
		if r.Result == "storage" {
			fmt.Fprintln(out, "请检查 CampusLink 目录和权限。")
		} else {
			fmt.Fprintln(out, "查询失败，请检查 CampusLink 服务是否正在运行。")
		}
		return
	}
	switch op {
	case 'c':
		fmt.Fprintln(out, "检测结果　", networkLabel(r.Code))
		fmt.Fprintln(out, "检测时间　", stamp(r.When))
		fmt.Fprintln(out, "本次仅查询校园网认证状态，未提交账号或密码。")
	case 's':
		mode := map[string]string{"none": "未设置账号", "locked": "已上锁", "unlocked": "已解锁", "legacy": "检测到旧版账号文件"}[r.Mode]
		if mode == "" {
			mode = "未知"
		}
		fmt.Fprintln(out, "插件版本　", r.Version)
		fmt.Fprintln(out, "认证网关　", map[bool]string{true: "已配置", false: "未配置"}[r.Configured])
		fmt.Fprintln(out, "账号状态　", mode)
		fmt.Fprintln(out, "自动重连　", map[bool]string{true: "已开启", false: "已暂停"}[r.Active])
		fmt.Fprintln(out, "最近检测　", networkLabel(r.Code), stamp(r.When))
		fmt.Fprintln(out, "上次成功重连（本次运行）　", stamp(r.LastOK))
		fmt.Fprintf(out, "正常检测每 %d 秒，掉线后 %d 秒复查，重试冷却 %d 秒，保留 %d 条记录。\n", r.Timing.Interval, r.Timing.Confirm, r.Timing.Cooldown, r.Timing.Keep)
	case 'H':
		if r.Timing.Keep == 0 {
			fmt.Fprintln(out, "登录记录已关闭。可在 LuCI 的「检测与记录」中设置保留条数。")
			return
		}
		if len(r.Rows) == 0 {
			fmt.Fprintln(out, "暂无自动登录记录。日常检测不记入历史，服务重启后记录清空。")
			return
		}
		fmt.Fprintf(out, "共 %d 条，最近的尝试排在前面。\n", len(r.Rows))
		for _, row := range r.Rows {
			label := map[string]string{"restored": "登录成功", "challenge": "握手失败，未提交", "rejected": "登录被拒，已锁定", "uncertain": "结果未确认，已锁定"}[row.Outcome]
			if label == "" {
				label = "结果未知"
			}
			fmt.Fprintf(out, "%s  %s  耗时 %d 秒\n", stamp(row.Start), label, max(int64(0), row.End-row.Start))
		}
	}
}
