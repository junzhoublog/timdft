# 华为 VRP 配置被清空/破坏后的恢复打法（Eudemon1000E 实测）

适用：客户设备疑似恢复出厂或配置被误改（典型签名：业务口全变二层 trunk、OSPF/NAT/默认路由/DNS proxy 全丢），手头有客户保存的标准配置文件（vrpcfg 导出件）。串口操作纪律（五步法、分页、回显核对）见 SKILL.md 主文，本文件只讲恢复流程与实测坑。

## 第一步：验明正身与破坏范围

1. `display version` 看型号与运行时长（刚重启 + 配置全无 → 疑似恢复出厂或异常丢配置）。
2. **先问用户现在连的是哪台**（总部/分支），再选参考配置对照——配置被破坏时管理口地址等标记本身可能不对，不能只凭它判定（实测把总部误判成分支）。
3. 逐项 display 对照参考配置，形成偏差表：
   - `display current-configuration interface GigabitEthernet0/0/x`（关键业务口逐个看：三层/二层、IP、DHCP）
   - `display current-configuration | include sysname|route-static|dns|ospf|nat-policy|rule name`
   - `display zone`（安全域划分）
   - `display ip routing-table`（默认路由、各网段是否在表）
   - `display ospf peer`（邻居是否建立）

## 第二步：按优先级恢复（P0 先通网络，P1 再补安全）

- **P0（恢复连通）**：接口三层化 → 默认路由 → NAT → DNS → OSPF
- **P1（补完整）**：安全策略、域名/区域封禁、SSLVPN、服务器映射等

实测顺序参考：三个业务口先修 → `ip route-static 0.0.0.0 0 <网关>` → `nat-policy` + rule（easy-ip）→ `dns server` ×N + `dns proxy enable` → `ospf 1 router-id <id>` + `default-route-advertise` + `area 0.0.0.0` + 各网段 `network`。

## 实测坑与解法（每条都踩过）

| 坑 | 现象 | 解法 |
|---|---|---|
| Vlanif1 DHCP 地址冲突 | 给业务口配 IP 报 "The specified address conflicts with another address"（Vlanif 曾从 DHCP 拿过同网段地址） | `interface Vlanif1` 下 `shutdown` 不够，必须 `undo ip address dhcp-alloc` + `undo ip address` 清干净再配业务口 |
| 全局 dhcp enable 丢失 | 接口下 `dhcp select interface` 报错 | 先回系统视图补 `dhcp enable`，再回接口配 DHCP |
| nat-policy 两层视图 | 配完 rule 接着发 dns/ospf 命令报 Wrong parameter | rule 视图 → quit → policy 视图 → quit → 系统视图；数着 prompt_after 发 |
| 探索性命令进批量脚本 | `display current-configuration configuration xxx` 这类无效语法在 script 里报错即停，剩余命令全没发 | 拿不准语法的命令先单发试探，确认有效再进批量脚本 |
| 接口 undo 顺序 | 直接 `undo portswitch` 报错或残留二层配置 | 先 `undo port trunk allow-pass vlan ...` → `undo port link-type` → `undo portswitch` → `ip address` |

## 第三步：回读验证清单

- `display ip routing-table`：默认路由 + 各业务网段直连/OSPF 路由在表
- `display ospf peer`：对端邻居 Full（**对端设备的互联口也要修好**，单侧修好邻居起不来）
- `display current-configuration interface ...`：逐口核对 IP/模式/DHCP
- `display current-configuration | include route-static|nat-policy|dns`：路由/NAT/DNS 逐项在
- 最后单独确认 save（多段交互见 SKILL.md 五步法第 5 步）

## 判定"配置被清空"与"配置在但没起来"

- **被清空**：startup/saved-configuration 为 NULL 或只剩壳；接口模式、路由、NAT 全丢
- **配置在但没起来**：startup.cfg 内容全，但物理口 DOWN → 静态路由下一跳不可达不进 FIB，路由表只剩本机表项——先查线路/对端，别急着改配置
