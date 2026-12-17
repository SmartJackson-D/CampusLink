# CampusLink 1.3.1 安装与使用

适用于 Linux ARM64（aarch64）架构的 OpenWrt。安装包已编译，下载后直接解压使用。只在获准使用的网络中登录自己的账号。

[查认证参数](#查询认证参数) · [Windows 菜单](#windows-安装助手) · [LuCI 网页](#luci-网页配置) · [SSH 逐步配置](#通过-ssh-单独配置) · [忘记解锁密码](#忘记解锁密码怎么办)

## 安装前确认

- SSH 登录路由器，执行 `uname -m` 应显示 `aarch64`。需要 LuCI、rpcd 可执行插件支持、procd、ubus、curl（位于 /usr/bin/curl）、sha256sum。根文件系统需要至少 4 MiB 可写空间，临时目录建议预留 10 MiB。
- 仅适配使用 SRBX1、get_challenge 和 srun_portal 的兼容深澜 SRun 认证。网关和客户端须使用内网 IPv4。仅支持域名的网关、短信认证、验证码或其他协议不在支持范围内。
## 从 1.3.0 升级

1. 下载并完整解压 **1.3.1**。打开新目录里的 `CampusLink.cmd`，选 **1 Install/Upgrade**。只替换电脑上的助手不会更新路由器。也可以按手动安装步骤执行新版安装脚本。
2. 看到 `CampusLink 1.3.1 OK` 后，已有加密账号的用户选 **5 Unlock**，输入原解锁密码，再选 **7 Status** 确认自动重连已开启。使用 SSH 时依次运行 `campuslink unlock` 和 `campuslink status`。
3. 原加密账号、网关、AC ID、后缀和检测设置都会保留。升级会重启服务，内存中的登录历史会清空，LuCI 可能需要重新登录。

**不要先选 9 卸载**，这会删除账号和设置。仅支持原版 1.3.0 ARM64 安装包原地升级。发现其他版本或修改过的旧文件时会停止，请保留旧安装并检查提示。1.2.x 及更早版本的账号文件不兼容。

无需打开公网管理端口。

## 查询认证参数

先让电脑连上路由器要使用的校园网线路，打开学校官方上网认证页。不同校区、有线和无线接入、不同运营商的参数可能不同。已联网时可以先查看地址栏和学校的上网指南，无需特意注销。

假设认证页跳转到 `http://10.12.34.56:8080/srun_portal_pc?ac_id=17&theme=demo`，选择运营商后，登录请求里的 `username` 为 `student01@isp`。**以下数据均为虚构示例，请按自己的线路填写。**

| 插件字段 | 从哪里找 | 示例填法 |
| --- | --- | --- |
| 认证网关 `Portal origin` | 取认证服务的协议、内网 IPv4 地址和端口（如有）。去掉路径、问号和后面的参数 | `http://10.12.34.56:8080` |
| 接入编号 `AC ID` | 找网址或登录请求中的 `ac_id`，只填等号后的 1–8 位数字 | `17` |
| 账号后缀 `Account suffix` | 查看学校给出的运营商后缀，或看登录请求中账号末尾从 `@` 开始的部分。后缀限 `@` 加 1–48 位英文字母、数字、点、下划线或短横线，无后缀留空 | `@isp` |
| 校园网账号 `Account` | 填去掉后缀的账号。插件会自动拼接后缀 | `student01` |

**地址栏里没有参数，或者网页只有「移动登录」「电信登录」按钮怎么办？**

1. 在电脑的 Edge 或 Chrome 打开学校认证页，按 `F12`，选择「网络（Network）」，勾选「保留日志（Preserve log）」。
2. 在下次正常登录时选择自己的运营商。用筛选框找 `srun_portal`，点开包含 `action=login` 的请求。只查看自己账号的请求。
3. 在「标头（Headers）」中查看请求 URL，取 `/cgi-bin/srun_portal` 前的部分作为网关。在「负载 / 有效负载（Payload）」的查询参数或表单数据里找 `ac_id` 和 `username`。若显示 `%40`，解码后是 `@`。可参考 [Edge 网络面板说明](https://learn.microsoft.com/zh-cn/microsoft-edge/devtools/network/reference)。
4. 如果网址与请求指向不同服务，向学校网络中心确认官方认证网关。仅有域名、看不到相关字段或账号格式不同，也请先确认兼容性。切勿凭运营商名称猜后缀，或把域名自行换成解析出的 IP。

> 只记下网关、AC ID 和账号后缀。完整请求可能包含账号、认证数据或会话信息，请勿分享请求链接、HAR 文件、复制的 cURL 命令或未遮挡的截图。查看完可以清空网络面板。

## Windows 安装助手

完整解压 ZIP，保留 `CampusLink.cmd` 和 `campuslink-arm64.tar.gz` 在同一目录。需要 Windows PowerShell 和 OpenSSH 客户端。双击 `CampusLink.cmd`，在 `OpenWrt router IPv4 address` 输入**路由器管理 IP**，省略协议和路径。`SSH port [22]` 使用默认端口时直接回车。

**首次使用按 1 → 2 → 3 → 4 操作，已安装 1.3.1 且还没配置时从 2 开始。** 每个菜单操作都会重新连接 SSH。首次连接先核实路由器主机指纹。看到 `root@…'s password` 时输入路由器 root 密码，输入时屏幕不显示字符。

| 选项 | 用途 | 具体操作 |
| --- | --- | --- |
| `1 Install/Upgrade` | 安装或升级 | 等待 `CampusLink 1.3.1 OK`。如提示检测到旧版，先阅读迁移说明 |
| `2 Configure portal` | 设置认证参数 | 依次填网关、AC ID、后缀，核对后输入大写 `SAVE`。这一步不用填校园网密码 |
| `3 Check network` | 即时网络检测 | 立即向网关查询认证状态，显示结果和时间，不发起登录 |
| `4 Set account` | 加密保存并开启 | 依次输入不含后缀的账号、两次校园网密码、两次独立解锁密码。看到 `ENCRYPTED OK` 和 `UNLOCKED` 即完成 |
| `5 Unlock` / `6 Lock` | 解锁或暂停 | 重启后用 5 输入解锁密码。6 暂停自动重连，保留当前上网会话 |
| `7 Status` | 运行状态 | 查看版本、网关配置状态、账号是否解锁、自动重连开关、最近检测与时间参数。不会重新检测 |
| `8 History` | 自动登录历史 | 按时间倒序显示登录尝试、耗时和结果。没有尝试时显示「暂无自动登录记录」，保留条数为 0 时显示「登录记录已关闭」 |
| `9 Remove` | 卸载 | 确认后删除插件、账号和设置。忘记解锁密码时不要选此项 |
| `0 Exit` | 退出助手 | 路由器继续运行，电脑可以关机 |

如果校园网已经在线，但插件还没有自动登录过，3 会显示「校园网已认证」，7 可以显示「自动重连已开启」，8 仍会显示「暂无自动登录记录」。日常检测和手动检测都不会产生登录记录。

交互式 SSH 下，`campuslink check`、`campuslink status`、`campuslink history` 默认显示中文，时间末尾标注时区偏移。输出重定向或接入管道时默认返回 JSON。可加 `--text` 或 `--json` 指定格式，例如 `campuslink history --json`。LuCI 的 RPC 接口保持不变。

`Permission denied, please try again` 表示 SSH 登录未通过，请检查路由器账号和密码。看到 `Portal origin` 说明已进入认证参数配置。

## 手动安装

已用 Windows 助手选 `1 Install/Upgrade` 的用户跳过这一步。其他用户请先解压 ZIP，在解压目录的电脑终端执行以下命令。替换示例端口与路由器 IP。`-O` 表示使用传统 SCP 传输，适合没有 SFTP 服务的 OpenWrt。

```sh
scp -O -P 22 campuslink-arm64.tar.gz root@192.168.8.1:/tmp/campuslink-arm64.tar.gz
ssh -p 22 root@192.168.8.1
```

首次连接请先核对路由器的 SSH 主机指纹。登录路由器后执行以下安装命令。

```sh
(
  set -eu
  umask 077
  d=$(mktemp -d /tmp/clink.XXXXXX)
  trap 'cd /; rm -rf "$d"' EXIT
  cd "$d"
  tar -xzf /tmp/campuslink-arm64.tar.gz
  sh install.sh
)
```

升级用户请按上面的升级步骤解锁。首次安装看到 `CampusLink 1.3.1 OK` 后，任选 LuCI 或 SSH 完成配置。若已在 SSH 会话中，请从下文 SSH 第 2 步开始。

## LuCI 网页配置

LuCI 是 OpenWrt 的网页管理后台。安装插件后重新登录并刷新页面。若浏览器提示证书不可信，请改用 SSH 或 Windows 助手。

1. 通过可信 HTTPS 进入 **服务 → 校园网重连**。在「认证设置」填入网关、AC ID 和账号后缀，点「保存认证设置」。
2. 点「立即检测」。已在当前线路登录时应看到「校园网已认证」。若显示「无法确认网络状态」，先核对网关地址和线路。
3. 点「设置账号」，填写不含后缀的账号、两次校园网密码和两次独立解锁密码。解锁密码需 14–128 位可打印 ASCII 字符，可含空格。
4. 点「加密保存并启动」。看到「自动重连已开启」即可关闭页面。服务或路由器重启后，点「解锁并启动」并输入解锁密码。

## 通过 SSH 单独配置

适合已安装 1.3.1、希望全程使用终端的用户。Windows 助手和 LuCI 与下列命令共用同一份配置，选一种方式即可。**每次执行一条命令，等交互提示完成后再执行下一条。**

### 1. 连接 OpenWrt

若已登录路由器，直接从第 2 步开始。否则在电脑终端执行下面的命令。将示例 IP 和端口换成自己的路由器管理地址和 SSH 端口。首次连接先核对主机指纹，按提示输入路由器 root 密码。

```sh
ssh -p 22 root@192.168.8.1
```

看到路由器的命令提示符后，在这个 SSH 会话里执行其余命令。全程无需把密码写进命令行。

### 2. 保存认证参数

```sh
campuslink configure
```

看到 `HTTP does not verify the server` 是对 HTTP 网关的安全提示。仅使用已核实的学校官方地址，支持可信 HTTPS 时优先使用。按以下顺序逐项输入，每项按回车确认。

| 终端提示 | 应输入的内容 |
| --- | --- |
| `Portal origin` | 上文查到的学校认证网关（与路由器管理 IP 分开填写），保留 `http://` 或 `https://`，不要带登录路径 |
| `AC ID (digits)` | 当前线路的 `ac_id` 数字 |
| `Account suffix` | 包含 `@` 的完整后缀，无后缀直接回车 |
| `Type SAVE to confirm` | 核对屏幕上显示的三项参数，确认无误后输入大写 `SAVE` |

看到 `Portal settings saved` 表示已保存。可用 `campuslink profile` 复核，注意不要公开输出。若提示 `Gateway changes are blocked while an account is stored`，已有账号绑定了参数。只想解锁时请直接执行 `campuslink unlock`。

### 3. 检查认证状态

```sh
campuslink check
```

查看中文检测结果，括号内为状态码。这一步只查当前状态，不能验证账号、密码或运营商后缀是否正确。

| `code` | 含义和下一步 |
| --- | --- |
| `online` | 网关报告已认证，可继续设置账号 |
| `offline` | 网关报告未认证。确认连接的是目标线路后可继续 |
| `missing_ip` | 暂未取得有效内网地址，先检查路由器上联和地址分配 |
| `settings` / `unknown` | 参数未配置或无法识别网关。核对 `campuslink profile` 和认证地址，排查线路或代理影响 |
| `limited` | 网关限制查询频率，稍后再试 |

### 4. 加密保存账号并启动

```sh
campuslink encrypted-setup
```

输入时屏幕不显示字符，按提示依次输入以下五项。

1. `Account` 填校园网账号，不含后缀。允许 1–24 位英文字母、数字、点、下划线或短横线。
2. `Campus password` 填学校上网密码，支持 1–128 位可打印 ASCII 字符。
3. `Repeat campus password` 再输入一次校园网密码。
4. `New unlock phrase` 设置独立的解锁密码，使用 14–128 位可打印 ASCII 字符，可含空格。不要与账号、校园网密码或路由器密码相同。
5. `Repeat unlock phrase` 再输入一次解锁密码。

看到 `ENCRYPTED OK` 和 `UNLOCKED - auto reconnect ON` 后，运行 `campuslink status`。确认「自动重连」显示「已开启」后，可以退出 SSH。要确认实际登录结果，可在下次自然掉线后运行 `campuslink history` 查看记录。

### 5. 重启后恢复自动重连

路由器或服务重启后，重新连接 SSH，执行下面的命令，输入第 4 步设置的解锁密码即可。

```sh
campuslink unlock
```

无需重新配置网关或账号。手动暂停可用 `campuslink lock`，不会注销当前校园网会话。

## 忘记解锁密码怎么办

**原解锁密码无法找回。只要还知道校园网账号和校园网密码，就能重新加密保存，无需旧解锁密码或卸载插件。** 如果忘记的是校园网密码，请先通过学校或运营商的官方渠道重置。

| 操作入口 | 更换解锁密码的步骤 |
| --- | --- |
| Windows 助手 | 已解锁时先选 `6 Lock`，再选 `4 Set account`。出现替换提示时输入大写 `REPLACE` |
| SSH | 已解锁时先执行 `campuslink lock`，再执行 `campuslink encrypted-setup`。看到 `Type REPLACE to continue` 时输入 `REPLACE` |
| LuCI 网页 | 在可信 HTTPS 后台打开「服务 → 校园网重连」。已解锁时先点「上锁并暂停」，再点「更换账号或解锁密码」并确认 |

重新输入不含后缀的账号、两次校园网密码和两次新解锁密码。保存成功后，旧加密账号会被替换，认证网关、AC ID、后缀和检测设置都会保留。仅更换解锁密码时，**不用清除账号，也不要选 `9 Remove`**。

## 调整与维护

- 在「检测与记录」中修改正常检测间隔（5–3600 秒，默认 15）、掉线复查间隔（1–300 秒，默认 3）、重试冷却时间（60–43200 秒，默认 600）和登录记录条数（0–50，默认 50）。保存后立即生效。0 条关闭记录，调低上限立即清除超出的旧记录。
- 「立即检测」只查询状态。自动重连要求连续两次明确下线，并取得有效内网地址。超时、页面异常或代理故障本身不会触发登录。被拒或提交结果不明时自动上锁，请核对后再解锁。
- 「上锁并暂停」不会注销当前网络。重启后在可信 HTTPS 后台点「解锁并启动」或执行 `campuslink unlock`。
- 更改网关、AC ID 或后缀时，先上锁，确认自己仍知道登录凭据，再点「清除已存账号」并输入 DELETE。保存新的认证设置后重新录入。原账号不会自动转发到新网关。
- SSH 下用 `campuslink profile` 查看认证参数，`campuslink status` 查状态，`campuslink history` 查记录，`campuslink lock` 上锁。`campuslink clear` 会删除账号并清空记录，保留网关和检测设置。
- 如需卸载，在 Windows 菜单选 9 并确认，或执行 `campuslink-remove --yes`。这会删除插件、加密账号与设置，当前网络会话不主动注销。

## 保存位置与隐私

账号和校园网密码通过 AES-256-GCM 加密，保存在路由器 /etc/campuslink/vault。解锁密码用 PBKDF2-HMAC-SHA256 和随机盐派生密钥，迭代 600000 次。网页在浏览器中加密，并通过一次性 P-256 ECDH 密钥封装传给后台。解锁密码不写入配置文件。解锁后运行中的服务需要使用密钥，服务退出后须重新解锁。

网关、AC ID、后缀和定时设置分别以普通配置保存在 /etc/campuslink/portal.json 与 timing.json，仅供本机管理。登录记录仅在内存里保留时间和结果，服务重启后清空。请勿公开路由器备份、认证链接或含配置的截图。

本地加密不能保护已被控制的路由器或浏览器，也不能替代认证网关的 TLS。使用 HTTP 网关时，链路上的账号和认证数据仍有被观察或篡改的风险。
