# AITS 串口桥协议速查

## 架构与部署位置

- `aits_serial.exe`：GUI 主程序，独占串口，在本机 `127.0.0.1:7566` 暴露一行文本协议（只监听回环、无认证）。
- `aits_ai.exe`：命令行客户端，给 AI / 脚本 / 批处理调用。
- MCP 服务器：`mcp-server/server.py`（stdio，本地 `.venv`，mcp 2.3.0 / MCPServer），TeleAgent 注册名 `aits-serial`；注册 JSON 在 `mcp-server/teleagent-mcp-config.json`。
- 当前部署：`C:\Users\zj\Desktop\赛道1赛道4\AITS\`；以 TeleAgent 工具设置里实际注册的路径为准。

## 一行协议（TCP 127.0.0.1:7566）

一次 TCP 连接一条请求，`\n` 结尾，回一行 JSON。实测可用请求：

| 请求 | 说明 |
|---|---|
| `STATUS` | 桥状态：`open / port / baud / rx / tx / bridge / pid` |
| `PORTS` | 本机可用串口列表 |
| `OPEN <COMx> <baud>` | 打开/切换串口 |
| `CLOSE` | 关闭串口（设备侧会话随之结束） |
| `SEND <文本>` | 原样发送，支持转义 |
| `SENDHEX <hex>` | 按十六进制字节发送 |
| `CMD <idle_ms> <timeout_ms> <文本>` | 发送并等回显；**不自动补回车** |
| `READ <ms>` | 读自上次读取以来的增量数据（游标式） |
| `MARK` | 重置读取游标 |

实测边界（2026-11，H3C MSR1000 / Comware 9.1.041 R9119P12）：

- `CMD` 空文本 = 什么都不发（`sent: 0`）；只发回车用 `CMD <idle> <timeout> \r`，实测 `\r` 在 CMD 下正确转为 1 字节 CR、设备回提示符。
- `SEND` 的 `\xNN` 十六进制转义可靠（`\x20` → 1 字节空格）；`\r` 在 SEND 下一次实测出现设备收到字面 `\r` 两字符的异常——**精确控制字节一律用 `\x0d`（CR）/ `\x0a`（LF）**。
- 设备回显含 `\r\r\n`（回显 CR + 输出 CRLF），raw 查看多空行属正常，JSON 解析不受影响。
- 每次调用都是新 TCP 连接、不向串口写额外字节 → 设备侧登录态/视图跨调用保持。

## aits_ai.exe CLI

```powershell
aits_ai.exe --status                     # 桥/串口状态
aits_ai.exe --ports                      # 串口列表
aits_ai.exe --cmd "display clock"        # 发命令（CLI 层自动补回车）
aits_ai.exe --cmd ""                     # 只发回车：探提示符 / Password:
aits_ai.exe --read 800 --raw             # 只读增量，不发字节
aits_ai.exe --send "text"                # 原样发送
aits_ai.exe --hex "41 54 0D"             # 十六进制发送
```

- 可调参数：`--idle <ms>`（默认 800）、`--timeout <ms>`、`--raw`（纯文本；默认一行 JSON：`ok / sent / ms / bytes / output / hex`）
- 退出码：`0` 成功 / `2` 设备或串口错误 / `3` 连不上主程序

## MCP 工具默认值（注册名 aits-serial）

| 工具 | 作用 | 关键参数默认值 |
|---|---|---|
| `aits_serial_status` | 桥 + 串口状态（含 ping） | — |
| `aits_serial_ports` | 串口列表 | — |
| `aits_serial_open` | 打开/切换串口 | `baud=9600` |
| `aits_serial_close` | 关闭串口 | — |
| `aits_serial_cmd` | 发命令收回显（自动补回车） | `idle_ms=800, timeout_ms=3000, max_chars=4000` |
| `aits_serial_send` | 原样发字节 | `text` |
| `aits_serial_read` | 只读增量 | `wait_ms=800, max_chars=4000` |
| `aits_serial_script` | 批量执行 NetCfg 脚本 | `dry_run=true, stop_on_error=true, idle_ms=800, line_timeout_ms=8000, max_chars_per_line=2000` |

回显附加字段：`hints`（More / Password / 空回显等情形的操作提示）、`prompt`（从回显尾部提取的当前提示符，用于判断所在视图）。
