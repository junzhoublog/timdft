# 中兴 ZXWT S5860-E 交换机参考示例库（V3.07.04）

> 来源：厂商命令大全《ZXWT S5860-E系列（V3.07.04）全千兆智能路由交换机 配置指导》提取。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、exit 退出当前视图、end 退回特权模式；接口命名 gei-0/1/1/1（四段式，以手册为准）；VLAN 配置在 switchvlan-configuration 模式下；write 保存；show 查看；注释用 !。提示符格式 ZXWT(config)#。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | VLAN 与接口配置 |
| 2 | SSH 登录配置 |
| 3 | DHCP 服务器配置 |
| 4 | SmartGroup 链路聚合（LACP） |
| 5 | DHCP Snooping（防私接小路由） |
| 6 | IPSG IP 源防护 |
| 7 | DHCP 静态绑定与排除地址 |
| 8 | DHCP Option 43（AC 发现） |
| 9 | STP 生成树 |
| 10 | Trunk Native VLAN（AP 管理口） |
| 11 | SNMPv3 与 Trap |
| 12 | NTP 客户端 |
| 13 | Syslog 日志主机 |
| 14 | OSPF 基本配置 |
| 15 | ACL 接口过滤 |
| 16 | VRRP 网关备份（对称双组） |
| 17 | 端口镜像（span session） |
| 18 | Web 管理（TODO：手册未收录） |

## 1. VLAN 与接口配置

说明：VLAN 成员用 switchport pvid 批量指定；上联口 switchport mode trunk + switchport trunk vlan 逐个放行；三层网关在 interface vlan<N> 上。来源：配置指导 4.2.4 VLAN 配置实例。

```
configure terminal

! 1) 创建 VLAN 并指定接入口（pvid 方式）
switchvlan-configuration
 vlan 10
  switchport pvid gei-0/1/1/1-2
  exit
 vlan 20
  switchport pvid gei-0/1/1/4-5
  exit
 interface gei-0/1/1/24
  switchport mode trunk
  switchport trunk vlan 10
  switchport trunk vlan 20
  exit
 exit

! 2) 三层 VLAN 网关
interface vlan10
 ip address 192.168.10.1 255.255.255.0
 exit

end
write

! 验证：show vlan（switchvlan 模式下）/ show running-config switchvlan / show ip interface brief
```

## 2. SSH 登录配置

说明：S5860-E 用户管理走 system-user + 认证/授权模板 + AAA 模板三层绑定；SSH 服务用 ssh server enable 开启（提取文本中 sshserverenable 为 PDF 空格丢失，实际命令带空格）。来源：配置指导 1.1.1.5 与 9.6.4。

```
configure terminal

! 1) 开启 SSH 服务
ssh server enable

! 2) 本地用户与模板绑定
system-user
 user-name admin
  password Admin@1234
  bind authentication-template 1
  bind authorization-template 1
  exit
 authentication-template 1
  bind aaa-authentication-template 2001
  exit
 authorization-template 1
  bind aaa-authorization-template 2001
  local-privilege-level 15
  exit
 exit

! 3) AAA 模板：本地认证
aaa-authentication-template 2001
 aaa-authentication-type local
 exit
aaa-authorization-template 2001
 aaa-authorization-type none
 exit

! 4) 可选：限制 SSH 来源网段
! ssh server access-class ipv4 MGMT-ACL

end
write

! 验证：show ssh / show running-config system-user
```

## 3. DHCP 服务器配置

说明：中兴 DHCP 分三层：ip pool（地址池）→ ip dhcp pool（绑定 IP 池+DNS/网关/租期）→ ip dhcp policy（策略）→ dhcp 视图下使能并绑定接口。来源：配置指导 3.3.1 DHCP Server 配置实例。

```
configure terminal

! 1) IP 地址池
ip pool pool1
 range 192.168.10.2 192.168.10.254 255.255.255.0
 exit

! 2) DHCP 池绑定
ip dhcp pool pool1
 ip-pool pool1
 default-router 192.168.10.1
 dns-server 114.114.114.114 223.5.5.5
 lease-time 3 0 0 0
 exit

! 3) DHCP 策略
ip dhcp policy policy1 1
 dhcp-pool pool1
 exit

! 4) 业务 VLAN 与网关
switchvlan-configuration
 vlan 10
  switchport pvid gei-0/1/1/1
  exit
 exit
interface vlan10
 ip address 192.168.10.1 255.255.255.0
 exit

! 5) DHCP 使能与接口绑定
dhcp
 enable
 interface vlan10
  mode server
  policy policy1
  exit
 exit

end
write

! 验证：show ip local pool / show ip dhcp pool / show ip dhcp server user
```

## 4. SmartGroup 链路聚合（LACP）

说明：中兴聚合口叫 SmartGroup；先建 smartgroup 接口，再进 lacp 模式配聚合方式/负载分担，成员口在 lacp 模式下用 smartgroup <id> mode active 加入。来源：配置指导 4.8 SmartGroup 配置实例。

```
configure terminal

! 1) 创建聚合组
interface smartgroup1
 exit

! 2) LACP 配置
lacp
 lacp system-priority 32768
 interface smartgroup1
  lacp mode 802.3ad
  lacp load-balance src-dst-ip
  lacp minimum-member 1
  exit
 interface gei-0/1/1/1
  smartgroup 1 mode active
  lacp timeout short
  exit
 interface gei-0/1/1/2
  smartgroup 1 mode active
  exit
 exit

! 3) 聚合口放行业务 VLAN
switchvlan-configuration
 interface smartgroup1
  switchport mode trunk
  switchport trunk vlan 10
  switchport trunk vlan 20
  exit
 exit

end
write

! 验证：show lacp / show running-config-interface smartgroup1
```

## 5. DHCP Snooping（防私接小路由）

说明：中兴关键字是 dhcp-snoop（带连字符）进入配置模式；全局与 VLAN 级均用 ip dhcp snooping enable 开启；信任口在 dhcp-snoop 模式下直接跟接口名（ip dhcp snooping trust gei-x），其余接口缺省为非信任口，私接小路由的 DHCP 应答会被丢弃。静态终端可在 VLAN 模式下手动加绑定条目。（来源：S5860-E 配置指导 3.3.4.2 命令表与 3.3.4.4.1/2/6/7 配置实例，行号 13213-13319、13749-13779、13876-13902）

```
configure terminal

! 1) 全局开启 DHCP Snooping（dhcp-snoop 模式，不是 dhcp snooping）
dhcp-snoop
 ip dhcp snooping enable

! 2) 业务 VLAN 下开启（VLAN 号按实际替换）
 vlan 10
  ip dhcp snooping enable
  exit

! 3) 上联口/合法 DHCP 服务器方向设为信任口（接口按实际替换）
 ip dhcp snooping trust gei-0/1/1/24

! 4) 可选：固定终端手动加静态绑定（MAC 点分三段式，infinite 为永久租期）
 vlan 10
  ip dhcp snooping binding 0010.9400.0001 192.168.10.50 gei-0/1/1/1 infinite
  exit
 exit

end
write

! 验证：show ip dhcp snooping configure / show ip dhcp snooping trust / show ip dhcp snooping vlan / show ip dhcp snooping database
```

## 6. IPSG IP 源防护

说明：ip-source-guard 模式下按接口开启源地址过滤，模式可选 ip-base / mac-base / mac-ip-base，vlan 参数指定生效 VLAN（1-4094，缺省 default）。S5860-E 交换机命令不带 switch 关键字（ISG 路由器才带）。依赖 DHCP Snooping 绑定表：动态终端先开 Snooping（见示例 5），静态 IP 终端需手动添加 snooping binding 条目，否则报文会被过滤。（来源：S5860-E 配置指导 3.3.4.2 步骤 48-49 及参数说明，行号 13416-13427、13567-13574）

```
configure terminal

! 前提：DHCP Snooping 已开启并建立绑定表（见示例 5）

! 接入口开启 IP+MAC 双元素过滤（接口/VLAN 按实际替换）
ip-source-guard
 ip-source-guard gei-0/1/1/1 mac-ip-base vlan 10
 ip-source-guard gei-0/1/1/2 mac-ip-base vlan 10
 exit

! 可选模式：ip-base（仅源IP）/ mac-base（仅源MAC）
! 删除：no ip-source-guard gei-0/1/1/1

end
write

! 验证：show ip dhcp snooping database（确认绑定表条目存在）/ show running-config
```

## 7. DHCP 静态绑定与排除地址

说明：排除地址在 ip pool 视图下用 exclude <起始IP> [<结束IP>]（保留不参与动态分配）；静态绑定在 ip dhcp pool 视图下用 binding <mac> <ip> <mask>（MAC 在前 IP 在后，不是 static-bind；MAC 为点分三段式）。其余 DHCP Server 三层结构同示例 3。（来源：S5860-E 配置指导 3.3.1.2 步骤 13 及参数说明，行号 11833-11836、11847-11850、11916-11923）

```
configure terminal

! 1) 地址池 + 排除地址（exclude 在 ip pool 视图，保留给静态/网络设备）
ip pool pool1
 range 192.168.10.2 192.168.10.254 255.255.255.0
 exclude 192.168.10.2 192.168.10.10
 exit

! 2) DHCP 池 + 静态绑定（binding 在 ip dhcp pool 视图，MAC 在前 IP 在后）
ip dhcp pool pool1
 ip-pool pool1
 binding 0010.9400.0001 192.168.10.2 255.255.255.0
 default-router 192.168.10.1
 dns-server 114.114.114.114
 exit

! 3) 策略与使能（同示例 3，接口/VLAN 按实际替换）
ip dhcp policy policy1 1
 dhcp-pool pool1
 exit
dhcp
 enable
 interface vlan10
  mode server
  policy policy1
  exit
 exit

end
write

! 验证：show ip local pool / show ip dhcp pool（BindNum 列为静态绑定个数）/ show ip dhcp server user
```

## 8. DHCP Option 43（AC 发现）

说明：在 ip dhcp pool 视图下用 option <code> {ascii <str> | hex <str> | ip <ip>} 下发任意选项（选项码 1-254）。手册零部署实例验证了 option 150 ip 与 option 67 ascii 写法；Option 43 为 AC 发现常用选项码，此处套用同一语法，选项码与值按实际 AC 要求替换（部分 AC 要求 ascii 或 hex 格式）。（来源：S5860-E 配置指导 3.3.1.2 步骤 14 option 命令与 1.9.2 零部署实例，行号 11861-11865、4558-4559、11936-11940）

```
configure terminal

! 1) AP 管理地址池（网段按实际替换）
ip pool pool-ap
 range 192.168.200.2 192.168.200.254 255.255.255.0
 exit

! 2) DHCP 池下发 Option 43 指向 AC（AC 地址按实际替换）
ip dhcp pool pool-ap
 ip-pool pool-ap
 default-router 192.168.200.1
 option 43 ip 192.168.100.2
 ! 或 ASCII 写法：option 43 ascii 192.168.100.2
 exit

! 3) 策略与使能（接口/VLAN 按实际替换）
ip dhcp policy policy-ap 1
 dhcp-pool pool-ap
 exit
dhcp
 enable
 interface vlan200
  mode server
  policy policy-ap
  exit
 exit

end
write

! 验证：show ip dhcp pool（OptionNum 列）/ show ip dhcp server user
```

## 9. STP 生成树

说明：中兴关键字是 spantree（不是 spanning-tree）；spantree 模式下 enable 全局开启，mode 选 sstp/rstp/mstp；MSTP 下 mst priority 设网桥优先级（须为 4096 的倍数）。接口级在 spantree 模式下 interface <port> 进入，enable 参与计算、edged-port enable 设边缘端口、bpdu-guard enable 防私接设备发 BPDU；批量边缘端口用 edged-port-batch enable <接口>。上联口不要设边缘端口。（来源：S5860-E 配置指导 4.6.2 命令表与 4.6.4.1/2 配置实例，行号 17101-17106、17107-17114、17148-17150、17200-17219、17421-17431、17481-17487）

```
configure terminal

! 1) 全局开启 STP 并选模式（sstp/rstp/mstp 按需，优先级按实际替换）
spantree
 enable
 mode mstp
 mst priority 32768 instance 0

! 2) 接终端的接入口：边缘端口 + BPDU 保护（接口按实际替换）
 interface gei-0/1/1/1
  enable
  edged-port enable
  bpdu-guard enable
  exit
 ! 批量设边缘端口可改用：edged-port-batch enable gei-0/1/1/1
 exit

end
write

! 验证：show spantree instance 0 / show spantree interface gei-0/1/1/1
```

## 10. Trunk Native VLAN（AP 管理口）

说明：接 AP 的口设 trunk，native VLAN 走 AP 管理流量（untagged，AP 默认不带 tag 获取管理地址），业务 VLAN tagged 透传。switchport trunk vlan 支持逗号列表与范围（手册实例：switchport trunk vlan 4001,1-1000）；native vlan 须与 trunk vlan 放行配合设置，指定 VLAN 的 MAC 学习才生效。管理 VLAN 网关在 interface vlan<N> 上（见示例 1）。（来源：S5860-E 配置指导 4.2.2 步骤 3/5/7，行号 16283-16301；列表写法见 19777；native 与 trunk 配合说明见 18837）

```
configure terminal

! 1) AP 上联口：管理 VLAN 100 为 native，业务 VLAN 200 tagged（VLAN/接口按实际替换）
switchvlan-configuration
 interface gei-0/1/1/24
  switchport mode trunk
  switchport trunk vlan 200,100
  switchport trunk native vlan 100
  exit
 exit

! 2) 管理 VLAN 网关（地址按实际替换）
interface vlan100
 ip address 192.168.100.1 255.255.255.0
 exit

end
write

! 验证：show running-config switchvlan / show vlan（switchvlan 模式下）
```

## 11. SNMPv3 与 Trap

说明：S5860-E 缺省 v1/v2c/v3 全部 disable，须先 snmp-server version v3 enable；视图用 snmp-server view <名> <OID> included（注意是 included 不是 include）；组用 snmp-server group <组> v3 {auth|noauth|priv} read <视图>，用户用 snmp-server user <用户> <组> v3 auth {md5|sha} <认证口令> [priv {des56|aes128} <加密口令>]（命令表支持 des56/aes128，此处按审计口径用 md5+des56）；Trap 目的主机用 snmp-server host <ip> trap version 3 priv <用户>（关键字是 trap 不是 traps，v3 时末尾参数为用户名），配合 snmp-server enable trap 开启上报。手册实例为 auth 级别（group group1 v3 auth read AllView write AllView / user 123 group1 v3 auth md5 123456），priv 写法出自命令表步骤 8/12。（来源：S5860-E 配置指导 1.3.1.2 命令表步骤 8/9/12/13/19 与 1.3.1.4 配置实例，行号 2062-2133、2406-2408、2415）密码/地址按实际替换。

```
configure terminal

! 1) 开启 v3 版本（缺省 disable）
snmp-server version v3 enable

! 2) 视图（included 关键字；AllView 为手册缺省视图名）
snmp-server view AllView 1.3.6.1 included

! 3) v3 组（priv 认证+加密）与用户（auth md5 + priv des56）
snmp-server group group1 v3 priv read AllView
snmp-server user monitor_ro group1 v3 auth md5 Snmp@Auth123 priv des56 Snmp@Priv123

! 4) Trap 目的主机（trap 关键字，version 3 priv 后跟用户名）+ 开启上报
snmp-server host 10.10.10.2 trap version 3 priv monitor_ro
snmp-server enable trap

end
write

! 验证：show snmp / show snmp user / show snmp config / show running-config snmp
! 注：可选 snmp-server access-list ipv4 <ACL名> 限制网管来源；只认证不加密用 auth 级别（去掉 priv 段）
```

## 12. NTP 客户端

说明：S5860-E 用 ntp enable 开启 NTP 功能；ntp server <ip> priority <n> 指定服务器（IP 和 priority 为必配项，每台服务器优先级须不同，手册实例用 priority 1）；源地址用 ntp source ipv4 <IP>（不是接口名，只对客户端有效）。提取文本中 ntpenable/ntpserver 为 PDF 空格丢失，实际命令带空格。（来源：S5860-E 配置指导 1.7.2 命令表与 1.7.4 配置实例，行号 4030-4043、4095、4163-4175）服务器/源地址按实际替换。

```
configure terminal

ntp enable
ntp server 192.168.5.93 priority 1
ntp source ipv4 192.168.10.1

end
write

! 验证：show ntp status（Clock is synchronized 表示已同步）/ show running-config ntp
! 注：可配多台服务器不同 priority 做主备；认证用 ntp authenticate + ntp trusted-key（客户端四条验证命令须全配，密钥命令以设备 ? 核实）
```

## 13. Syslog 日志主机

说明：S5860-E 日志上报用 syslog / syslog-server 命令族（不是 Cisco 的 logging server）：logging on 为告警总开关；syslog level <级别> 设上报 SYSLOG 服务器的级别（取值 1-8，缺省 notifications，手册实例用 warnings）；syslog-server host <ip> 指定服务器（可选 fport/lport，缺省 514）；syslog-server facility 设上报源（缺省 local0）；syslog-server source ipv4 <IP> 设源地址。（来源：S5860-E 配置指导 1.3.3.2 命令表、1.3.3.4 配置实例、1.3.5.2 告警模块 logging on，行号 2590-2603、2652-2656、2815）地址/级别按实际替换。

```
configure terminal

! 1) 告警总开关
logging on

! 2) 上报级别（手册实例 warnings；缺省 notifications，按需调整）
syslog level warnings

! 3) SYSLOG 服务器（缺省端口 514，可加 fport/lport）
syslog-server host 10.10.10.2
syslog-server facility local0
syslog-server source ipv4 192.168.10.1

end
write

! 验证：show logging configuration / show running-config | include syslog
! 注：上报日志类型缺省含 alarmlog/cmdlog/debugmsg 等，可在 host 后指定；时间显示方式 logging timestamps datetime
```

## 14. OSPF 基本配置

说明：S5860-E 的 OSPF 宣告在 area 子模式下用 network <网段> <反掩码>（不是 Cisco 式 network ... area）；router ospf <进程号> 进入 OSPF 模式，router-id 建议手工指定（推荐 loopback 地址）；三层网关在 interface vlan<N> 上。同链路两端 area 必须一致。（来源：S5860-E 配置指导 2.3.2 配置 OSPF 基本功能命令表与配置实例，行号 5712-5752）网段/进程号按实际替换。

```
configure terminal

! 1) 三层互联 VLAN 接口（地址按实际替换）
interface vlan10
 ip address 30.0.0.1 255.255.255.252
 exit

! 2) （可选）loopback 作 router-id
interface loopback1
 ip address 1.1.1.2 255.255.255.255
 exit

! 3) OSPF 进程 + area 子模式 network 反掩码宣告
router ospf 10
 router-id 1.1.1.2
 area 0
  network 30.0.0.0 0.0.0.3
  network 1.1.1.2 0.0.0.0
  exit
 exit

end
write

! 验证：show ip ospf / show ip protocol routing / show ip ospf neighbor
! 注：修改 router-id 后需 clear ip ospf process <进程号> 重启进程生效
```

## 15. ACL 接口过滤

说明：S5860-E 用 ipv4-access-list <名> 建 ACL（名称最长 31 字符），rule <序号> {permit|deny} 定义规则（扩展规则可匹配协议/源目地址反掩码/端口 eq telnet 等）；末尾隐含 deny，须显式配 rule 20 permit any 放行其余流量；绑定用全局命令 ipv4-access-group interface <口> {ingress|egress} <ACL名>（不是接口下 ip access-group）。（来源：S5860-E 配置指导 9.1.2 命令表与 9.1.4 ACL 配置实例，行号 31623-31649、32067-32071）地址/接口按实际替换。

```
configure terminal

! 1) ACL：拒绝 PC2（10.20.30.20）Telnet 到服务器（30.20.10.1），其余放行
ipv4-access-list test
 rule 10 deny tcp 10.20.30.20 0.0.0.0 30.20.10.1 0.0.0.0 eq telnet
 rule 20 permit any
 exit

! 2) 绑定到接口入方向（也可绑对端出方向 egress）
ipv4-access-group interface gei-0/1/1/1 ingress test

end
write

! 验证：show ipv4-access-lists name test / show ipv4-access-groups
! 注：标准规则只匹配源地址（rule 1 permit 192.168.0.0 0.0.0.255）；解绑 no ipv4-access-group interface gei-0/1/1/1 ingress
```

## 16. VRRP 网关备份（对称双组）

说明：S5860-E 的 VRRP 不在 SVI 接口下配，而是全局 vrrp 模式 → interface vlan<N> 进入 VRRP 接口模式 → vrrp <vrid> ipv4 <虚IP>；虚 IP 与某设备接口 IP 相同时该设备为 IP Owner（优先级自动 255 成为 Master）；两台设备互为主备可配两个组（对称 VRRP），不同 PC 网关指向不同虚 IP 实现负载分担；虚 IP 与接口 IP 不同时用 vrrp <vrid> priority <1-254> 指定主备（缺省 100），可 vrrp <vrid> track interface <上行口> 跟踪上行链路（口 down 优先级默认减 10）。（来源：S5860-E 配置指导 10.2.2 命令表步骤 3/4/8 与 10.2.4.2 对称 VRRP 实例，行号 36268-36307、36862-36881）VLAN/地址按实际替换。

```
! ===== S1（组1 的 Owner，组2 的 Backup）=====
configure terminal
interface vlan30
 ip address 10.0.0.1 255.255.0.0
 exit
vrrp
 interface vlan30
  vrrp 1 ipv4 10.0.0.1
  vrrp 2 ipv4 10.0.0.2
  exit
 exit
end
write

! ===== S2（组2 的 Owner，组1 的 Backup）=====
configure terminal
interface vlan30
 ip address 10.0.0.2 255.255.0.0
 exit
vrrp
 interface vlan30
  vrrp 1 ipv4 10.0.0.1
  vrrp 2 ipv4 10.0.0.2
  exit
 exit
end
write

! 可选：虚 IP 非接口 IP 时用 priority 指定主备，并跟踪上行口
! vrrp
!  interface vlan30
!   vrrp 1 ipv4 10.0.0.254
!   vrrp 1 priority 120
!   vrrp 1 track interface gei-0/1/1/24
!   exit
!  exit

! 验证：show vrrp ipv4 brief / show vrrp interface vlan30 vrid 1
! 注：PC 网关分别指向两组虚 IP；抢占缺省开启（vrrp <vrid> preempt delay <秒> 可调）
```

## 17. 端口镜像（span session）

说明：S5860-E 端口镜像用 span session <会话号>（范围 1-4）进入会话模式，default destination interface <口> 指定目的口（接监控服务器），再全局用 span apply session <号> source interface <口> direction {both|rx|tx} 绑定源口与方向（both 双向/rx 入/tx 出）。不是 Cisco 的 monitor session 写法。（来源：S5860-E 配置指导 1.3.4.2 命令表与 1.3.4.4 配置实例，行号 2706-2743、2783-2786）接口/会话号按实际替换。

```
configure terminal

! 1) 创建镜像会话，目的口 gei-0/1/1/1 接流量分析工作站
span session 1
 default destination interface gei-0/1/1/1
 exit

! 2) 绑定源口 gei-0/1/1/2 的入方向流量（双向改 both）
span apply session 1 source interface gei-0/1/1/2 direction rx

end
write

! 验证：show span session all / show running-config span-session
! 注：多个源口可重复 span apply 绑定到同一会话；删除 no span session 1
```

## 18. Web 管理（TODO：手册未收录）

说明：TODO。S5860-E 配置指导（V3.07.04）提取文本中未找到设备 Web 网管的 http/https 开启命令；手册中的 web-server / web-server-group 命令族（9.11 Portal 章节，行号 35233-35469）是配置 Portal 认证服务器参数（source-ip/server-ip/url/version），不是设备自身 Web 管理，不可混用。如需 Web 管理，请在设备上用 ? 核实是否支持 http server enable / web 管理相关命令后再补入本示例。

```
! TODO：手册未收录设备 Web 管理命令，待设备 ? 核实后补充
! 注意：web-server 1 / server-ip / url http://... 是 Portal 认证服务器配置，不是设备网管开关
```

> AI生成