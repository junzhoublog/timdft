# 中兴 ZXROS 路由器参考示例库（ZXWT ISG 系列）

> 来源：厂商命令大全《ZXWT ISG系列路由器配置指导》提取。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换。

**本厂商语法要求**：configure terminal 进入、exit 退出当前视图、end 退回特权模式；接口命名 gei-0/1（连字符）；write 保存；show running-config 查看；注释用 !。提示符格式 ZXWT(config)#。用户管理走 system-user 三层绑定（与 S5860-E 交换机一致），无 Cisco 式 username/line vty/login local/transport input 命令。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | DHCP 服务器配置 |
| 2 | SmartGroup 链路聚合（LACP） |
| 3 | VLAN 与接口配置 |
| 4 | SSH 登录配置 |
| 5 | SNMPv3 配置 |
| 6 | NTP 客户端 |
| 7 | Syslog 日志主机 |
| 8 | OSPF 多区域配置 |
| 9 | NAT Easy IP（CGN 体系复用出接口） |
| 10 | ACL 接口过滤 |
| 11 | BGP 基础（EBGP/IBGP 邻居） |
| 12 | GRE 隧道（gre_tunnel + gre-config） |
| 13 | IPSec site-to-site VPN（IKE 预共享） |
| 14 | 静态路由与浮动备份 |
| 15 | PPPoE 拨号（SDC + virtual_template） |

## 1. DHCP 服务器配置

说明：中兴 DHCP 分三层：ip pool（地址池）→ ip dhcp pool（DHCP池绑定）→ dhcp（使能+接口绑定）。来源：ISG配置指导03 第4.8.5节。

```
configure terminal

! 1) 三层 VLAN 接口
interface vlan1
 ip address 172.17.0.1 255.255.255.0
 exit

! 2) IP 地址池
ip pool zxwt
 range 172.17.0.2 172.17.0.254 255.255.255.0
 exit

! 3) DHCP 池绑定
ip dhcp pool zxwt
 ip-pool zxwt
 default-router 172.17.0.1
 dns-server 114.114.114.114 223.5.5.5
 exit

! 4) DHCP 策略
ip dhcp policy zxwt 1
 dhcp-pool zxwt
 exit

! 5) DHCP 使能与接口绑定
dhcp
 enable
 interface vlan1
  mode server
  policy zxwt
  exit
 exit

end
write

! 验证：show ip dhcp server user / show ip dhcp pool
```

## 2. SmartGroup 链路聚合（LACP）

说明：中兴聚合口叫 SmartGroup；先建 smartgroup1 接口，再进 lacp 模式配聚合方式/负载分担/最小成员数，成员口必须在 lacp 模式下用 interface gei-x/x 进入后以 smartgroup <id> mode active 加入（不是在全局接口下直接 smartgroup）。ISG 负载分担方式为 per-packet/per-destination（缺省 per-destination）。来源：ISG配置指导01 第2.6.2节 / 03 第4.13节。

```
configure terminal

! 1) 创建聚合组（组号范围：01 为 1~64，03 二层 SmartGroup 为 1~16）
interface smartgroup1
 exit

! 2) LACP 配置
lacp
 lacp system-priority 32768
 interface smartgroup1
  lacp mode 802.3ad
  lacp load-balance per-destination
  lacp minimum-member 2
  exit
! 3) 成员口加入聚合组（lacp 模式下；active 主动协商，对端可 passive）
 interface gei-0/1
  smartgroup 1 mode active
  lacp timeout short
  exit
 interface gei-0/2
  smartgroup 1 mode active
  lacp timeout short
  exit
 exit

end
write

! 验证：show lacp 1 internal / show lacp 1 neighbors
```

## 3. VLAN 与接口配置

说明：ISG 路由器物理口缺省为三层口，作二层交换口使用前需先在接口下 switch attribute enable 切换（交互确认，输入 y）。VLAN 创建与端口 VLAN 配置均在 switchvlan-configuration 模式下：vlan <id> 建 VLAN，interface gei-x/x 进入端口后配 switchport mode/access/trunk。三层网关在 interface vlan<N> 上。来源：ISG配置指导03 第4.2.1/4.2.2节。

```
configure terminal

! 1) 物理口切换为二层（交互确认 Would you change the L2/L3 attribute of the interface?[yes/no]: 输入 y）
interface gei-0/1
 switch attribute enable
y
 exit
interface gei-0/24
 switch attribute enable
y
 exit

! 2) 创建 VLAN 并配置端口 VLAN（均在 switchvlan-configuration 模式下）
switchvlan-configuration
 vlan 10
  exit
 vlan 20
  exit
 interface gei-0/1
  switchport mode access
  switchport access vlan 10
  exit
 interface gei-0/24
  switchport mode trunk
  switchport trunk vlan 10,20
  exit
 exit

! 3) 三层 VLAN 接口
interface vlan10
 ip address 192.168.10.1 255.255.255.0
 exit

end
write

! 验证：show vlan / show running-config switchvlan
```

## 4. SSH 登录配置

说明：ISG 用户管理走 system-user + 认证/授权模板 + AAA 模板三层绑定（与 S5860-E 交换机一致）；SSH 服务用 ssh server enable 开启。无 Cisco 式 username/line vty/login local/transport input 命令。来源：ISG配置指导01 第1.1.3节（SSH）/ 第1.5节（用户管理，本地认证示例见1.5.5）。

```
configure terminal

! 1) 开启 SSH 服务（可选指定监听端口：ssh server enable listen 49152）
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
 aaa-authorization-type local
 exit

! 4) 可选：限制 SSH 来源网段（绑定 IPv4 ACL）
! ipv4-access-list MGMT-ACL
!  rule permit tcp 192.168.10.0 0.0.0.255 any
!  exit
! ssh server access-class ipv4 MGMT-ACL

end
write

! 验证：show ssh / show users / show running-config adm-mgr
```

## 5. SNMPv3 配置

说明：ISG SNMPv3 需先 snmp-server version v3 enable 开启 v3 版本（缺省 disable）；用户加密算法仅支持 des56（手册无 aes）；TRAP 关键字为 trap（不是 traps），snmp-server enable trap 开启告警上报。来源：ISG配置指导01 第1.7.1节。

```
configure terminal

snmp-server version v3 enable
snmp-server view AllView internet included
snmp-server group ro-group v3 priv read AllView
snmp-server user monitor_ro ro-group v3 auth sha Snmp@Auth123 priv des56 Snmp@Priv123
snmp-server host 10.10.10.2 trap version 3 priv monitor_ro
snmp-server enable trap

end
write

! 验证：show snmp / show snmp user / show running-config snmp
```

## 6. NTP 客户端

说明：ISG NTP 需先 ntp enable 开启；ntp server 必须带 priority（必配项）；源地址用 ntp source ipv4 <IP>（不是接口名）；认证密钥用 md5 clear <明文>；开启认证时 server 需指定 key。来源：ISG配置指导01 第1.10.1/1.10.2节。

```
configure terminal

! TODO：clock timezone 具体语法手册提取文本未给出，需设备上 clock timezone ? 核实后再配（时区名与偏移量）
ntp enable
ntp server 10.10.10.1 priority 1 key 1
ntp source ipv4 192.168.10.1
ntp authenticate
ntp authentication-key 1 md5 clear Ntp@Key123
ntp trusted-key 1

end
write

! 验证：show ntp status / show clock / show running-config ntp
```

## 7. Syslog 日志主机

说明：ISG 日志上报用 syslog / syslog-server 命令族（不是 Cisco 的 logging server/facility/trap/source-interface/buffered）。logging on 为告警总开关，logging level 设记录级别，logging buffer 设缓冲区大小（单位KB，100~1000）；syslog level 设上报 SYSLOG 服务器的级别，syslog-server host 指定服务器，facility 设上报源，source 设源地址。来源：ISG配置指导01 第1.8.1节（告警）/ 第1.9.1节（SYSLOG）。

```
configure terminal

logging on
logging level informational
logging buffer 200
syslog level informational
syslog-server facility local5
syslog-server host 10.10.10.2
syslog-server source ipv4 192.168.10.1

end
write

! 验证：show logging configuration / show running-config alarm
```

## 8. OSPF 多区域配置

说明：ISG OSPF 宣告在 area 子模式下用 network（反掩码），不是 Cisco 式 network ... area。router-id 建议手动指定。来源：ISG配置指导02 第2.2节 / 03 第3.1节，测试4手册验证通过。

```
configure terminal

router ospf 1
 router-id 192.168.1.1
 area 0
  network 202.100.1.0 0.0.0.3
  exit
 area 1
  network 192.168.1.0 0.0.0.255
  exit
 exit

end
write

! 验证：show ip ospf neighbor / show ip route ospf / show running-config ospf
```

## 9. NAT Easy IP（CGN 体系复用出接口）

说明：ISG 不存在 Cisco 式 ip nat inside source / ip nat outside / overload。NAT 走 CGN 体系：cgn-pool 地址池（mode pat 复用）→ section 绑定出接口 → domain 域动态规则 → subscriber 绑定内网口。来源：ISG配置指导03 第3.2.4节"复用出接口NAT44"，测试4手册验证通过。

```
configure terminal

! 1) ACL 匹配内网流量
ipv4-access-list NAT-LAN
 rule 10 permit 192.168.1.0 0.0.0.255
 exit

! 2) CGN 地址池（复用出接口 IP）
cgn
 cgn-pool EASYIP poolid 1 mode pat
  section 1 interface gei-0/1
  exit

 ! 3) 域动态 NAT 规则（域类型按产品形态，手册实例用 sr ipv4-issued）
 domain 1 1 type sr ipv4-issued
  dynamic source rule-id 1 ipv4-list NAT-LAN permit pool EASYIP
  exit

 ! 4) 用户绑定内网口
 subscriber ipv4 public subscriber-id 1 nat-domain 1
  interface gei-0/2
  exit
 exit

end
write

! 验证：show cgn pool / show cgn domain / show cgn subscriber
! 注意：domain type 按产品形态（sr/standalone）需现场核对；动态规则+接口复用池组合建议实验环境验证
```

## 10. ACL 接口过滤

说明：ISG 用 ipv4-access-list <名> 建 ACL（名称最长 31 字符），rule <序号> {permit|deny} 定义规则；末尾隐含 deny，须显式配 rule 20 permit any 放行其余流量；绑定用全局命令 ipv4-access-group interface <口> {ingress|egress} <ACL名>。注意 ISG 扩展规则的端口匹配位置与 S5860-E 不同：eq telnet 紧跟源地址之后、目的地址之前（手册实例：rule 10 deny tcp 10.20.30.20 0.0.0.0 eq telnet 30.20.10.1 0.0.0.0）。（来源：ISG配置指导03 第1.4.3节 ACL 配置实例，行号 932-939）地址/接口按实际替换。

```
configure terminal

! 1) ACL：拒绝 PC2（10.20.30.20）Telnet 到服务器（30.20.10.1），其余放行
ipv4-access-list test
 rule 10 deny tcp 10.20.30.20 0.0.0.0 eq telnet 30.20.10.1 0.0.0.0
 rule 20 permit any
 exit

! 2) 绑定到接口入方向（也可绑对端出方向 egress）
ipv4-access-group interface gei-1/1 ingress test

end
write

! 验证：show ipv4-access-lists name test / show ipv4-access-groups
! 注：标准规则只匹配源地址（rule 1 permit 10.10.0.0 0.0.0.255）；感兴趣流也用同一 ACL 体系（见示例 13）
```

## 11. BGP 基础（EBGP/IBGP 邻居）

说明：ISG 用 router bgp <AS号> 进入 BGP 模式，neighbor <ip> remote-as <对端AS> 建邻（同 AS 为 IBGP、异 AS 为 EBGP）；network <网段> <正掩码> 宣告路由（注意是正掩码不是反掩码）；直连接口建邻无需额外参数，非直连/环回口建邻需核实 update-source/ebgp-multihop 支持情况（手册本实例为直连建邻）。（来源：ISG配置指导03 第1.6.6节 BGP 路由策略配置实例的建邻与宣告部分，行号 2226-2263）AS/地址/网段按实际替换。

```
! ===== R1（AS 1011，与 R2 建 EBGP）=====
configure terminal
interface gei-3/2
 no shutdown
 ip address 131.4.1.1 255.255.255.0
 exit
router bgp 1011
 neighbor 131.4.1.2 remote-as 200
 network 7.7.7.0 255.255.255.0
 network 8.8.8.0 255.255.255.0
 exit
end
write

! ===== R2（AS 200，与 R1 建 EBGP、与 R3 建 IBGP）=====
configure terminal
interface gei-3/1
 no shutdown
 ip address 131.4.1.2 255.255.255.0
 exit
interface gei-3/2
 no shutdown
 ip address 131.4.2.2 255.255.255.0
 exit
router bgp 200
 neighbor 131.4.1.1 remote-as 1011
 neighbor 131.4.2.1 remote-as 200
 exit
end
write

! ===== R3（AS 200，与 R2 建 IBGP）=====
configure terminal
interface gei-3/2
 no shutdown
 ip address 131.4.2.1 255.255.255.0
 exit
router bgp 200
 neighbor 131.4.2.2 remote-as 200
 exit
end
write

! 验证：show ip bgp summary / show ip bgp route
! 注：宣告的网段须本地路由表中存在；路由策略用 neighbor <ip> route-map <名> {in|out}
```

## 12. GRE 隧道（gre_tunnel + gre-config）

说明：ISG 的 GRE 隧道接口名是 gre_tunnel<N>（范围 1-4000，不是 Cisco 式 interface tunnel N）：先全局 interface gre_tunnel1 配隧道 IP，再进 gre-config 模式 → interface gre_tunnel1 配 tunnel mode ip（GRE over IPv4）、tunnel source ipv4 <本端公网IP>（也可 tunnel source interface <口>）、tunnel destination ipv4 <对端公网IP>；两端源/目互换，隧道网段互通后内网路由指向隧道。可选 tunnel keepalive 保活、tunnel key 校验。（来源：ISG配置指导02 第2.5.1节命令表与 2.5.3节 IPv4 GRE 配置实例，行号 14903-14951、15056-15085）地址按实际替换。

```
! ===== R1（本端公网 100.0.0.1，对端 200.0.0.1）=====
configure terminal
interface gei-1/1
 no shutdown
 ip address 100.0.0.1 255.255.255.0
 exit
interface gre_tunnel1
 ip address 11.0.0.1 255.255.255.0
 exit
gre-config
 interface gre_tunnel1
  tunnel mode ip
  tunnel source ipv4 100.0.0.1
  tunnel destination ipv4 200.0.0.1
  exit
 exit
end
write

! ===== R2（本端公网 200.0.0.1，对端 100.0.0.1）=====
configure terminal
interface gei-2/1
 no shutdown
 ip address 200.0.0.1 255.255.255.0
 exit
interface gre_tunnel1
 ip address 11.0.0.2 255.255.255.0
 exit
gre-config
 interface gre_tunnel1
  tunnel mode ip
  tunnel source ipv4 200.0.0.1
  tunnel destination ipv4 100.0.0.1
  exit
 exit
end
write

! 验证：show ip interface gre_tunnel1 / show running-config-interface gre_tunnel1 / ping 11.0.0.2
! 注：两端公网地址须路由可达；内网互访路由下一跳指向 gre_tunnel1（见示例 14）
```

## 13. IPSec site-to-site VPN（IKE 预共享）

说明：ISG 无 Cisco 式 crypto map，体系为：感兴趣流 ACL → isakmp enable + isakmp policy（authentication pre-share / encryption / group / hash）→ isakmp pre-shared key ipv4-address <对端> netmask <掩码> 下 key <密钥> → isakmp exchange-mode main 指定主模式 → crypto ipsec transform-set 转码集（algorithm 可选 ah/esp 系列）→ crypto ipsec static-profile（set transform-set + match acl <名> v4）→ ipsec-config 模式下 interface ipsec_tunnel<N> 配 tunnel local/remote ipv4-address 并绑 ipsec-profile；对端网段路由指向 ipsec_tunnel。两端策略/密钥/转码集须一致。（来源：ISG配置指导02 第2.6.8节 IPSec IKE 协商站点到站点 VPN 配置实例，行号 15903-15979；命令表 2.6.2-2.6.4）地址/密钥按实际替换。

```
! ===== R1（本端公网 11.1.1.1，内网 10.1.1.2；对端公网 11.1.1.2，内网 30.1.1.2）=====
configure terminal

! 1) 感兴趣流（本端内网→对端内网）
ipv4-access-list 1
 rule 1 permit ip 10.1.1.2 0.0.0.0 30.1.1.2 0.0.0.0
 exit

! 2) IKE 阶段1：策略 + 预共享密钥 + 主模式
isakmp enable
isakmp policy 1
 authentication pre-share
 encryption aes-128
 group 2
 hash md5
 exit
isakmp pre-shared key ipv4-address 11.1.1.2 netmask 255.255.255.255
 key Vpn@Key123
 exit
isakmp exchange-mode main ipv4-address 11.1.1.2 netmask 255.255.255.255

! 3) 转码集 + 静态 profile（手册实例用 ah-md5-hmac；需加密改 esp 系列如 esp-sha-hmac）
crypto ipsec transform-set 1
 algorithm ah-md5-hmac
 exit
crypto ipsec static-profile 1
 set transform-set 1
 match acl 1 v4
 exit

! 4) IPSec 隧道接口（ipsec-config 模式）
ipsec-config
 interface ipsec_tunnel1
  tunnel local ipv4-address 11.1.1.1
  tunnel remote ipv4-address 11.1.1.2
  ipsec-profile 1
  exit
 exit

! 5) 对端内网路由指向隧道
ip route 30.1.1.2 255.255.255.255 ipsec_tunnel1

end
write

! ===== R2 镜像配置：感兴趣流源目互换、isakmp 密钥/交换模式指向 11.1.1.1、
!      tunnel local 11.1.1.2 / remote 11.1.1.1、路由 ip route 10.1.1.2 255.255.255.255 ipsec_tunnel1 =====

! 验证：show isakmp sa / show crypto ipsec sa nego
! 注：手册实例为 AH 认证（不加密），需加密时转码集用 esp 算法并两端一致；DPD 用 isakmp keepalive
```

## 14. 静态路由与浮动备份

说明：ISG 用 ip route <网段> <掩码> <下一跳> [管理距离]；管理距离缺省 1（范围 1-255），值越小越优先，同目的多条路由时距离大的作浮动备份；以太口作出接口必须同时指定下一跳（ip route x x gei-0/2 <下一跳>），点到点口可只指出接口；缺省路由 ip route 0.0.0.0 0.0.0.0 <网关>。（来源：ISG配置指导01 第4.2.1/4.2.2节，行号 12517-12608；浮动路由实例见配置指导03 第1.6.3节行号 1924-1927；缺省路由见配置指导03 第1.6.8节行号 2636）网段/下一跳按实际替换。

```
configure terminal

! 1) 明细路由（下一跳直连）
ip route 10.9.1.0 255.255.255.0 10.6.1.18

! 2) 缺省路由指向运营商网关
ip route 0.0.0.0 0.0.0.0 100.1.1.1

! 3) 浮动备份：同目的两条路由，管理距离小的优选（主 3 备 4）
ip route 3.3.3.0 255.255.255.0 gei-1/6 30.0.0.6 3
ip route 3.3.3.0 255.255.255.0 loopback1 4

! 4) 出接口+下一跳写法（以太口必须带下一跳）
! ip route 10.9.1.0 255.255.255.0 gei-0/2 10.6.1.18

end
write

! 验证：show ip protocol routing / show ip forwarding route / show running-config static
! 注：非直连下一跳会递归迭代解析，须保证到该下一跳的路由存在；黑洞路由用 null1 作下一跳
```

## 15. PPPoE 拨号（SDC + virtual_template）

说明：ISG 的 PPPoE Client 走 SDC 拨号体系（不是 Cisco 式 pppoe-client dial-pool-number）：全局建 dialer 口与 virtual_template 口（VT 必须 mode ppp 封装）；ppp 模式下进 VT 配认证（PAP：ppp pap sent-username <账号> password <密码>；CHAP：ppp chap hostname / ppp chap password）；sdc 模式下 virtual-template inter <VT> 绑定拨号物理口，dialer interface <dialer口> 下 member priority low <VT> 关联并 manual open 手动拨号（也可 acl <名> 触发拨号或 spy 监听主链路备份拨号）。（来源：ISG配置指导01 第3.6.1节命令表与 3.6.3节 SDC 手动拨号配置实例，行号 11500-11558、11695-11717）账号/密码/接口按实际替换。

```
configure terminal

! 1) 拨号物理口（不配 IP，仅开启）
interface gei-1/1
 no shutdown
 exit

! 2) dialer 口与 VT 口（VT 必须封装 PPP）
interface dialer1
 exit
interface virtual_template1
 mode ppp
 exit

! 3) PPP 认证（手册实例用 PAP；CHAP 改用 ppp chap hostname/password）
ppp
 interface virtual_template1
  ppp pap sent-username isg password 123
  exit
 exit

! 4) SDC：VT 绑物理口，dialer 绑 VT 并开启手动拨号
sdc
 virtual-template inter virtual_template1
  bind interface gei-1/1
  exit
 dialer interface dialer1
  member priority low virtual_template1
  manual open
  exit
 exit

end
write

! 验证：show sdc dialer（CONNECTED 表示拨号成功）
! 注：按需拨号备份用 spy 监听主链路接口状态/流量；ACL 触发拨号在 dialer 下配 acl <名>；
!      拨号成功后地址协商与内网 NAT/默认路由按实际组网补充（手册本实例未包含，以设备 ? 核实）
```

> AI生成