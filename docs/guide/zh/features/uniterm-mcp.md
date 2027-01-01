# uniTerm MCP（外部 AI Agent）

uniTerm 可以作为 MCP(Model Context Protocol)服务器运行,让 Claude Code、Codex、ZCode、Kimi、Gemini CLI、Trae、WorkBuddy、DeepSeek 等外部 AI Agent **直接在 uniTerm 管理的远程主机上执行命令、读取输出、传输文件**。

核心原则:**凭据永远留在 uniTerm**。Agent 拿不到任何密码或私钥——它只是向 uniTerm 发起请求,由 uniTerm 用已保存的连接代为执行,每一步都经过审批与审计。

## 工作原理

```
外部 Agent(Claude Code / Codex / ...)
      │  MCP over Streamable HTTP + Bearer Token
      ▼
uniTerm(127.0.0.1:61207/mcp)
      │  审批弹窗 → 策略引擎 → 审计日志
      ▼
已保存的 SSH 连接(凭据不出应用)
```

- **默认仅监听本机回环地址**（127.0.0.1），远程访问需要手动开启
- **每个客户端一枚 Bearer 令牌**,明文只在生成时显示一次,服务端只存哈希
- 所有调用记录在 `<数据目录>/mcp-audit.log`(JSONL),包含客户端名、命令、退出码

## 启用步骤

### 1. 打开 MCP 服务器

设置(`⌘,`)→ **uniTerm MCP**:

1. 打开「启用 uniTerm MCP」开关,状态行显示 `运行中 · 127.0.0.1:61207`
2. 按需调整:
   - **监听端口**(默认 61207,改后需重新生成接入配置)
   - **命令审批策略**(见下文)

所有工具默认全部可用,副作用完全由审批策略约束。

![uniTerm MCP 设置](/imgs/mcp_server_light.webp)

### 2. 生成令牌并接入客户端

1. 令牌名称填一个可辨识的名字(如 `claude-code`)→ 点「生成令牌」
2. 弹出「接入 AI 客户端」向导:**令牌只显示这一次**,请立即复制
3. 切换到你要用的客户端 tab,一键复制对应的配置

::: warning 令牌只显示一次
令牌明文不做存储(服务端只有 SHA-256 哈希),关闭向导后无法再查看。丢了只能重新生成——同名生成会轮换旧令牌,旧令牌立即失效,需同步更新客户端配置。
:::

### 3. 客户端配置示例

**Claude Code**(任意项目目录执行):

```bash
claude mcp add --transport http uniterm http://127.0.0.1:61207/mcp \
  --header "Authorization: Bearer <你的令牌>"
```

**Codex**(`~/.codex/config.toml` 追加):

```toml
[mcp_servers.uniterm]
url = "http://127.0.0.1:61207/mcp"
http_headers = { "Authorization" = "Bearer <你的令牌>" }
```

**ZCode**(`~/.zcode/cli/config.json` 的 `mcp.servers` 合并):

```json
{
  "mcp": {
    "servers": {
      "uniterm": {
        "type": "http",
        "url": "http://127.0.0.1:61207/mcp",
        "headers": { "Authorization": "Bearer <你的令牌>" }
      }
    }
  }
}
```

**Trae**(项目根 `.trae/mcp.json` 或用户级 `~/.trae/mcp.json`):

```json
{
  "mcpServers": {
    "uniterm": {
      "url": "http://127.0.0.1:61207/mcp",
      "headers": { "Authorization": "Bearer <你的令牌>" }
    }
  }
}
```

**WorkBuddy**(连接器目录 `~/.workbuddy/connectors-marketplace/connectors/uniterm/mcp.json`,并在 App 内启用):

```json
{
  "mcpServers": {
    "uniterm": {
      "type": "streamableHttp",
      "url": "http://127.0.0.1:61207/mcp",
      "headers": { "Authorization": "Bearer <你的令牌>" }
    }
  }
}
```

**DeepSeek**(dsh 的 Cordis overlay 片段,保存为 `uniterm.cordis.yml`,启动时 `dsh web --patch <该文件>`;令牌放在环境变量 `UNITERM_MCP_TOKEN` 中):

```yaml
- id: mcp-uniterm
  name: '@deepseek-ai/dsh-mcp-client'
  config:
    serverName: uniterm
    transport: streamable-http
    url: http://127.0.0.1:61207/mcp
    headers:
      Authorization: !!js `Bearer ${process.env.UNITERM_MCP_TOKEN}`
    toolCallTimeoutMs: 130000
```

**Kimi**(任意项目目录执行):

```bash
kimi mcp add --transport http uniterm http://127.0.0.1:61207/mcp \
  --header "Authorization: Bearer <你的令牌>"
```

**Gemini**(`~/.gemini/settings.json` 的 `mcpServers` 合并):

```json
{
  "mcpServers": {
    "uniterm": {
      "type": "http",
      "url": "http://127.0.0.1:61207/mcp",
      "headers": { "Authorization": "Bearer <你的令牌>" }
    }
  }
}
```

## 远程客户端与端口转发

直接远程访问仅适用于可信网络。MCP 端点使用明文 HTTP，不加密流量或令牌。

1. 在「设置 → uniTerm MCP」中开启「允许远程访问」。监听地址变为 `0.0.0.0:<端口>`；服务重启会断开现有 MCP 连接。
2. 将远程客户端的 URL 配置为 `http://<本机IP>:61207/mcp`，并提供 Bearer 令牌。使用客户端可访问的本机 IPv4 地址或主机名，不要使用 `0.0.0.0`。按需在本机防火墙中放行监听端口。
3. 在令牌接入向导中填写服务器地址，再复制客户端配置。如果端口转发使用了其他端口，还需调整复制配置中的端口。

远程模式也允许端口转发请求使用非本机 `Host`，解决 `Forbidden: invalid Host header` 报错。令牌鉴权和命令审批继续生效。请求携带 `Origin` 时，必须与端点的来源一致；跨站浏览器请求仍会被拒绝。

如果 AI Agent 运行在远程 Linux 服务器上，可以使用 SSH 反向隧道加密连接，并保持「允许远程访问」关闭。在运行 uniTerm 的电脑上执行：

```bash
ssh -N -R 127.0.0.1:61208:127.0.0.1:61207 user@remote-linux
```

在远程 Linux 服务器上，将 Agent 的 URL 设为 `http://127.0.0.1:61208/mcp`，并提供 Bearer 令牌。SSH 服务器需要允许远程端口转发；Agent 使用期间保持 SSH 命令运行。此方式使用回环 `Host`，可在默认的仅本机模式下连接。

关闭「允许远程访问」后，服务重新监听 `127.0.0.1`，并恢复仅允许本机 Host 的校验。

## 开始使用

接入后,直接用自然语言对 Agent 下达任务,例如:

> 用 uniterm 列一下我有哪些 SSH 连接,然后在 web-01 那台上跑 `nginx -t` 看看配置有没有问题

Agent 会自动调用相应工具完成「发现连接 → 建立会话 → 执行命令 → 读取结果」的全流程。Agent 通过 `connect` 建立的连接会在 uniTerm 中打开终端标签页,**你全程可见,也可以随时接管输入**。

## 工具一览

| 工具 | 组 | 说明 |
|------|----|------|
| `list_connections` | 发现 | 列出已保存的 SSH 连接(id、名称、host、user)。**永不返回凭据** |
| `list_sessions` | 发现 | 列出当前活动会话(id、标题、状态、当前目录) |
| `connect` | 执行 | 按连接 id 建立新 SSH 会话(打开前需审批) |
| `exec_command` | 执行 | 在已连接会话上执行命令:独立非 PTY 通道,stdout/stderr 分离、真实退出码,不影响你正在使用的终端 |
| `get_command_output` | 执行 | 按命令 id 轮询长命令的输出与状态(超过 20 秒自动转异步) |
| `interrupt_command` | 执行 | 向运行中的命令发送 SIGINT / SIGTERM / SIGKILL |
| `upload_file` | 文件 | 上传本地文件到远程主机(流式,内容不经过模型) |
| `download_file` | 文件 | 下载远程文件到本地(流式) |
| `list_remote_dir` | 文件 | 列出远程目录(500 条上限) |
| `read_remote_file` | 文件 | 读取远程文件内容(≤256KB,支持分页) |
| `browser_open` | 浏览器 | 在浏览器会话窗口打开 http(s) 地址(设备 Web 页面),保留窗口登录态,等待页面加载 |
| `browser_snapshot` | 浏览器 | 读取当前页面标题、地址、可见文本与可交互元素(带 ref);密码框值永不返回 |
| `browser_click` | 浏览器 | 按 ref 用原生鼠标事件点击;「重启 / 恢复出厂 / 格式化」为危险级,「保存 / 提交 / 删除」等为写入级 |
| `browser_fill` | 浏览器 | 按 ref 填写输入框或下拉框(不触发提交) |
| `browser_press` | 浏览器 | 按 Enter / Tab / Esc 等按键(Enter 可能提交表单,按写级审批) |
| `browser_screenshot` | 浏览器 | 截取当前页面:保存为本地 PNG 并同时回传图片内容 |

**浏览器连接(设备 Web 配置)**:在「新建连接 → 终端 → 浏览器」打开一个带地址栏的 Edge/Chrome 窗口(起始 URL 可留空,自己在地址栏输入设备地址)。连接里保存的用户名/密码会自动填充设备登录页,登录态随连接保留。外部 Agent 通过 `list_sessions` 找到 `type=browser` 的会话(带 `cdpPort`)后,用 `browser_*` 工具经 CDP 驱动同一窗口;也可用 `connect` 打开已保存的浏览器连接。写级/危险级操作走审批与审计;`browser_snapshot` 读到的页面文本进入防注入观察缓冲。

**内置 AI 也能用**:同一组工具通过进程内 MCP 会话提供给内置 AI 面板(`mcp__timdft__browser_*` 和 `mcp__timdft__list_sessions`),无需开启 MCP 服务或配置令牌——打开浏览器后,直接在内置 AI 对话里让它配置设备即可;只读浏览不逐条弹窗,写级/危险级操作仍走审批。

**典型工作流**:`list_connections` / `list_sessions` 找到目标 → 没有会话就 `connect` → `exec_command` 执行 → 长命令用 `get_command_output` 轮询 → 需要搬文件用 `upload_file` / `download_file`。

## 命令审批策略

| 策略 | 行为 |
|------|------|
| 每条命令都确认(默认) | 任何 `exec_command` / `connect` / 文件传输都弹窗确认 |
| 仅写入类命令确认 | 命令分级为「写入」及以上才弹窗(如 mv、systemctl restart、重定向) |
| 仅危险命令确认 | 仅危险级命令弹窗(rm -rf、mkfs、`curl \| sh`、写 /etc 等) |
| 全部放行 | 不弹窗,**但危险级命令仍然强制弹窗** |

审批弹窗会显示:请求的客户端名、目标连接、**完整命令全文**。你可以:

- **允许** — 执行
- **拒绝** — 阻断执行
- **拒绝并说明** — 理由会回传给 Agent,它能据此调整方案

::: warning 超时即拒绝
110 秒内未响应(切走了窗口、不在电脑前),审批自动拒绝并告知 Agent「用户未响应」。这是刻意设计:宁可让 Agent 重试,也不让命令在你不知情时执行。
:::

## 文件传输的审批

`upload_file` / `download_file` 的本地路径和远端路径都不受目录限制,但**每次传输都会弹审批**——传输属于写操作,会覆盖远端或本地的同名文件。弹窗里可以看到完整的源路径和目标路径,不想传就拒绝。

## 任务路由与能力层

`timdft_agent_route` 把任务分为主场景(kb / netcfg / device_change / general),返回**全部命中场景**(`kinds`)、**判定依据**(`match=intent` 关键词命中 / `domain` 域词兜底)、该任务需要的**全部能力层**(`layers` / `skills`,主层在前)与有序步骤。

**排障意图优先作主层**:只要命中排障/故障词,主层就是 kb(查库定策先行),生成与纪律作支撑层。这样「排查断网并生成一份华为配置」这类复合任务不会被子场景抢走主层而拿不到知识库全文。意图词全不命中、但文本含装维域词汇(设备/交换机/光猫/VLAN 等)时兜底归 kb,并标记 `match=domain` 提示这是启发式判定,行动前应先确认场景;不含域词汇的普通问题仍为 general,不加载技能。

知识库层与生成规范层是**横切能力**,不是互斥的任务类别:网络配置与故障处理都会用到。因此 kb 层在两个场景常驻;涉及编写配置时带入生成规范层;涉及下发或排障后续改动时带入纪律执行层。配置生成的步骤保留技能自身的「知识库补充查询」,变更与排障步骤从「查库定策」开始。

内置 AI 经 `GetAgentSkillContext` 分级加载:主层给技能全文,支撑层只给具名指引(其核心小节已随共享规则每轮注入,不重复下发),避免挤占设备回显与 Diff 的上下文空间。外接智能体按 `skills` 顺序用 `timdft_skill_read` 自行取用。

## 安全模型速查

| 层 | 机制 |
|----|------|
| 传输 | 默认仅回环监听，可手动开启远程 IPv4 访问；校验 Origin，所有客户端均需 Bearer 令牌；可用 SSH 加密连接 |
| 认证 | 每客户端一枚令牌,SHA-256 存储,可吊销,可热加载；令牌只标识客户端,不做工具级权限区分 |
| 授权 | 审批策略矩阵(命令按风险分级,策略决定何时弹窗)；所有令牌与内置 AI 可用工具一致；写/变更类工具另需当前规则版本回执(先调 timdft_agent_bootstrap),缺失即拒绝并给出短指引,完整规则由 bootstrap 响应携带,只读工具不设卡 |
| 执行 | 独立 exec 通道,不触碰你的交互终端;并发上限 8,单命令 5 分钟硬超时 |
| 审计 | JSONL 全量记录(客户端 / 工具 / 命令 / 退出码 / 审批结果) |
| 凭据 | 永不出应用——Agent 看不到任何密码、私钥、密钥内容 |

## 常见问题

**`claude mcp list` 显示连接失败?**
确认设置页开关已打开且状态行为「运行中」;若改过端口,客户端配置里的 URL 也要同步改。

**调用返回 401?**
令牌错误或已被吊销/轮换。重新生成令牌并更新客户端配置。

**写操作被拒绝并返回一大段规则?**
这是规则回执闸门:写/变更类工具要求先调 `timdft_agent_bootstrap`(无参数)取得当前 rulesVersion。拒绝响应只给短指引与所需版本号,完整共享规则在 bootstrap 响应里,取到回执后重试即可。技能文件更新后 rulesVersion 会变,需要重新取一次回执。只读查询与知识库检索不受影响。

**重复读同一个技能文件为何只返回一段提示?**
`timdft_skill_read` 按客户端记录已读文件与内容哈希,同一未变文件不重发全文。确需重新获取(例如上下文已被压缩)时传 `force=true`。文件内容变更后会照常返回新全文。

**命令一直没有执行?**
大概率在等审批弹窗——切回 uniTerm 窗口处理。110 秒未响应会自动拒绝。

**exec_command 报 `session is not connected`?**
Agent 需要先 `connect` 建立会话;或你在 uniTerm 里手动打开该主机的终端标签页,再让 Agent `list_sessions` 找到它。

**上传/下载一直在等确认?**
传输属于写操作,每次都会弹审批——切回 uniTerm 窗口处理。110 秒未响应会自动拒绝。

**令牌丢了怎么办?**
无法找回(设计如此)。重新生成一枚,客户端配置同步更新。旧令牌立即失效。

> AI生成
