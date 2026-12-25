# 锐捷 RG-WALL 防火墙参考示例库（RG-WALL 1600 / Z 系列）

> 来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通(V3.4)（Web 配置步骤 + 真实 CLI 查看命令）。RG-WALL 以 Web 管理为主，CLI 无配置模式。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：RG-WALL 1600-Z 无 CLI 配置模式（手册未收录 configure terminal/write），配置全部走 Web 界面；CLI 仅用于 show 查看与排障（firewall> 提示符）；注释用 !。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 安全策略（内网 → 外网放行） |
| 2 | NAT（源 NAT + 服务器映射） |
| 3 | 开启 SSH 登录 |
| 4 | 安全区域与接口绑定（WAN/LAN → untrust/trust） |
| 5 | 地址对象 + 安全策略（trust→untrust 放行） |
| 6 | NAT 策略（源 NAT，出接口地址） |
| 7 | CLI 巡检/排障查看命令集 |

## 1. 安全策略（内网 → 外网放行）

说明：防火墙默认拒绝域间流量，需显式放行。RG-WALL 1600-Z 安全策略走 Web 配置（无 CLI 配置命令）；配置后可用 show security-policy content type policy 核实（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4）。

```
! RG-WALL 1600-Z 配置以 Web 界面为准（无 CLI 配置模式）

! Web 步骤：
! 1) [对象]>>[地址]>>[IPv4地址]>>新增：新建内网网段 192.168.10.0/24
! 2) [策略]>>[安全防护]>>[安全策略]>>新增：
!    源区域 trust、目的区域 untrust、源地址选内网网段、
!    目的 any、服务 any、动作 允许
! 3) 规则顺序自上而下匹配，放行规则放在拒绝规则之前

! 验证（真实 CLI）：
show security-policy content type policy
```

## 2. NAT（源 NAT + 服务器映射）

说明：RG-WALL 1600-Z NAT 走 Web 配置：源 NAT 转换类型选“出接口地址”（Easy IP）；服务器映射为目的地址转换（端口映射），配置后需在安全策略放行（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4，端口映射章节）。

```
! RG-WALL 1600-Z 配置以 Web 界面为准（无 CLI 配置模式）

! Web 步骤：
! 1) [策略]>>[NAT策略]>>[NAT转换]>>新增：源 NAT 规则，
!    源区域 trust、源网段 192.168.10.0/24、目的区域 untrust，
!    转换类型=出接口地址（Easy IP）
! 2) [策略]>>[NAT策略]>>[NAT转换]>>新增：转换类型=目的地址转换，
!    原始数据包目的地址=WAN口地址 202.100.1.10、目的端口 8080（外部端口），
!    转换后数据包 IP=192.168.10.100、端口 80（内部端口）
! 3) 映射后需在安全策略中放行外网到该服务器的访问

! 验证（真实 CLI）：
show nat-policy
show nat-pool
```

## 3. 开启 SSH 登录

说明：RG-WALL 1600-Z 管理员与管理服务走 Web 配置；SSH 管理功能在接口上开启，可用可信主机限制登录来源（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4，接口管理功能/可信主机章节）。

```
! RG-WALL 1600-Z 配置以 Web 界面为准（无 CLI 配置模式）

! Web 步骤：
! 1) [设备管理]>>[账号权限设置]>>[新建管理员]：新建管理员账号、设置强密码，
!    可配置可信主机限制登录来源 IP
! 2) [网络]>>[接口]>>[物理接口]>>编辑：在管理接口开启 SSH 管理功能
!    （关闭 Telnet 等明文管理方式）
! 3) 用 PuTTY/Xshell 以 SSH2 登录验证
```

## 4. 安全区域与接口绑定（WAN/LAN → untrust/trust）

说明：RG-WALL 1600-Z 以 Web 配置为主，CLI 主要用于查看/排障。路由模式下 WAN 口（PPPoE/静态地址）加入 untrust 区域，LAN 口加入 trust 区域；PPPoE 成功后自动生成缺省路由（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4，单条ADSL线路上网案例）。参数按实际替换。

```
! RG-WALL 1600-Z 配置以 Web 界面为准（以下为真实配置步骤，非 CLI 命令）

! Web 步骤：[网络]>>[接口]>>[物理接口]，选中接口点<编辑>
! 1) WAN 口：模式=路由模式，所属区域=untrust，接口类型=WAN口，
!    连接类型=PPPoE，账号=admin 密码=ruijie@123（按运营商实际替换）；
!    PPPoE 成功后系统自动生成一条缺省路由，无需手动配默认路由；
!    建议开启接口管理功能 HTTPS/PING/SSH
! 2) LAN 口：模式=路由模式，所属区域=trust，接口类型=LAN口，
!    连接类型=静态地址，IP/网络掩码=192.168.1.1/24
! 3) [网络]>>[路由/负载]>>[路由表] 查看自动生成的默认路由

! 验证：Web 查看接口状态与区域绑定；内网 PC 设 192.168.1.10/24、
! 网关 192.168.1.1，ping 外网测试连通
```

## 5. 地址对象 + 安全策略（trust→untrust 放行）

说明：先把内网网段建为地址对象，再配安全策略（源区域 trust / 源地址对象 / 目的区域 untrust / 目的 any / 服务 any / 应用 any）；防火墙默认拒绝域间流量，需显式放行，规则自上而下匹配（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4）。参数按实际替换。

```
! RG-WALL 1600-Z 配置以 Web 界面为准

! Web 步骤：
! 1) 地址对象：[对象]>>[地址]>>[IPv4地址]>>新增，
!    名称=lan，IP地址/范围=192.168.1.10（按实际内网网段替换）
! 2) 安全策略：[策略]>>[安全防护]>>[安全策略]>>新增>>直接新增，
!    源安全区域=trust，源地址=lan，目的安全区域=untrust，
!    目的地址=any，服务=any，应用=any，动作=允许
! 3) 放行规则放在拒绝规则之前；可在策略上开启 IPS/AV/URL过滤等防护

! 验证（真实 CLI）：
show security-policy content type policy
! 输出含 policy 名 / policy-id / source-zone / dest-zone / source-network /
! dest-network / service / action permit / match-count 等字段
```

## 6. NAT 策略（源 NAT，出接口地址）

说明：trust→untrust 的源 NAT，转换类型选"出接口地址"（Easy IP）；流量从 trust 区域进、untrust 区域出时源地址被转换；服务器映射另需目的 NAT 并在安全策略放行（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4）。参数按实际替换。

```
! RG-WALL 1600-Z 配置以 Web 界面为准

! Web 步骤：[策略]>>[NAT策略]>>[NAT转换]>>新增
! 源区域=trust，源地址=lan，目的区域=untrust，目的地址=any，
! 转换类型=出接口地址
! 说明：当流量从 trust 区域进入设备、从 untrust 区域出设备时，源地址将被转换

! 验证（真实 CLI）：
show nat-policy
show nat-pool
show state vrf main cg-nat
```

## 7. CLI 巡检/排障查看命令集

说明：RG-WALL 1600-Z 的 CLI 主要用于查看与排障（配置走 Web）；以下为产品一本通维护/排障章节的真实查看命令（来源：锐捷RG-WALL 1600-Z系列新一代防火墙产品一本通V3.4）。

```
! 安全策略（管理面记录，含 source-zone/dest-zone/action 等）
show security-policy content type policy

! NAT 策略 / 地址池（管理面记录）
show nat-policy
show nat-pool

! NAT 策略配置状态
show state vrf main cg-nat

! NAT 数据面配置记录（排障）
cmd debug-support npf exec "vrf-exec 0 nat-rule all"
cmd debug-support npf exec "vrf-exec 0 nat-pool all"

! 硬盘 / 系统状态
show sata
show state system linux
```

> AI生成