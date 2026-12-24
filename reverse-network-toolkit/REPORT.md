# network-toolkit.exe 逆向分析报告（用于 TIMDFT 网络工具箱 0-10）

来源：`C:\Program Files\网络测试工具箱\network-toolkit.exe`（PE x86_64，Rust，stripped）
工具：craft-anything（overview / feature_find / function_study）
日期：2026-12-24

## 概览
- PE Windows x86_64，约 25.7MB，Rust（MSVC toolchain），内部符号剥离。
- 50000 functions / 56597 strings / 455 imports / 30 libraries。
- 模块路径证据：`src\modules\network\loop_detect.rs`、`lldp_discovery.rs`、`dhcp_detect.rs`、`dhcp_server.rs`、`src\commands\lldp_discovery.rs`、`src\commands\dhcp_detect.rs`。
- 前端资源：`/assets/LldpView-*.js/css`、`/assets/DhcpDetectView-*.js/css`（JS 前端 + Rust 后端）。

## 各功能核心逻辑（据字符串与模块）

| # | 功能（TIMDFT 面板） | 参考模块/协议 | 核心判定/行为 |
|---|---|---|---|
| 0 | 网络扫描 | host/port scan + HTTP banner + OUI(oui.txt) | Ping 存活 + TCP 端口 + HTTP 指纹 + OUI 厂商 |
| 1 | Ping（含 TCP ping） | ICMP / TCP 握手 | 持续统计丢包率、min/avg/max、抖动；TCP ping 免 ICMP 限制 |
| 2 | 追路由 | tracert（可 Geo） | 逐跳 IP/RTT；Geo 在线 whois 归属地 |
| 3 | 环路检测 | `loop_detect.rs`（Npcap L2） | 统计非单播(广播/组播) pps 与重复帧：接收非单播持续偏高→疑似环路/广播风暴；本机发出组播多但接收正常→不判环；单播业务流量高→忽略非环特征。报告文案含"检测到网络环路/建议检查交换机冗余链路与 STP" |
| 4 | IP 冲突/网关冒充 | SendARP + ARP 快照 + sender MAC | 同 IP 多 MAC→冲突；本机 IP 被应答→本机冲突；网关 sender MAC≥2→疑似冒充 |
| 5 | DHCP 检测 | `dhcp_detect.rs`（Npcap DHCP Discover/Offer） | 发 Discover（MSFT vendor class）→ 收 Offer：server_id/网关/DNS/租期；多 Offer/陌生 server→私接/非法 DHCP；另有"当前非管理员：DHCP 检测"提示与 DHCPNAK/ACK 校验 |
| 6 | 网速测试 | 公网下载 + 内网 iperf3/内置打流 | 公网节点测速；内网 iperf3（对端 iperf3 -s）或内置 TCP 打流服务端 |
| 7 | 会话/最大应用连接数 | netstat + 递增并发 | 只读会话统计；固定/递增并发压测输出 max_app_connections、stop_reason（connect_failures/reached_max/time_limit） |
| 8 | 端口定位 | `lldp_discovery.rs`（LLDP/CDP） | 抓 LLDP/CDP 邻居：chassis/port/sysname/mgmt + 本机接口/MAC/IP/网关；附华为/H3C/Cisco/锐捷查询命令模板 |
| 9 | WiFi 分析 | netsh wlan | 当前 SSID/BSSID/信号/信道/协议 + 周边 BSSID 信道干扰（无 monitor mode） |
| 10 | 摄像头 | ONVIF WS-Discovery(3702) + RTSP/FFmpeg | 组播发现 + 端口/HTTP 指纹猜品牌（海康/大华/宇视等）；认证 GetDeviceInformation 取厂商/型号/固件；RTSP 抽帧快照 |

附加：MTU 探测（DF 位 ICMP 二分）、MAC OUI 离线查询、AI 助手"小测"（本报告不实现）。

## 界面文案（用于 UI 对齐）
- 左栏：网络扫描 / Ping 测试 / 路由追踪 / 环路检测 / IP 冲突检测 / DHCP 检测 / 网速测试 / 会话测试 / 端口定位 / WiFi 分析 / 摄像头扫描。
- 按钮：开始扫描、开始 Ping、开始追踪、开始测试、开始摄像头扫描。
- 输入提示：请输入摄像头 IP 或主机名、请输入摄像头账号。

## 对 TIMDFT 的落地映射
- Go 原生：`backend/netops`（ping/tracert/ipcheck/sessions/wifi/speedtest）。
- 其余（含 Npcap 环路/DHCP/LLDP/摄像头）经内嵌 `netops.ps1`（同一套协议/判定）暴露，UI 用上述文案与入口；MCP `timdft_netops_run` 同源。
- 环路检测文案与判定按 `loop_detect.rs`（非单播持续偏高=疑似；发出组播多不判环；单播高忽略）。
- DHCP 检测按 `dhcp_detect.rs`（Discover→Offer，多/陌生 server=私接嫌疑）。
- LLDP 端口定位按 `lldp_discovery.rs`（chassis/port/sysname/mgmt）。
- 摄像头按 ONVIF 3702 + 品牌指纹 + RTSP 快照。
