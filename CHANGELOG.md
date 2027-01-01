# TIMDFT 更新日志

基于 uniTerm（Apache-2.0）fork 改造的电信装维智能交付与故障处理终端。

## v1.5.84（2027-01-02）

- **F70（中·审批策略独立）内置 AI 与外接 MCP 的命令审批策略分离、互不影响**（`backend/mcp/server.go`、`backend/mcp/tools.go`、`app.go`、`app_mcp.go`、`frontend/src/components/AISidebar.vue`、`frontend/src/i18n/locales/*.json`）
  - 现状问题：内置 AI 面板右下角档位（`aiStore.mode`）只作用于内置 AI 的终端命令（execute_command/start_command）；内置 AI 的 MCP 工具（`mcp__timdft__*` / `mcp__wireshark__*` / `mcp__playwright__*`）审批走服务端 gateExec，取的是「设置→TIMDFT MCP→命令审批策略」——与外接 MCP 共用同一策略，导致内置档位管不到内置工具、改 MCP 设置会影响内置。
  - 修复：`mcp.Env` 新增 `BuiltinPolicy`；`gateExec` / `gateConnect` 改经 `policyFor(ctx)` —— 带令牌（外接 MCP）用 `Policy`（TIMDFT MCP 设置），无令牌（内置 AI 进程内会话 + `RunBuiltinRemoteTool`）用 `BuiltinPolicy`（AI 面板档位）；内置档位由前端 `SetBuiltinApprovalMode(mode)` 同步到后端，默认 `confirm_dangerous`。工具集、判级（bridgeRisk 等）与审计保持同源一致。
  - 文案：「设置→TIMDFT MCP→命令审批策略」描述改为「外接 MCP Agent 执行命令前是否需要你在 TIMDFT 中确认（与内置 AI 面板的档位互不影响）」。
  - 测试：新增 `backend/mcp/gate_policy_split_test.go`（gateExec 7 组内置/外接场景 + `BuiltinPolicy` 为空回退 + gateConnect 3 组）全部通过；`go build ./...` 通过；`go test ./backend/mcp ./backend/mcpclient` 仅 3 个既有环境失败。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.84，UPX 后 44,936,192 字节；`TIMDFT-amd64-installer.exe` 47,433,527 字节。SHA256：`TIMDFT.exe` = `c78f2d27ae717995840b5a73a78619760aff6847398af696d289011d7622862c`；`TIMDFT-amd64-installer.exe` = `87341207f3b75dcb64e4e32912c66be90e7ed4615ae42fdaaf3e7511c2b6b8b5`。

## v1.5.83（2027-01-01）

- **F69（中·内置 AI 对齐）内置 AI 补齐与外接 MCP 的能力/逻辑差距**（`backend/mcp/internal.go`、`backend/mcp/bridge.go`、`backend/mcp/tools_wireshark.go`、`app_ai.go`、`backend/mcpclient/manager.go`、`frontend/src/services/mcpTools.ts`）
  - **工具面**：`InternalToolServer` 补注册 `registerDrawioTools` 与 `registerFileTools`——内置 AI 此前缺 12 个工具（拓扑/drawio 7 个 `timdft_topology*` / `timdft_drawio_library` + `list_remote_dir` / `upload_file` / `download_file`；`connect` / `list_connections` 属终端管理，设计差异）。`contract_test` 共享清单加入拓扑/文件 10 个工具，断言内置与外接同名同 schema。
  - **判级/审批**：内置 AI 直连 mcpclient 的 `mcp__playwright__*` / `mcp__wireshark__*` 此前绕过桥接层（无判级无审批）。新增 `Server.RunBuiltinRemoteTool`：与外接 `BridgeRemoteTools` 同一套 `bridgeRisk` 判级（`browser_evaluate` / `browser_run_code_unsafe` / 危险标签 click → dangerous）、`gateExec` 审批（F66 只读免审批同样生效）、audit、playwright `session_id` 聚焦 + 点击标签回查 + 保存提醒 + 观测缓冲。`CallMCPTool` 对这两个 server 走该方法；`clientLabel(nil)` 记为 `timdft-builtin-ai`。
  - **内置 playwright 补 `session_id` 可选参数**：`ListMCPTools` 返回前由 `addPlaywrightSessionArgHint` 注入 schema 与描述（外接桥接同样参数），可指向 `list_sessions` 的 browser 会话聚焦共享 CDP 代理。
  - **口径**：独立 wireshark helper（内置 AI，无前缀工具名）的链式描述去掉 `wireshark_` 前缀（`wiresharkChainDesc`）；`toAgentToolEntry` 的「External MCP tool」后缀改为「MCP tool」。
  - **测试**：新增 `backend/mcp/builtin_remote_test.go`（gate、confirm_dangerous 下只读豁免、click 标签判级、session_id 聚焦、bare 描述）全部通过；`go build ./...`、`go test ./backend/mcp`、`./backend/mcpclient` 通过（仅 3 个既有环境失败）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.83，UPX 后 44,931,584 字节；`TIMDFT-amd64-installer.exe` 47,427,950 字节。SHA256：`TIMDFT.exe` = `422c57fab073c3253c1b2445798ae7b35e0d69a9d5f7f1ecae9d206c75ac0f94`；`TIMDFT-amd64-installer.exe` = `7e546cbba3376520d2e8d264c0583e3adcf6807b7f987dc31a1790e91d4fb5f0`。

## v1.5.82（2027-01-01）

- **F68（中·Npcap 兼容）netops.ps1 在「Npcap 未勾选 WinPcap 兼容模式 + 系统残留旧 WinPcap wpcap.dll」的机器上误判 Npcap 未安装**（`backend/netops/assets/netops.ps1`）
  - 现象：`timdft_netops_lldpport / loopdetect / dhcpdetect` 均返回 "未找到对应的 Npcap 抓包设备 / MISSING Npcap"；`netops.ps1 check` 显示 `dll_exists=True service=Running devices=0 ready=False`，而 tshark 同机可正常列 21 个接口并抓包（Wireshark 走 Npcap 目录的 dll）。
  - 根因：`C:\Windows\System32\wpcap.dll` 为残留的旧 WinPcap 4.1.3（4.1.0.2980），Npcap 1.10.4 装在 `System32\Npcap\wpcap.dll`（注册表 `WinPcapCompatible=0`，安装时未勾兼容模式，System32 根目录旧 dll 未被覆盖）；`NetOpsPcap` 的 `DllImport("wpcap.dll")` 按默认搜索顺序命中了旧 dll，`pcap_findalldevs` 返回 0 设备。
  - 修复：注册内嵌 C# 前先把库名解析为 Npcap 目录的绝对路径（`System32\Npcap\wpcap.dll` 存在则用之，否则回退短名"wpcap.dll"）；`Get-NpcapStatus` 的 dll 检查顺序改为 Npcap 目录优先。
  - 验证：同机 `netops.ps1 check` → `devices=20 ready=True`；`netops.ps1 loop -Duration 4` 正常抓到广播/ARP 并出判定；重装后 MCP 侧 lldpport/loopdetect/dhcpdetect 待装机复验。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.82，UPX 后 44,938,240 字节；`TIMDFT-amd64-installer.exe` 47,435,328 字节。SHA256：`TIMDFT.exe` = `419ed7180ded0ca943204938e4f5ea72fcc4791fc201cffe354c869a47c53b13`；`TIMDFT-amd64-installer.exe` = `4e1f56bbb478a8ac7d79911535c13e67a3e11995070a71348711cbd7ca763843`。

## v1.5.81（2027-01-01）

- **F67（高·外接可用性）桥接工具（wireshark_* / playwright_*）对外透传远端真实 InputSchema，修复外接 AI 看不到参数签名、空调用被必填校验拒绝的问题**（`backend/mcp/bridge.go`、`app_browser.go`、`wireshark_provision.go`）
  - 现象（实测 O15）：外接 MCP 客户端拿到的桥接工具 schema 是空 `properties` + `additionalProperties`（go-sdk 对 `map[string]any` 入参的默认推导），模型连续 9 次发出空参数调用，`wireshark_analyze_errors` / `wireshark_capture_live` 在参数校验阶段报 `missing properties: ["file_path"] / ["interface"]`；审计日志证明调用已到达服务端，非丢参。
  - 根因：`BridgeRemoteTools` 注册时只填 `Name`+`Description`，未带 `InputSchema`；而发现侧 `mcpclient.DiscoveredTool` 本就已持有远端真实 schema。
  - 修复：`RemoteToolSpec` 增加 `InputSchema any`；两处桥接调用点（playwright / wireshark）把 `t.InputSchema` 一并传入；注册时经 `bridgeInputSchema` 校验后赋给 `mcp.Tool.InputSchema`（go-sdk 显式 schema 优先于推导）。**仅接受 `type=="object"` 的 schema**（SDK 对其他类型会 panic），空/非对象/非法值回退旧空 schema 行为，绝不让畸形远端 schema 拖垮 MCP 服务。
  - 测试：新增 `TestBridgeInputSchema`（透传与回退分支）与 `TestBridgeRemoteToolsExposesRemoteInputSchema`（in-memory tools/list 验证 `interface / duration / required` 出现在对外 schema；无 schema 与坏 schema 的 spec 仍正常注册）。`go test ./backend/mcp`（仅 3 个既有环境失败）、`./backend/mcpclient`、根包 `go build` 通过。**rulesVersion 不变**（未改 instructions）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.81，UPX 后 44,936,704 字节；`TIMDFT-amd64-installer.exe` 47,433,925 字节。SHA256：`TIMDFT.exe` = `2423ccbf20856d86417f5a183272c0eb289ac66a9ada59b370c878b09af9d028`；`TIMDFT-amd64-installer.exe` = `87de2b6e28bee3d5d772970a8889d4919d261cdc11f4bac0f609370bf218e87b`。
- 打包备注：NSIS 应使用 `build\windows\nsis\project.nsi`（TIMDFT 产物名、DictSize 64、vcxsrv 可选）；`build\windows\installer\project.nsi` 为 uniTerm 遗留旧版（DictSize 128，本机报 `deflateInit() failed`），勿用。

## v1.5.80（2027-01-01）

- **F66（中·审批策略）网络工具箱与抓包工具的只读调用在所有审批档位下免命令审批**（`backend/mcp/tools.go` `gateExec`）
  - 需求：网络工具箱（`timdft_netops_*`）与抓包（`wireshark_*`）功能不要审批。实现为**按只读豁免**：这两组里 `risk == RiskRead` 的调用（ping/子网/ARP/扫描/会话与路由查询/LLDP/环路/DHCP/冲突/WiFi 分析/内网测速/摄像头发现与快照，以及 `wireshark_status / capture_guide / list_interfaces / get_protocols / get_packet_statistics / io_stat / conversation_stats / analyze_pcap / analyze_errors / analyze_protocols / extract_fields`）在 confirm_all / confirm_write / confirm_dangerous / bypass 四档下都不再弹命令审批。
  - **不豁免（安全边界，仍须确认）**：`sessiontest`（并发压测）、`localservice`（启停监听）、`wifipassword show`（读 WiFi 密码）、`firewall enable/disable/autostart/apply`、`localsettings flush_dns/dhcp_renew/clear_proxy`、`toolbox`（启动控制台）、`portscan full`（全端口）、`capture_live`（实时抓包）、`netops_run` 的 extra 含 `Confirm` 的压测。这些动作涉及凭据、系统/网络/安全状态变更或压力测试，不能默认静默执行。
  - 反注入回显防线（`commandEchoesObservedOutput`）优先于本豁免；`browser_` 只读豁免规则不变。
  - 测试：新增 `tools_gate_netops_exempt_test.go`（四档下两组只读工具不弹审批；9 个写/危险动作仍各弹一次；其它只读命令在 confirm_all 下仍弹）。`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.80，UPX 后 44,936,192 字节；`TIMDFT-amd64-installer.exe` 47,433,701 字节。SHA256：`TIMDFT.exe` = `e58702fdc63f8cf1d2fce862cb84e747e92623f12e4ae53ac7f1385876a9ef1f`；`TIMDFT-amd64-installer.exe` = `c8b8bc537415cf3db4b6adbe3c689ab825d2814d06e613a02960587d42e17928`。

## v1.5.79（2027-01-01）

- **F65（中·抓包工具链）12 个 `wireshark_*` 工具改为「链式描述」，按两条链 + 一个辅助组织**（`backend/mcp/tools_wireshark.go`、`instructions.go`）
  - 评估结论：不做 12 个串成一条——分析现成 pcap 时前置的实时抓包环节是多余的，所以拆成**链A（实时抓包）+ 链B（pcap 分析）+ 辅助（协议清单）**，并**不在代码层强制顺序**（分析类工具可独立使用），只用描述与指引。
  - 新增包级 `wiresharkChainDescriptions` 表，12 条描述统一为「第几环 + 上一环 + 下一环 + file_path 怎么传 + 只读/写类」：
    - 链A：`status`（第1环 状态检查）→ `capture_guide`（第2环 接线/授权引导）→ `list_interfaces`（第3环 选网卡）→ `capture_live`（第4环 抓包并返回 file_path，写类需回执）
    - 链B：`get_packet_statistics`（第1环 全局统计）→ `io_stat`（第2环 分时 I/O）/ `conversation_stats`（第2环 会话统计）→ `analyze_errors`（第3环 异常检测）→ `analyze_pcap`（第4环 报文解码）→ `extract_fields`（第5环 字段提取）/ `analyze_protocols`（第5环 协议细解）
    - 辅助：`get_protocols`（写 `protocol=` 或 `-Y` 前先查）
  - `instructions.go` 第 8 条同步改成「链A / 链B」表述；`capture_guide` 返回的 7 步指引保持不变。
  - 测试：新增 `tools_wireshark_chain_test.go`（12 条描述齐全、链A 四环标注与衔接、链B 各环标注、`file_path` 传递、辅助标记）；`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）、`go test ./backend/wireshark` 全过。**instructions 文本变化 → `rulesVersion` 再变**。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.79，UPX 后 44,931,584 字节；`TIMDFT-amd64-installer.exe` 47,428,641 字节。SHA256：`TIMDFT.exe` = `a713492d99c708e2b69d794f273332c78a19790c362908bc58fe607af9accb9d`；`TIMDFT-amd64-installer.exe` = `bef6bcfcd31ff82d86b51953e2893253fee18f7afec96aae1fec1beaa82d4e56`。

## v1.5.78（2027-01-01）

- **F64（中·工具箱功能映射）网络工具箱 23 项 UI 功能全部有对应 MCP 工具与中文功能描述，AI 可按功能名找到工具**（新增 `backend/mcp/tools_netops_features.go`、`app_netops_mcp.go`；`tools_netops.go` / `tools_netops_extra.go` 描述统一；`server.go` Env 扩展）
  - **新增 14 个功能工具 + 1 个能力目录**：
    - 诊断检测：`timdft_netops_portscan`（端口扫描，quick/common/normal/full/端口列表，全端口为 dangerous）
    - 速度测试：`timdft_netops_lanspeed`（内网测速，内置引擎/iperf3）、`timdft_netops_sessiontest`（并发 TCP 压测，dangerous）
    - 诊断检测：`timdft_netops_lldpport`（终端端口 LLDP/CDP）
    - 故障检测：`timdft_netops_loopdetect`（环路）、`timdft_netops_dhcpdetect`（DHCP）、`timdft_netops_ipconflict`（IP 冲突）
    - 无线和监控：`timdft_netops_wifianalysis`（WiFi 分析）、`timdft_netops_camera`（摄像头 scan/snapshot）
    - 实用工具：`timdft_netops_wifipassword`（WiFi 密码，list 只读 / show 为 dangerous）、`timdft_netops_localsettings`（本机设置 show 只读，flush_dns/dhcp_renew/clear_proxy 为 write）、`timdft_netops_toolbox`（运维百宝箱，打开本机控制台为 write）
    - 网络服务：`timdft_netops_localservice`（HTTP/TFTP/Syslog/DHCP/RADIUS/FTP/SSH/Telnet/NFS/S3 启停，dangerous）、`timdft_netops_firewall`（远端 firewalld/ufw：probe/list_rules 只读，enable/disable/autostart_on/off/apply 为 dangerous；**只用已保存连接凭据，不接收内联密码**）
    - 能力目录：`timdft_toolbox_catalog`（23 项 UI 功能 → 工具/action、full/partial/ui_only、只读/写类、注意事项）
  - **`timdft_netops_ping` 扩展**：新增 `intervalMs / timeoutMs / sizeBytes / tcpPort` 参数（复用 UI `NetopsPingStart` 同源作业），覆盖「单个 / 连续 / 指定包长 / 循环 TCP Ping（tcping）」；未给这些参数时保持原简单 ICMP 行为；批量/网段仍用 `timdft_netops_pingmulti`，单次 TCP 握手时延用 `timdft_netops_conntest`。
  - **描述统一**：现有 23 个 `timdft_netops_*` 与 `timdft_netops_run` 的描述改为「中文功能名 + 子功能 + 只读/写类」，并保留“TIMDFT 内置、优先于外部工具”的口径。
  - **规则回执**：`requiresRulesReceipt` 增加 `sessiontest / localservice / localsettings / wifipassword / toolbox / firewall / portscan`（写或危险动作需先 `timdft_agent_bootstrap`）。
  - **指引同步**：`instructions.go` 第 8 条改为「23 项功能都有对应工具，完整映射见 `timdft_toolbox_catalog`，并补上 `wireshark_get_protocols`」；`router.go` kb 工作流第 3 步改为「本机网络诊断先查 `timdft_toolbox_catalog` 再用 `timdft_netops_*`」。**instructions 文本变化 → `rulesVersion` 变化**。
  - **边界**：摄像头只开放发现与 RTSP 快照（厂商操控/批量升级仅 UI）；WiFi 密码 show 明文为 dangerous；会话压测与本地服务启停为 dangerous；防火墙规则编辑仍在 UI。
  - **测试**：新增 `backend/mcp/tools_netops_features_test.go`（目录 23 项与合法性、新工具注册 schema、回执分类、ping 新字段、PS 不可用报错）。`go build ./...`、`gofmt`、`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）、`go test ./backend/netops ./backend/wireshark` 全过。
  - **注意**：MCP SDK 的 jsonschema 描述**不能含 `=`**（报 `tag must not begin with 'WORD='`），本版所有新 tag 已规避。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.78，UPX 后 44,932,608 字节；`TIMDFT-amd64-installer.exe` 47,430,280 字节。SHA256：`TIMDFT.exe` = `8705e020a74735beaf8d0e311b3fbd05dcfcfda817ca617196b9ad6d6d7ec736`；`TIMDFT-amd64-installer.exe` = `8e36e52a1513cc416ff503b4cba95a14611af4460ffa37ed3c29592a5d384f26`。

## v1.5.77（2027-01-01）

- **F63（中·指引缺口）排障任务「需要抓包/本机探测时优先用 TIMDFT 内置工具」没有任何产品侧指引，外接 AI 可能另找外部抓包软件**（`backend/mcp/instructions.go`、`backend/mcp/router.go`、`backend/mcp/tools_wireshark.go`、`backend/mcp/tools_netops.go`、`backend/wireshark/service.go`）
  - 背景：v1.5.76 检查发现 `instructions.go` / `router.go` / 三个技能文本里 `wireshark`、`netops` 均 0 命中——`wireshark_*`（12 工具）与 `timdft_netops_*`（23 工具）虽然已注册、可见、有描述，但没有任何指令把它们挂到排障/配置工作流上，AI 用不用全靠自己判断。
  - 修 1（`instructions.go`）：MCP initialize / `timdft_agent_bootstrap` 下发的纪律新增第 8 条——名称以 `wireshark_` 和 `timdft_netops_` 开头的工具是 TIMDFT 内置的本机抓包与网络探测能力，任务需要抓包、丢包/时延/握手失败分析、本机连通性测量时优先用它们，不要另找外部抓包软件（Wireshark 命令行、tcpdump）或其他 MCP 的抓包/扫描服务；给出抓包链（`wireshark_status` → `capture_guide` → `list_interfaces` → `capture_live`；已有 pcap：`get_packet_statistics` / `io_stat` / `conversation_stats` → `analyze_pcap` / `analyze_errors` / `analyze_protocols` / `extract_fields`）与本机探测清单（`timdft_netops_ping` / `pingmulti` / `tracert` / `hostscan` / `conntest` / `dns` / `ssl` / `mtu` / `ipcheck` / `connstats` / `portproc` / `routes` / `arp` / `sessions`，以及 `netops_run` 的 loop/conflict/dhcp/port/session/camera），并写明「串口/SSH 会话 ≠ 能抓到设备流量，需镜像口/TAP」与「`netops_run` 的 extra 含 Confirm 属写类，需先 bootstrap 回执」。
  - 修 2（`router.go`）：kb 工作流新增一步「需要看报文或本机验证时先用 TIMDFT 内置工具：`wireshark_capture_guide` → `wireshark_list_interfaces` → `wireshark_capture_live`（pcap 用 `wireshark_get_packet_statistics` → `wireshark_analyze_*`）；本机探测 `timdft_netops_ping` / `tracert` / `hostscan` / `netops_run`，不要另找外部抓包软件或其他 MCP 的抓包/扫描服务」；`kbTerms` 补「抓包 / 抓个包 / 报文 / pcap / wireshark / tracert / traceroute / ping / 端口扫描 / 网段扫描 / 冲突」→ 这类输入落入 kb 工作流（原来可能落到 general）。
  - 修 3（工具描述）：`wireshark_capture_guide` / `wireshark_capture_live` 描述加「TIMDFT's built-in capture chain (local tshark + Wireshark GUI)… use these wireshark_* tools first instead of external capture software or another capture MCP」；`timdft_netops_ping` / `tracert` / `pingmulti` / `hostscan` / `run` 描述加「TIMDFT built-in local probe / toolbox… prefer it over external … tools」。
  - 修 4（`wireshark/service.go` `CaptureGuide` 返回文案）：注明「TIMDFT 已内置本机抓包（wireshark_* 工具，本机 tshark + Wireshark GUI，无需另装抓包 MCP）；需要抓包排查时优先走本流程，不要另找外部抓包软件」。
  - 测试：`instructions_test.go` 关键词补 `wireshark_capture_guide` / `wireshark_capture_live` / `timdft_netops_ping` / `timdft_netops_run` / 「不要另找外部抓包软件」（动态与兜底两条路径）；`router_test.go` 新增 `TestRouteFaultWorkflowMentionsBuiltInDiagnostics`。gofmt、`go vet ./backend/mcp ./backend/wireshark`、`go test ./backend/mcp -run 'TestBuildInstructions|TestBootstrap|TestRoute|TestClassify|TestAgentRoute'`、`go test ./backend/wireshark` 全过；`go test ./backend/mcp` 仅 3 个既有环境失败。
  - 注意：instructions 文本改动 → **`rulesVersion` 必变**（装机后用 `timdft_agent_bootstrap` 取新值；客户端不重新 bootstrap 会被写类回执闸门拒绝）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.77，UPX 后 44,892,672 字节；`TIMDFT-amd64-installer.exe` 47,394,023 字节。SHA256：`TIMDFT.exe` = `c6af649edfc4f242bdcad92e2fc2aa3067d323ba015a0349fb3ea786ff282636`；`TIMDFT-amd64-installer.exe` = `377a0fa313e308f8a7c4692dd4d2276ea8e724e065a902ef102b03f0312ddebe`。

## v1.5.76（2027-01-01）

- **F62（观察 O14·wireshark 分析工具）`max_packets` 实际是 tshark `-c` 的读取上限，带显示过滤器时会漏掉后面的匹配帧**（`backend/wireshark/service.go`、新增 `backend/wireshark/stream.go`、`backend/mcp/tools_wireshark.go` 描述）
  - 现象（v1.5.75 实测，附六十/附六十一）：25 包 WLAN 抓包里第 24 帧是 192.168.0.128:3209 → 142.251.153.14:443 的 SYN 重传；`wireshark_analyze_errors(error_type=tcp, max_packets=10)` 返回 `[]`，`max_packets=5000` 才返回该帧；`wireshark_analyze_pcap(filter=tcp, max_packets=5)` 只回 2 帧（帧 1、2）。根因：tshark `-c N` 只读前 N 个报文，显示过滤器只在读到的 N 个报文里生效。
  - 修复：`analyze_pcap` / `extract_fields` / `analyze_protocols` / `analyze_errors` 不再传 `-c`，改由 `runProcessLimited` + `collectLimited` 读 tshark 标准输出，数到第 `max_packets` 个「匹配报文」就结束 tshark：`-T json` 输出在截断处补回合法的数组收尾（`去掉上一帧后的逗号 + \n]`），`-T fields` 按行计数（空行也算一个匹配报文），输出超 256 KB 仍置 `truncated`。`wireshark_capture_live`（实时采集）保持 `-c` 不变（那是采集上限，不是过滤后计数）。
  - 描述同步：`max_packets` 的 jsonschema 说明改为「最大匹配报文数（过滤器扫全文件）」；`analyze_pcap` / `analyze_errors` 工具描述同步说明 `max_packets counts matching packets, not packets read`。
  - 测试：新增 `backend/wireshark/stream_test.go`（JSON/fields 截断、不足 limit 保持原样、空行计数、字节超限不补 `]`；真实 tshark 用例 `TestRealTsharkMatchesBeyondReadCap`，设置 `TIMDFT_TEST_PCAP` 才跑）；`service_test.go` 断言参数不再含 `-c`。gofmt、`go vet ./backend/wireshark ./backend/mcp`、`go test ./backend/wireshark` 全过；`go test ./backend/mcp` 仅 3 个既有环境失败（TestBrowserMCPEndToEnd、TestCompletionCommandsInRealShells、TestCompletionCommandGBKFilter）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.76，UPX 后 44,896,256 字节；`TIMDFT-amd64-installer.exe` 47,398,064 字节。SHA256：`TIMDFT.exe` = `748278ffb5bf60c099cdb226432f92e99b0a7026b60079efe27f6471cbb5e177`；`TIMDFT-amd64-installer.exe` = `f357b91c261148e20309b5956c3438adfe1dc60f7f605d2d2d7e7010a3cf2f1d`。

## v1.5.75（2027-01-01）

- **F61（中·浏览器通道判级）playwright 快照带帧前缀的 ref（`f1e36`）不被 `browserRefRe` 接受，click 真实标签回查失效**（`backend/mcp/bridge.go`）
  - 现象（v1.5.74 实测，附五十七）：内嵌浏览器页面（iframe）的 Playwright 快照 ref 形如 `f1e36`；`playwrightClickLabel` 用 `browserRefRe`（`^e[0-9]+$`）判断 ref → 不匹配 → 退回 `element` 描述 → `element="重启"` 仍判 dangerous 弹窗（mcp-audit `playwright_browser_click 重启 approved:true`），真实标签「登录」没被查到。
  - 修复：新增 `playwrightRefRe = ^(?:f\d+)?e\d+$`，`playwrightClickLabel` 用它判断 ref；`snapshotRefLabel` 的 `\bref=<ref>\b` 对 `f1e36` 也能匹配。
  - 测试：新增 `TestPlaywrightRefReAndFramedLabelLookup`（`e3` / `f1e36` / `f12e7` 通过，`f1e` 被拒；带帧 ref 可解析出「登录」标签）。
- **v1.5.74 实测结论**（附五十七）：F57 `timdft_device_vendor` ✓（h3c / MSR1008 / 版本行）；F52 内嵌浏览器 connect ✓（返回 `embedded-…`）；playwright navigate / snapshot / click 正常；F60 Wireshark GUI ✓（`capture_live` 后 Wireshark 进程出现，标题「Wireshark 网络分析器」）；F58 的真实标签降级在 1.5.74 上因帧前缀 ref 又失效 → 由本版修。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.75，UPX 后 44,886,016 字节；`TIMDFT-amd64-installer.exe` 47,388,210 字节。SHA256：`TIMDFT.exe` = `839eb447b736c181f0215e021a868e5a864c36fa67181f693006e771791d9ef4`；`TIMDFT-amd64-installer.exe` = `9331dbad2d27c4358b58f82e930dc16313a992095fec765e75294269d0a551de`。

## v1.5.74（2027-01-01）

- **F60（中·Wireshark 抓包）`wireshark_capture_live` 拉不起 Wireshark GUI——`-k -r` 参数在 Wireshark 4.4.7 直接退出**（`backend/wireshark/service.go`）
  - 现象（实测）：`wireshark_status` ready（TShark 4.4.7 @ `C:\Program Files\Wireshark`）；`wireshark_capture_live` 抓 4 秒成功落盘 444B pcapng，但 **Wireshark.exe 进程不存在**（没开窗）。手工 `Wireshark.exe -k -r <pcapng>` 退出码 1；只用 `-r` 能开窗口；`-k -i 9 -a duration:3` 可正常开实时抓包窗口。
  - 修复：`launchWiresharkGui(iface, duration, filter)` 改为用同一网卡 / 时长 / 过滤器开 Wireshark **实时抓包窗口**（`-k -i <iface> -a duration:N [-f filter]`，与 tshark 抓包并行），不再用 `-k -r`；`CaptureLive` 调用点同步。
  - 测试友好：`wiresharkGuiPath` / `wiresharkGuiIsActive` / `launchGuiProcess` 改为可覆盖变量（单测不真拉 GUI）；新增 `TestLaunchWiresharkGuiUsesLiveCaptureArgs`。
  - 说明：与 tshark 同网卡并行抓包（Npcap 支持多开）；已有 Wireshark 进程时仍不重复开窗；GUI 路径仍为 `C:\Program Files\Wireshark\Wireshark.exe`。
- **测试**：`go test ./backend/wireshark` 全部通过；gofmt、`go vet ./backend/wireshark` 通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.74，UPX 后 44,893,184 字节；`TIMDFT-amd64-installer.exe` 47,389,570 字节。SHA256：`TIMDFT.exe` = `ff1be8e387d33b47b370a7a528993985362145cfcfbbeb9d862ccc4e9c28efde`；`TIMDFT-amd64-installer.exe` = `981307c3f0ac76ec50a85eabf7688a90410ad123f79bb03452237b41cb18e32e`。

## v1.5.73（2027-01-01）

- **v1.5.72 实测发现并修复两处（F57 / F58 补充）**
  - **F57 补充：`timdft_device_vendor` 的 `version` 取到了命令回显行 `<H3C>display version`、`model` 取到家族名 `MSR1000` 而非板卡 `MSR1008`**（`backend/mcp/tools_netcfg.go` `deviceVersionSummary`）
    - 修：版本行判定改用 `versionLineRe`（`\bversion\b` 后 16 字符内要有数字——回显行无数字不再误中）；H3C 槽位行 `Slot N: RT-<model> uptime is` 优先于 `H3C <family> uptime is`（MSR1008 取代 MSR1000）。
  - **F58 补充：`playwright_browser_click` 用 ref 回查到真实标签后只「升」不「降」**（`backend/mcp/bridge.go`）
    - 现象：`element="重启"`（dangerous）但 `target` 真实是「登录」按钮时，审批命令已是 `playwright_browser_click 登录`，但风险仍按 element 判 dangerous → 仍弹窗。
    - 修：解析出真实标签后，风险以真实标签为准：命中 dangerous 词才 dangerous，否则 write。
- **测试**：新增 `TestDeviceVersionSummaryRealH3CDisplayVersion`；gofmt、`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.73，UPX 后 44,890,112 字节；`TIMDFT-amd64-installer.exe` 47,392,524 字节。SHA256：`TIMDFT.exe` = `10c476dd9a54c400c7442b93ebf3d980d8b54cc4fb10b63842769d1d1cf57664`；`TIMDFT-amd64-installer.exe` = `002bb76fba76897ea6be0f00927255601a16d78ad476141fabb2025d16863126`。

## v1.5.72（2027-01-01）

- **F59（低·工具命名统一）`uniterm_exec` 更名为 `timdft_exec`**（`backend/mcp/tools_job.go` 及引用处）
  - 工具注册名（foreground / background 两个模式都改）、`timdft_exec_result` / `timdft_interrupt` 描述里的引用、jsonschema 说明；`rulesgate.requiresRulesReceipt` 的写工具名单；审计与操作日志里的工具名（`s.audit(…, "timdft_exec", …)`、`opsAppend("timdft_exec", …)`）同步改名。
  - 文档 / 技能同步：instructions.go 第 3 条、serial-console-ops SKILL.md（含示例）与 references/timdft-tool-reference.md、README、docs/adr ×2、wayfinder ticket、TIMDFT改造蓝图.md。
  - `uniterm_exec_result` / `uniterm_interrupt` / `uniterm_capture` / `uniterm_collect_output` / `uniterm_send_key` 名称不变。
  - 注：instructions 与 skill 文本改动 → rulesVersion 会变（装后 bootstrap 查看）。
- **测试**：rulesgate_test / contract_test / internal_test / tools_job_test 里工具名同步；gofmt、`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）、`go test .` 通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.72，UPX 后 44,892,672 字节；`TIMDFT-amd64-installer.exe` 47,389,441 字节。SHA256：`TIMDFT.exe` = `d2c845f2126b6c97f2086fd768ebc284704ae89e10f796fbdc3085189c381739`；`TIMDFT-amd64-installer.exe` = `7759ad6a7927a0386cc91c7b1407303d060a679c84fc780e30e671651dbd1c6f`。

## v1.5.71（2027-01-01）

- **F58（中·浏览器通道统一判级）playwright 桥接补齐：session 选择、click 按 ref 回查真实标签、F53 保存提醒 / 防注入移植**（`backend/mcp/bridge.go`）
  - **session 选择**：桥接的 playwright 工具支持可选 TIMDFT 扩展参数 `session_id`（list_sessions 里 type=browser 的会话 id）：调用前 `focusPlaywrightSessionArg` 解析并 `BrowserFocus(port)` 把共享 CDP 代理指向该会话，参数在转发前剥除（Playwright 服务器看不到未知字段）；不带则沿用当前焦点。桥接工具描述追加说明。
  - **click 判级按真实标签**：`playwrightClickLabel` 用 `target`（ref，如 e3）去当前 Playwright 快照里查该 ref 行上的引号名字（`snapshotRefLabel`），真名优先于调用方写的 `element` 描述 → `classifyBrowserTarget` 判 dangerous；查不到再退回 `element`。
  - **原生独有行为移植**：`playwrightAfterCall` —— 写级 click 置未保存标记并在返回文本追加「记得保存」提醒（F53 同款），点「保存」清标记；`browser_snapshot` 在未保存时追加 save_reminder 并把快照文本喂 `noteObservedOutput`（防注入 echo 规则）。
  - 原生 `browser_*` 6 个保留作 fallback（playwright 桥不可用时仍可用）；四档策略不变（bridgeRisk → gateExec）。
- **测试**：`bridge_test.go` 增 `TestSnapshotRefLabel`、`TestFocusPlaywrightSessionArg`、`TestPlaywrightAfterCallSaveReminder`。gofmt、`go vet ./backend/mcp`、相关单测通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.71，UPX 后 44,894,208 字节；`TIMDFT-amd64-installer.exe` 47,396,875 字节。SHA256：`TIMDFT.exe` = `ba011d443f24670d02f70d5dde18320431dec3cd5c04b74fc8a0ba45812a1ee4`；`TIMDFT-amd64-installer.exe` = `0b8bbaf2392918095bf022e59599ee16014a3b106d98da3153b06d86dc3f651b`。

## v1.5.70（2027-01-01）

- **F57（中·配置生成层）新增只读工具 `timdft_device_vendor(session_id)`：出配置前先读设备版本信息定厂商**（`backend/mcp/tools_netcfg.go`、`skills/netcfg-studio/SKILL.md`、`skills/netcfg-studio/skill-manifest.json`、`backend/mcp/router.go`）
  - 背景：生成层（netcfg-studio 第 1 步）原先只靠「用户没说厂商就先问，绝不猜」，不看设备；预检端的 display version 识别（F55）在脚本生成之后。
  - 新工具：`timdft_device_vendor(session_id)`（只读）→ 在 netdev CLI 会话上跑 `display version`（Cisco 风格提示符先 `show version`）→ 返回 `{vendor, model, version}`（vendor 复用 `vendorFromVersionOutput` 七厂商特征；model/version 用 `deviceVersionSummary` 尽力提取，如 H3C MSR1008 / HUAWEI S5735-52P-SI / RG-S5760C-24GT8XS-X / ZXR10 …）；vendor 写入 `vendorByDevice` 缓存（与 validate 共用）。
  - 重构：抽出 `readVersionBanner()` / `rememberVendor()` / `deviceVersionSummary()`；`vendorFromSession` 改走同一 banner 读取。
  - 技能：netcfg-studio SKILL.md 第 1 步改为「有已连接的设备 CLI 会话时，先调 `timdft_device_vendor(session_id)` 从设备 display version 读厂商/型号/版本，按它判定；没有会话或读不到时，用户没说厂商再先问，绝不猜」；型号/版本条同步提及；skill-manifest requiredTools 加 `timdft_device_vendor`；`agent_route` 的 netcfg / device_change 工作流第一步改为「判定厂商与设备类型能力（有设备会话时先用 timdft_device_vendor 读版本）」。
  - 注：SKILL.md 改动 → 技能 contentHash 与 rulesVersion 会变化（装机后以 bootstrap 返回为准）。
- **测试**：新增 `TestDeviceVendorToolReadsVersionBanner`、`TestDeviceVersionSummaryOtherVendors`；contract 的共享工具清单加 `timdft_device_vendor`。gofmt、`go vet ./backend/mcp`、`go test ./backend/mcp`（仅 3 个既有环境失败）、`go test .` 通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.70，UPX 后 44,886,528 字节；`TIMDFT-amd64-installer.exe` 47,382,708 字节。SHA256：`TIMDFT.exe` = `a4f369a5020c21e8c73267e8eb48f73111cb05fb56baf814f4d362793abc7952`；`TIMDFT-amd64-installer.exe` = `916e28cb538a59206bb394aeb6056ef82d5a804dff7d9079193e00c65bace506`。

## v1.5.69（2027-01-01）

- **F56（中·浏览器通道判级）playwright 桥接工具保持原 read/write 分级，把 4 类调用提升为 dangerous 档**（`backend/mcp/bridge.go`、`backend/mcp/rulesgate.go`）
  - 原状：`bridgeRisk` 只按工具名固定——snapshot/screenshot/console_messages/network_requests/_tabs 为 read，其余全 write，无 dangerous（`confirm_dangerous` 档下 `playwright_browser_click` 点「重启 / 恢复出厂」不弹窗）。
  - 改：`bridgeRisk(name, args)` 带参数判级：
    - `browser_click`：`element` 文本命中 `classifyBrowserTarget` 的 dangerous 词 → dangerous（与原生 browser_click 同口径）；
    - `browser_evaluate`、`browser_run_code_unsafe` → dangerous（任意页面 JS / Playwright 代码可绕开按钮分级直接提交）；
    - `browser_handle_dialog` 且 `accept=true` → dangerous（接受确认框，通常是破坏性动作的最后一捺）；`accept=false` 仍 write；
    - 其余保持原判定（read 名单不变，其余 write）。
  - rulesgate 的 `requiresRulesReceipt` 对 playwright_ 改调 `bridgeRisk(name, nil)`（无参数时上述提升仍按静态名判定）。
- **测试**：新增 `bridge_test.go` `TestBridgeRiskDangerousPromotions`（read/write 不变 + 4 类 dangerous 提升 + 反例）。gofmt、`go vet ./backend/mcp`、相关单测通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.69，UPX 后 44,883,968 字节；`TIMDFT-amd64-installer.exe` 47,380,463 字节。SHA256：`TIMDFT.exe` = `11954734231f0f7d6214e07efb74a7902100ab38bf8d7051117664161d56007a`；`TIMDFT-amd64-installer.exe` = `0bd9e95aa369f48940ad6a2175ce1dd0cbb735ef569f8e606b05662dd626f9b9`。

## v1.5.68（2027-01-01）

- **F55（中·配置生成层）`timdft_netcfg_validate` 支持按设备版本信息判定厂商（vendor 为空时不再只靠脚本词表）**（`backend/mcp/tools_netcfg.go`、`backend/mcp/server.go`）
  - 现象（附四十七）：H3C Web 管理脚本（`system-view` + `ip http/https enable` + `local-user admin class manage` …）不传 vendor 时被判 `unknown`（exit 2）——`system-view` 同时属于华为/华三弱特征，弱特征多厂商命中一律 unknown；用 24 个示例配置跑 `detect_vendor`：6 个 unknown（h3c-firewall / h3c-router / huawei-bras / huawei-olt / ruijie-firewall / tplink-firewall）+ 1 个判错（telecom-bras → zte）。
  - 修复：`timdft_netcfg_validate` 新增可选参数 `session_id`；`vendor` 为空且给了 `session_id` 时，在该会话上跑只读 `display version`（Cisco 风格提示符先试 `show version`），按版本横幅特征表（`vendorFromVersionOutput`：Comware/H3C→h3c，Versatile Routing Platform/VRP/Huawei→huawei，RGOS/Ruijie→ruijie，ZXROS/ZTE→zte，MyPower/Maipu→maipu，TP-LINK→tplink）判厂商；结果按 deviceKey 缓存（`vendorByDevice`），同一设备不重复跑；非 netdev 会话或读不到时退回原词表识别。
  - 返回新增 `vendor_source`（`param` / `device` / `script`）；`vendor` 填实际使用的厂商名；ops 日志的 vendor 标签同步用解析后的值。
  - 说明：只识别底层厂商；`telecom` 专属仍需显式 `vendor=telecom`；Cisco 不在 validator 的 7 厂商列表里 → 版本识别不出，回落 unknown 提示显式传。
- **测试**：`tools_netcfg_test.go` 新增 `TestVendorFromVersionOutput`（7 条版本横幅）、`TestNetcfgValidateVendorFromDeviceVersion`（空 vendor + session_id → 跑 `display version` 得 h3c、vendor_source=device、二次调用走缓存不重复跑）。gofmt、`go vet ./backend/mcp` 通过；`go test ./backend/mcp` 仅 3 个既有环境失败。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.68，UPX 后 44,897,792 字节；`TIMDFT-amd64-installer.exe` 47,395,728 字节。SHA256：`TIMDFT.exe` = `f1b80247c176942d9e4ed906df4f0b07e5d19d7a1a52fbafe8c1cc2fba26d049`；`TIMDFT-amd64-installer.exe` = `f796b60fcb632524adc8d2a8cf75e121afd6bdf341b79355e5f68114cb46898c`。

## v1.5.67（2027-01-01）

- **F54（中·任务路由）设备 Web 界面任务不再路由到纪律层 / 配置生成层**（`backend/mcp/router.go`、`backend/mcp/instructions.go`）
  - 现象（附四十七）：`agent_route` 对「通过 web 管理页面修改 H3C 路由器的管理地址」返回 kind=netcfg、layers=[generation, kb]，会去读 netcfg-studio、调 netcfg_validate；浏览器通道用不上 CLI 的生成/纪律工具链，白耗性能。
  - 新增 `browserTerms`（web界面 / web 页面 / 网页 / 浏览器 / browser / web登录 / 管理页面 / 网页管理 …）与 `browser` 场景：主层优先级 kb > browser > netcfg > device_change（故障类仍 kb 主层）；`kind == "browser"` 时 layers 只给 `[kb]`（skills 仅 survey-delivery-fault-kb），workflow 为 browser_* 操作步骤 + 查知识库 + 记得点「保存」。
  - `timdft_agent_route` 工具描述同步：browser = 浏览器通道 Web 界面任务，只带知识库层，不要为它调 timdft_script / timdft_save_gate / timdft_netcfg_validate。
  - instructions tail 加一句：设备 Web 界面任务只查知识库（手册里的界面步骤），不要调 CLI 脚本工具（rulesVersion 随之变化）。
- **测试**：`router_test.go` 新增 `TestRouteBrowserWebUITask`（3 条 Web 任务 → browser + [kb]；`web 页面打不开` → kb；`生成 web 管理配置脚本` → netcfg）。gofmt、`go vet ./backend/mcp`、相关单测通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.67，UPX 后 44,880,896 字节；`TIMDFT-amd64-installer.exe` 47,377,049 字节。SHA256：`TIMDFT.exe` = `47ed3c3be164ddfd1801841024f583b2b83cd50db3609b0bea8ac37c7d91b92a`；`TIMDFT-amd64-installer.exe` = `644a96699bee5002c974c009c48d59d779cc873ead2181da51ec73f1ec604840`。

## v1.5.66（2027-01-01）

- **F53（低·浏览器通道提醒）设备 Web 界面改完配置后提醒「记得保存」**（`backend/mcp/tools_browser.go`、`backend/mcp/instructions.go`）
  - `browser_click`：按 `classifyBrowserTarget` 判为写/危险级的点击（排除「注销/Logout」这类退会话）后，给该 browser 会话置未保存标记，并在返回里加 `reminder`：「如果这一步改动了设备配置，记得在页面上点「保存」保存配置（未保存的配置重启后会丢失）。」；点到「保存 / Save…」这类保存控件则清标记。
  - `browser_snapshot`：该会话有未保存标记时返回 `save_reminder`：「页面上有未保存的配置改动：请点击页面上的「保存」按钮保存配置，否则重启后会丢失。」
  - `browser_click` 工具描述加一句“设备 Web 界面改完配置后点页面保存控件保存，否则重启丢失”；纪律说明（instructions tail 第 4 条）加同口径一句。
  - 按用户决定只做“记得保存”提醒，不做浏览器 change 记录 / 基线指纹 / 回读验证 / 保存闸门。
  - 注：instructions 文本变化 → `rulesVersion` 会变（以装机后 bootstrap 返回为准）。
- **测试**：`backend/mcp` 新增 `TestBrowserSaveReminderHelpers`（保存标签识别、注销排除、未保存标记置/清）。gofmt、`go vet ./backend/mcp`、相关单测通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.66，UPX 后 44,874,752 字节；`TIMDFT-amd64-installer.exe` 47,370,950 字节。SHA256：`TIMDFT.exe` = `2af2652ab451bebed91c1774937677eafb05926d13b0c19ee9f820f0a8aefa22`；`TIMDFT-amd64-installer.exe` = `f3f25d88fe87f6b0752fb6e23c5ac0ed55890c1eaa201298ea71039e9395c958`。

## v1.5.65（2027-01-01）

- **F52（中·浏览器通道默认行为）AI 通过 MCP `connect` 打开 browser 连接时默认改用内嵌浏览器标签，内嵌不可用才退回独立 Edge 窗口**（`app_mcp.go`、`frontend/src/App.vue`）
  - 之前：`connect` 对 browser 连接一律 `CreateSession("browser")` → 外部 Edge 窗口（带 profile 锁、compat-layer 自重启等问题）。
  - 现在：`mcpOpenTerminal` 对 `browser` 类型先 `mcpOpenEmbeddedBrowser(config)` —— emit `mcp:open-browser`（含 requestId + config）给前端 → 前端 `launchConnection(cfg, {persist:false})` 打开内嵌浏览器标签页（BrowserTabContent → EmbeddedWebviewAttach），4 秒内拿到面板绑定的内嵌会话 id 后调用新绑定 `McpBrowserOpened(requestId, sessionId)` 回传；返回空（前端没回/异常/超时 8 秒）→ 退回原来的外部 Edge 路径。
  - 前端 App.vue：导入 `McpBrowserOpened`；新增 `onMcpOpenBrowser` 与 `mcp:open-browser` 订阅（onUnmounted 退订）。
  - `backend/mcp/tools.go` 的 `connect` 工具描述同步改为“browser 连接默认在 App 的内嵌浏览器标签页打开，内嵌不可用时才用外部浏览器窗口”。
- **测试**：新增 `app_mcp_test.go` `TestMcpBrowserOpenedDeliversSessionID`（waiter 通道交付 session id，未知 requestId 为 no-op）。`gofmt` 干净；`go build ./...`、`go test .` 通过；`wails3 build` 重新生成 bindings（含 `McpBrowserOpened`）。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.65，UPX 后 44,871,680 字节；`TIMDFT-amd64-installer.exe` 47,368,103 字节。SHA256：`TIMDFT.exe` = `a881dfa4d7647d6fa0f9330757a9955f53a960e4094b051e09906ac81581c40f`；`TIMDFT-amd64-installer.exe` = `9c2227882582eeed524729382981617aaae30e8436fa961d5313e00061459422`。

## v1.5.64（2027-01-01）

- **F51（中·浏览器通道）F49 修复后会话仍 disconnected——Edge 自重启（compat layer）使 `cmd.Wait()` 误判窗口已关**（`backend/session/browser_session.go`）
  - 现象（v1.5.63 实测，附四十四）：`connect` browser 连接后数秒内 session 变 disconnected，但 `cdpPort` 与活着的 Edge 端口一致（13905）且 CDP 可达；活着的 Edge 命令行带 `--edge-skip-compat-layer-relaunch`（启动的父进程 13516 已退出，Edge 自己重启了子进程）。
  - 修复：`watch()` 在 `cmd.Wait()` 返回后先探测 CDP（新增 `browserAlive(port)`，GET `/json/version`）——仍可达则保持 connected 并转 `watchCDPAlive` 每秒轮询、连续 3 次不可达才置 disconnected；不可达则按原逻辑立刻断开。
- **测试**：新增 `backend/session` `TestBrowserAliveProbesCDPEndpoint`（httptest 模拟 CDP 起/停）。gofmt 干净；`go vet ./backend/session`、`go test ./backend/session -run Browser` 通过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.64，UPX 后 44,874,752 字节；`TIMDFT-amd64-installer.exe` 47,376,339 字节。SHA256：`TIMDFT.exe` = `1510efda696e17f59687c0290e17d09f0585f6c803a59c6a60745edd81673627`；`TIMDFT-amd64-installer.exe` = `9bb07d1be7ca6ec5f131630f13cd8da995ed54ed5b59511557402f3777e43f51`。

## v1.5.63（2027-01-01）

- **F50（中·互斥边界）刚连上、还没发过命令的 SSH/telnet 会话首个 dry_run 落到 `session:<id>` 键，绕开另一通道的 `device:h3c` 锁**（`app_mcp.go` `mcpDeviceName`）
  - 现象（v1.5.62 实测，附四十一）：串口持 `device:h3c` 的 approved change 时，另一条刚连上、未发过命令的 SSH / telnet 会话 dry_run 仍获批（`device_key=session:<id>`），跨通道互斥失效；`uniterm_capture` 这些会话屏幕为空。
  - 根因：`app_terminal.go` `SessionResize` 在终端挂载量到 cols/rows 后 `removeCapture` 重建截屏仿真器（新屏为空），原屏光标行只存进 `carriedSeed`（仅供 `startForegroundJob` 作 job seed）；`mcpDeviceName` 只看 `cap.screen.PromptSeed()` 与 `CaptureScreen`（均空）→ 设备名 "" → mcp 侧 `capturePrompt` 同样读到空屏。
  - 修复：`mcpDeviceName` 在 `PromptSeed().Line` 解析不出时回退 `cap.carriedSeed.Line`（走 `vendorHostname`，同样兼容 `<H3C>display clock` 同行形态）。
- **测试**：新增 `app_mcp_test.go` `TestMcpDeviceNameFallsBackToCarriedSeedAfterResize`（空屏 + `carriedSeed.Line="<H3C>"` → `mcpDeviceName` 返回 `H3C`）。`gofmt` 干净；`go vet .` 仅有既存 `app_windows.go` unsafe.Pointer 告警；`go test . -run "TestMcpDeviceName|TestVendorHostname"` 通过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.63，UPX 后 44,870,656 字节；`TIMDFT-amd64-installer.exe` 47,366,784 字节。SHA256：`TIMDFT.exe` = `ddb2577e462d99b61f00ea7aed351b049e9ce2c98a0267dce391f099176ee06a`；`TIMDFT-amd64-installer.exe` = `83a67773f9e1bee17d2e5482f35e4820bba043a651448a6d45753bdb93ab215a`。

## v1.5.62（2027-01-01）

- **F48（中·浏览器会话选择）已断开的 browser 会话被当成“活会话”，`session_id` 选择被污染**（`backend/mcp/tools_browser.go` `resolveBrowserSessionID`）
  - 现象：浏览器窗口关掉后会话行仍带着最后的 `cdpPort`，旧判定 `Status == "connected" || CDPPort > 0` 把 5 个断电的 browser 会话都算作 live → 不传 `session_id` 报 `multiple browser sessions are open (…6 个…) — pass session_id`（内嵌浏览器明明只有 1 个）；显式传一个已断开的 `session_id` 时，真正的 `browser session is not connected` 被同一个多条提示吞掉。
  - 修复：live 只认 `Status == "connected"`；显式传入的 `session_id` 是已知 browser 会话但 `BrowserPort` 失败时，直接报 `browser session <id> is not usable: <原因>`，不再落入多条会话分支。非 browser 的过期 id 仍按原规则回退到唯一连接的浏览器会话。
- **F49（中·浏览器通道）MCP `connect` 打开 browser 连接后会话立刻变 disconnected，真正的 Edge 窗口仍在跑**（`frontend/src/App.vue` `onMcpSessionCreated`、`backend/session/browser_session.go`）
  - 根因：foreground 执行模式下 `connect` → `CreateSession` 已为 browser 启动一次 `Connect`（`launchConnectGoroutine`），前端 `onMcpSessionCreated` 又对所有非 tcp 类型调 `SessionStart` → 第二次 `Connect`。同一 profile 下第二个 Edge 把请求交给已有实例后立刻退出 → `watch()` 把会话翻成 disconnected，并把 `s.cdpPort` 覆盖成那个已死端口；活着的 Edge 在另一个端口上，`browser_*` 因“会话未连接”无法使用。
  - 修复：前端 `onMcpSessionCreated` 对 `browser` 类型提前返回（与 `tcp` 同路径，不再调 `SessionStart`）；`BrowserSession.Connect` 增加幂等保护 `hasLiveWindow()`（已连接且有进程句柄时直接返回），其它重复 Connect 路径同样被挡住。
- **测试**：`tools_browser_test.go` 的 `mk` 让 `BrowserPort` 对非 connected 行返回错误，并新增 F48 用例（断开行不算 live、显式死会话报 `not usable`、只剩断开会话时报“无浏览器会话”）；新增 `backend/session` `TestBrowserHasLiveWindow`。`gofmt`、`go vet`、`go test ./backend/session ./backend/mcp -run Browser` 通过；`wails3 build VERSION=1.5.62` 生成 `bin/TIMDFT.exe`（FileVersion 1.5.62）。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.62，UPX 后 44,869,632 字节；`TIMDFT-amd64-installer.exe` 47,365,656 字节。SHA256：`TIMDFT.exe` = `c99b9c3dfbf510e4bad03b739ca9e2a2764509bead3143dd340e23230045da74`；`TIMDFT-amd64-installer.exe` = `ea7db92be4da4d37c5157d22b4725a15330f710e452deef3ee3fab0b27f0eb62`。

## v1.5.61（2027-01-01）

- **F47 再补充（中·互斥键）v1.5.60 的提示符回退在「提示符 + 命令回显同一行」时解析出错误设备名**
  - 现象：v1.5.60 上串口会话屏幕残留命令行（如 `<H3C>display …`），`vendorHostname` 的默认分支按 `>` 截断返回 `<H3C` → `device_key=device:<h3c`（与 `device:h3c` 不互斥），未挡住另一个通道的 approved change。
  - 修复：`app_mcp.go` `vendorHostname` 与 `backend/mcp/netdev.go` `promptDeviceName` 对 `<…>` / `[…]` 一律取到对应闭合括号为止（`<H3C>display clock` → `H3C`），再套用原有的 `-`/接口后缀与 `~*` 标记剥离；保留 `[HUAWEI-bgp]` 这类非接口视图全名的既有行为。
- **测试**：`app_mcp_test.go` `TestVendorHostnameStripsCommitMarker` 与 `backend/mcp` `TestPromptDeviceName` 增加 `<H3C>display clock`、`[H3C]display clock`、`[H3C-GigabitEthernet0/0/1]display ip` 用例。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp` 仅 3 个既有环境失败；根包全过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.61，UPX 后 44,878,848 字节；`TIMDFT-amd64-installer.exe` 47,375,564 字节。SHA256：`TIMDFT.exe` = `1ddd03f7fd94c34a6e39a1ec6c08b9dde219a1b434b6e36adb2edce20211dc6a`；`TIMDFT-amd64-installer.exe` = `691dcfa5cfd9e5f257c51b6092fe1f700e98144a9900568c9f38d2fd653bdb59`。

## v1.5.60（2027-01-01）

- **F47 补充（低·互斥边界）刚连上的新会话首个 dry_run 也能解析设备名**
  - `backend/mcp/tools_discipline.go` `deviceName`：`env.DeviceName` 返回空时，用 `capturePrompt`（`env.Capture` 读屏最后一行提示符）解析设备名——新增 `backend/mcp/netdev.go` `promptDeviceName`（与 app 侧 vendorHostname 同口径：`<H3C>` / `[H3C]` / `[H3C-GigabitEthernet0/0/1]` / `Switch#`）；仍无结果才回退缓存、再回退 session 级键。
  - `app_mcp.go` `mcpDeviceName`：屏幕回退改为从尾部逐行向上找提示符（不再只看最后一行）；删除已无引用的 `lastLineOf`。
  - 效果：重启后刚连上、app 侧尚未解析过设备名的会话，首个 `dry_run` 不再落到 `session:<id>`（与另一通道的 `device:h3c` 不互斥）。
- **测试**：新增 `TestDeviceKeyFallsBackToPromptCapture`、`TestPromptDeviceName`；`TestChangeInterlockFallsBackWhenDeviceUnidentified`、`TestDeviceKeyKeepsLastKnownNameOnTransientMiss` 关闭 `env.Capture` 以表示“无来源”场景。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp` 仅 3 个既有环境失败；根包全过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.60，UPX 后 44,875,264 字节；`TIMDFT-amd64-installer.exe` 47,371,396 字节。SHA256：`TIMDFT.exe` = `852934e9204f8cd653222fbfa7639d05f47b828abdd73a1fde908d9d6419b3`；`TIMDFT-amd64-installer.exe` = `138f7c83806e5a31c6ef9072477d1e0cd36cbaae8cc4494e1d4d5350b3aaf191`。

## v1.5.59（2027-01-01）

- **F47（中·纪律层互斥）设备名解析瞬时失败不再把 deviceKey 退化成 session 级键**
  - `backend/mcp/tools_discipline.go` `deviceName`：记住每个会话最近一次非空设备名（`Server.lastDeviceName`，`deviceNameMu` 保护）；当 `env.DeviceName` 暂时返回空时回退到该名字而不是 `""`。
  - `backend/mcp/change.go` `deviceKey` 改走 `s.deviceName`（原来直接调 `s.env.DeviceName`）；会话从未解析到过设备名时仍走 `session:<id>` 的回退（`device_identified=false`），既有单测保持通过。
  - 关闭了「同一设备在 prompt 瞬时不可读时出现 `device:h3c` 与 `session:<id>` 两把锁、可同时各持一个 approved change」的窗口（实测见附三十四）。
- **测试**：新增 `TestDeviceKeyKeepsLastKnownNameOnTransientMiss`、`TestDeviceKeyLastKnownNameStillInterlocks`。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp` 仅 3 个既有环境失败；根包全过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.59，UPX 后 44,872,192 字节；`TIMDFT-amd64-installer.exe` 47,368,253 字节。SHA256：`TIMDFT.exe` = `8b6fa88029ed25dadcf9c50a4706628d52e65f6b9af9c260b5073bdc3cb4ec6f`；`TIMDFT-amd64-installer.exe` = `b4afef9beb9303033a0f5cd934cf50417aea51e474e7614c4b2da2b97db02c8b`。

## v1.5.58（2027-01-01）

- **F46（中·O12 回归）带管道过滤的 display 读命令在 confirm_write / confirm_dangerous 下被误弹审批**
  - `backend/discipline/grading.go` 新增 `netdevFilterVerbs`（`include` / `exclude` / `begin` / `section` / `count`，仅精确匹配）并在 `isNetdevKnownVerb` 中视为读级——`splitSegments` 按 `|` 切段后，`display current-configuration | include local-user` 的第二段此前因首词 `include` 不在词表被整条判为 `risk=3 unknown`。
  - `backend/mcp/tools.go` `gateExec` 的 `PolicyConfirmDangerous` 由 `risk >= RiskDangerous` 改为 `risk == RiskDangerous`（精确高危）：`RiskUnknown(3)` 数值排在 `RiskDangerous(2)` 之后，旧阈值会让 unknown 也在高危档弹窗。unknown 仍由 `confirm_write`（`risk >= RiskWrite`）与 `confirm_all` 覆盖。
- **测试**：`grading_unknown_test.go` 增加管道过滤读的判级用例（含 `includes` 前缀不算读）；新增 `backend/mcp/gate_f46_test.go`（confirm_dangerous 只弹危险；confirm_write 下管道 display 免弹、unknown 仍弹）。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp` 仅 3 个既有环境失败（WSL×2、浏览器 e2e）；`backend/discipline`、根包全过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.58，UPX 后 44,873,728 字节；`TIMDFT-amd64-installer.exe` 47,369,359 字节。SHA256：`TIMDFT.exe` = `10be968e22e72fe7b2850490cedb7997c6df64379d2ac61c7616b5f0f0d21403`；`TIMDFT-amd64-installer.exe` = `f182a6eb0bce9a6d021c3d3e7e75a72a9bd53e5d424c3d450f8f7e1cf5957e19`。

## v1.5.57（2027-01-01）

- **O4 根因修正（v1.5.56 的「只答最近提示」未治本）**：真机复验发现 save 后仍有 `% Unrecognized command`。逐字节串口模拟定位到根因——**未结束尾行的「以冒号结尾即视为可行动提示」判定**误中了文件名提示行在字节流中的截断形态 `Please input the file name(*.cfg)[flash:`（以 `:` 结尾且含 `file name`），提前回了一个回车；设备把它当成文件名默认值，之后每次应答都错位一格，最终在保存完成后的提示符上多出一个 `y`。修复：`backend/mcp/netdev.go` 新增 `tailBracketsBalanced`，尾行判定要求冒号不在未闭合的 `[]`/`()` 内（`(To leave … key):` 与 `[Y/N]:` 仍正常识别）；保留 v1.5.56 的「只答最近一个未决提示」。新增逐字节流单测 `TestJobSaveDialogByteStreamAnswersCleanly`（断言应答恰为 `y` / 回车 / `y`，保存完成后无多余写入）。
- 其余 v1.5.56 的改动（O5 / O11 / O12 / O13）不变。
- **验证**：`go build ./...`、gofmt 干净；`backend/mcp` 仅 3 个既有环境失败；`backend/discipline`、根包全过。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.57，UPX 后 44,873,216 字节；`TIMDFT-amd64-installer.exe` 47,369,275 字节。SHA256：`TIMDFT.exe` = `59112aab54e3d22e2829035f34f4d09d828a365f708d0df8e4ba3d2f374f84bc`；`TIMDFT-amd64-installer.exe` = `1526d2c08556d1ab1e2ff713d7cb9b5338ae9ff5cbe3210a36553264745da4d0`。

## v1.5.56（2027-01-01）

- **O4（低·保存噪声）提示应答器只回应最近一个未决提示**（`backend/mcp/netdev.go` `answerPendingPromptLocked`）：同一读块里出现多条提示行（H3C save 的过期 `overwrite? [Y/N]:` 与设备重问的 `Before pressing ENTER … [Y/N]:`）时，旧实现逐行各答一次，第二个 `y` 落到保存完成后的提示符上，设备回 `% Unrecognized command`。现在先扫完整行只记最后一个候选，再用未结束的尾行（更新）覆盖候选，只答一次。
- **O5（低·残留）被互斥拒绝的 dry_run 不再留 planned 记录**（`change.go` 新增 `dropPlannedChange`，`tools_discipline.go` 在 approve 失败时调用）：此前每次被 `another active change … already owns this device` 拒绝都会在 agent-changes.json 遗一条 planned。
- **O11（低·备份洁净）备份落盘裁掉尾部提示符/空行**（`backend/discipline/backup.go` 新增 `trimBackupTail`，`Save` 校验后、写文件前）：`return` 之后不再写入 `<H3C>` 行。
- **O12（低·未知命令分级）未识别命令不再当读级**（`backend/discipline/grading.go`、`script.go`、`backend/mcp/netdev.go`、`server.go`）：新增 `RiskUnknown`（`String()="unknown"`）——`ClassifyNetdevCommandFamily` 对「非危险、非写、且不在读/中性命名词表」的命令返回 unknown；新增 `netdevNeutralVerbs`（system-view / configure / end / quit / exit / return / enable / disable / screen-length / terminal / help）保持读级；`ParseScript` 给 unknown 行加 `note` 提示。mcp `RiskClass` 新增 `RiskUnknown`（数值 3，排在 RiskDangerous 之后），`gateExec` 的 `risk >= RiskWrite` 阈值因此也覆盖 unknown：confirm_write 档弹窗、confirm_dangerous 档也弹（保守）。dry_run 计划里未知命令显示 `"risk": 3` 并带 `note`。
- **O13（低·文案）cancel 拒绝文案按状态区分**：executed / diff_reviewed → `…run timdft_config_diff (change_id) and then timdft_save_gate`；saved → `change cannot be cancelled: it is already saved`。
- **测试**：新增 `backend/discipline/grading_unknown_test.go`（unknown / 中性命名词表 / 多段最严 / plan note）、`TestJobAnswersOnlyLatestPromptInBuffer`（O4）、`TestBackupSaveTrimsTrailingPrompt`（O11）；互斥测试加 O5 断言；`TestChangeCancelRefusesExecutedChange` 补 saved 文案断言。`go build ./...`、`go vet`、gofmt 通过；`backend/discipline`、`backend/kb`、根包全过；`backend/mcp` 仅 3 个既有环境失败（WSL×2、浏览器 e2e）。`rulesVersion` 不变。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.56，UPX 5.2.0 `--best --lzma` 后 44,871,680 字节；`TIMDFT-amd64-installer.exe` 47,367,890 字节。SHA256：`TIMDFT.exe` = `d36833617bb07721655a54e6f0adb8168ff95e65209c3ce6bfaea80e2ce6620d`；`TIMDFT-amd64-installer.exe` = `f66f1de9e10c4841aaac27f1a4c8c5249d56440cc43f1d754416c991ab195dac`。

## v1.5.55（2027-01-01）

- **O6（低·纪律层一致性）设备名不再回退会话标题**（`app_mcp.go` `mcpDeviceName`）：提示符里解析不出厂商主机名时返回 `""`（而不是 `COM3@9600` 这类会话标题）。此前新会话首个 dry_run 会把 `device_key` 记成 `device:com3@9600`，提示符可见后又变成 `device:h3c`，同一设备的互斥键可能分裂；首登自动备份也会被命名成 `COM3@9600_*.cfg`。现在未识别时 `deviceKey` 走文档约定的 `session:<id>` 回退（`device_identified=false`），首登自动备份等设备名可见后再做；设备名未知时手动 `timdft_backup` 报 `cannot determine device name for session`。
- **O7（低·备份可信）备份落盘前内容校验**（`backend/discipline/backup.go` 新增 `ValidateBackup`，`BackupStore.Save` 强制）：空、体量 <200 字节、不以 `return`/`end` 收尾（跳过尾部提示符行与空行）、或含行首 `%` CLI 报错行的采集一律拒存。此前曾落盘过 156 字节的乱命令报错输出当基线（`_H3C_20261231-222044.cfg`）。自动首登备份与手动 `timdft_backup` 共用该校验，被拒不计入已有备份。
- **O10（低·响应体积与形状）kb 工具响应清理**（`backend/mcp/tools_kb.go`）：`timdft_kb_docs` 命中去掉与 `content` 重复的 `lines[]`、与 `pages` 重复的 `kb_pages`（响应约减半），保留 `name/content/pages`；`kb_search` / `kb_query` / `kb_docs` / `kb_images` 无结果统一返回 `[]`（不再 `null`）；顺带把 kb 注册处过时注释 83/375 改为 107/844，`kb_docs` 描述改为 “text content and page list”。
- **测试**：新增 `backend/discipline/backup_validate_test.go`（ValidateBackup 含 O7 156 字节样本、Save 拒存）与 `backend/mcp/kb_tools_test.go`（kb_docs 无 lines/kb_pages、四个 kb 工具空结果均为 `[]`）；调整 4 个原本用极小假配置的备份测试（补合法假配置 `fakeValidConfig()`、sub-cap 流补 `return`）。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp`、`backend/discipline`、`backend/kb` 全过（`backend/mcp` 仅 3 个既有环境失败：WSL×2、浏览器 e2e）；根包 `go test .` 通过。
- **rulesVersion 不变**（未改 SKILL.md / instructions）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.55，UPX 5.2.0 `--best --lzma` 后 44,865,536 字节；`TIMDFT-amd64-installer.exe` 47,361,520 字节。SHA256：`TIMDFT.exe` = `d8ba52d8c4546532ed3bfa2e141aca58acc6d134c7140f4fbcb55be5449cf5fd`；`TIMDFT-amd64-installer.exe` = `d5d94a3142c564ce1768f564eecc5e742202f023471fbbdaaf75b0b48503c9c5`。

## v1.5.54（2027-01-01）

- **F42（中·纪律层逻辑）新增 `timdft_change_cancel`，重启后 approved 计划自动作废**：
  - 新工具 `timdft_change_cancel(change_id[, session_id])`（`backend/mcp/tools_discipline.go`、`backend/mcp/change.go` `cancelChange`）：放弃不再继续的 change，状态置 `cancelled`，释放设备互斥（可重新 dry_run），并允许之后直接 `timdft_save_gate`。仅 planned / approved / failed / stale 可取消；executed / diff_reviewed / saved 拒绝取消（设备状态仍须 config_diff 复核 + save）。`session_id` 可省略，便于放弃属于已消失会话的旧计划。
  - `loadPersistedChanges` 的降级集合加入 `approved`（原先只有 approving/executing/executed/diff_reviewed → failed）。此前 dry_run 获批后放弃：change 绑定已消失的 session id，永远无法执行/复核/保存，设备互斥跨重启一直占住，只能手改 `agent-changes.json`。
- **F43（低·纪律层可用性）failed 不再阻塞直接 save**：`changeForSave` 的 unfinished 判定只看活跃态，不再把 failed 算入。此前脚本失败后想保存已成功的部分，会被 `this session has an unfinished change` 挡住，而 failed change 自身又不能 diff/save，只能另开一个新 change 走一遍五步法才能保存。带 change_id 保存仍要求 diff_reviewed。
- **F41（中·实现与文档口径）统一「视图重试」口径**：实现一直是「设备**解析拒绝**后换视图重试一次（读/写命令均可能；危险命令与已被接受后执行失败的命令不重试）」，文档却写「只读才重试、写命令一律不自动重试」。本次改文档对齐实现并明确风险：`backend/mcp/view.go` 文件头注释、`backend/mcp/instructions.go` 第 3 条、`skills/serial-console-ops/SKILL.md`（原生实现第 3 条、「写命令必须自带视图导航」节、五步法列清单、uniterm_exec 条，并新增「放弃与失败善后」）、`references/timdft-tool-reference.md`（视图导航段 + 新增 `timdft_change_cancel` 行）。注意：写命令在错误视图被解析拒绝后会在其所属视图**真正执行**，「发错视图就等于安全失败」不成立；配置脚本首行仍必须显式 `system-view`。
- **rulesVersion 会变化**（SKILL.md 与 instructions 文本改动），外接 MCP 客户端需重新 `timdft_agent_bootstrap` 取回执。
- **测试**：新增 `TestChangeCancelReleasesDeviceAndDirectSave`、`TestChangeCancelRefusesExecutedChange`、`TestFailedChangeDoesNotBlockDirectSave`；`TestChangeStatePersistsAndValidationExpires` 改为断言「重启后 approved 计划执行被拒且状态为 failed」；契约测试共享工具清单加入 `timdft_change_cancel`。`go build ./...`、`go vet`、gofmt 通过；`backend/mcp` 除 3 个既有环境用例（WSL×2、浏览器 e2e）外全过；根包 `go test .` 通过。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.54，UPX 5.2.0 `--best --lzma` 后 44,871,680 字节；`TIMDFT-amd64-installer.exe` 47,367,764 字节。SHA256：`TIMDFT.exe` = `b5dc58b8998b5d209c53b0704e8619b8d892ca57a8d2cc85cca3549247d91653`；`TIMDFT-amd64-installer.exe` = `9d51789e2acfdfede9bb60516e4a1515a9319d84e4465f5d4e705499f22b1165`。

## v1.5.53（2027-01-01）

- **F39（低·内嵌文档冲突）`skills/serial-console-ops/references/timdft-tool-reference.md` 三处旧口径修正**：`timdft_kb_docs`「83 份附件手册全文检索」→「107 个文本附件全文检索（共 111 条目，4 个 shell 类仅索引）」；`timdft_kb_images`「375 张截图按语义描述检索」→「844 条图片语义描述检索（主库 379 + 附件 465；内嵌图 285 + 整页渲染 94）」；`uniterm_exec`「网络设备 CLI 没有退出码 → 必然超时，不要用它跑设备命令」→「shell 会话等退出码；netdev 会话（串口/telnet 等无登录 shell）走厂商执行器（提示符 + 静默窗完成判定、自动翻页、只读被拒自动换视图重试、按风险闸门审批），设备单条查询可直接用」——与同技能 SKILL.md 第 7 条及实测一致。设备侧单条查询组合同步补 `uniterm_exec` 路径。
- **F40（低·内嵌文档缺参）**：`timdft_script` 行补 `validation_id` / `change_id` / `approval_id` 与「dry_run=false 必须三 ID、脚本 hash 须一致、不弹计划审批窗、执行时按 4 档策略逐条闸门」；`timdft_save_gate` 行补 `change_id` 与「带 change 须先 config_diff 复核、saved 后不可重放」；`timdft_config_diff` 行补 `change_id`，并在用法要点新增「change_id 复核路径」一条。
- 仅参考文档文本变更：`rulesVersion` 不变（SKILL.md 未改），`timdft_skill_read` 该文件的 `content_hash` 会更新；内嵌技能目录随升级整目录刷新。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.53，UPX 5.2.0 `--best --lzma` 后 44,870,656 字节；`TIMDFT-amd64-installer.exe` 47,366,749 字节。SHA256：`TIMDFT.exe` = `62ee3eccf9ae2b951f5d061951feb47b58086a2b1f1c029ddc54376265e5b351`；`TIMDFT-amd64-installer.exe` = `ccb4fca3d7d96d65555c2aadcba5a85fc9317d2dc2e792e504126fb1f14a350a`。

## v1.5.52（2027-01-01）

- **F38（中·逻辑）netcfg 预检的厂商自动识别正则词边界不认带编号接口名**：`skills/netcfg-studio/scripts/validate_config.py` 的 `\bVlanif\b` / `\bEth-Trunk\b` / `\bVlan-interface\b` / `\bBridge-Aggregation\b` / `\bAggregatePort\b`（强、弱特征表各一处）改为 `\bVlanif\d*\b` 等。此前 `Vlanif100` / `Eth-Trunk1` / `Vlan-interface100` / `Bridge-Aggregation1` / `AggregatePort1` 因数字与字母同为词字符而 `\b` 不成立 → 强特征 0 命中、`system-view` 又为华为/华三共有 → 判 unknown（exit 2、accepted=false）。修复后同一华为脚本（`system-view` + `interface Vlanif100` + `snmp-agent community read public`）自动识别为 huawei，并正确报 `SNMP使用默认团体字` CRITICAL。
- **O8（低·一致性）`timdft_agent_route` 空输入返回零值**：`backend/mcp/router.go` `toolAgentRoute` 去掉 `strings.TrimSpace(in.Input)==""` 短路，与 `ClassifyAgentTask` 一致返回 `kind:"general"`（此前返回 `{"kind":"","skill":"","workflow":null}`）。`router_test.go` `TestAgentRouteTool` 增补 `""` 与 `"   "` 用例。
- **测试**：`go build ./...` 通过；`backend/mcp` 除 3 个既有环境用例（2 个依赖 WSL 的 completion 用例、1 个浏览器 e2e）外全过；根包 `go test .` 通过；`validate_config.py` 用真 Python 复核：`Vlanif100`→huawei、`Vlan-interface100`→h3c、`AggregatePort1`→ruijie、`Bridge-Aggregation1`→h3c，无编号写法回归正常。未做装机真机复测（待新构建安装后验证）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.52，UPX 5.2.0 `--best --lzma` 后 44,864,000 字节；`TIMDFT-amd64-installer.exe` 47,365,618 字节。SHA256：`TIMDFT.exe` = `4c74558dffa0a29942fc43a614c96a3458f2c6ee88bdb7b20fefb9ae6a160d53`；`TIMDFT-amd64-installer.exe` = `dd00b76b56375c0cabf9e98b3a1fe477d9a26cc35eb053087f887ed01c58e40b`。

## v1.5.51（2026-12-31）

- **取消计划级审批（产品决定）**：`timdft_script dry_run`（带 `validation_id`）不再弹「Approve complete NetCfg plan」审批窗——审批统一交给 **4 档命令审批策略**，由 `execNetdevCommand` 在执行阶段逐条 `gateExec` 判定（全部确认每条 / 写指令确认写与危险 / 高危指令确认仅危险 / 全部免确认全免）。`approveChange` 只做设备互斥检查、采基线指纹并生成 `approval_id`（执行绑定用，不再对应弹窗），不再调用 `requestApprovalResult`；三 ID 绑定（validation_id / change_id / approval_id）与基线漂移校验不变。同步改 `backend/mcp/instructions.go` 尾注、`backend/mcp/router.go` 工作流步骤文案、`skills/serial-console-ops/SKILL.md` 五步法第 3 条。新增单测 `TestDryRunApprovesWithoutPlanDialog`（dry_run 带 validation 自动 approved 且不调用 Approve）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.51，UPX 5.2.0 `--best --lzma` 后 44,865,024 字节；`TIMDFT-amd64-installer.exe` 47,360,697 字节。SHA256：`TIMDFT.exe` = `6b9efa77e9f412eb9b8c2577d060d4c4260f153231eeb7d7aad4f81004a2323d`；`TIMDFT-amd64-installer.exe` = `7919437cb2d8a81fbb4b2678288a10bfd6f8ac848490022c46ca24295231b051`。

## v1.5.50（2026-12-31）

- 修复「内嵌与技能调用」实测（记录附五）发现的文档 / 内嵌 / 行为冲突（F33–F36、O3；均为文案与内嵌一致性问题，不影响运行逻辑）：
  - **F33** `survey-delivery-fault-kb` SKILL.md「检索策略」§5：`docs` 全文检索仍写「83 个附件」→ 改为「107 个文本附件（共 111 条目，4 个 shell 类仅索引）」。
  - **F34** 同文件「数据边界」图片数「242 页有图，内嵌图 281 张」与 `images_index.json` 实际（pdf_pages 278 / pages_with_images 245 / embedded_images 285 / fullpage_renders 94）不符 → 按实际改写。
  - **F35** 同文件声明「构建/脱敏/预检等维护脚本属作者本机工具链，不随包分发」，但内嵌技能目录实含 7 个维护脚本（build_kb*.py ×5 / sanitize_kb.py / precheck_marketplace.py）→ 从 `skills/survey-delivery-fault-kb/scripts/` 移除这 7 个、仅保留 `kb.py`（种子更新会整目录替换已播种的技能）；README 同步改「用法指导 + kb.py 检索 CLI」。
  - **F36** `serial-console-ops` 核心纪律 #7 与共享指令尾注「网络设备不要用 uniterm_exec（必然等到超时）」与实测不符（netdev 会话的 `uniterm_exec` 走厂商执行器，正常返回）→ 改写为「netdev 会话单条查询可用 uniterm_exec：提示符+静默窗完成判定、自动翻页、只读被拒自动换视图重试、受风险闸门约束」；`uniterm_exec` 工具描述同步区分 shell 会话（退出码）与 netdev 会话（厂商执行器）。
  - **O3** 知识库层口径尾注「多关键词收窄」与 `kb_query` 实际 OR 匹配矛盾 → 尾注改为「单关键词最准，多词为 OR 匹配，要收窄用 timdft_kb_search 多词 AND」。
- 规则版本随技能文本变化（rulesVersion 为 buildInstructions 摘要），外接客户端需重新 `timdft_agent_bootstrap` 取新回执。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.50，UPX 5.2.0 `--best --lzma` 后 44,875,776 字节；`TIMDFT-amd64-installer.exe` 47,371,604 字节。SHA256：`TIMDFT.exe` = `e9f0c5ff53ebea2a29fe275f89ee638967f5494ab026b89dde0a62a9e7a8a22d`；`TIMDFT-amd64-installer.exe` = `ca576a1e7aa3998f4777114b60b9de44e050ee31a7e919d3a9c19bee017d5ec8`。

## v1.5.49（2026-12-31）

- **F37（中·逻辑）应用重启后未完成 change 的 session 失配 → 该 change 永远无法收尾、设备互斥锁永久占用**。`loadPersistedChanges` 原只把 `approving`/`executing` 降级 `failed`，`executed`/`diff_reviewed` 原样恢复；而 session id 在重启后重新生成，`changeForSave` 要求 `change.SessionID == sessionID` → `timdft_save_gate(change_id)` 恒报 `change_id does not match session_id`；该 change 仍算 active（`deviceKey` 不变）→ 同设备新 change 被 `another active change … already owns this device` 拒绝 → 该设备永久锁死（1.5.48 装机实测：description 改到 diff_reviewed 时重启应用后复现）。
  - **修复**：`loadPersistedChanges` 将 `approving / executing / executed / diff_reviewed` 一律降级 `failed`（重启后 session 必变，change_id 校验不可能再对上；按既有「重启无法证明在途步骤完成」原则要求重新验证、生成新计划）。新增单测 `TestRestartDemotesAwaitingSaveChanges`（持久化 diff_reviewed → 重启后 failed，且同设备新 change 可再次获批）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.49，UPX 5.2.0 `--best --lzma` 后 44,885,504 字节；`TIMDFT-amd64-installer.exe` 47,381,915 字节。SHA256：`TIMDFT.exe` = `a146f6ac64da16639ecafb5e00377122721d8dc72163434a7bfafa8f0f8f3364`；`TIMDFT-amd64-installer.exe` = `c7f21ec01cf21d724aeea91588062b01b246ef2356a2b32429b7866aff033335`。

## v1.5.48（2026-12-31）

- **F32（高）save 交互提示在串口上答晚了：armed 应答器只认「换行结束的完整行」**。1.5.47 装机五步法实测：`timdft_save_gate` → 设备出 `The current configuration will be written to the device. Are you sure? [Y/N]:`（行尾无换行，光标停在同一行等输入）→ `answerPendingPromptLocked` 按 `\r`/`\n` 切行，永远等不到完整的提示行 → 25s idle 后 `save_gate` 报 `save ended (idle) without a recognized success marker` → 设备 Y/N 超时退回 `<H3C>` 提示符、换行到达时应答器才发 `y` → 落在提示符上成 `% Unrecognized command`。结果：save 未完成、change 停在 `diff_reviewed`、同设备互斥锁不解。
- **修复**：`backend/mcp/netdev.go` `answerPendingPromptLocked` 在完整行扫完后，若**未结束的尾行以可操作的 `:` 结尾**（Y/N 问句、文件名提示的落点行）也分类一次，与 `saveWithPromptAnswer` 非 armed 兜底路径的「未结束尾行」规则一致；`lastAnswered` 守卫保证回显后不重复应答。新增单测 `TestJobAnswersDevicePromptWithoutTrailingNewline`（无换行 Y/N 立刻答 `y`、回显不重答、无换行文件名行答回车）。
- 注：v1.5.46/1.5.47 已修的 F28（PATH 目录枚举）/F31/F29/F30 不受影响（v1.5.47 实测 F28 预检、F30 审计、F29 均通过）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.48，UPX 5.2.0 `--best --lzma` 后 44,887,040 字节；`TIMDFT-amd64-installer.exe` 47,383,671 字节。SHA256：`TIMDFT.exe` = `690f006072483fb27ad849e71d6e624efedde72d5680a4a2097a76e1429caa09`；`TIMDFT-amd64-installer.exe` = `e3cb727ab1a81632eb5f26d0e39fd438ce76102987ddf344f2677767a248dcf7`。

## v1.5.47（2026-12-31）

- **F28 补丁：Python 解释器探测改为遍历 PATH 目录**。v1.5.46 的候选按**命令名**（`py -3` / `python3` / `python`）经 `exec.LookPath` 解析，而 `LookPath` 只取 PATH 里第一个同名命中——Windows 上 0 字节 Store 别名（`WindowsApps\python.exe`，exit 9009）通常排在真 Python 之前，探测到别名即失败、不会再试 PATH 后面的真解释器，`timdft_netcfg_validate` 仍拿不到 `validation_id`（1.5.46 装机实测复现）。现改为**遍历 PATH 目录**、对每个 `python3.exe` / `python.exe` 的完整路径逐个探测（0 字节别名直接跳过；`py` 启动器仍走 LookPath；`TIMDFT_PYTHON` 覆盖优先）；缓存、9009 重探与可操作错误文案不变。单测改为 PATH 目录桩（别名在前、真 Python 在后），6 例通过。F31/F29/F30 修复见 v1.5.46 条目。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.47，UPX 5.2.0 `--best --lzma` 后 44,892,160 字节（原 204,062,208）；`TIMDFT-amd64-installer.exe` 47,388,016 字节。SHA256：`TIMDFT.exe` = `e4d87e77d4112af1829870dac06c3bc05bf5dcf904d3b8b868b4b7e2b323a7f4`；`TIMDFT-amd64-installer.exe` = `a56f6659467c2fc1bea6cc4b7e53e58da2155f07933e337635a7aff56964c742`。

## v1.5.46（2026-12-31）

修复 2026-12-31 外接 MCP 三层实测与 4 档审批策略实测发现的问题（F28/F31/F29/F30；F11 随 F31 关闭）。详见《TIMDFT-v1.5.45-缺陷修复规划-20261231.md》。

- **F28（阻断）netcfg 预检的 Python 解释器解析**：`app_netcfg.go` 不再写死 `exec.Command("python")`（Windows Store 的 0 字节 `WindowsApps\python.exe` 别名桩返回 exit 9009，使 `timdft_netcfg_validate` 永远 `accepted=false`、拿不到 `validation_id`，整条五步法写链路被堵死）。改为按序探测候选（`TIMDFT_PYTHON` → `py -3` → `python3` → `python`），每个候选真执行 `-c "import sys; sys.exit(0 if sys.version_info >= (3,7) else 1)"` 校验；结果缓存，遇到 9009 清缓存重探一次；全部失败返回可操作错误（列出尝试过的候选与 `TIMDFT_PYTHON` 指引）。
- **F31（高，F11 根因）netdev 读级命令不过闸门**：`backend/mcp/view.go` `execNetdevCommand` 去掉 `risk != RiskRead` 条件，统一判定风险后凡非内置 AI 预批一律 `gateExec`（`gateExec` 自身未改：`confirm_write`/`confirm_dangerous`/`bypass` 的 read 仍免弹窗，`confirm_all` 必弹，回声反注入对读级同样生效——此前 bypass 下把 `display clock` 输出片段当命令发送无弹窗直接下发）。另新增 `restoreUserView`：被拒读命令的爬升重试失败后补发 `exitToUser` 回用户视图（此前会话停在 `[H3C]` 系统视图）。
- **F29（高）kb 附件全文检索失效**：`backend/kb/kb_extra.go` `AttDoc` 增加 `lines[]`/`kb_pages` 兼容字段，加载时 `lines[].t` 拼接为 `Content`、`kb_pages` 回填 `Pages`（旧扁平 `content` 形态保持可用）。此前 107 篇附件全为 `lines[]` 而 struct 只认 `content`，`Content` 恒空 → `timdft_kb_docs` 只按附件名匹配、`kb_query` 附件组 snippet 恒空。
- **F30（中·审计）预检失败仍记 ok**：`backend/mcp/tools_netcfg.go` 审计 result 按 `accepted` 记 `ok`/`failed`，摘要改为 `<vendor> accepted=<bool> findings=<n> hash=<12位>`。
- **文档**：README 数据口径同步（107 文本附件/111 条目/844 条图片语义描述，原写 83 手册/375 图）；`backend/mcp/router.go` 补 O1 已知取舍注释（含厂商名的变更任务主层归 netcfg）。
- **测试**：新增单测 15 例（`app_netcfg_test.go` 6、`backend/mcp/view_gate_test.go` 6、`backend/kb/kb_test.go` 3、`backend/mcp/tools_netcfg_test.go` 1）。`go build ./backend/...` 通过；`backend/kb`、`backend/discipline` 全过；`backend/mcp` 除 3 个既有环境性用例外通过；根包 F28 用例通过。未做重新装机后的真机复测（待新构建安装后按《TIMDFT-v1.5.45-真机复测步骤》执行）。
- **Windows 分发**：`TIMDFT.exe` FileVersion 1.5.46，UPX 5.2.0 `--best --lzma` 压缩后 44,886,528 字节（原 204,060,672）；`TIMDFT-amd64-installer.exe` 47,388,614 字节。SHA256：`TIMDFT.exe` = `a3c3ba3da7145b19cbacb1be28a9f3dad3d5f0f64e0e904c4849da5515a25526`；`TIMDFT-amd64-installer.exe` = `7b1c36794ec3b6f0f6ba2a0b4f79f21163bf8c3a3642659285ef983e6e2e74a6`。

## v1.5.45（2026-12-31）

- **write 级风险分类三条差异已统一**：此前契约锁定的三条 write 级不一致全部消除。
  - `systemctl restart nginx`、`git push origin main`：前端由 read 升级为 **write**。前端原先只有 systemctl stop/disable、且完全没有 git 规则；现补齐 systemctl 状态变更全集（restart/start/stop/disable/enable/mask/kill，与后端子命令表一致）与 git 变更类子命令（push/reset/clean/checkout/rebase/rm）。
  - `ls > /dev/null`：前端由 write 改为 **read**。`/dev/null` 是通用静默器、不产生文件，前端原先无条件把任何 `>` 判为写；现按后端口径豁免——检测到指向 /dev/null 的重定向时重定向写探针整体豁免（含 `2>&1` 这类 fd 复制），其他重定向仍判写。
- **契约收紧**：`risk_contract.json` 的 `divergentByDesign` 从 4 条减为 **1 条**，只保留刻意相反的默认策略（前端未匹配 read、只升级，模型声明为主闸门；后端未匹配 write，未知不得当只读）。一致向量从 37 条增至 **48 条**（22 危险 + 16 写 + 10 只读），新增 systemctl start/enable/stop、git checkout/reset、`ls > /dev/null 2>&1`、systemctl status、git status 等边界向量。
- **实际影响**：「写指令确认」档位下，`systemctl restart`、`git push` 现在内置与外接都会弹审批（此前内置不弹）；`ls > /dev/null` 两边都不弹（此前内置弹）。
- **验证**：Go 全量编译通过；`backend/mcp` 契约与既有分类测试通过；根包全量通过。后端全量运行中 `backend/session` 出现失败（首轮 zmodem 计时器用例，复跑换成隧道 host key 用例），两个用例隔离运行均通过——该包本次未改动，属用例间共享 known_hosts 与端口复用导致的状态/时序干扰，是既有测试卫生问题。前端全量 109/109 文件、**1323/1323 项**通过（契约断言 41→49），类型基线 193/193、0 新增，Vite 生产构建通过。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。README 同步。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.45，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `c4705336499da8d95dd9893ddd62794a9542e6b0c035de41edbf1a034d3c79f0`；`TIMDFT-amd64-installer.exe` 为 `05748bca735965b7a6fc963a17de8e58baf27d599ccaeec02689302cd4674b3d`。

## v1.5.44（2026-12-31）

- **任务路由实测评估**：用 14 条输入实测分类器，13 条装维输入中 **7 条落 general（54%）**、技能完全不加载，远超此前点出的两例。查明词表硬遗漏：**「华三」不在词表**（只有 `h3c`），而 syntax-rules 与 24 个示例文件通篇用「华三」；自然动词短语（写一份/开局配置/配置一下/划几个VLAN）、自然故障说法（上不了网/连不上/网速很慢/注册失败）以及设备技术名词（VLAN/交换机/OLT/ONU/WiFi/光猫）全部缺失。
- **补全词表**：厂商中文名（华三/烽火）与 CLI 名（comware/rgos/zxros/mypower/vrp）、自然动词短语、自然故障说法、变更类自然说法。
- **域词汇兜底（结构性修复）**：三类意图词全不命中但文本含装维域名词时归 kb（查库定策是装维通用入口），不再静默落 general。新增 `match` 字段标识判定依据（`intent` 关键词命中 / `domain` 域词兜底）；内置侧在上下文头注明「域词兜底判定，请先确认场景」，外接工具描述同样提示行动前先确认场景。不含域词汇的普通问题仍为 general。
- **多标签 `kinds`**：返回全部命中场景，消除单标签造成的信息丢失，智能体可按需 `skill_read` 其他技能全文。
- **主层优先级改为 kb > netcfg > device_change**：排障意图命中即主层为 kb（查库定策先行），修复复合任务被 netcfg 抢走主层、拿不到 KB 全文的问题。行为变化：「排查断网并生成一份华为配置」由 netcfg 改为 kb 主 + generation/discipline 支撑；「设备丢包，需要改配置」由 device_change 改为 kb 主 + discipline 支撑，加载 KB 全文（约 8.2K 字符）而非 serial 全文（约 16.4K），纪律核心小节与变更状态机硬闸门不变。
- **验证**：Go 全量编译通过；后端全量与根包全量**连续第二轮单次运行均全绿**；`backend/mcp` 全量通过，新增 4 组路由回归（自然措辞覆盖、域兜底与负例、多标签保真、跨层组合更新）；前端新增域兜底提示用例，全量 109/109 文件、1315/1315 项通过，类型基线 193/193、0 新增，Vite 生产构建通过；绑定重生成（510 方法 / 185 模型）。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。README 与中英文 MCP 指南同步，并修正 v1.5.41 后未更新的「支撑层核心小节」陈旧描述。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.44，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `4dc77dc5f192acbe3543d00dce8dc1823cafd9038d3f6221bb84df6c03453be8`；`TIMDFT-amd64-installer.exe` 为 `c0753840f72aca6d1c52ec7ff69fee876b9feefb852878473c23613609de26e0`。

## v1.5.43（2026-12-31）

- **小节标记收敛为单一来源**：新增 `backend/mcp/layers.go` 的 `layerSpecs` 表，统一声明每层的归属技能、核心小节标题、抽取终止标记与兜底常量。此前同一组标记在 `instructions.go` 与 `skillcontext.go` 各自硬编码，技能名也在 `instructions.go` 硬编码，而 `skill-manifest.json` 的 `coreSections` 独立声明且从不驱动抽取——改一个标题要同步改两处 Go，manifest 会静默不一致，且无测试断言三者一致。
- **两个抽取入口共用该表**：`buildInstructions` 的三层小节与 `BuildSkillContext` 的降级兜底都经 `layerCoreText`；`LayerSkill` 映射改为从 `layerSpecs` 派生，不再单独维护。纪律层由原先「五步法 + 回退」两次抽取合并为一次区间抽取，内容等价。
- **新增跨包契约测试**：`TestLayerSpecsMatchSkillManifests`（根包，读真实内嵌技能）断言每层声明的小节与 manifest `coreSections` 完全一致、起止标记在 SKILL.md 中存在、每个声明小节都落在抽取区间内；`TestLayerCoreTextFeedsBothEntryPoints` 与 `TestLayerCoreTextFallbackIsShared`（mcp 包）断言两个入口同源、降级用同一组常量。今后改标题若漏改会直接测试失败，而非静默漂移。
- **验证**：Go 全量编译通过；**后端全量与根包全量本轮单次运行均全绿**（含此前连续两轮并行抖动的 `backend/store` 防抖用例）；`backend/mcp` 全量通过；`git diff --check` 通过。前端本轮无源码改动，沿用 v1.5.41 的类型基线 193/193 与全量 1314/1314 结果，打包内 Vite 生产构建通过。UPX 完整性校验、NSIS 打包与 SHA256 一致性通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.43，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `1b4a305b546688f4049113b0df77dd0e47f33b24987e74679a09fa8b9c4f1444`；`TIMDFT-amd64-installer.exe` 为 `7dd9d9c1fd2eb567ca8f3b743139f2ef2a8f81a961c01de365f9439f8359870b`。

## v1.5.42（2026-12-31）

- **闸门拒绝响应不再重复下发规则全文**：写类工具缺少当前规则回执时，拒绝响应只给短指引（被拒原因、下一步调 `timdft_agent_bootstrap`、所需 rulesVersion），完整共享规则由随后的 bootstrap 响应携带。此前拒绝响应附全文、客户端随后 bootstrap 又拿一份，同一份文本在一次往返里送两遍。闸门本就强制先 bootstrap，去掉拒绝里的全文不损失任何信息。
- **`timdft_skill_read` 按客户端去重**：服务端记录每个客户端已读文件与内容哈希，重复读取同一未变文件只返回简短提示（含 content_hash 与 force 用法），不再重发全文。新增 `force` 入参用于上下文被压缩后重新获取；内容变更、不同客户端、内置进程内会话均照常返回全文。输出新增 `content_hash` 与 `already_read` 字段；路径空值与 `SKILL.md` 视为同一次读取。
- **刻意保留的重复**：initialize 与 bootstrap 内容相同仍保留，那是长连接客户端刷新规则版本的手段；skill_read 全文包含已在 instructions 里的核心小节也保留，截断全文得不偿失。
- **验证**：Go 全量编译通过；`backend/mcp` 全量通过，含新增去重测试（首读全文、再读短提示、force 重发、不同客户端独立、内容变更重发、路径归一化、内置不去重）与更新后的闸门测试（断言拒绝含下一步与版本号、不含规则全文、长度受限）；根包 MCP/Agent/Skills 通过。后端全量运行中 `backend/store` 的 `TestTerminalHistoryDebounceTimer` 再次在并行负载下失败，单独复跑 6.2s 通过（该包本轮未改动，连续两轮同一用例，属计时抖动）。`git diff --check` 通过。前端本轮无源码改动，沿用 v1.5.41 的类型基线 193/193 与全量 1314/1314 结果，打包内 Vite 生产构建通过。UPX 完整性校验、NSIS 打包与 SHA256 一致性通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.42，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `55e19a26dfa46ab2494f3e161302391d27f472480a521fe6cc444e9628f71f3b`；`TIMDFT-amd64-installer.exe` 为 `9538ef721dd12c3a9702fbdb78583fcc4386d106f2f18ff8c9c088014189cdae`。

## v1.5.41（2026-12-31）

- **消除内置侧两处重复注入**：核实两条通道时序后确认，内嵌与技能同源、无口径矛盾，问题都是同一份内容被送多次。本轮消掉内置侧两处。
- **分级上下文不再重复支撑层核心小节**：`BuildSkillContext` 只输出主层全文 + 支撑层技能名指引。支撑层核心小节已由 `buildInstructions` 抽取并每轮注入系统提示词，再随用户消息下发属重复。实测体量：配置场景 8,430→5,481、故障场景 9,876→8,284、变更场景 19,438→16,489 字符。主层全文保持不变，其中包含的自身核心小节属全文一部分，刻意保留。
- **`use_skill` 本轮去重**：`runAgent` 内维护本轮已加载技能集合（显式选择与路由自动加载都计入），模型再调 `use_skill` 同名技能时返回「本轮已加载」提示而非再灌一遍全文，并引导用 `read_skill_file` 取具体参考文件。集合为本次 `runAgent` 局部状态，不跨会话泄漏；`continueAgent` 视为新一轮。
- **刻意保留的重复**：外接 initialize 与 bootstrap 内容相同、闸门拒绝时再附一份 instructions，均不改——前者是长连接客户端刷新版本的手段，后者只在违规时付出成本。
- **验证**：Go 全量编译通过；`backend/mcp` 全量通过（分级上下文测试改为断言主层全文存在、支撑层内容不重复、指引具名）；根包 MCP/Agent/Skills 通过。后端全量运行中 `backend/store` 的 `TestTerminalHistoryDebounceTimer` 失败一次，单独复跑 6.2s 通过（该包本轮仅改注释，属并行负载计时抖动）。前端新增 `use_skill` 去重用例，全量 109/109 文件、1314/1314 项通过，类型基线 193/193、0 新增，Vite 生产构建通过。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.41，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `6954c891bc040129221ea3e63155dadccf11c50a0460100cc10c53c0cb872d0d`；`TIMDFT-amd64-installer.exe` 为 `029fe4c692753b6e0890d5088260657aaa9f079ab263bc5f20c2b40e7c050e2e`。

## v1.5.40（2026-12-31）

- **执行模式默认前台（任意终端）**：设置 → MCP 服务 → 执行模式默认选中「前台执行（任意终端，推荐）」。后端 `DefaultMCPSettings` 与 `mcpExecMode` 自 v1.5.15 起已默认前台，但**前端默认值与保存回退仍是 background**——用户不动下拉就会把显式 background 写回后端，默认前台实际未生效。本次补齐这处遗漏。
- **改动点**：`types/mcp.ts` 默认 `execMode: 'foreground'`；`SettingsTab.vue` 保存回退改为 `mcp.execMode || 'foreground'`；`backend/mcp/tools_job.go` 的 `execMode()` 对 nil/未知值回退前台，仅显式 background 才切到 SSH-only 工具集；中英文标签把「推荐」移到前台项，前台说明标注为默认模式。
- **注释同步**：`settings_store.go` 的 ExecMode 文档与 `app_mcp.go` 的 `mcpExecMode` 注释此前仍写「默认后台」，已改为前台，避免继续误导。
- **兼容性**：已显式保存过 background 的用户配置不受影响，仍走后台工具集；只有空值/缺失/未知值才落到新的前台默认。
- **测试意图显式化**：4 项原本隐式依赖「后台回退」的测试（`TestEndToEndTools`、`TestDeniedApprovalBlocksExec`、`TestStartPreservesClientSession`、`TestWriteToolBlockedUntilBootstrapOverHTTP`）改为显式 `ExecMode: background`；`TestExecModeDefaultsToBackground` 重写为 `TestExecModeDefaultsToForeground`，并新增「显式 background 仍被尊重」断言。
- **验证**：Go 全量编译通过；`backend/mcp`、`backend/store` 全量通过；根包 MCP/Agent/Skills 通过。后端全量运行中 `backend/localsrv` 的 `TestHTTPServer_NotFoundForMissingFile` 超时失败一次，单独复跑 2.3s 通过（该包本次未改动，属并行负载时序抖动）。前端类型基线 193/193、0 新增，全量 109/109 文件、1313/1313 项通过。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.40，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `e2c32f1392945705c05450a380eea29221e6bbd949299723c178a579b9a7c4e4`；`TIMDFT-amd64-installer.exe` 为 `e3d5a0760557bf511208d0ccb612b403577c0c7b5e68aa23fc38da4a8bff03de`。

## v1.5.39（2026-12-31）

- **互斥改为设备级**：`changeRecord` 新增 `DeviceKey`/`DeviceIdentified`，`approveChange` 的互斥判定从 `SessionID` 改为设备身份键（由 `Env.DeviceName` 从厂商提示符解析的设备名）。同一台设备的串口/Telnet/SSH 多会话从此共享一个活动变更名额；此前两个会话可各自持有已批准变更，「同一设备整单互斥」实际形同虚设。设备名无法解析时保守回退到会话级，并在审批文案与 dry_run 输出中标明，不静默宣称设备级保护。
- **执行前配置漂移检测**：新增 `discipline.ConfigFingerprint`，复用 ConfigDiff 的同一套易变行规则（版本横幅/时间戳）生成配置指纹。批准时采集运行配置记录基线哈希，执行前重采比对；不一致即中止、变更置为 `stale`，要求重新校验与预演。这是替代分布式锁的乐观并发控制——另一个实例、另一个会话或人工改了设备都能挡住。
- **可见性与兼容性**：dry_run 输出新增 `device_key`/`device_identified`/`baseline_protected`/`baseline_note`；无法回读的会话（shell、无前台引擎）明确报告保护缺失而非静默跳过，无基线时跳过漂移检查，不破坏既有流程。采集在锁外进行，避免数十秒回读阻塞其他变更操作；批准与执行两处都重检状态，防止回读期间被并发消费。旧持久化记录无 DeviceKey 时回填会话级键。
- **未做分布式状态机**：单机桌面工具，同实例多客户端已共享同一份状态与互斥；跨实例并发由上述漂移检测覆盖，不引入共享存储或共识。
- **验证**：Go 全量编译通过；新增 8 项回归测试全部通过（同设备多会话互斥、不同设备不互斥、设备名未识别回退、漂移中止且置 stale、仅时间戳差异不误拦、无回读能力显式报告、无基线跳过检查、指纹忽略易变行）；既有 `TestValidationAndChangeWorkflow` 与 `TestChangeStatePersistsAndValidationExpires` 保持通过；`backend/mcp`、`backend/discipline` 全量通过；根包 MCP/Agent/Skills 相关测试通过。后端全量运行中 `backend/session` 出现一次失败，单独复跑 37s 通过（该包本次未改动，属并发时序抖动）。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。前端本轮无源码改动，沿用 v1.5.38 的类型基线 193/193 与全量 1313/1313 测试结果，打包内 Vite 生产构建通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.39，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `a8b9cdb238164a959df8a7457f857675fe76ee00334f3952631063795cac4ad9`；`TIMDFT-amd64-installer.exe` 为 `65c812c742edf974f0f9527b076c229238b35bbcb815a4adee464e2b16f4496c`。

## v1.5.38（2026-12-31）

- **危险判定同源契约**：新增 `backend/mcp/testdata/risk_contract.json`，Go（`risk_contract_test.go`）与 Vitest（`localRisk.contract.test.ts`）读取同一组向量双向断言：22 条危险、9 条写、6 条只读必须两边一致，4 条刻意差异被锁定防止静默漂移。Go RE2 无 lookahead 而 JS 有，两套实现无法共享正则，因此共享向量而非代码。
- **后端补齐危险判定**：`eval`、`base64 … | 解释器`、变量间接执行（`VAR="cmd"; $VAR`）、命令替换 `$()`/反引号（递归判内层且外层不得为只读）、`kill -9`/`-KILL`、`killall`/`pkill`、`chmod 777|000` 作用于绝对路径。下载管道解释器从 sh/bash/zsh 扩展到 fish/ksh/python/python3/perl/ruby，并改为按管道段首词判定，避免 `| show` 被误判为 `| sh`。下载管道升级收进 `classifyCommand` 内部，调用方不再需要自行补做。
- **前端补齐危险路径写入**：重定向或 cp/mv/tee/install/rsync/dd/truncate 写入 `/etc/`、`/boot/`、`/sys/`、`/proc/sys/`、`/dev/` 升级为 dangerous，`/dev/null` 保持豁免。
- **修复的实际安全差异**：此前在「高危指令确认」档位下，`eval "rm -rf /"`、`base64 … | sh`、`kill -9`、`killall`、`chmod -R 777 /`、`curl … | python3` 内置 AI 判 dangerous 会弹窗、外接 MCP 判 write 不弹窗；`echo x > /etc/passwd` 方向相反。现已两边同判 dangerous。
- **保留的设计差异**：前端未匹配默认 read（取 `max(modelRisk, localRisk)`，本地层只升级），后端未匹配默认 write（无可信声明，未知不得当只读）。二者刻意相反，未合并为单一函数。write 级覆盖差异（systemctl restart、git push、`ls > /dev/null`）本轮未统一，已在契约中显式锁定并记录原因。
- **验证**：Go 全量编译通过；后端全部包通过（含 sync 130s，需 PATH 中有 git）；根包 MCP/Agent/Skills 相关测试通过；既有 `TestClassifyCommand` 与 `TestClassifyDownloadPipe` 断言全部保持。前端全量 109/109 文件、1313/1313 项通过（含新增契约 41 项），类型基线 193/193、0 新增，Vite 生产构建通过。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.38，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `0a8c681777849757a785300c79c5690600461938a053718c8210cb44c6a04955`；`TIMDFT-amd64-installer.exe` 为 `0f22eddd9ec85078a0535837f6968b3aa496d0f4803d3dcea1281d013a15a51a`。

## v1.5.37（2026-12-31）

- **能力层改为横切建模**：知识库层与生成规范层不再被当成互斥的任务类别——网络配置与故障处理两个场景都会用到。`timdft_agent_route` / `GetAgentTaskRoute` 保留 `kind`/`skill` 主场景字段（向后兼容），新增 `layers` 与 `skills`（主层在前）：kb 层在两个场景常驻，涉及编写配置时带入生成规范层，涉及下发或排障后续改动时带入纪律执行层。
- **修复路由与技能的口径漂移**：netcfg-studio 自身四步工作流的第 3 步是「知识库补充查询」，旧路由数组把这一步丢了。现已补回，配置场景为 5 步（涉及下发再追加交付 5 步）；变更与排障步骤从「查库定策」开始，变更链保留备份→校验→dry_run 与审批→逐行执行→全量 ConfigDiff→独立保存。
- **依赖显式声明**：三个 `skill-manifest.json` 新增 `layers` 与 `dependsOn`；netcfg-studio 与 serial-console-ops 声明依赖 kb 层并把 KB 工具写入 `requiredTools`，netcfg 增加 `kb_supplement` 闸门声明。`SkillMeta` 与清单解析同步返回这两个字段。
- **内置分级加载**：新增 `backend/mcp/skillcontext.go` 与 App 导出 `GetAgentSkillContext`——主层给技能全文，支撑层只给核心小节并指明需要细则时读哪一篇；`agent.ts` 改用它替代「路由 + 单技能全文」。实测上下文体量（含层标注）：配置场景 8,430 字符（原 5,365）、故障场景 9,876（原 8,171）、变更场景 19,438（原 16,368）；三技能全文合计 29,904 的方案未采用。
- **验证**：Go 全量编译通过；`backend/mcp` 与 `backend/serverpolicy` 全量测试通过；根包 MCP/Agent/Skills 与新增 manifest 依赖契约测试通过。新增测试覆盖跨层路由组合、workflow 保留知识库步、分级加载的主层全文与支撑层核心小节区分、无技能文件时回退共享口径。前端类型基线 193/193、0 新增，全量 108/108 文件、1272/1272 项测试通过，Vite 生产构建通过；Wails 绑定重生成（510 方法 / 185 模型）。UPX 完整性校验、NSIS 打包、SHA256 一致性与 `git diff --check` 通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.37，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `111639ee8617691ab555da59503224dda096f0516d2af94af8bb9cd1f9466091`；`TIMDFT-amd64-installer.exe` 为 `2d7910dbd5794b53dab3a7060f03a9d85e37640e5173335be1de9134848b051d`。

## v1.5.36（2026-12-31）

- **外接规则回执闸门**：新增 `backend/mcp/rulesgate.go`，把变更状态机已有的 rulesVersion 绑定扩展到全部写/变更类工具。外接客户端必须先调 `timdft_agent_bootstrap` 取得当前规则版本回执，否则连接、执行、按键、中断、上传下载、script/backup/save_gate、netops_run、拓扑绘图、浏览器交互与实时抓包一律拒绝执行。闸门落在 `addTool` 这一唯一注册入口，覆盖当前与后续新增工具。
- **违规时一次性注入**：拒绝以工具级错误（IsError）返回，同一条响应内附当前规则全文（已含装维知识库层、生成规范层、纪律执行层核心小节）与明确下一步，使「强制」与「注入」一次完成。正常流程零上下文膨胀，只有违规时才付出 token 成本。
- **只读不设卡 + 分层尾注**：会话与连接列表、命令输出、远端目录、ConfigDiff、审计、KB 检索、技能读取、NetCfg 预检、bootstrap 与任务路由均不受闸门限制；KB 五个工具与 `timdft_netcfg_validate` 的结果尾部附对应层口径，结构化输出保持不变。
- **内置 AI 不受限**：内置走进程内会话、无令牌上下文，每轮已自动注入规则，闸门只作用于外接。判别使用原始令牌名而非 `clientLabel`，避免把内置会话误判为外接客户端。
- **版本绑定与审计**：回执绑定 rulesVersion 而非连接，技能文件更新导致版本变化即重新设卡；每次拒绝写入 MCP 审计。
- **验证**：Go 全量编译通过；`backend/mcp` 全量测试通过，含 5 项新增闸门测试（内置不受限、只读不受限、违规拒绝且携带规则与下一步、版本变更重新设卡、HTTP 端到端先拒后放）；后端全部包通过——`backend/sync` 首轮 14 项失败经确认为 PATH 缺 git 所致，补入工作区 Git 后 140s 全通过；根包 MCP/Agent/Skills 相关测试通过；`git diff --check` 通过。UPX 完整性校验、NSIS 打包与 SHA256 一致性通过。前端本轮无源码改动，沿用 v1.5.35 的类型基线 193/193、0 新增与生产构建结果。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.36，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `6d7556eb54c7ea877e2e66677bf82289f4ffa1bcc3bcf22d0503d2327e3b5ae4`；`TIMDFT-amd64-installer.exe` 为 `c060348e2f8b971d72d810d07bd381d3945d0f3318eb71d268cffdfedbbe4914`。

## v1.5.35（2026-12-31）

- **取消令牌工具权限（scope）**：删除 `backend/mcp/authz.go` 及其测试，移除外接 MCP 的令牌级工具授权与 tools/list 过滤。所有令牌与内置 AI 可用的工具完全一致，令牌只用于标识客户端（审批弹窗与审计署名）。内置 AI 走进程内会话、本来就没有工具级权限控制，本次改动使两个通道的控制模型统一。
- **保留的安全边界**：Bearer 令牌鉴权、Origin 校验、命令审批策略四档、防注入回显确认（「全部免确认」下仍生效）、远程访问强制 TLS、本地路径限制与统一审计均未改动。
- **界面简化**：设置 → TIMDFT MCP 的「生成令牌」去掉只读/完整权限/自定义 scope 下拉与输入框，只保留令牌名称与生成按钮；令牌说明补充「所有令牌可用工具一致，是否弹窗由审批策略决定」。
- **兼容性**：旧 `mcp.json` 中残留的 `scope` 字段可正常读取并被忽略，下次写入时自动清除；已签发令牌无需重新生成。
- **接口变更**：移除 App 导出方法 `GenerateMCPTokenWithScope`，`GenerateMCPToken(name)` 保留；Wails 绑定已重生成（509 个方法）。
- **验证**：Go 全量编译通过；`backend/mcp` 与 `backend/serverpolicy` 包全量测试通过；根包令牌持久化测试通过（含旧 scope 字段兼容与清除断言）；前端类型基线 193/193、0 新增，Vite 生产构建通过。前端全量 108 个测试文件中 107 个通过、1271/1272 项通过：`terminalCommandWrap.test.ts` 的 forceRefresh 断言在并发运行中失败一次，单独复跑 11/11 通过，相关文件本次未改动。UPX 完整性校验、NSIS 打包与 SHA256 一致性通过。未做真实设备、真实外接客户端、应用界面与安装流程实测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.35，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `5ad235a958530eed7fb23b26a2c7f96c6b3f88cdefedc6363c1d095075404b24`；`TIMDFT-amd64-installer.exe` 为 `bf07dfb0c0e26463f8efe0465ce39953e207caa7137b608437608832b89250a1`。

## v1.5.34（2026-12-31）

- **终端补全历史采集修复**：Enter 采集历史时，若终端提示符正则提取失败，回退到本地行缓冲，避免自定义/瞬态提示符导致历史不入缓存、智能补全/行内提示/建议弹窗无候选。
- **验证**：useTerminalInput/useSuggestions/terminalGhostText/terminalInputDelivery 相关测试通过；新增本地行缓冲回退测试。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.34，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `14c391c54baf7db22e6477a747fab70e90c9113ae78f0928da8c8459faa9e61a`；`TIMDFT-amd64-installer.exe` 为 `7ffcbd91efef90dcd8e47c7f7d6b237bc27eb89e892f2fe22535d5a453181165`。

## v1.5.33（2026-12-30）

- **工具列表按权限过滤**：外接 MCP 的 tools/list 按令牌 scope 过滤，未授权工具不再展示；tools/call 仍做服务端授权。
- **统一审计出口**：KB、Skills、NetCfg、任务路由、拓扑、扩展 NetOps、ConfigDiff 和纪律工具统一写入 MCP 审计，避免部分工具只写操作日志。
- **验证**：MCP 包全量测试通过；新增 tools/list 过滤测试。真实设备与界面实测仍留待用户联测。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.33，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `48b26c6db8f33e82d206a48ec42a5641c2a748d9a34e7a1a902fcf75135f047f`；`TIMDFT-amd64-installer.exe` 为 `6fe2f0b96b6921b7195e288d9b18caa8d27cc48c9791f6641a352ae8d61341a9`。

## v1.5.32（2026-12-30）

- **内置与外接三层共享**：内置 AI 每次任务、外接 MCP 每次 bootstrap 使用同一核心规则与版本；内置进程内工具补齐前台执行、纪律、ConfigDiff、KB、Skills、NetCfg 和扩展 NetOps。
- **技能与知识库**：系统技能资源支持 `.system` 真实路径与递归清单；三个技能新增 `skill-manifest.json`，bootstrap 返回内容哈希、核心小节、所需工具和闸门。KB 主库、附件、图片语义及同义词按有效磁盘覆盖刷新，同义词按组内 OR、词组间 AND 检索。
- **变更状态机**：NetCfg 返回 validation_id、脚本哈希、规则版本和结构化 findings；完整 dry_run 计划经审批后返回 change_id + approval_id；执行、实时 ConfigDiff 和保存按状态阻断跳步。状态本机持久化，校验单两小时过期，同一设备整单互斥，重启后不恢复不确定的执行中状态。
- **安全收敛**：内置通用命令通过 Wails 专用入口复用厂商执行器，不重复后端审批；首登备份先于设备命令且失败阻断；未知 Shell 命令至少按 write，引号与 shell -c 负载得到正确解析；新外接令牌默认只读，旧令牌兼容，本地路径限制在应用数据目录，桥接工具补审计。
- **工程门禁**：新增共享工具/schema/权限/规则版本契约测试，覆盖变更全流程、篡改、过期、互斥与备份失败；CI 前端新增 Vitest，修复 tabSnapshot 与 AIMessage 测试加载环境。
- **任务路由与远程权限**：新增 `timdft_agent_route` 按任务选择技能和顺序，内置 AI 自动加载匹配技能全文；外接令牌支持自定义 scope；非本机访问必须配置 PEM 证书和私钥并自动使用 HTTPS，本机回环兼容。

- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.32，UPX 压缩后 44.9 MB；NSIS 安装包 47.4 MB。
- **SHA256**：`TIMDFT.exe` 为 `1448d5ca47bc0c41b9e4b0627765fd2fbf3e8f0c2805286d6d7d6cb3bec4817f`；`TIMDFT-amd64-installer.exe` 为 `cef9a7aad8ee84aff4b9bcbf5fec38ce7b570010fd61fc6fbd7cd71d72b316cd`。

验证：前端全量 108/108 个测试文件、1271/1271 项测试通过；类型基线 193/193、0 新增错误，Vite 生产构建通过。Go 全量运行中 backend 包通过，根包临时日志清理偶发 Windows 文件占用，单独复跑通过；TLS、任务路由、变更状态与权限定向测试通过。真实设备、真实外接客户端、应用界面与安装流程留待统一联测。

## v1.5.31（2026-12-30）

- **会话测试默认服务器**：主服务器默认 `183.2.172.177:80`，备用服务器默认 `14.152.80.169:80`。
- **补全开关联动修复**：AI 转写默认关闭，旧配置中的空值也按关闭处理；隐藏建议弹窗不再清空行内灰字，关闭行内提示或智能补全会立即清理，停用终端时同步释放建议和请求。
- **AI 转写健壮性**：失败、超时和空响应改为不可采纳的 `ai-error`，避免误清空当前命令；敏感输入在本地阻止发送；正常结果仍只补全、不自动执行。
- **请求生命周期**：转写使用独立会话 ID 和请求代际，关闭后晚到结果不再写回；新增按 sessionId 定向取消活动流，避免误停其他 AI 会话，并重新生成 Wails 绑定。
- **Windows 分发**：`TIMDFT.exe` 版本资源为 1.5.31，UPX 压缩后 44.8 MB；NSIS 安装包 47.3 MB。
- **SHA256**：`TIMDFT.exe` 为 `a885fd43adef99fe51faca51e0725367483a696ca3bc9046b9e4f1bfa1773a2d`；`TIMDFT-amd64-installer.exe` 为 `067bd14f3bea57333c777919829f8f83a4d31a527d292ac91b1578401744f45a`。

验证：Wails 生产构建、UPX 完整性检查及 NSIS 打包通过；8 个聚焦前端测试文件 77/77 通过（含新增补全/AI 转写 10 项）；Go AI 协议、定向取消及设置存储测试通过；类型基线 193/193、0 新增错误，`vite build` 通过。全量前端测试 106/108 个套件通过、1254 项断言通过，`tabSnapshot.test.ts` 与 `AIMessage.clipboard.test.ts` 因 DOM/Wails mock 不完整在加载阶段失败，单独复跑仍失败。未进行真实应用界面、安装流程或真实模型端到端实测。

## v1.5.30（2026-12-29）

- **源码与发布对齐**：将 v1.5.28/v1.5.29 发布期间留在工作区的功能实现纳入 `main`，包括网络工具箱、MCP 指引、厂商控制台判定等；本版不额外扩展功能范围。
- **Windows 分发**：`TIMDFT.exe` 版本资源统一为 1.5.30，UPX 压缩后 44.8 MB；NSIS 安装包 47.3 MB。
- **SHA256**：`TIMDFT.exe` 为 `7db8a067174e27fd7f288a8811ef93fb34c8fb47737c4dbc09097f009ca2d1fd`；`TIMDFT-amd64-installer.exe` 为 `8ecde09314822ac3ef45e5d1d46e1196d96b187bd37d809b208e29fdeca07f43`。

验证：Wails 生产构建、`vite build`、前端类型基线（193/193，0 新增）、UPX 完整性检查及 NSIS 打包通过；完整 Go 测试中全部 backend 包通过，根包 `TestBuiltinBrowserToolsRegisteredForAI` 单独复跑通过，但完整根包运行仍存在 Windows 临时目录内 `wireshark-mcp` 可执行文件被占用导致的清理失败（非测试断言失败）。

## v1.5.28（2026-12-27）

按 `reverse-network-toolkit/REPORT-ping.md`（network-toolkit.exe `start_segment_ping` 参数与截图基线）补齐网段 Ping 界面，仅复用既有能力、不新增工具与目录。

- **网段 Ping 参数行**：新增「网卡」下拉（复用 `NetopsLocalSettings`，物理网卡在前、VPN/虚拟网卡在后，标注 [有线]/[无线]/[虚拟] 与主网卡，选中自动带出该网卡 `/24` 网段）与「刷新」；参数对齐参考为「网段 + 超时(秒) + 包数 + 并发」（默认 2 秒 / 1 包 / 50 并发），补参考提示文案。
- **扫描底层**：新增后端网段/批量 Ping 作业 `backend/netops/pingmultijob.go`（复用 `jobRegistry`），绑定 `NetopsPingMultiStart/Status/Stop`（已加入 serverpolicy GroupRemote 并重新生成 wails 绑定）；`PingMultiState` 实时返回 total/scanned/alive/dead/current/results（对应参考 sping:cell/progress），结果按 IP 排序；目标展开 `expandPingTargets` 与单主机统计 `pingHostSummary` 和一次性 `PingMulti` 共用；并发 worker 池，停止后不再派发新主机/发包，在途探测按超时收尾，Stopped 幂等。前端轮询回填统计卡与主机地图，「停止」取消后续主机。
- **主机地图**：固定 1–255 格（32 列 × 8 行），不在本次 CIDR 候选内的格子显示「待测/跳过」灰态，图例改为「绿=在线 · 红=离线 · 灰=待测/跳过 · 点击查看详情」，网段页地图填满剩余高度。
- Ping 页副标题对齐参考「连通性与时延实时探测 · 抖动/丢包统计 · 存活地图 · TCP 握手分析」。
- **TCP Ping 对齐 `start_tcp_ping(host, port, count, timeoutSec)`**：界面改为独立次数（默认 10）与超时秒（默认 3，转 ms 下发），新增端口快捷 chips 80/443/22/3389/3306/6379，目标默认 `www.baidu.com`；底层沿用 `StartPing` TCP 分支（DialTimeout 握手计时），日志改为 TCP 语义（`开始 TCP Ping host:port …`、`TCP 连接 … 成功 (#i) 时间=Xms` / 失败/超时），不再复用 ICMP「字节=」文案。新增 `TestTCPPingJob` 本地监听实测两次握手与日志。
- **端口扫描对齐 `start_port_scan(host, startPort, endPort, threads, timeoutMs, useCommon)`**：进入页面即渲染完整仪表盘（`emptyScanState` 0 值快照 + 「待机」，替换整页空态），默认目标 `127.0.0.1`、范围 `常规 (1-1024)`，无开放端口时禁用导出；后端 `PortScanStatus` 开放端口按端口号升序，卡片墙不再随并发完成顺序跳动。新增 `TestPortScanJobOpenDetect` 本地双监听实测开放识别、时延与排序。
- **终端端口（LLDP/CDP）对齐 `start_lldp_scan(device, durationSecs)`**：监听改为 `NetopsPSStart('port') + NetopsPSStatus` 异步轮询，不再用同步 `NetopsPSRun` 阻塞整个等待时长，组件卸载自动停止；头部按参考补「提权重启」（仅非管理员显示，复用 `ElevateSelf` UAC 重启）；无可监听网卡时提示「未发现可监听网卡」。
- **serverpolicy 既有缺口补齐**：`ElevateSelf→GroupAdmin`，`NetopsPSStart/Status/Stop→GroupLocalServices`，`NetopsSessionStart/Status/Stop→GroupRemote`，`TestMethodsCoverEveryAppMethod` 恢复通过。
- **单独环路检测对齐 `start_loop_detection(ifaceKey)`**：手输网卡改为物理网卡下拉（默认「全部物理网卡」，仅已连接且有 IPv4 的有线/Wi-Fi，VPN/虚拟网卡不参与）+ 刷新与「已识别 N 张物理网卡」提示；新增常驻「综合评估/分项结果」占位与「检测报告」面板（GetIfTable2 非单播速率、pps 阈值、广播组播字节阈值、发送组播与单播下载不参与判定）；检测改为 `NetopsPSStart('loop') + NetopsPSStatus` 异步轮询，卸载自动停止。
- **DHCP 检测对齐 `start_dhcp_detect(ifaceIp, mac, timeoutSecs)`**：头部新增「以管理员身份重启」（仅非管理员显示，复用 `ElevateSelf`）；网卡下拉改为全量地址（含虚拟/VPN/未连接并标注类型与状态，物理已连接在前）；探测改为 `NetopsPSStart('dhcp') + NetopsPSStatus` 异步轮询，耗时与轮询共用计时器，卸载自动停止。
- **IP 冲突检测对齐 `start_ip_conflict(range, ifaceName, threads, timeoutMs)`**：网卡选中自动带出 `/24` 网段；检测改为 `NetopsPSStart('conflict') + NetopsPSStatus` 异步轮询并新增「停止」（对应 `stop_ip_conflict`），卸载自动停止。
- **外网测速对齐 `start_speed_test(server, uploadUrl)`**：进入页面即渲染实时下载仪表/吞吐曲线/过程日志（`emptySpeedState` 0 值快照 + 「待机」、进度 0%），未采样时禁用导出；底层沿用 `NetopsSpeedStart` 国内优先节点 + 多流下载 + 可选上传。
- **内网测速对齐 `start_lan_speed_test(serverIp, port, duration, mode, engine, streams)`**：服务端运行中显示本机地址 chips（IP · 网卡 · 未连接标记，便于告知对端）；新增 `TestLanSpeedLoopback` 回环实测内置 TCP 引擎（启动服务端→客户端打流 2s，吞吐非零，实测通过）。
- **会话测试对齐 `start_session_test(delayMs, maxConn, …)`**：页面与参考一致（主/备服务器、延迟/线程/最大连接/失败上限、曲线与日志）；新增 `TestSessionRampLocal` 本地监听实测并发爬坡（成功数达标、停止原因「已达最大连接」、峰值与已释放数一致），实测通过。
- **WiFi 分析对齐 `scan_wifi_networks` / `list_wifi_interfaces`**：接口输入增加无线接口候选 datalist；扫描改为 `NetopsPSStart('wifi') + NetopsPSStatus` 异步轮询，卸载自动停止；三图、推荐信道、接入点表与导出沿用既有实现。
- **摄像头发现对齐 `start_camera_scan` / `stop_camera_scan`**：按主网卡自动带出 `/24` 网段；扫描改为 `NetopsPSStart('camera') + NetopsPSStatus` 异步轮询，卸载自动停止；组播/快速/深度指纹、设备卡片、品牌分布、导出沿用既有实现，不新增改密/升级等写操作。
- **厂商操控边界**：改密/批量升级等高风险写操作不实现（需逐台授权与单独评估）；发现阶段已采集的 `http_auth`/`rtsp_auth` 在设备详情中补充展示（HTTP 认证 / RTSP 认证），并注明协议与写操作边界。
- **在线预览（JPEG 快照）**：新增只读 `NetopsCameraSnapshot(target, rtsp)`（内嵌 CLI + ffmpeg 单帧抽帧，返回 base64，RTSP 凭证统一脱敏为 `://***@`、不落地）；设备详情新增快照预览：按品牌生成 RTSP 地址、可选账号密码仅内存使用、抓取快照/复制地址；连续视频播放不做，提示用 VLC/PotPlayer。
- **批量升级**：不实现（不可逆高风险写操作，需逐台授权与型号核验、灰度与审计，记录于 `REPORT-camera.md` 第 6 节）。
- **本机设置**：`OpenSystemTool` 白名单扩充只读控制台入口（事件查看器/计算机管理/资源监视器/性能监视器/磁盘管理/控制面板/防火墙控制面板，管理员 CMD/PowerShell 经 UAC RunAs）；分组按钮补齐；RDP 改端口、Winsock/TCP-IP 重置等高风险写操作不纳入并在界面注明。
- **网络服务**：服务卡片补充 运行/停止 状态文本与根目录摘要；每服务请求计数与功能自检未纳入（localsrv 无协议级统计与自检流程，详见 `REPORT-netsvc.md`）。
- **防火墙配置**：新增规则工具条——规则搜索（端口/协议/来源模糊匹配）、「仅工具箱规则」筛选（本地记录本次加入的 ruleKey）、快捷模板（RDP/HTTP/HTTPS/DNS/TFTP/Syslog，点击仅预填表单不直接写规则）；公用/专用 Profile 切换未纳入（需后端按 Profile 读写并改系统状态）。
- **打包发布**：`build-local.ps1 -Target all` 产出 `bin\TIMDFT.exe` 与 NSIS 安装包；随后 UPX -9 压缩 exe（203.6MB→58.5MB），启动 18s 验证通过，安装包同步重打（57.9MB），未压缩原文件备份于 `.temp\TIMDFT-before-upx.exe`。
- **建议弹窗开关修复**：`suggestionPopup` 此前只在设置页存在、未接入渲染，导致「弹窗关、智能补全开」仍出下拉。现由 `suggestionPopupEnabled` 同时门控弹窗 `visible` 与键盘导航（`isSuggestionVisible`），关闭即 `suggestions.close()`；行内灰字仍由 `inlineHint` 独立控制（二者并列，非包含）。
- **BaseTerminal 既有类型错误修复**：`unsubHistoryCleared` 提升到与 `unsubscribe`/`statusUnsubscribe` 同一 setup 作用域，消除卸载时跨作用域引用。`vue-tsc` 基线门禁由 2 个新增错误转为 **PASS**。
- **OLT/厂商 CLI 不再收到 `echo __UT_` 回执**（SSH 到 MA5680T 报「% Too many parameters」）：`backend/mcp/job.go` 完成判定改为——厂商提示符（含首屏最近 3 行扫描）→ netdev 静默判定；明确 POSIX/Windows 提示符（`user@host:~$`、`PS `、`C:\…>`）才保留裸 echo 回执；首屏未就绪/未识别一律无回执，宁可放弃 exit code 也不向设备写非法标记。新增 `TestStartUnknownSeedUsesNetdev`（空种子 + OLT 提示符），`backend/mcp` 测试全绿。
- **4 个页面浅色主题修复**：终端端口（LldpPort）、单独环路检测（LoopDetect）、DHCP 检测（DhcpDetect）、IP 冲突检测（IpConflict）此前把浅色覆盖写成 `:global(:root[data-theme="light"]) .xx`，与其余组件不一致导致不随主题切换；统一为 `:root[data-theme='light'] .xx`。已验证构建产物编译为 `:root[data-theme=light] .xx[data-v-…]`（与正常页面同形）。
- **摄像头四页签完整实现**：扫描发现 / 厂商操控 / 在线预览 / 批量升级按参考重做并接通底层 CLI 异步作业。厂商操控支持只读探测（ONVIF 厂商/型号/固件/序列号）与修改密码（≥8 位，未勾选授权只预演，勾选+二次确认才执行）；在线预览支持快照、RTSP 地址生成/复制、25s 自动刷新；批量升级支持固件路径、设备多选、读取当前版本、灰度首台→队列串行、失败即停、导出报告，未勾选授权只预演。凭证仅内存使用并脱敏，未做真机验证。
- **串口/Telnet/SSH 厂商控制台判定统一**：`SerialSession.NetdevConsole()` 与 `TCPSession.NetdevConsole()` 恒定 true；`SSHSession.NetdevConsole()` 在未识别到登录 shell 时为 true（OLT/交换机/防火墙与串口同走无回执完成判定），已识别 bash/pwsh/cmd 的会话不受影响。新增 `TestNetdevConsoleAcrossTransports` 跨三类接入回归，`backend/session`、`backend/mcp` 测试全绿。
- **外接智能体自动获得纪律指引**：`backend/mcp/server.go` 在 MCP `initialize` 时通过 `ServerOptions.Instructions` 下发五步法、回退取原值、危险确认、只读重试、厂商控制台判定与知识库检索规则（`backend/mcp/instructions.go`），外接 MCP 智能体与内置 AI 一致，不再依赖先调 `timdft_skill_read`。新增 `TestDisciplineInstructionsCoverFiveStepAndRollback` 校验指引完整性。
- **纪律指引改为动态同源**：`buildInstructions()` 直接从 `serial-console-ops/SKILL.md` 截取「改配置五步法」「回退不等于复原」小节（`extractSkillSection`），消除 instructions 与技能文件的漂移风险；技能不可读时回退内置兜底全文。新增 `TestBuildInstructionsFromSkillFile`（含小节截断校验）与 `TestBuildInstructionsFallbackWhenSkillUnavailable`，`backend/mcp` 测试全绿。
- **生成规范与知识库也自动加载**：`buildGenerationSection()` 取 `netcfg-studio/SKILL.md`「工作流（每次生成必走四步）」，`buildKnowledgeSection()` 取 `survey-delivery-fault-kb/SKILL.md`「检索策略」，经 initialize.instructions 同源下发；不可读时回退内置口径。至此外接智能体与内置 AI 一样，装维知识库层、生成规范层、纪律执行层三层全部自动加载（细则全文仍可 timdft_skill_read 调阅）。
- **厂商命令分级优化**：危险词典补充 `erase` / `halt` / `poweroff` / `upgrade` 与 `write erase`、`erase config`、`delete startup-config`、`delete config.text`、`reset factory-configuration`、`clear logging`、`clear config`；写级词典补充 `write`、`clear`、`ssh`、`stelnet`、`telnet`、`dns`、`route`、`route-static`、`eth-trunk`、`irf`、`boot`、`bootrom`，覆盖思科 write/write memory、清计数器、远程接入与常规配置。`backend/discipline` 测试全绿。

验证：`go build ./...` 通过；netops 测试全绿（新增 `TestPingMultiJobProgressAndStop`：/30 进度、IP 排序、非法网段报错、停止幂等）；`vite build` 通过；serverpolicy `TestMethodsCoverEveryAppMethod` 与类型基线门禁报的既有缺口（`ElevateSelf`、`NetopsPSStart/Status/Stop`、`NetopsSessionStart/Status/Stop` 未分类；`BaseTerminal.vue` `unsubHistoryCleared` 跨作用域）均为本次改动前问题，本次新增方法已分类、两个前端文件 0 新增类型错误。

## v1.5.27（2026-12-27）

R3/R1/F27/F5/R4/F8 收尾。

- **R3 输入增强**：建议匹配改为「整行前缀优先 + 单 token 模糊」（含空格的整行不再走模糊子序列，避免 display ech 误推 echo）；End/→ 接受行内提示、Esc 关闭与快捷键 title 说明；历史项标注「历史」；设置页新增「清空历史命令」（清磁盘 + 终端重读为空）。
- **R1 抓包自动拉起 Wireshark GUI**：`capture_live` 在装有 Wireshark 且未运行时以 `Wireshark.exe -k -r <pcapng>` 尾随显示本次抓包，停止后窗口保留供回看；pcap 路径仍可 analyze_pcap 复读。
- **F27 防火墙提权入口**：非管理员时出现「以管理员身份重启」按钮（`ElevateSelf` 经 PowerShell RunAs 触发 UAC），解决仅显示「需管理员」标题的死角。
- **F5 页码显示健壮化**：`[0,0]` 归一化为 nil（不再误显示为第 0 页），检索与 show 输出一致。
- **R4 残留清理**：跳过 Chromium 下载时清理 `.links/__dirlock` 残留。
- **F8 NSIS 版本资源**：RCedit 对 NSIS 自解压安装包会稳定截断覆盖数据（实测两次均截为 174KB），不采用；NSIS 本机两个 makensis 亦不产版本资源，故安装包仅作分发器、无版本元数据（主程序 TIMDFT.exe 版本资源正常）。

验证：agent 62 例全绿、backend 全量构建与 netops/mcp/wireshark 测试通过、类型基线门禁 193 签名 0 新增、vite build 通过、rcedit 版本资源实测。

## v1.5.26（2026-12-27）

按 8 张参考截图对齐诊断检测各页界面。

- **网段 Ping**：主机地图改为全量 1–255 网格（按 CIDR 展开，扫描前即显示待测灰格，结果回填在线/离线）；KPI 改为「网段 / 目标 / 已扫 / 在线 / 离线 / 在线率」；新增「并发」参数（PingMulti 后端并发数可配，默认 32）与「刷新」按钮；图例补「灰=待测/跳过 · 点击查看详情」。
- **TCP Ping**：KPI 行对齐参考（发送 / 成功 / 失败 / 平均 / 质量 / 状态），三栏「连接质量环 / 握手时延曲线 / 成功率环 + 日志」与端口快捷 chips 保留。
- 路由追踪 / 主机发现 / 端口扫描核对：KPI、三栏结构、角色与分类 chips、原始输出文案与参考一致（此前已按同基线实现，本轮复核无需改动）。

验证：PingMulti 并发参数实测（127.0.0.1 与 223.5.5.5 均 alive）、netops 测试通过、类型基线门禁 193 签名 0 新增、vite build 通过。

## v1.5.25（2026-12-27）

按需求清单 R2/R5 与流程缺口③④修复。

- **R2 只读定级统一**：`getRisk` 新增「明确只读」白名单判定（display/show/cat/ls/ping/kb.py 检索等且无重定向/管道/替换时），只读命令即使被模型过度声明为 write/dangerous 也归 read，不再被「高危指令确认」逐条误审批；`curl|sh`、重定向、rm -rf、reload/save 等不受影响。回归测试 `agent.readonly.test.ts` + 既有 62 例全绿。
- **R5 会话测试按 V9.2 重做**：Go 作业 `backend/netops/sessionramp.go`——主/备用服务器、延迟(ms)、线程数、最大连接、失败上限；成功保持「存活」并计并发峰值，失败达上限自动停止，结束全部释放并计「已释放 N」；状态行（成功/失败/耗时/已释放）、KPI 四卡、累计成功与失败实时曲线、逐连接 `#n(存活 n)` 日志与导出。实测成功/峰值/释放/停止原因与失败上限均正确。
- **③ NetCfg 生成后自动预检**：新增 `timdft_netcfg_validate`（App `netcfgValidate` 调用技能内 validate_config.py），生成配置可即时报严重/警告/提示与行号；实测 huawei 配置 0 问题通过。
- **④ netops 只读工具补齐**：新增 14 个只读工具（subnet/ipinfo/ipquery/mac/arp/routes/dns/ssl/mtu/sites/connstats/portproc/conntest 等），外接智能体与人工覆盖面一致；切片结果统一对象包装避免 AddTool panic。

验证：backend 全量构建与 netops/mcp/wireshark 测试通过、根包 go test 通过、agent 62 例全绿、类型基线门禁 193 签名 0 新增、vite build 通过。

## v1.5.24（2026-12-27）

按冒烟记录修复 P1 小项。

- **F1 非法 CIDR**：主机发现后端对非法网段直接出错误态（新增 `HostScanState.error`），前端展示；输入框同步格式校验，不再把 `999.1.1.1/33` 当单主机执行。
- **F6 工具描述口径**：`timdft_kb_docs` 附件数 83→107、`timdft_kb_images` 375→844，与数据一致。
- **F20 依赖提示位置**：`DependencyBanner` 由「设置 → TIMDFT MCP」移至「设置 → AI → MCP 客户端（MCP 服务器）」区块。
- **F21 终端历史误收输出**：`getCurrentCommandFromTerminal` 增加提示词前缀形态过滤（长度≤48、不含括号/Hardware/Ver.）与命令首字符校验，`XSFP…(Hardware)Ver.B`、`Redirect it to a file…` 等输出行不再进入历史候选。
- **F26 Npcap 提示增强**：已装 wpcap.dll 但设备不可用时，明确提示需勾选 WinPcap 兼容模式并以管理员运行。
- **F4 检索回退**：多关键词 AND 检索在知识库无命中时按 OR 重试（保留显式 mode 参数），避免自然短语 0 命中。
- **F9 审计合并**：`timdft_audit` 在外置 operations 日志后追加 `mcp-audit.log`（外接调用与审批）尾部，单一审计出口。
- **F18 save 确认行**：脚本中紧随 save 的 `y` 行不再单独下发，由保存流程内联回答，消除 `% Unrecognized command`。
- **F22 AI 转写**：加 25s 超时，模型无响应不再永久滞留「AI 转写…」，超时给失败提示并复位。
- **F3 Chromium 预置**：有内嵌 WebView2 CDP 时跳过 316MB 内核下载（playwright 走 `--cdp-endpoint`），仅 headless/server 才下载。
- **F8 安装器版本资源**：`project.nsi` 已加 `VIProductVersion/VIFileVersion`（四段数字格式），但本机两个 NSIS 二进制产出仍无版本资源（最小脚本复现），属工具链问题未闭环；主程序 TIMDFT.exe 与卸载项 DisplayVersion 正常。
- 另：F5（部分子节 pages=[0,0]）属知识库源数据缺页码，已记录给作者补数，未臆造；F27 防火墙配置非管理员仅标题属预期权限提示。

验证：backend 全量构建与 netops/mcp/wireshark/discipline 测试通过、根包 go test 通过、类型基线门禁 193 签名 0 新增、vite build 通过。

## v1.5.23（2026-12-27）

按干净虚拟机冒烟记录（F11/F2/F12/F19/F23/F24/F25）修复 P0 缺陷。

- **F12（高·安全）本地 shell 与设备终端隔离**：内置 AI 的「执行命令」命中 python/node/powershell/cmd/bash 等本地解释器且目标为设备 CLI（无 shell）时，改投本机 local 终端执行（新增 `backend/mcp/tools_local.go`，`execNetdevCommand` 与 `exec_command` 双入口），不再把 `validate_config.py`、知识库脚本逐行写进在网设备；SSH 到 Linux/Windows 主机保持远端解释器语义。
- **F11「全部确认」策略被降级修复**：`internalBrowserPolicy` 不再把 confirm_all 全局降为 confirm_write，改为仅在 gateExec 内对 `browser_*` 只读工具豁免；display 等只读命令在「全部确认」下也逐条审批，browser 只读仍免审。
- **F2 桥接只读误审修复**：`bridgeRisk` 只读名单补齐 wireshark_status / list_interfaces / capture_guide / get_protocols / analyze_* / get_packet_statistics / conversation_stats / io_stat / extract_fields；`capture_live` 保持写级审批。
- **F19 浏览器标签关闭资源释放**：`closeTab` 对 browser 类型显式 `EmbeddedWebviewDestroy` + `CloseSession`，不再只依赖组件卸载钩子，CDP 端口与内嵌会话随标签关闭释放。
- **F23 抓包落盘**：`wireshark_capture_live` 在返回解码 JSON 的同时以 `-w` 落盘 pcapng（`%TEMP%\timdft-captures\capture-*.pcapng`）并返回 `file_path`，可直接交 `wireshark_analyze_pcap` 复读。
- **F24 DNS 卡「查询中」**：后端 `DnsLookup` 空域名立即返回提示、解析加 6s 超时；前端空域名直接提示，按钮状态不再永久 disabled。
- **F25 会话测试可停止**：新增异步 PS 作业三件套 `NetopsPSStart/PSStatus/PSStop`（backend/netops/psjob.go），前端会话测试改为轮询 + 停止按钮 + 预计/已用时显示与卸载清理；实测自然完成（done/admin/ready）与中途停止（kill 后 done）均正确。

验证：backend 全量构建与 netops/mcp/wireshark 测试通过、根包 `go test .` 通过、类型基线门禁 193 签名 0 新增、vite build 通过。

## v1.5.22（2026-12-27）

架构优化与工程门禁打包发布（对应 commit 498c585…ab7e592，全部经 CI 三 job 全绿验证）。

**性能（第 2 项）**
- 主 chunk 4,281.66 kB → 400.49 kB（gzip 1,283.59 → 112.98 kB）：vite `manualChunks` 将 element-plus / codemirror / xterm / novnc / spice / ironrdp / vue 核心拆为独立缓存 chunk；21 个大视图（Settings/Tools/Monitor/DB/RDP/Browser/K8s/Container/ConnectionForm 等）改 `defineAsyncComponent` 按需加载，首屏不再解析未打开功能的代码。
- 遗留：element-plus 整包 chunk（987 kB）仍随壳加载，后续可改组件级按需引入进一步压缩首屏。

**第 5 项（评估结论 + 首片拆分）**
- Node 内嵌运行时维持现状：装维现场常离线，内嵌 Node 正是离线 Playwright 的保障；分发包已 UPX 压缩（201MB→48MB），再改内嵌压缩或按需下载收益小、离线回归风险大，故不实施。
- 组件拆分首片：SettingsTab「关于」区块抽为 `SettingsAboutPanel.vue`（模板 + 样式 + 更新检查逻辑同迁；`updateCheck` 实例由父组件注入，与 UpdateDialog 自动检查共用）；顺带修复 lucide `size` 字符串→数字的类型错误。SettingsTab 仍约 3.9k 行，快捷键/AI/MCP 等更大区块的拆分列为持续项，建议配合一次人工 UI 验收再做。

**结构（第 4 项）**
- netops 流式 job 生命周期收口到泛型 `jobRegistry[J]`（`backend/netops/jobregistry.go`）：id 分配 / 查找 / stop 分发 / 保留期清理统一实现；ping / hostscan / portscan / tracert / speed / lan / lanServers 七套注册表全部迁移，删除各自重复的 map+mutex+seq+cleanup；行为逐字等价，netops 测试与根包测试全绿。
- App 业务下沉首片：代理解析索引与禁用判定下沉为 `store.ProxyStore.Resolver()/DisabledName()`；系统代理解析下沉为 `session.SystemProxyFor(host, port, resolve)`（注入 App 的 llmProxy，保持 session 包不依赖 App 缓存/设置）；app.go 对应方法变为薄委托，净减约 60 行 App 层逻辑。
- 既有提示：`go vet` 对 app_windows.go 两处 Win32 interop 报 unsafe.Pointer 疑似误用（历史代码，非本次引入；CI 不跑 vet）。

**工程门禁（本次新增）**
- `.github/workflows/ci.yml`：backend（windows runner：production 标签构建 + `go test ./backend/...`）、frontend（ubuntu：npm ci + 类型基线门禁 + vite build）、skills（NetCfg golden 24 用例 + KB stats 冒烟）。
- `scripts/check-type-baseline.mjs` + `frontend/type-baseline.json`：冻结 193 条错误签名（对应 603 行历史报错），新增类型错误即门禁失败；入口 `npm run typecheck:ci`，`--update` 收紧基线需人工评审。
- `update_kb.ps1` 路径参数化：`-SkillRef/-ToolsDir/-Wails3/-NsisDir/-GhExe/-NoPush/-NoRelease` + 环境变量 + 自动探测，移除旧机器硬编码；附件分片经 `scripts/merge_kb_docs.py` 合并为单文件；脚本转 UTF-8 BOM 兼容 PS 5.1；实测母本无变化时幂等退出 0。
- 根包测试隔离修复（第 3 项）：`TestMCPBackgroundConnectStartsWithoutTerminalView` 显式置 background 执行模式（v1.5.15 起默认前台，旧测试隐式依赖默认值导致会话不启动）；`TestBuiltinBrowserToolsRegisteredForAI` 注册 `mgr.CloseAll` 与 `log.Close` 清理（先于 TempDir 删除，避免 Windows 锁定 wireshark-mcp exe / 日志文件）。`go test .` 全绿（42.6s），CI backend job 扩为 `go test . ./backend/...`。

## v1.5.21（2026-12-26）

知识层同步技能母本 2026-12-26 增量；配置生成层保持程序强化版（差异见下）。

**知识层（survey-delivery-fault-kb）**
- 主库 `kb_data.json`、附件索引 `attachments_index.json`（111 条目）、图片索引 `images_index.json`、图片语义 `image_desc.json`（844 条描述）同步母本；`synonyms.json` 无变化。
- 附件全文母本已改三分片形态（part1/2/3，107 篇 28003 行）；合并为单文件 `attachments_docs.json` 以兼容程序内嵌（`backend/kb/kb.go` 六文件 embed 不变），仓库技能副本同置单文件形态。
- 检索 CLI `scripts/kb.py` 与 SKILL.md 同步母本：联合检索 `query`（主库+附件全文+图片语义）、`search-images`、分片/整体双形态兼容。
- 同步后实测 `kb.py stats`：19 章/102 子节、111 附件链接、107/107 附件全文、844 图片语义；`query FTTR-B 收编` 联合检索命中附件手册。

**配置生成层（netcfg-studio）——本次不合并广场 v2 增量**
- 程序内嵌为 V2 强化版（v1.5.19 已含 NetCfg V2 fixes），24 个 golden 用例编码真机手册纠偏。
- 广场 netcfg-studio-v2 于 12-26 更新的 4 个华为示例、syntax-rules、validate_config 直接覆盖会导致 30 处断言失败：厂商自动识别错判、`no shutdown` 危险告警缺失、OLT 流量表回退为 `traffic-table index` 写法、未验证命令（如 `ssh server-source all-interface`）重回正例块、迈普/中兴占位口令回潮。
- 结论：保持程序强化版；广场增量与真机纠偏的取舍留待作者逐条决策，不做盲目覆盖。

**验证与分发**
- `go test ./backend/kb/...` ok、`tests/test_golden.py` 24 用例 ok、`go test ./backend/netops/...` ok；根包两个失败为环境性既有问题（wireshark-mcp 临时文件清理被占用、MCP 后台连接依赖运行时），与本次数据同步无关。
- wails3 build VERSION=1.5.21 + UPX + NSIS 重打，checksums 更新；首启清磁盘层（%APPDATA%\TIMDFT\kb 与 .system 技能缓存）让新内嵌基线生效（发布链同款动作）。

## v1.5.20（2026-12-26）

网络工具箱界面逐页对齐参考程序《网络测试工具箱》V9.2。基线为参考 exe 内嵌前端资产（122 个 js/css，与安装版同 SHA256 `172c8531…`），仅改显示层与只读接口，不新增写操作与后端能力。

**外壳**
- 工具箱画布改深色海军蓝 + 28px 网格底纹（径向遮罩），侧栏分组左侧色条 + 同色图标 + 选中高亮；标题行改为「标题 + 说明」居左、右侧操作槽（页面工具条经 Teleport 汇入），浅色主题同组变量覆盖。

**逐页**
- **终端端口**：标题行「抓包驱动就绪 / 管理员 / N 邻居」徽标 + 刷新/导出/开始扫描；监听网卡改下拉（只读快照带 IP）；扫描前即显示待机拓扑与邻居详情空态；时长默认 60s。
- **Ping 测试**：批量列表过滤空行与 `#` 注释；按页签空值校验与次数 1–100 校验；新增间隔(ms)输入（接通后端既有参数）与导出日志；批量扫描中主机地图以待测灰格展示。
- **路由追踪 / 端口扫描 / 主机发现**：三次探测补单位 ms；自定义端口范围格式校验；空态与范围校验文案对齐。
- **DHCP 检测 / IP 冲突检测**：判定与管理员徽标、网卡下拉、耗时 KPI、Offer/结果空态、IP 范围空值校验。
- **外网 / 内网测速**：补「正在停止」中间态；内网服务端徽标补「已停止」。
- **会话测试**：新增累计成功（尝试−失败）与运行时间 KPI。
- **WiFi 分析**：新增刷新按钮；接入点「认证」列更名「加密」（导出同步）。
- **子网计算 / IP 信息检测**：VLSM 明细补序号/首主机/末主机/总主机（由网段+前缀推导，/31、/32 点对点特例）；IP 信息补耗时 KPI。
- 摄像头扫描、MAC 地址、WiFi 密码、路由表、连接测试、运维百宝箱、网络服务/防火墙逐块核对确认已齐备，未重复改动。

**明确不纳入**（新增能力或写操作）：摄像头改密/RTSP 预览/PTZ、路由表增删、本机设置 IP/预设写入、连接测试 DNS 优选/劫持检测、Ping 网卡选择（后端无该参数）。

**实测修复（23 项只读实测后发现）**
- 内网测速：后端 mode 别名归一（download/upload/bidirectional → down/up/both），finish 耗时除零守卫；界面 Mbps 显示对 NaN/Inf 兜底为 —。实测自测下载吞吐恢复真实数值。
- IP 冲突：前端展开 `a.b.c.1-254` 末 octet 范围为主机列表后再调用（后端仅收 CIDR 或逗号/空白分隔全 IP），兑现输入框承诺的格式；实测 6 主机列表探测正常。
- 实测环境性空结果：本机无无线网卡（netsh 确认）→ WiFi 分析/密码为空属预期，界面有空态提示。另实测发现现场网络存在 3 台 DHCP 服务器（172.16.1.2/3/4），属网络侧现象，建议排查私接。

**验证与分发**
- 每片 vue-tsc：改动文件零报错（全仓 603 处历史基线不变）；wails3 build exit 0；字段契约以内嵌脚本真实输出核验（`check` 的 admin/ready）。
- UPX 5.3.1 `--lzma`：201MB → 48.2MB（23.96%），`upx -t` 完整性 OK；NSIS 3.13 重打安装包 50.7MB（VERSION=1.5.20）；`bin/checksums.txt` 同步更新。
- 界面观感未做浏览器核验，以实际打开为准。

## v1.5.19（2026-12-24）

新增「网络工具箱」板块（替换原开发者工具箱），并对齐参考程序《网络测试工具箱》的界面与能力；人工可操作 + 内置 AI 与外接 MCP 同源调用。

**结构**
- 工具箱改为 **6 分组 23 功能**：诊断检测（Ping 测试 / 路由追踪 / 端口扫描 / 主机发现 / 终端端口）、故障检测（单独环路检测 / DHCP 检测 / IP 冲突检测）、速度测试（外网测速 / 内网测速 / 会话测试）、无线和监控（WiFi 分析 / 摄像头扫描）、实用工具（子网计算 / IP 信息检测 / MAC 地址 / WiFi 密码 / 路由表 / 连接测试 / 本机设置 / 运维百宝箱）、网络服务（网络服务 / 防火墙配置）；分组可折叠。
- 删除原开发者工具箱全部组件（JSON/哈希/JWT/Cron/正则/YAML/翻译等）与侧栏「网络」菜单；IP 扫描由主机发现覆盖，端口扫描迁入工具箱。
- 命名对齐参考程序：环路检测→单独环路检测、端口定位→终端端口、网络扫描→主机发现、网速测试拆为外网/内网测速。

**逐页富界面**
- **Ping 测试**：单个 / 持续 / **批量** / **网段** / TCP 五个页签；包大小预设（32B/1KB/4KB/8KB）、快捷目标、发送/接收/丢包/平均/最小最大/抖动 KPI、链路质量与成功率仪表、时延曲线、逐包色阶柱图、原始日志、导出 CSV。批量/网段页签并发探测（≤256 主机、32 并发），输出逐主机 发送/接收/丢包/平均/最小最大/抖动/存活 汇总表。
- **主机发现**：扫描结果 / 局域网拓扑 / 远程唤醒（WOL）三页签；网段、方式（TCP/Ping/混合）、线程、超时；进度条与 进度/存活/网关/耗时 KPI、角色筛选、主机卡片（MAC/OUI 厂商/角色/开放端口）、角色环图、时延柱图、详情与实时日志。
- **路由追踪（独立流式视图，逐页对齐参考程序 TracertView）**：目标 / 最大跳数（1-64）/「快速（tracert -d）」开关 + 快捷目标（阿里 DNS/腾讯 DNS/百度）+ 清空/导出/停止/开始追踪；状态行「目标：X · 最大跳数 N · 快速 tracert -d / 解析主机名」；KPI 目标 IP / 已发现跳数 / 是否到达（追踪中/已停止/已到达/未到达）/ 末跳时延；**路径时延曲线**（按跳绘 RTT 折线，超时跳以阴影带标注并断开折线，点可点选）；**跳点列表**（逐跳 chip，选中显示三次探测/平均/归属地/运营商详情）；跳点明细表（跳/主机名/IP/超时/平均 ms/三次探测 ms/归属地/运营商）；原始输出实时滚动。
  - 后端改为**流式作业** `TracertStart/TracertStatus/TracertStop`：逐行读取 tracert 输出、边解析边推送跳点，支持中途停止；关闭快速模式时由系统解析主机名（去掉 `-d`），主机名剥离三次探测 token 后单独成列；每跳解析完成后异步补 归属地/运营商/AS。
  - 归属地走 ip-api.com（zh-CN，结果缓存、6 并发），私网/环回/CGNAT 直接标注「局域网」不联网；系统代理环境下经 PowerShell 回退。
- **外网/内网测速**：上下行**半环仪表盘**（自适应满量程）+ 节点/字节/耗时 KPI + **测速历史**（最近 10 次）；外网提供 CDN URL 预设（默认/阿里云/清华），内网支持对端 iperf3 或内置 TCP 打流（端口/时长/流数）。
- **端口扫描**：端口预设（常用/Web/远程/数据库/监控）+ 超时；结果表含主机/端口/服务/状态。
- **7 个专用视图（逐页对齐参考程序）**：不再共用通用结果面板，改为各自独立的工具页——
  - **单独环路检测**：检测网卡/时长 + 评分环（综合得分/满分/风险）+ 分项结果表（项目/得分/满分/状态/详情，6 项）+ 以太网流量检测结果 + Top Talkers + 建议 + 检测报告导出。
  - **IP 冲突检测**：检测配置（网卡/IP 范围 CIDR 或 1-254/并发/超时）+ 判定横幅 + 冲突/有响应/无响应/共 IP 数/已探测/网关 MAC 数 KPI + 筛选（全部/冲突/正常/仅存活）+ 结果表 + 网关冒充判定。
  - **DHCP 检测**：网卡/等待时长 + 风险判定（正常·单 DHCP / 告警·多 DHCP / 无 Offer）+ 服务器分布环图 + 租约时长柱图 + Offer 明细（服务器/分配 IP/掩码/网关/DNS/租约秒/类型）+ 提示。
  - **终端端口**：监听网卡/时长 + 接入拓扑（本机→交换机→接入端口，可复制端口）+ 邻居详情表（协议/交换机/端口/机箱 ID/管理 IP/端口描述/系统描述）+ 无线网卡告警 + 交换机侧核对命令。
  - **会话测试**：测试配置（服务器/最大连接/步进/每档秒数/随机公网池/授权勾选）+ 最大应用连接数/并发峰值/尝试/失败/停止原因 KPI + Top 远端柱图与表 + Top 进程 + 口径说明。
  - **WiFi 分析**：接口/频段筛选 + 当前连接横幅 + 2.4G/5G 推荐信道（按干扰排序、非 DFS）+ 信号强度 Top16 柱图 + 信道拥挤度柱图 + 接入点列表（SSID/BSSID/信号/质量/信道/频段/协议/认证）；Windows 仅返回 SSID 时给出权限/扫描限制提示。
  - **摄像头扫描**：网段/模式（组播发现/快速/深度指纹）/线程/超时 + 发现/品牌数 KPI + 设备卡片（点选看详情）+ 品牌分布柱图 + 设备详情（硬件/XAddr/HTTP与RTSP Server）+ 实时日志。改密/批量升级等高风险写操作未纳入，需设备侧逐台授权。
  - 共享 `netops/parse.ts`（按 action 解析 CLI 原始输出为结构化数据）、`netops/netops.css`（统一版式）、`netops/export.ts`（本地导出报告）。
- **实用工具 / 网络服务**：子网计算、IP 信息、MAC OUI、WiFi 密码、路由表、连接测试、本机设置、运维百宝箱逐项面板；网络服务与防火墙配置复用原有对话框。

**逐页对齐参考程序（第二轮：端口扫描 / 测速 / 实用工具全组）**
- **端口扫描**：改为流式作业 `PortScanStart/Status/Stop`，范围预设（常规 1-1024 / 常用 1-1000 / 快速关键口 83 / 全端口 1-65535 / 自定义）+ 线程/超时 + 全端口二次确认；**Banner 服务识别**（明文问候 / HTTP Server 头，只读不写）、**运维分类**（远程/数据库/邮件/文件/缓存/物联/其他）与**风险分级**（高/中/低/信息）；进度条 + 进度/开放/高风险/中风险/耗时 KPI + 分类筛选 + 服务分类与时延柱图 + 服务卡片（点选看 Banner）+ 端口详情 + 明细表 + 实时日志。
- **外网测速**：改为 Go 流式作业 `SpeedStart/Status/Stop`，节点选择（自动优先国内 / 腾讯 / 中科大 / 阿里 / 清华）+ 流数 + 上传地址；TCP 延迟与抖动探测、多流 Range 下载按 400ms 采样、峰值统计、质量与等级判定；KPI 实时下载/峰值/上传/延迟/抖动/质量等级 + **实时吞吐曲线**（下载实线、上传虚线）+ 更多测速站点 + 过程日志。
- **内网测速**：新增内置 **TCP/UDP 服务端**（绑定/端口/启停/请求计数/服务端日志）与客户端（对端 IP/端口/时长/流数/模式 下载·上传·双向），引擎可选 内置 TCP / 内置 UDP / iPerf3（自动检测是否安装）；**本机一键自测**；实时上下行吞吐曲线 + 客户端日志。
- **子网计算**：四页签——子网计算（IPv4/IPv6，网络/广播/掩码/反掩码/前缀/可用主机/类别/地址构成）、子网划分与 **VLSM 分配**（名称,主机数 逐行需求，按需求降序对齐分配）、**路由汇总**（CIDR 列表聚合成超网并列出被覆盖网段）、掩码/反掩码换算。
- **IP 信息检测**：主机名/主 IP/公网出口 + 本机地址表（网卡/地址/类型/范围）+ 地址类型分布图 + 公网归属地（国家/省份/城市/运营商/AS）与经纬度示意 + **任意 IP 归属查询**。
- **MAC 地址**：厂商 OUI 查询 + **四种格式转换**（冒号/横线/点分/无分隔）+ 本机 **ARP 表**（IP/MAC/类型/厂商/网卡）与 ARP 厂商分布图。
- **WiFi 密码**：一次性读取全部已保存配置（SSID/认证/密钥），显示·隐藏·复制密码·复制 SSID，认证方式分布与读取状态统计；逐配置 netsh 改为 8 并发 worker 池（40+ 配置由约 20s 降到数秒）。
- **路由表**：IPv4 + IPv6 双表、默认路由加粗高亮、路由类型/按接口聚合图、KPI 路由条目/默认路由/IPv6 路由/IPv6 默认。
- **连接测试**：八页签——DNS查询（系统解析器，记录类型/耗时）、站点测试（固定站点+自定义主机，成功/失败/平均延迟/延迟柱状）、Telnet端口（握手时延+近期历史）、MTU测试（Ping DF 逐档探测+可达性柱图+建议）、SSL检查（证书主题/颁发者/有效期/剩余天数/协议/套件/序列号/DNS名+健康度）、连接统计（状态分布/Top远程/服务命中）、端口进程（端口·服务·分类·进程·风险，支持仅监听/仅已识别/端口筛选）、密码生成（字符集可选+熵估计+强度+历史）。
- **本机设置**：网卡/IP/DNS 结构化表格（原为原始 JSON）+ 刷新DNS/DHCP续租/关代理。
- **运维百宝箱**：系统管理台卡片 + 六组运维速查（STP/环路/聚合、SSH/Telnet/Web、VLAN/接口、DHCP/DNS/NAT、排障速查、本机 Windows 命令）。
- **Ping 批量/网段**：补齐参考要素——总数/在线/离线/成功率/平均延迟 KPI、在线分布环图、在线主机时延柱图、**网段主机地图**（绿在线/红离线，点选看详情）、明细表改为 序号/主机/在线/平均/最小/最大/丢失/状态。
- 网络服务/防火墙：选中分类即展开既有配置面板，不再需要额外点一次按钮。

**修复（本轮）**
- **直连外网失败**：Go 的 HTTP 客户端只读环境变量代理，本机依赖 Windows 系统代理时外网测速「所有节点均下载失败」、公网 IP 取不到；新增 `proxyClient` 读取注册表 Internet Settings 的 ProxyEnable/ProxyServer 并注入 Transport，外网测速与公网 IP 查询统一走该客户端。
- **公网 IP 解析错误**：myip.ipip.net 返回中文句子，原按首个空白截断得到「当前」；改为正则提取 IPv4，并增加 ifconfig.me 兜底。
- **MAC 厂商查不到**：OUI 库键为无分隔 6 位十六进制，原按 `68:DD:B7` / `68-DD-B7` 查表必然落空；改为统一去分隔符取前 6 位（ARP 表同修）。
- **WiFi 密码读取慢/读不到**：逐配置串行 spawn netsh（40+ 个约 20s）改为 8 并发 worker 池；单条 PowerShell 批量脚本在 GUI 进程下因命令行引号转义返回空，已回退到经验证的逐配置 netsh 路径并并发化。
- **外网测速自动节点无效**：nodeKey=auto 时误把 URL 为空的 auto 节点本身当作下载目标，导致「所有节点均下载失败」；改为 auto 展开为全部国内节点依次尝试。

**后端与 MCP**
- `backend/netops`：Ping（IcmpSendEcho，含包大小）、**PingMulti**（批量/网段）、Tracert/**TracertEx**（逐跳 RTT 采样 + 超时标记 + 归属地）、**Geo**（归属地/ISP/AS，缓存）、IPCheck（Ping+SendARP）、HostScan（并发发现 + OUI + 角色 + 进度）、PortScan、WakeOnLan、Sessions、Wifi、Speedtest，以及实用工具 Extras；内嵌 `assets/netops.ps1`（120KB，覆盖 0-10 全部能力，随 exe 分发）。
- MCP 工具：`timdft_netops_ping/pingmulti/tracert/geo/ipcheck/sessions/wifi/speedtest/hostscan/run`，同时注册到 MCP Server 与内置 AI InternalToolServer，配置/排障时可按描述自动调用（写操作走 gateExec 审批）。
- 冒烟测试补充：PingMulti 列表/CIDR 展开、tracert RTT 采样解析、私网归属地免联网标注。
- Npcap 为系统级抓包驱动，不内置；缺失时内嵌脚本提示安装步骤（环路/DHCP/LLDP 依赖）。

**修复**
- **启动即退出（exit 1）**：新增 MCP 工具 `timdft_netops_pingmulti` 的处理函数返回裸切片 `[]HostPingSummary`，MCP SDK 要求输出 schema 为 object，`AddTool` 在 ServiceStartup 阶段 panic 导致 GUI 直接退出；改为对象包装 `{total, alive, hosts}`，并补回归测试 `TestRegisterNetopsToolsOutputSchemas`（注册全部 netops 工具，防止同类 panic 再次发生）。
- **PS 结果 key=value 解析错位**：原解析把整行第一个 `=` 之前的内容当键，`[speed] down_mbps=72.1 up_mbps=… download_node=…` 只得到一个假键 `[speed] down_mbps`，导致测速 KPI/仪表盘与所有 PS 面板的结构化字段全部取不到值；改为剥离 `[action]` 前缀后按 `key=` 词法切分（值取到下一个键之前，末键去掉尾随括号说明），补 `TestParsePSKVSpeedLine` 回归。
- **归属地查询在系统代理环境下失败**：Go 的 HTTP 客户端只读 `HTTP(S)_PROXY` 环境变量、不读 Windows 系统代理，ip-api.com 直连超时；新增 PowerShell 回退（继承系统代理）并统一 JSON 解析，实测可返回 中国·浙江·杭州 / ISP / AS37963。
- `openTools` 新建标签后漏 `setActiveTab` 导致内容区空白；模板把 computed `isPS` 当函数调用导致切换分类 TypeError；`PingTest.start` 漏 `await` 使 jobId 为 Promise → 422 反序列化错误。
- NSIS `SetCompressorDictSize` 128MB 字典导致 `deflateInit failed`，降为 64MB。

**其它**
- 参考程序逆向报告落盘 `reverse-network-toolkit/REPORT.md`（界面文案、模块划分、依赖与 0-10 核心逻辑）。
- 逆向方法补充：参考程序前端为 brotli 压缩内嵌资产，按 `/assets/<Name>-<hash>.js` 定位后逐段 brotli 解压，**122 个 js/css 全部还原**，据此逐页核对控件、列名与图表（会话/DHCP/终端端口/IP 冲突/WiFi/环路/摄像头）。

## v1.5.18（2026-12-22）

并发与锁优化 + 死代码清理（审查遗留推荐项）：
- **tunnel StartChain 锁外拨号**：`ts.mu` 不再跨 SSH 握手/本地 listen（原可阻塞 Stop/Shutdown/其它 Start 数十秒）；发布时重检 closed/duplicate，冲突即 teardown 防泄漏。
- **外编上传移出锁**：pollExternalEditor 仅在 extEditMu 内做 baseline claim，PutContent 网络上传在锁外；失败回滚 claim 以便重试。
- **mcpEnsureFileSession 竞态修复**：新增 mcpFileCreateMu 全程串行 check-then-create，杜绝并发双建 companion 文件会话泄漏。
- **死代码删除**：connDelta/computeConnDelta/saveConnSnapshot/lastConnSnapshot*/sessionDataEvent/sessionBinaryEvent/sessionDataPool（确认无调用者）。
- **修复 1.5.17 WebView2 预检误报**：注册表路径误把 WOW6432Node 拼在 SOFTWARE 之上，导致本机（键在 SOFTWARE\WOW6432Node 下）被误判"缺少运行依赖"而拒绝启动；改为正确枚举 SOFTWARE\WOW6432Node\… 与 SOFTWARE\… 及 HKCU。
- **修复内嵌浏览器遮挡主界面弹层**：内嵌 WebView2 为原生子窗口（HWND）恒在主 WebView2 之上，主界面菜单/对话框/下拉会被盖住（如右上菜单"跑到浏览器后面"）；新增 nativeOverlay 侦测可见 HTML 弹层。弹层打开时改为**冻结快照**：截取子窗口当前画面显示在浏览器区域（内容仍可见）、隐藏原生子窗口让弹层在上；关闭后恢复实时页面。恢复显隐用 WebView2 控制器 `PutIsVisible`（仅 ShowWindow 会 HWND 可见但页面不重绘）。串口/终端标签不受影响。
- **修复 MCP stdio 客户端弹 cmd 窗口**：GUI 进程拉起 npx.cmd 等控制台子进程未隐藏控制台，每次启动/重连闪出 cmd 窗口；Windows 下加 CREATE_NO_WINDOW + HideWindow。
- **标签关闭按钮默认右侧**：`tabCloseButton` 默认由 left 改为 right（后端 defaultSettings 与前端默认同步；已有用户配置不受影响）。
- **内置离线 Playwright 运行时**：将 Node.exe 与 @playwright/mcp（含 playwright/playwright-core 依赖）embed 进 exe，首启释放到数据目录 runtime/ 并按版本更新；playwright MCP 客户端优先使用内置 node+cli.js（旧 npx 注册自动升级），其它用户**免装 Node、免 npx 联网下载**即可获得全量 Playwright 工具。安装包约 44.6MB（含运行时 ~107MB 压缩后）。无 payload 的 dev 构建仍回退 npx。playwright/playwright-core 固定**稳定版 1.66.1**（npm pack+extract 替换，保留 @playwright/mcp），payload 指纹变化触发重释放。
- **运行时后台预热**：ServiceStartup 后异步释放运行时，首次打开浏览器不再阻塞 ~100MB 写盘。
- **overlay 扫描节流 + 快照防抖**：nativeOverlay 扫描 150ms 节流（终端高频 DOM 变化不再逐帧扫描）；弹层快照 300ms 复用 + 代际守卫防过期清理。
- **browser_fill 支持 select 按 option 文本选值**：先按 value 精确匹配，未命中再按 option 文本匹配，未命中返回可选项列表（修复设备出接口等 IfIndex 数字 value 下拉无法按显示文本填写）。
- **多内嵌浏览器 CDP target 路由**：browser 工具每次调用按解析到的会话 BrowserFocus 重定向 cdpbridge 至该会话端口，多个内嵌浏览器不再都驱动最后 attach 的那个。
- **KB 磁盘覆盖层损坏回退内嵌**：readKB 仅在磁盘内容与内嵌不同且为合法 JSON 时才用磁盘；写一半/损坏的副本回退内嵌，检索不再因此失效。
- **技能中断副本检测**：`.seed-complete` 完成标记（存于技能目录外），只有"完整副本 + 内容被改"才视为用户改动保留；写一半的副本判为中断并更新，不再被误判为用户改动而永久不更新。
- **弹层体验**：nativeOverlay 排除 tooltip（role=tooltip / el-tooltip__popper），hover 提示不再触发快照/隐藏；冻结快照改用 CDP `Page.captureScreenshot`，与窗口前台/遮挡无关，不再混入其它窗口内容。
- **WebView2 预检兼容**：注册表检测缺失时回退到"是否存在 Edge/Chrome"，固定版/绿色版不再被误判拒启动。
- **运行时缓存按数据目录+payload 键控**：更换数据目录或换 pin 版本都会正确重释放，不再复用旧路径/旧内容。
- **缺依赖横幅挂到 AI 侧栏**：node/playwright 缺失在 AI 面板也可见（浏览器标签 + MCP 设置 + AI 侧栏三处）。
- **运行时交付方式调整**：安装包只内嵌 **Node.exe + npm**（离线可用，首启释放+后台预热）；`@playwright/mcp@0.0.88`（含 playwright/playwright-core 稳定 1.66.1）与 **Playwright Chromium 内核**改为**首次使用后台静默拉取**（内置 node/npm 执行，不提示用户；MCP 包装好立即重连 25 工具，Chromium 随后台下载）；依赖横幅对这两项不再提示。

## v1.5.17（2026-12-22）

缺依赖可见化 + 跨机启动修复：
- **缺失依赖横幅**：浏览器标签页 + 设置→MCP 新增 DependencyBanner，探测 Node/npx、@playwright/mcp、浏览器内核、WebView2 Runtime 四类；缺失时逐类告警 + 分类安装链接 + 重新检测/收起（scope 过滤）。
- **WebView2 启动预检**：Windows GUI 启动前检测 Evergreen Runtime，缺失弹 Win32 明确提示并退出（不再静默无响应）；headless server 构建跳过。
- **installer 自动补 WebView2**：NSIS 打包在线 bootstrapper，检测到缺失时静默安装（需联网），干净电脑安装后即可运行。

## v1.5.16（2026-12-22）

终端交互默认值对齐常用配置 + 历史行数提升：
- **选中后执行**默认「复制到剪贴板」（原 none）。
- **右键功能**默认「粘贴剪贴板中内容」（原 menu）。
- **中键功能**默认「弹出右键菜单」（原 paste）。
- **多行粘贴**默认「弹出确认框」、**命令发送换行方式**默认「逐行执行」、**Ctrl/Cmd+滚轮缩放字体**默认开启（显式写入默认值）。
- **最大历史行数**默认 10000（后端原 5000、前端原 2500）。
- 后端 `defaultSettings()` 与前端 `DEFAULT_SETTINGS.terminal` 同步对齐，新装/重置即生效；已有配置不受影响。

## v1.5.15（2026-12-22）

界面与默认值调整 + 逻辑修复：
- **浏览器表单**：移除「高级配置」（SSH 隧道/代理）板块，浏览器用不到。
- **连接类型顺序**：终端分类中「串口」「浏览器」排在 SSH 前面。
- **MCP 执行模式默认前台**（任意终端）；仅显式选择后台才用 SSH-only 工具集。
- **AI 转写默认关闭**（智能补全下的 AI 转写开关默认 off）。
- 修复：MCP 令牌缓存 `os.Stat` 失败时空指针 panic；TOTP 到期无在途守卫导致的请求风暴；
  设置页快捷键重绑定在 KeepAlive 切走/卸载时监听器泄漏（吞键盘）。

## v1.5.14（2026-12-21）

性能与健壮性优化：
- **CDP 连接复用**：`browser_*` 工具每个页面目标维持一条持久 WebSocket（串行调用、id 递增、
  出错自动重建），snapshot/click/fill/press/screenshot 序列不再每次 dial，降低开销。
- **injectCredentials 提前停止**：登录表单填充成功即退出轮询，不再空转 30s。
- **cdpbridge 健壮性**：accept 瞬时错误不再永久杀死代理（仅 listener 关闭退出）；拨号加 2s 超时。
- **Playwright 桥接**：全局单轮询 goroutine（原先每次 browser 工具调用都 spawn 90s goroutine）。
- **webviewembed**：移除进程全局 `Setenv` 副作用，参数改经 `AdditionalBrowserArgs`。
- 修复 `app_ai_test` 多余 append；浏览器/会话测试与 vet 通过。

## v1.5.13（2026-12-21）

内嵌浏览器升级为 **WebView2 子控件**（丝滑 + 全部独立浏览器功能）：
- **WebView2 子控件内嵌**：vendor Wails `internal/webview2`（`backend/wv2`，原生 Go loader 直接加载
  已安装 `EmbeddedBrowserWebView.dll`），`backend/webviewembed` 在**主 UI 线程 STA**（`application.InvokeSync/
  InvokeAsync`）创建/驱动子控件，无跨进程重挂、无 COM 死锁，与本地终端同级丝滑。
- **全功能**：子控件带 `--ignore-certificate-errors` + `--remote-debugging-port`，设备自签 HTTPS 直接加载，
  且可被 CDP / `@playwright/mcp` 全量驱动（内置 `mcp__playwright__*` / 外接 `playwright_*` 经 cdpbridge 代理）。
- 顶部 TIMDFT 地址栏 + 打开/刷新/独立窗口；切换标签自动隐藏/恢复；缩放/停靠同步。
- **验证**：真实应用内子控件创建无挂起（Responding=True），CDP 导航读标题成功；build/vet 通过。

## v1.5.12（2026-12-21，汇总 1.5.12–1.5.21）

设备 Web 配置：浏览器连接 + 内嵌标签页 + 内置 AI / 外接 MCP 全量 Playwright。

- **浏览器连接**（新建连接 → 终端 → 浏览器）：打开带地址栏的 Edge/Chrome，起始 URL 可留空、由用户自输
  设备地址；可选启动 URL 与设备登录用户名/密码（登录页自动填充，快照/日志不含密码）；每连接独立
  profile，登录态重连保持；容忍设备自签 HTTPS 证书。
- **内嵌标签页**：浏览器以 iframe 在 TIMDFT WebView2 内渲染（与本地终端同 DOM 路径，丝滑、无跨进程死锁）；
  顶部 TIMDFT 地址栏 + 打开/刷新/独立窗口；AI 面板 [+] 菜单新增「打开浏览器」。被 framing 拦截或需 AI
  控制时点「独立窗口」。
- **内置 AI 配置设备**：进程内 MCP 会话提供 `mcp__timdft__browser_*`（open/snapshot/click/fill/press/
  screenshot）；`session_id` 可省略自动解析唯一会话；系统提示补充浏览器操作说明；写/危险级走审批。
- **外接 MCP 配置设备**：TIMDFT MCP 暴露同一组 `browser_*` 与 `cdpPort`，`connect` 可打开浏览器连接。
- **全量 Playwright**：`backend/cdpbridge` 固定回环端口 CDP 代理 + 自动注册 `@playwright/mcp` Client
  （内置 `mcp__playwright__*`）；`backend/mcp/bridge.go` 再把其桥接为 `playwright_*` 暴露给外接 MCP；
  桥接调用走 gateExec 审批。内置与外接均获 25 个 Playwright 工具。
- **修复**：跨进程 SetParent 死锁（改 owner/iframe）；内嵌卡顿（仅布局变化同步）；密码经元素 name 泄漏；
  快照清旧 ref 防隐藏元素冲突；原生鼠标点击；点击后等待页面稳定。
- **验证**：真实 Chrome 端到端（自输地址→AI 导航→自动填充→点击/填表→保存审批→echoed→截图→重连登录保持）；
  内置/外接工具注册与调用；外接 tools/list 62 个含 25 个 playwright_*。

> 过程版本 1.5.13–1.5.21 的逐版记录见下方（已合并发布为 1.5.12）。

## v1.5.21（2026-12-21）

外接 MCP 智能体也获得全部 Playwright 能力：
- 新增 `backend/mcp/bridge.go`：把内部 Playwright Client 的工具以 `playwright_*` 前缀桥接注册到
  TIMDFT MCP Server，外接智能体连接后即获得全量 Playwright 工具（与内置 `browser_*` 并存）。
- 桥接调用仍走 `gateExec` 审批（只读检查=read，交互/导航/求值=write），转发到内部 Playwright Client。
- Playwright Client 连接异步就绪后自动桥接；MCP Server 重启后重新桥接（StartMCP/EnsureMCPRunning）。

## v1.5.20（2026-12-21）

内置 AI 获得全部 Playwright 能力（作用于同一已登录浏览器窗口）：
- 新增 `backend/cdpbridge`：固定回环端口（9222+）的本地 CDP TCP 代理，转发到当前浏览器会话的
  随机 CDP 端口，给外部 CDP 客户端一个稳定的 `--cdp-endpoint`。
- 打开/使用浏览器时自动注册 `playwright` MCP Client（stdio `npx -y @playwright/mcp@latest
  --cdp-endpoint http://127.0.0.1:<固定端口>`），内置 AI 随即拥有 `mcp__playwright__*` 完整
  Playwright 工具集（自动等待/定位器/hover/拖拽/上传/下载/dialog/iframe/网络/断言等），与内置
  `browser_*` 子集并存、不冲突。
- 已验证 `@playwright/mcp` 可经 npx.cmd 正常启动；代理与注册逻辑 build/vet 通过。

## v1.5.19（2026-12-21）

内嵌浏览器与 AI/MCP 控制链路完善：
- 尝试给 TIMDFT WebView2 增加 `--remote-debugging-port`，并提供 `RegisterEmbeddedBrowser`：仅当
  WebView2 真正暴露可达的 DevTools 端点时，才把内嵌 iframe 注册为 CDP 可控制会话（`browser_*` 优先
  取设备 iframe target）。本机构建 WebView2 未暴露该端口时自动回退，不注册无效会话。
- **AI/MCP 控制设备的可靠路径仍是「独立窗口」**：打开真实可控制浏览器后，内置 AI 与外接 MCP 的
  `browser_open/snapshot/click/fill/press/screenshot` 直接配置设备（已验证）。内嵌 iframe 供人工
  丝滑浏览；被 iframe 拦截或需 AI 控制时用「独立窗口」。

## v1.5.18（2026-12-21）

浏览器改为与本地终端同路径的丝滑内嵌（WebView DOM / iframe）：
- **内嵌方式重构**：放弃跨进程原生窗口重挂/owner 覆盖，浏览器标签页改为在 TIMDFT WebView2 内用
  iframe 渲染设备 Web 界面——与本地终端（xterm.js）相同的同进程 DOM 渲染路径，滚动/缩放/切换均丝滑，
  无跨进程窗口、无死锁。顶部保留 TIMDFT 地址栏（输入设备地址回车打开）+ 打开/刷新/独立窗口。
- **自签证书**：给 TIMDFT WebView2 增加 `--ignore-certificate-errors`（Wails AdditionalBrowserArgs），
  内嵌 iframe 可直接加载设备自签 HTTPS 页面。
- **回退/可控**：个别页面若禁止被 iframe 嵌入（X-Frame-Options/CSP）或需 AI/CDP 自动控制，点「独立窗口」
  打开真实可控制浏览器（browser_* 工具作用于该窗口）。浏览器连接不再自动弹外部窗口。

## v1.5.17（2026-12-21）

修复内嵌浏览器导致整个 TIMDFT 无响应（死锁）：
- **根因**：v1.5.15/16 用跨进程 `SetParent` 把 Edge 挂为 TIMDFT 子窗口，产生跨线程
  `SendMessage` 死锁（我方线程等 Edge、Edge 等其新父窗口=我方线程），主窗口消息泵被拖死，
  表现为程序无响应（Responding=False、CPU 不涨）。
- **修复**：改为「owner 覆盖」方案——不再 `SetParent`，仅把主窗口设为浏览器窗口的 owner
  （`GWLP_HWNDPARENT`，只影响 z-order/随主窗口最小化，不产生父子消息路由），并按标签页矩形
  定位（client→screen 换算）。彻底消除死锁，同时保持内嵌外观；浏览器保留自带地址栏。
- 窗口移动/缩放用 1s 低频检测仅在几何变化时重定位；几何不变不做任何窗口操作，保持流畅。

## v1.5.16（2026-12-21）

内嵌浏览器流畅度优化：
- 去掉 350ms 高频矩形轮询与每次轮询的窗口置顶/重绘，改为仅在真实布局变化（ResizeObserver /
  窗口 resize / 标签激活 / 挂载后两帧 settle）时同步内嵌矩形，消除内嵌视图相对本地终端的卡顿/闪烁。
- 几何未变化时不再重复 SetWindowPos/MoveWindow；Chrome 尺寸调整改用 repaint=false 由其自行
  按 WM_SIZE 失效重绘，resize 更顺滑。地址栏刷新降为 2s。

## v1.5.15（2026-12-21）

浏览器内嵌到中部标签页 + AI 添加菜单支持浏览器：
- **内嵌浏览器标签页（Windows）**：浏览器连接不再弹独立窗口，而是像本地终端一样内嵌在 TIMDFT 中部标签页。
  通过 Win32 把 Edge/Chrome 窗口重挂到标签页内容区的宿主子窗口并裁掉浏览器自带标题栏/地址栏；标签页顶部
  提供 TIMDFT 自己的地址栏（输入设备地址回车打开）+「打开 / 刷新 / 独立窗口」按钮。切换标签页自动隐藏、
  切回恢复；窗口缩放/停靠布局变化同步跟随；可一键「独立窗口」弹出或「嵌入到标签页」收回。
- **AI 面板 [+] 添加菜单**：新增「打开浏览器」入口（直接新建并关联一个内嵌浏览器标签页），且已打开的
  浏览器标签页会出现在可关联列表里，内置 AI 可直接操作。
- 新增绑定 `BrowserEmbedRect / BrowserUnembed / BrowserReload / BrowserNavigate / BrowserCurrentURL`。
- 非 Windows 平台仍回退为独立窗口并给出提示。

## v1.5.14（2026-12-21）

内置 AI 面板操作浏览器修复：
- **browser_* 工具的 `session_id` 改为可省略**：只打开一个浏览器会话时自动解析该会话；传错
  session_id 时若只有一个浏览器会话也回退到它；0 个或多个会话时返回可读提示。修复内置 AI 对话时
  因模型不知道/传错 session_id 导致工具校验失败、无法操作浏览器的问题。
- **内置 AI 系统提示补充浏览器操作说明**：提示模型使用 `mcp__timdft__browser_*` 工具驱动
  「新建连接 → 终端 → 浏览器」打开的窗口，并给出 snapshot → open → fill/click → snapshot 流程，
  避免模型回答“不能操作浏览器”。
- 外接 MCP 路径同步受益（session_id 同样可省略）；测试补充单/多会话解析用例。

## v1.5.13（2026-12-21）

浏览器 + AI 配置设备 Web 界面（新方案；撤回的 1.5.12 浏览器实现已整体回退到 1.5.11 后重建）：
- **新建连接 → 终端 → 浏览器**：打开带地址栏的 Edge/Chrome 窗口，起始 URL 可留空，由用户自己在地址栏
  输入设备地址；可选填启动 URL 与设备登录用户名/密码（打开登录页后自动填充，快照/日志不含密码）。
  每连接独立 profile，登录态重连保持，容忍设备自签 HTTPS 证书。
- **内置 AI 对话即可配置设备**：内置 AI 面板通过进程内 MCP 会话获得 `list_sessions` 与
  `mcp__timdft__browser_open / browser_snapshot / browser_click / browser_fill / browser_press /
  browser_screenshot`，直接在同一浏览器窗口中导航、读页面、点击、填表、截图；写级/危险级操作走审批，
  只读浏览不打扰（默认策略下也不逐条弹窗）。
- **外接 MCP 智能体同样可对话配置**：TIMDFT MCP 暴露同一组 `browser_*` 工具与 `cdpPort`，`connect`
  可打开已保存的浏览器连接，`list_sessions` 列出浏览器会话；截图同时回传 PNG 路径与图片内容。
- **测试**：真实 Chrome 端到端（空白地址栏打开 → AI 导航 → 自动填充登录 → 原生鼠标点击/填表 → 保存审批
  → echoed 防注入 → 截图 → 重连登录保持）+ 内置工具注册/调用测试 + App 层会话发现测试。

## v1.5.11（2026-12-06）

- **echoed 规则 netdev 域修复**：v1.5.10 的 echoed 规则照搬了面板 shell 词表的
  形状门槛（管道/重定向字符）——设备命令没有 shell 语法，规则在 netdev 域永不
  触发。netdev 域改为纯长度门槛（≥8；"vlan 1"=5 字符不匹配）。真机验证通过：
  配置 dump 进观察缓冲 → `interface Vlan-interface1` 命中 → 强制弹确认框

## v1.5.10（2026-12-06）

交互应答与防注入纪律：

- **设备 Y/N 提示自动应答（假成功修复）**：作业数据 tap 按行状态机应答设备
  Y/N 与文件名提示（`y\n` / 回车），应答过的行按前缀去重；arming 在 watcher
  启动前完成。exec 路径真机验证闭环（`undo vlan 89`：一次应答、真实删除、
  exit 0 如实报成功）。**已知限制**：save 的文件名步在本机 H3C 上受串口写
  时序影响未全自动（诊断留档 tickets/yn-answer-gap.md；手动序列 y→回车→y→回车
  仍可用）
- **echoed 规则（防注入重放，ADR-0004）**：命令文本出现在近期观察到的工具输出里
  → 强制确认，只加确认不降档（bypass 保持 bypass）； netdev 路径已接入，
  shell 异步路径因拿不到产生命令未接入（已知限制）
- 文档：ADR-0004 + GLOSSARY 术语；wayfinder 票同步

## v1.5.9（2026-12-04）

审查修复批量落地（P0×1 / P1×4 / P2×4 / P3×1），行为修复与架构文档同步：

- **采集截断不再假「一致」（P0）**：配置采集取全量、缓冲上限提至 1MiB、
  溢出计数，截断时拒绝备份/比对而非存残缺基线（此前会以 identical=true 假成功）
- **`sh` 判级按 CLI 家族消解（P1）**：Cisco 系判只读、华为/H3C 保留写级，
  家族判定要求正向证据
- **层级结构纳入比对（P1）**：缩进/归属块变化计入 changed，渲染原始行
- **错误标记拆拒绝类/执行后类（P1）**：行首锚定，仅真实解析拒绝允许写级
  爬升重试一次；执行后失败与危险命令永不重发
- **Collect 回传旧 job id（P1）**：已完成结果不再丢失在新观察器后
- **Cisco 备份命令按家族选择（P2）**：`R1#`/`R1>` 提示符发 show running-config，
  promptEcho/barePrompt 正则同步补 Cisco 风格
- **vendorHostname 剥 `*`（P2）**：华为提交态 `[*Device]` 与 `<Device>` 归一
- **package.ps1 产物新鲜度守卫（P2）**：构建后 mtime 早于构建起点即中断
- **只读输出引用错误文本不再误报（P2）**：成功路径只看行首锚定的解析拒绝
- **串口重连代际修复（P3）**：sync.Once 不复位导致重连后会话静默死亡，
  改为连接代际计数，每代独立 quit/readDone

文档：新增 ADR-0001/0002/0003 与 GLOSSARY.md；wayfinder 决策地图（本地）。

验证：全量 `go test ./...` 通过；真机回归（H3C MSR1000，COM3）config_diff
identical=true 137/137、备份正常、判级符合设计。**如实标注**：截断拒绝、
Cisco 系 sh 判只读、写级爬升重试三项仅单元测试覆盖（真机条件无法触发）。

## v1.5.8（2026-12-04，已发布）

串口采集与比对的两处假差异修复，外加一处串口释放时序加固。**第三项的真机结论
与最初假设相反，已如实更正，见下文「CH340 误归因更正」。**

### 1. 串口/裸 TCP 采集网格不再取 UI 面板宽度（假差异根因）

- **症状**：`timdft_config_diff` 右侧实时回读凭空多出配置段。实测
  `identical=false`，左侧备份 137 行、右侧 141 行，新增 6 段 / 缺失 2 段 /
  改值 2 段，而设备配置 SHA256 与基线一致、`description Single_Line1` 已复原
- **根因**：`app_mcp.go` 的 `sessionScreenSize` 把会话 `GetPendingSize()`（UI
  面板尺寸）当作模拟器网格尺寸。但 `SerialSession.Resize` 与 `TCPSession.Resize`
  都是 **no-op**——串口与裸 TCP 线上没有宽度协商，设备根本不知道我们的面板多宽，
  按自己的默认 80 列输出。于是采集网格在**面板宽度 44 列**处插入了设备从未发送的
  换行，把长行切成两截；后半截行首词变了，分段器将其当成新配置段
- **算术铁证**：`address range 240E:699:C501:C00::100 240E:699:C501:C00::1FF`
  全长 60 列 → 切成 44+16；`ip route-static 0.0.0.0 0 GigabitEthernet0/0/1
  118.123.145.1` 全长 61 列 → 切成 44+17。四条长行断点全部精确落在 44 列，
  而 Comware 默认 80 列不会切 60 列的行
- **修复**：`sessionScreenSize` 按会话类型分派——`*session.SerialSession` 与
  `*session.TCPSession` 一律用宽松网格 `screenCols × screenRows`（200×60，宽于
  任何厂商默认）；**PTY 类会话（local/WSL/SSH/telnet）保持真实协商宽度不变**，
  否则远端重绘错位、绝对光标定位落错行。telnet 走 NAWS、SSH 走 WindowChange，
  都真协商宽度，不能一刀切改宽
- **受益面**：三个生产调用点同时修好——`StartForeground`、
  `StartForegroundCapture`、`CaptureScreen`，故 `timdft_backup` 一并受益
- **原则**：**配置采集不得依赖窗口宽度，diff 两侧必须同宽**
- **残留局限**：窄面板时期采集的**旧备份本身仍是折行的**。当前最旧基线恰好洁净
  故不影响；将来拿窄面板期备份当基线仍会假差异，需重采基线

### 2. 连接后首次调用：裸命令回显不再被当成配置

- **症状**：连上设备后第一条命令就是 `config_diff` 时，报「新增 1 段 / 1 行」，
  内容恰为裸的 `display current-configuration`
- **根因**：`normalizeConfig` 的 `promptEcho` 正则要求
  `^[<\[][^>\]]*[>\]]\s*(display|show)\b` 前缀。连接后首次调用时屏幕被登录横幅
  占据（串口不主动重绘），job 的 `PromptSeed()` 拿不到干净 `<H3C>`，回显丢失
  提示符前缀变成裸行，匹配不上 → 被当成配置内容
- **修复**：`DiffOptions` 新增 `CommandEcho`，把**实际下发的命令**传入比对层，
  整行 trim 后相等即按回显丢弃（左右两侧同时适用）。命令来源抽成
  `readCommandOrDefault`，工具层与 `readLiveConfig` 共用，保证剔除的与下发的
  一致，而非硬编码默认值。采用精确整行相等而非猜测，近似行仍保留
- **真机复验**：连接后**不先唤提示符**直接调用，`identical=true`、137/137、
  增删改全 0

### 3. 串口释放时序加固（正确实践，但**未解决** CH340 故障）

- **改动**：`Connect` 设 `SetReadTimeout(100ms)` 使 `port.Read` 有界返回；
  `readLoop` 每轮检查 `quit`；`Disconnect` 先**有界等待**（500ms）读者离开
  `port.Read`，再 `ResetInputBuffer` / `ResetOutputBuffer`（`PurgeComm` 带 ABORT
  标志）中止驱动仍持有的 I/O，最后才 `CloseHandle`。读错误分支先显式信号
  `readDone` 再调 `Disconnect`，避免等自己的 defer 造成死锁
- **动机（当时的假设）**：库 `serial_windows.go` 的 `nativeOpen` 强制
  `SetReadTimeout(NoTimeout)`，`Read` 经 `GetOverlappedResult(bWait=TRUE)` 无限
  阻塞，一个 overlapped IRP 永久挂起；原 `Disconnect` 关 quit 后立刻
  `port.Close()`（仅 `CloseHandle`，无 purge 无等待）。库作者在 `:303-311`
  亲述 CH340 驱动对高位为 1 的超时值处理异常（arduino/serial-monitor#112）
- **测试**：新增 `serial_release_test.go`，`fakeSerialPort` 实现全部 13 个
  `serial.Port` 方法并记录事件序列，3 项测试断言关闭序列恰为
  `[purge-rx, purge-tx, close]`、读错误路径不死锁、无读者时立即返回

### CH340 误归因更正（重要，勿把上一节当作故障修复）

**上述释放时序加固的真机决定性验证未通过，原根因假设被推翻。**

验证设计：跑修复版 → 关闭它 → **不重插**直接再连。能连上才算修好。
（注意坑：**重建动作本身会触发故障**，因为关的是旧二进制，所以「重建后能连上」
不构成证据。）

| 隔离步骤 | 结果 |
|---|---|
| 修复版连接 → 关闭 → 不重插重连 | **失败**，会话未建立 |
| .NET `SerialPort` 独立探针（不经 TIMDFT 代码） | `error 31` device not functioning |
| 换 USB 口重插（COM4→COM5，InstanceId 变更），TIMDFT **全关** | 首次 open **仍** `error 31` |
| raw `CreateFile`（重叠 / 非重叠） | **均成功拿到有效句柄** |
| `GetCommState` / `SetupComm` / `SetCommTimeouts` / `EscapeCommFunction` / `GetCommModemStatus` / `PurgeComm` | **全部成功** |
| **`SetCommState`** | **失败 `err=203`** |
| 波特率扫描 12 次 | 9600 成功 3 次失败 1 次，38400/57600 失败 → **间歇性，非波特率特定** |
| 重复测试 38 次 | **全部失败** → 由间歇劣化为持续 |
| 系统事件日志 / PnP | 无 USB 错误事件，`ProblemCode 0`，设备判定正常 |

**真实失败点是 `SetCommState`（驱动→芯片的线路参数控制传输），在 TIMDFT 完全
未运行、设备刚换口重新枚举的情况下即可复现。**故「挂起 IRP 上直接 CloseHandle」
不是本次故障的成因；此前「每次重建后必须重插」的相关性属**误归因**——重插只是
暂时恢复了这块本就不稳定的适配器。驱动为 wch.cn `CH341SER_A64` 3.9.2024.9
（2024-09-16）。

**换硬件对照（同一套探针、同一系统）**：

| 适配器 | `SetCommState` 9600 × 38 | 关闭 TIMDFT 后探测 | 不重插重连 |
|---|---|---|---|
| CH340（VID_1A86&PID_7523） | 末轮 **0/38** | — | **失败** |
| Prolific PL2303（VID_067B&PID_23A3，Dtech，COM3） | **38/38** | 两轮均 **38/38** | **2/2 成功** |

PL2303 上 `timdft_config_diff` 两次均 `identical=true`、137/137、增删改全 0，
设备全程只读、未 save。**原「每次重建必重插」症状在健康适配器上完全消失。**

**处置**：释放时序加固作为正确的 Win32 释放实践予以保留（有界排空 + purge 后
关句柄本就是应当遵守的次序），但**不得描述为解决了 CH340 故障**。

**排障指引**：串口 open 报 `Invalid serial port` 时，不要先怀疑本程序的关闭
时序。用 raw Win32 探针区分 `CreateFile` 与 `SetCommState`：若 `CreateFile`
成功而 `SetCommState` 失败（尤其 `err=203` / `error 31`），指向适配器芯片 /
USB 链路 / 驱动，应换适配器或换 USB 口对照，而非改本程序代码。

### 测试与构建

新增 10 项回归测试（采集宽度 2 + 裸回显 5 + 释放时序 3）。`go test ./...`
**24 包全绿 EXIT=0**（修复 2、3 两轮均未撞上已知 flake）。提交前全量复跑一次
撞上该 flake（仅根包 `TestApp_TestConnection_RidesJumpHostTunnel`），单独重跑
根包 `EXIT=0`，与既有定性一致；本轮改动的 discipline / mcp / session 三包均绿。

已知环境项（沿用 v1.5.7 记录，本轮未处理）：① `backend/sync` 需 git 在 PATH；
② 根包 `TestApp_TestConnection_RidesJumpHostTunnel` /
`TestSessionJumpHostChainTraffic` 经真实 SSH 栈写用户真实
`~/.timdft/known_hosts`，随机回环端口撞历史条目即触发 MITM 保护假失败，重跑即绿。

构建：`package.ps1 1.5.8` → built 80.9MB / upx 18.2MB / installer 18.7MB。
`checksums.txt` 须手工重生（`package.ps1` 不生成），GNU 格式两空格、**无 BOM**。

**发布记录（v1.5.8）**：已提交 `9ad70a0`（11 文件，634 插入 / 13 删除）、推送
`91e8010..9ad70a0 main`，并建 GitHub Release（Latest，非 draft/prerelease，
target=main；远端 tag 与远端 main 同指 `9ad70a0`）。三资产服务端 digest 与本地
SHA256 逐字节一致：exe 19123200 B（`03cd45ae…`）、安装包 19568625 B
（`8330d399…`）、checksums.txt 170 B（`1e0c72c8…`）。运行中 exe 哈希与
checksums 条目一致，即发布产物本身；发布前已在该产物上真机复核
`identical=true` / 137/137 / 增删改全 0（只读、未 save）。

## v1.5.7（2026-12-04）

配置比对工具：把五步法第 4 步「回读验证」从肉眼比对变成机械化全量比对。

- **新增 `timdft_config_diff`（只读）**：逐行比对两份配置，返回每条差异的
  **所属配置段 + 原始源文件行号**，同段内首词相同、文本不同的删除+新增合并为
  一条「改值」而非一删一增。两侧各自独立解析：右侧（当前态）优先
  `right_text` / `right_file`，否则用 `session_id` 实时回读；左侧（基线）优先
  `left_text` / `left_file`，否则取该设备备份，`use_backup=first`（最旧 = 首登
  基线，默认）或 `latest`。**只传 `session_id` 即答「自首登以来改了什么」**，
  这是现场最常用的调用。同一侧给两个来源报 ambiguous；`section` 可收窄到单块
- **动机是一次真机误判（v1.5.6 验证事故）**：`undo description` 把接口**原有**的
  `description Single_Line1` 一并删掉，而当时只目视比对改动段其余行就下了
  「设备已复原」的结论。**危险方向不是「改没改上」，而是「回退把原有配置删了」**
  ——后者在改动段的回读里完全看不出来。人眼比对 200+ 行不可靠，必须由程序做
- **分段无厂商词典**：按分隔符（`#` / 裸 `!`）与「缩进回退到当前块头缩进」切块，
  Comware（全局缩进 1 空格、接口头在第 0 列）/ 华为 VRP / Cisco IOS 通用，
  不维护接口名或命令关键词表。`section` 大小写不敏感、精确匹配优先，否则按
  「块名 + 空格」前缀匹配——`0/0/1` 绝不会误中 `0/0/10`；块名不存在时报错并
  列出真实存在的块，不静默返回空差异
- **采集时点标记默认剔除并报告**：版本横幅、`!Last configuration was
  updated/saved at …`、`Current configuration : N bytes`、`Building
  configuration…` 等每次采集都变的行不计作差异（否则每次比对都假报），剔除
  清单在 `ignored` 中列出，`keep_volatile=true` 可保留。识别用「显式前缀表 +
  `!` 注释含绝对日期/时钟时间的通用正则」，不靠穷举厂商文案
- **回读走与备份同一套 job 引擎**：分页原生处理，不需要先关分页；
  `read_command` 经风险分级校验，**非只读一律拒绝**（默认
  `display current-configuration`，Cisco/锐捷传 `show running-config`）；
  未完成或空回显一律拒绝比对——**半截配置不得当作完整态**
- **只读，不生成回滚脚本**：本工具不发任何写命令，也不输出「建议执行的恢复
  命令」。恢复是一次独立的、需用户确认的五步法变更；把回滚脚本塞进比对结果
  会诱导跳过确认直接下发。差异清单本身即恢复依据（含原值）
- **归一化与规模保护**：剥 ANSI、CRLF/CR 统一、tab→单空格、去行尾空格，
  丢弃页脚行/命令回显行/裸提示符/`return`/空行；行级 LCS 先裁公共前后缀，
  超规模上限报错并提示用 `section` 收窄，不静默截断
- **页脚标记双份防漂移**：`discipline.PageMarkers` 与 `netdev.go` 的翻页标记
  刻意重复（纯逻辑层不得反向依赖 mcp），加守卫测试逐条比对，任一侧改动而
  另一侧未同步即测试失败
- **技能与文档同步**：serial-console-ops 五步法第 4 步改为全量比对、误改恢复
  流程改为「差异清单即恢复清单」，新增**「回退不等于复原」**专节（含真机事故
  复现与四条正确做法）；工具 map 与 `references/timdft-tool-reference.md`
  补 `timdft_config_diff` 参数、默认值与用法要点；README 交付能力与五步法同步

新增 13 组纯逻辑层比对测试（含事故回归：回退误删原有行必须被检出；华为 VRP /
Cisco IOS 形态；易变行剔除与保留；section 过滤与 `0/0/1` vs `0/0/10` 边界；
移动/重复行；空输入；无词典结构分段；页脚误伤守卫）+ 7 组工具层测试
（文件对文件端到端、输入校验、备份 first/latest 选择、无备份指引、
section 错误列块、页脚标记漂移守卫）。

**真实事故数据核验（不依赖设备，用现存三份备份跑同一份源码）**：

| 核验 | 结果 |
|---|---|
| 基线 vs 误删态 | 精确检出 `[modified] interface GigabitEthernet0/0/1` → `- (line 57) description Single_Line1`，并附警示「回退操作可能连原有配置一起删掉了」——**正是当初肉眼漏掉的那一行、那个行号** |
| 基线 vs 写回原值后 | `identical=true`，归一化后 137/137 行零差异 |
| 基线自比对 | `identical=true` |
| `section` 收窄到该接口段 | 9 vs 8 行，同样检出第 57 行 |
| 前缀边界 `0/0/10` | 正确报 `section … not found on either side`，未误中 `0/0/1` |

**全量测试**：`go test ./...` 全部通过。两点环境说明：① `backend/sync` 需 git 在
PATH，否则 14 项假失败（本轮把 `tools\git\cmd` 加入 PATH 后 59.5s 全过）；
② 根包 `TestSessionJumpHostChainTraffic` 出现一次 `host key … changed` 失败，
定性为**既有测试隔离缺陷**而非本轮回归——该测试经真实 SSH 栈把主机密钥写进
用户真实 `~/.timdft/known_hosts`（现有 623 行，其中 603 行是 127.0.0.1 测试
条目），每次随机端口 + 新生成密钥，端口撞上历史条目即触发 MITM 保护；重跑
（端口不同）即绿。已记入蓝图待办，用户选择本轮不处理。

**构建与产物**：exe 19120128 B（UPX 后 18.2MB）、安装包 19566046 B、
`checksums.txt` 170 B（GNU 格式、无 BOM、含 exe 与安装包两条）。
运行中 exe 的 SHA256 `41a7b924…` 与 checksums 条目逐字一致。

**技能种子更新触达已确认**：重启后 `timdft_skill_list` 返回的 serial-console-ops
描述已含 `timdft_config_diff`，`timdft_skill_read` 读到的
`references/timdft-tool-reference.md` 已含新工具行与「用法要点」「回退不等于
复原」两处新增内容——证明 v1.5.6 修的种子机制对本轮内容改动同样生效。

**真机全链路验证已通过**（用户重插 USB 后 CH340 恢复，H3C MSR1000 /
Comware 9.1.041 R9119P12，`display version` 验明正身）：

| 步骤 | 操作 | 结果 |
|---|---|---|
| 零差异基准 | `timdft_backup` 取真机全量 → 与首登基线比对 | `identical=true`，归一化 137/137 行 |
| 页脚 robustness | 含 8 条 `---- More ----` 残留的**修复前**最旧备份（4155 B）vs 真机洁净采集（4035 B） | `identical=true`——页脚剥离在真实数据上生效，`use_backup=first` 选到污染采集也不会假报 |
| 人为改动 | `system-view` + `interface GE0/0/1` + `description TIMDFT-DIFFTEST` + `return`，四行全成功 | 采集 4038 B（+3 = 新旧值长度差） |
| 检差 | 基线 vs 改动后采集 | 配对为**一条改值**而非一删一增：`~ (line 57 -> 57) description Single_Line1 => description TIMDFT-DIFFTEST`，**原值直接呈现**；`section` 收窄同样命中 |
| 回退 | **显式写回原值** `description Single_Line1`（刻意不用 `undo description`） | 四行全成功 |
| 复原核验 | 基线 vs 回退后采集 | `identical=true`，**SHA256 逐字相同**（`718ce814…`）、208/208 行，**全程未 save** |

**验证路径说明（如实标注）**：上述比对由**与发布产物同一份 `discipline.ConfigDiff`
源码**对真机采集文件执行，覆盖「真机取全 → 归一化 → 分段 → 检差 → 复原判据」
完整链路。`timdft_config_diff` 的 MCP 包装层中「实时回读」分支未在真机上经 MCP
直接调用——原因是**客户端工具清单为会话建立时快照**，服务端新增工具不会出现在
已加载清单里（TIMDFT 侧重连不刷新）。该分支由 7 组工具层测试覆盖，且其取全
路径与 `timdft_backup` 共用同一 job 引擎（本轮真机已反复验证）。待客户端刷新
工具清单后可补一次单参数调用冒烟。

**发布记录**：v1.5.7 已提交 `3b32788`（10 文件，1638 插入 / 15 删除）、推送
`a4f1377..3b32788 main`，并建 GitHub Release（Latest，非 draft/prerelease）。
三资产服务端 digest 与本地 SHA256 逐字节一致：安装包 19566046 B
（`c02fd555…`）、exe 19120128 B（`41a7b924…`）、checksums.txt 170 B
（`6768e03d…`）。运行中 exe 哈希与 checksums 条目一致，即发布产物本身。

## v1.5.6（2026-12-04）

现场使用视角专项：配置下发阻断、技能更新触达、技能工具链过时。

- **MCP 参数被字符串化导致配置完全下发不了（阻断级）**：部分 MCP 客户端
  把布尔与整数一律序列化成 JSON 字符串（`"true"` / `"50"`），SDK 在工具
  处理器之前按 schema 校验，直接拒绝：
  `validating /properties/dry_run: type: true has type "string", want boolean`。
  对 `timdft_script` 是致命而非表象——`dry_run` 默认 true，唯一能真正执行的
  方式是传 false，而客户端永远表达不出来，**五步法第 3 步「逐行执行」整条
  不可达**。现新增接收中间件，在校验前按各工具自己推断出的 input schema
  把字符串归位为布尔/整数/浮点（含 anyOf 可空、嵌套对象与数组递归），
  由 schema 驱动而非参数名词典，覆盖全部 18 个工具及后续新增工具；
  已满足 schema 的值一律不改写，真字符串字段不受影响
- **内嵌技能更新永远触达不了已安装副本**：`installBuiltinSkills` 只在目录
  不存在时安装，已装即跳过。后果是技能内容在新版里改好了，老用户仍永远
  读旧副本——**内容修复对现场完全失效**。现改为按内容哈希清单
  （`.system/.seed-manifest.json`）判定：清单与磁盘一致 = 未经用户改动的
  厂商副本，安全更新；不一致 = 用户编辑，保留不动；无清单记录的历史安装
  先备份到 `skills/.seed-backup/<名>-<时间戳>/` 再更新。备份目录点前缀，
  不会被技能扫描误收
- **serial-console-ops 技能整篇指向已退役的 AITS 工具链**：`aits_serial_*` /
  `aits_kb_*` / `aits_audit` / `aits_ai.exe` / TCP 7566 / `kb.py` 三级降级 /
  依赖 Node.js 的 `tools/drawio/cli.mjs` 在 TIMDFT 中均不存在，AI 照做即
  走错路。现工具层全部改写为 TIMDFT 原生工具，并新增「已由程序原生实现、
  不要手工重复」一节（自动翻页、首登备份、只读命令视图重试、保存多段交互、
  报错即停、写命令缩写防护），删除与内置自动化冲突的手工步骤；五步法、华为
  VRP 实操要点、蓝牙 SPP 认口、CH340 驱动案例、WEB 后备等厂商通用知识
  全部保留。新增 `references/timdft-tool-reference.md`（工具参数与默认值）
  与 `references/backup-pagination.md`（原生翻页机制与备份完整性核验）
- **知识库技能未指向原生工具**：与「内嵌为源、MCP 读取优先内嵌」的设计
  相悖。现在开头明确 TIMDFT 中优先用 `timdft_kb_*` 五工具，CLI 降为独立
  部署与脚本自动化的兜底，并给出命令对照表
- **文档口径纠错：写命令并不自动对齐视图（真机实测）**：`execNetdevCommand`
  只对**只读**命令做「被拒后换视图重试一次」，写命令一律不重试——这是刻意
  的防重复执行保护（厂商报错匹配一旦误判，`undo` 会被发两遍）。但 README、
  蓝图 v1.2.3 记录与新写的技能都表述成「全命令视图自动对齐、脚本不必自带
  system-view」，照做即撞墙：真机从 `<H3C>` 用户视图发
  `interface GigabitEthernet0/0/1` 得到 `% Unrecognized command`，工具报
  `rejected (write-level, not auto-retried)`，剩余行不再执行。现统一更正为
  准确口径，并在 serial-console-ops 新增「写命令必须自带视图导航」一节、
  在 netcfg-studio 补「交给 timdft_script 执行时首行补 system-view」的适配
  说明（**生成口径不变**，仍按用户铁律不带包裹）。`view.go` 报错文案由
  「or use timdft_script」（脚本行同样不重试，提示有歧义）改为「prepend the
  view navigation (e.g. system-view) to the script and resend」，头部注释
  补上「仅只读命令重试」限定。**执行行为零改动**

新增 4 组参数归位测试（含端到端证明中间件早于校验生效）+ 6 组种子更新
测试（新装/幂等/厂商更新触达/保留用户编辑/历史安装备份/备份不被误扫）。
全量测试通过，仅剩 3 项本机未装 WSL 导致的环境依赖失败，与改动前基线一致。

验证：`timdft_audit` 传 `lines=5` 精确返回 5 行（整数归位）；`timdft_script`
传 `dry_run=true` 正常出计划（exec 2 / save 1，save 正确摘出）；传
`dry_run=false` **不再被 schema 拒绝**，进入执行分支并尝试下发（dummy
会话报 session not found，属预期）——修复前此处必为 validating 错误。
种子更新真机确认：清单已建、两个历史副本已备份、`skill_read` 通过 MCP
读到的已是新内容与新参考文件。

真机字节下发已验证（H3C Comware，COM4@9600，用户重插 USB 后适配器恢复）：
`display clock` 经 `dry_run=false` 实际执行并取回回显；配置脚本首行带
`system-view` 时三行全部成功，视图依次 `<H3C>` → `[H3C]` →
`[H3C-GigabitEthernet0/0/1]`，回读确认 `description TIMDFT-VERIFY` 落地；
随后 `undo description` + `return` + 回读确认该行消失、接口段其余行原样，
**全程未 save**。同一脚本不带 `system-view` 时按预期被拒且
不重试，据此更正了上述文档口径。

> **结论更正（2026-12-04 事后全量比对）**：当时「设备已复原 / 与基准逐行
> 一致」的说法**不成立**。基准备份 `H3C_20261204-120652.cfg` 第 57 行原本就有
> ` description Single_Line1`，`undo description` 把这条**原有配置**一并删了；
> 当时只目视比对了接口段其余行，未做全量比对，因而漏检。事后对 208 行全量
> 比对确认唯一差异即该行，已补回 `description Single_Line1`，重新备份后与
> 基线 **208/208 行零差异、SHA256 相同**（`718ce814…`），全程未 save。
> 教训：**回退不等于复原**——`undo` 删的是「当前值」而非「本次新增的值」，
> 验证必须全量比对而不是只看改动段。此事故直接促成 v1.5.7 的
> `timdft_config_diff` 配置比对工具。

上述链路在**更正后重新构建的 v1.5.6 二进制上复跑一遍**（H3C MSR1000，
Comware 9.1.041 R9119P12，`display version` 验明正身）：只读执行、无导航
写命令被拒、带 `system-view` 三行成功、回读落地、`undo description` 回退
后接口段其余行原样，全程未 save（**该轮回退同样误删了原有的
`description Single_Line1`，见上方结论更正**）。新报错文案已在线确认：
`rejected (write-level, not auto-retried to avoid double execution);
prepend the view navigation (e.g. system-view) to the script and resend`。
种子更新二次确认：`netcfg-studio` 走「清单==磁盘」的安全更新路径，落盘副本
与源码 SHA256 逐字节一致，新增的执行侧适配说明已可经 `skill_read` 读到。

## v1.5.5（2026-12-04）

设备操作正确性专项审计（视图判定 / 报错识别 / 提示符 / 风险词典）：

- **写命令缩写绕过分级（安全）**：`int g0/0/1`、`shut`、`un shutdown` 等唯一前缀
  缩写此前被判为只读，既跳过确认，又落进自动视图爬升重试路径——等于写命令
  被执行两次。现为 write 动词补上与 danger 同款的缩写防护（宁可多确认）
- **tab 分隔命令漏判（安全）**：动词/短语匹配只按空格切分，脚本行
  `interface\tGigabitEthernet0/0/1`、`reset\tsaved-configuration` 的 head 带着
  tab，匹配不到任何动词，配置/破坏性命令被判只读。现统一归一化空白
- **文件系统操作漏判**：`copy` / `move` / `rename` / `mkdir` / `rmdir` 修改设备
  存储却被判只读，现归入 write（`more` 仍为只读，未误伤）
- **华为未提交态提示符不识别**：两阶段提交的 `[*Device]`（已改未提交）不在
  提示符模式内，导致每条命令都失去完成信号、跑满硬超时；且 `*` 未剥离使
  视图被误判为深层视图。现模式接受 `*`/`~`，视图判定两者都归系统视图
- **Cisco/Ruijie/ZTE 视图误判 + 爬升词错误**：`R1(config)#` 此前判为用户视图，
  且爬升一律发华为的 `system-view`/`return`（在这些设备上无效）。现
  `(config)` 判系统视图、`(config-*)` 判深层视图，并按提示符风格选择
  `configure terminal`/`end`
- **厂商报错漏判**：H3C/Cisco 的 `% Ambiguous command` / `% Unknown command`
  此前不匹配（旧条目要求 `error:` 前缀），命令被拒却看起来正常，脚本继续
  往下执行。现补 `ambiguous command` / `unknown command` / `too many parameters`
- **save/reboot/reload 前导空白**：`commandHead` 只按空格切首词，`  save` 或
  `save\tflash:/x.cfg` 取不到 head，错过预对齐交互路径而挂在 Y/N 提示上。
  现按空白分词

新增 5 组回归测试；`go vet ./backend/...` 通过；backend 全域测试通过
（仅剩 3 项本机未装 WSL 导致的环境依赖失败，与改动前基线一致）。

真机复验（COM4，H3C Comware 9.1.041）：dry_run 分级 11 行全对——缩写
`int`/`shut`/`un` 判 write，tab 分隔的 `reset\tsaved-configuration` 与
`reboot\tfast` 判 danger，`more`/`display version` 仍只读无误伤；只读歧义
前缀 `di` 触发设备 `% Ambiguous command found at '^' position.`，被正确识别
并如实报错（修复前会当成成功），爬升重试后诚实失败。分页修复无回归：
备份仍为 4035 字节 / 208 行、页脚残留 0。

## v1.5.3（2026-12-04）

技能与知识库读取以「内嵌为源、磁盘为缓存」为准：

- `skill_read` 与知识库读取优先内嵌内容，磁盘副本仅作缓存；内嵌缺失时才回落
  磁盘，避免源码更新后磁盘陈旧副本被误当权威（装维现场技能内容修复不再 inert）

## v1.5.2（2026-12-04）

设备操作安全修复（写命令双执行 / 预览泄漏 / 路径穿越）：

- **写命令视图爬升不再双执行**：爬升重试此前会重发已改变状态的写命令；现
  写级/危险级命令拒绝后只如实报错，不自动重发
- **拓智图预览进程泄漏**：预览进程退出后未回收，现随会话生命周期收尾
- **拓扑文件路径穿越**：拓扑工具接受任意路径，现校验并限制在允许目录内

## v1.5.1（2026-12-04）

拓智图 draw.io 工具补齐编辑/多页/图标库/在线预览，与 CLI 全功能对齐：

- 新增 `timdft_topology_edit`、`timdft_topology_pages`（多页管理）、
  `timdft_drawio_library`（图标库查询）、`timdft_topology_preview`
  （本地 HTTP 实时预览）

## v1.5.0（2026-12-04）

拓智图 draw.io 绘图工具首次接入（拓扑 / PNG / PDF）：

- 新增 `timdft_topology`（mxGraphModel XML 校验并保存 .drawio）、
  `timdft_topology_png`（纯白底高清 PNG）、`timdft_topology_pdf`（本地 PDF），
  三件套交付；图标种子随技能内嵌

## v1.5.4（2026-12-04）

程序架构审计修复（逻辑 / 并发 / 资源类，非安全审计）：

- **设备分页翻页失效（真机暴露，影响所有长输出采集）**：`display
  current-configuration` 等长命令在 `---- More ----` 处卡死直至硬超时，
  `timdft_backup` 必然失败。三处根因一并修复：
  ① 页脚检测原先对**原始字节**做字面匹配，而 Comware 用反显高亮 More
  （线上字节为 `---- \x1b[7mMore\x1b[0m ----`，渲染后才是 `---- More ----`），
  匹配永不命中；现剥离 ANSI 后再匹配
  ② 9600 波特率下 14 字节页脚会跨多次串口读分片到达，逐 chunk 匹配同样
  永不命中；现保留 512 字节滚动窗口跨读匹配（同时容忍被截断的转义序列）
  ③ 被限流推迟的页脚原先永不补发——设备在等按键不会再有数据到达，检测
  路径无从重试；现由 watcher 定时器补发，并在命中后消费页脚避免重复空格
  ④ 真机复验发现页脚被当作普通行落盘（每 25 行一条 `---- More ----`），
  污染备份文件使其无法直接 diff/回灌；现在输出落盘点按整行相等剥离页脚
  （仅净化采集文本，屏幕显示不变；正文中提到 More 的配置行不受影响）
- 风险分级：`reset` 族命令不再漏判为只读（reset bgp/ospf/arp 等归入 write）；
  唯一前缀缩写防护（`reset sav` = reset saved-configuration、`reb` = reboot、
  `fo` = format 均正确判 danger），杜绝缩写绕过危险命令拦截
- 脚本引擎：`startup saved-configuration` 不再被误剥离为 save 行（save 闸门
  只发 save，被剥离的 startup 行会静默不执行）；现作为 write 级命令正常执行
- 后台结果缓存：同步完成的结果增加主动 TTL 清理（旧版仅在轮询时懒过期，
  从不轮询的条目永久堆积导致内存无限增长）
- 输出缓冲：后台命令改为与前台一致的稳定前缀策略（旧版滚动尾部算法在容量
  边界会整块清空缓冲，且使已返回的字节偏移失效）；轮询返回原始字节，截断
  标记不再污染 next_offset；同步结果缓存原始捕获，后续分页可读取全部输出
- draw.io 预览：同端口替换串行化（消除并发启动产生失控 node 进程的竞态）；
  进程退出由 reaper 回收（不再泄漏僵尸/句柄）；MCP 停止时清理全部预览；
  启动后探测端口实际监听，端口占用/瞬时崩溃返回错误而非死 URL
- draw.io 临时文件：create/edit/pages 改用唯一临时名（旧版固定名在并发操作
  同一文件时互相覆盖输入、误删对方正在使用的文件）
- 前台收集：Collect 不再返回已完成的 job（其 watcher 已退出、tap 已注销，
  复用会漏掉所有新终端输出）；改为新建观察器，旧结果仍可按 ID 轮询
- 打包脚本：修复 PS 5.1 下原生 exe（wails3/upx/makensis）stderr 触发
  NativeCommandError 的问题（Continue + 显式退出码检查）

真机验证（COM4 H3C Comware 9.1.041）：`timdft_backup` 采集 4035 字节 / 208 行
完整配置，以 `return` + 提示符收尾，页脚残留 0；与修复前逐行比对内容一致
（仅剥离 8 条页脚，配置零误伤）。修复前同一操作必然 `state=timeout`。
新增 7 组回归测试；全量测试仅剩 3 项本机未装 WSL 导致的环境依赖失败。

## v1.3.11（2026-12-02）

- 主题：电信红主题补全至顶栏快速切换与侧栏个性化面板（三处入口统一五项）

## v1.3.10（2026-12-02）

- 关于页：仅保留用户手册（GitHub README）与 GitHub 链接；更新源钉死 GitHub
- README 全面重写：交付能力 / 故障处理 / 内嵌知识库 / 真机验证记录

## v1.3.9（2026-12-02）

- 关于页链接改指向 GitHub 仓库，删除 Gitee；更新源去 Gitee 镜像选项

## v1.3.8（2026-12-02）

- 主题：默认改为跟随系统；新增电信红（Telecom Red）品牌主题

## v1.3.7（2026-12-02）

- 导航名恢复为 TIMDFT MCP

## v1.3.6（2026-12-02）

- 接入弹窗客户端标签单行横向滚动（修复 9 标签折行导致的选中态错位）

## v1.3.5（2026-12-02）

- 全新品牌图标：玻璃质感 "T" 字母 + 终端提示符 + 电信蓝渐变（修复上游构建链跳过图标再生成的问题）

## v1.3.3 ~ v1.3.4（2026-12-02）

- 知识库磁盘层：内嵌基线首用释放到数据目录、磁盘版优先（为免重编译更新铺路）
- 一键更新脚本 update_kb.ps1：母本变更检测 → 拷贝 → 版本自增 → 重编译
- 每周一 10:30 自动重编译定时任务（衔接 9:00 语雀增量更新）
- 技能文件读取修复 .system 系统技能路径解析

## v1.3.2（2026-12-02）

- 三个装维技能内置（netcfg-studio / serial-console-ops / survey-delivery-fault-kb），首启自动装进 skills/.system/
- 新增 timdft_skill_list / timdft_skill_read MCP 工具（外部 Agent 按需调阅技能细则）

## v1.3.0 ~ v1.3.1（2026-12-02）

- 知识库内嵌：274 页主库 + 83 附件手册全文 + 375 图片语义 + 同义词表（embed 进二进制）
- 知识库五工具：timdft_kb_search / kb_show / kb_query / kb_docs / kb_images
- 生成令牌弹窗新增 TeleAgent 客户端标签（第一个，默认选中）

## v1.2.6（2026-12-02）

- save 闸门 Y/N 竞态修复：设备确认提问在命令执行中毫秒级应答（此前等命令完成才发 y，被设备超时默认为 N）

## v1.2.3 ~ v1.2.5（2026-12-02）

- 全命令视图对齐（view.go）：下发前识别用户/系统/深层视图，自动 return/system-view 对齐；深层视图探测-攀升策略（字典无关，任何命令自适应）
  - **口径更正见 v1.5.6**：当时表述不准确。实际只对**只读**命令做被拒后重试，写命令一律不自动重试，配置脚本须首行自带 `system-view`

## v1.2.0 ~ v1.2.2（2026-12-02）

- 纪律引擎（M2）：timdft_script 脚本执行（dry_run 默认 / 逐行回显核对 / 报错即停 / save 拆出）、timdft_backup 首登自动备份、timdft_audit 按日中文审计、timdft_save_gate save 闸门
- 审计日志 O_APPEND 修复（并发写入不再互相覆盖）

## v1.1.0 ~ v1.1.1（2026-12-02）

- 网络设备模式（M1）：华为/H3C/锐捷提示符识别、静默+提示符完成判定（不再向设备追加 __UT_ 回执）、---- More ---- 自动翻页、网络设备命令风险分级（reboot/reset saved-configuration 等 danger 拦截）、SSH→厂商 CLI 扩展
- 真机验证：华为 Eudemon1000E-C1（COM4）全链路通过

## v1.0.0（2026-12-01）

- 首个版本：基于 uniTerm v2.0 fork 完成品牌改造（TIMDFT / com.teleagent.timdft module）、语言裁剪（简中+英文）、Apache-2.0 合规（NOTICE/THIRD_PARTY_NOTICES）、首次 wails3 构建成功

---

以下为上游 uniTerm 变更日志（v2.0.1 及更早，历史存档不再随本仓库维护，详见 https://github.com/ys-ll/uniterm/blob/main/CHANGELOG.md ）。

> AI生成
