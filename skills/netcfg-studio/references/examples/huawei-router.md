# 华为 AR 系列路由器参考示例库（AR6120 / AR6140 / AR2200 等，VRP）

> 来源：V1.0 现网实战示例 + 厂商命令大全（AR 系列与 S 系列交换机同属 VRP，语法基本一致，NAT/路由功能更丰富）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、interface GigabitEthernet0/0/1、display 查看、save 保存；注释用 #；除非必须要 quit，尽量减少 quit；按 y 确认的行单独一行且 y 前面不能有空格。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 开启 SSH 登录 |
| 2 | DHCP 服务器 |
| 3 | NAT 配置（Easy IP 出方向 + NAT Server 映射） |
| 4 | OSPF |
| 5 | 静态路由 |
| 6 | ACL 与接口过滤 |
| 7 | NAT 地址池方式（NAPT，多公网地址） |
| 8 | NAT Outbound + NAT Static 对外提供 WWW 服务 |
| 9 | OSPF 多区域（三区域，ABR 互联） |
| 10 | BGP 基本功能（EBGP + IBGP） |
| 11 | GRE 隧道 + 静态路由（私网穿越公网互通） |
| 12 | IPSec VPN（IKE 协商，预共享密钥） |
| 13 | SNMPv3（认证+加密+ACL 限制） |
| 14 | NTP 客户端（单播服务器/客户端+认证） |
| 15 | Syslog 日志主机 |
| 16 | PPPoE 拨号（Dialer 口+CHAP） |
| 17 | 策略路由（接口 PBR + 本地 PBR） |

## 1. 开启 SSH 登录

说明：AR 路由器多为 V200 版本，local-user 权限用 privilege level 15。
（手册核实修正·AR 差异）AR 设置 SSH 缺省认证方式用 `ssh user default-authentication-type password`，而非交换机的 `ssh authentication-type default password`（后者仅见于 S 交换机/ME60/NE40E/防火墙）。AR 手册 SSH 登录示例通常先 `rsa local-key-pair create` 生成本地密钥对。AR V200 指定源接口用 `ssh server-source -i <接口>`（或 -a <IP>）；正例不默认添加源接口命令。

```
system-view
stelnet server enable
ssh client first-time enable
ssh user default-authentication-type password
ssh user huawei
ssh user huawei authentication-type password
ssh user huawei service-type stelnet

aaa
local-user huawei password irreversible-cipher Admin@123
local-user huawei service-type ssh terminal
local-user huawei privilege level 15
quit
user-interface vty 0 4
authentication-mode aaa
protocol inbound ssh
quit

return
save

# 验证：display ssh server status / display ssh user-information
```

## 2. DHCP 服务器

说明：AR 用全局地址池 ip pool + 接口 dhcp select global；也支持接口地址池 dhcp select interface（网关即接口地址）。

```
system-view
dhcp enable

# 1) 内网网关接口
interface GigabitEthernet0/0/1
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 全局地址池
ip pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 excluded-ip-address 192.168.10.1 192.168.10.20
 lease day 3 hour 0 minute 0
quit
interface GigabitEthernet0/0/1
 dhcp select global
quit

return
save

# 验证：display ip pool / display dhcp server statistics
```

## 3. NAT 配置（Easy IP 出方向 + NAT Server 映射）

说明：AR 的 NAT 配在出接口上；nat outbound 绑定 ACL 做源 NAT，nat server 做内网服务器端口映射。这是路由器比交换机丰富的部分。

```
system-view

# 1) 允许做 NAT 的内网网段
acl number 3000
 rule 5 permit ip source 192.168.10.0 0.0.0.255
quit

# 2) WAN 出接口：Easy IP（复用出接口地址）
interface GigabitEthernet0/0/0
 ip address 202.100.1.10 255.255.255.252
 nat outbound 3000
quit

# 3) NAT Server：公网 8080 映射到内网服务器 80
interface GigabitEthernet0/0/0
 nat server protocol tcp global current-interface 8080 inside 192.168.10.100 80
quit

return
save

# 验证：display nat outbound / display nat server
```

## 4. OSPF

说明：AR 的 OSPF 进程下用 area + network 宣告网段（反掩码）；router-id 建议手工指定。

```
system-view
ospf 1 router-id 1.1.1.1
 area 0.0.0.0
  network 192.168.10.0 0.0.0.255
  network 10.0.0.0 0.0.0.3
 quit
quit

return
save

# 验证：display ospf peer brief / display ospf routing
```

## 5. 静态路由

说明：缺省路由指向运营商网关；明细路由可带 preference 做浮动备份（值越大优先级越低）。

```
system-view

# 1) 缺省路由
ip route-static 0.0.0.0 0.0.0.0 202.100.1.9

# 2) 明细路由（示例：到分支网段）
ip route-static 172.16.20.0 255.255.255.0 10.0.0.2

# 3) 浮动备份路由（主路由失效时生效）
ip route-static 172.16.20.0 255.255.255.0 10.0.0.6 preference 100

return
save

# 验证：display ip routing-table
```

## 6. ACL 与接口过滤

说明：基本 ACL 2000-2999 只匹配源地址；高级 ACL 3000-3999 可匹配协议/端口；traffic-filter 挂接口方向。

```
system-view

# 1) 基本 ACL：仅允许管理网段
acl number 2000
 rule 5 permit source 10.10.0.0 0.0.255.255
 rule 10 deny
quit

# 2) 高级 ACL：禁止内网某网段访问外网 80 端口
acl number 3001
 rule 5 deny tcp source 192.168.20.0 0.0.0.255 destination-port eq 80
 rule 10 permit ip
quit

# 3) 接口入方向过滤
interface GigabitEthernet0/0/1
 traffic-filter inbound acl 3001
quit

return
save

# 验证：display acl 3001 / display traffic-filter applied-record
```

## 7. NAT 地址池方式（NAPT，多公网地址）

说明：nat address-group 定义公网地址池，出接口 nat outbound 绑定 ACL + address-group，内网多用户复用地址池上网（区别于 Easy IP 只用出接口地址）。参数按实际替换。（来源：华为AR产品文档"配置内网用户通过NAT地址池方式访问Internet外网的示例"）

```
system-view
vlan batch 100

# 1) 允许做 NAT 的内网网段
acl number 2000
 rule 5 permit source 192.168.20.0 0.0.0.255
quit

# 2) NAT 地址池
nat address-group 1 2.2.2.100 2.2.2.200

# 3) 内网网关与接入口
interface Vlanif100
 ip address 192.168.20.1 255.255.255.0
quit
interface Ethernet2/0/0
 port link-type access
 port default vlan 100
quit

# 4) 出接口应用 NAT Outbound（引用地址池）
interface GigabitEthernet3/0/0
 ip address 2.2.2.1 255.255.255.0
 nat outbound 2000 address-group 1
quit

# 5) 缺省路由指向运营商
ip route-static 0.0.0.0 0.0.0.0 2.2.2.2

return

# 验证：display nat session / display nat outbound
```

## 8. NAT Outbound + NAT Static 对外提供 WWW 服务

说明：在地址池上网基础上，出接口用 nat static protocol tcp global <公网IP> <端口> inside <私网IP> <端口> 发布内网服务器（公网端口与私网端口可不同）。参数按实际替换。（来源：华为AR产品文档"配置通过NAT访问Internet外网，并对外提供www服务的示例"）

```
system-view
vlan batch 100
acl number 2000
 rule 5 permit source 192.168.20.0 0.0.0.255
quit
nat address-group 1 2.2.2.100 2.2.2.200
interface Vlanif100
 ip address 192.168.20.1 255.255.255.0
quit
interface Ethernet2/0/0
 port link-type access
 port default vlan 100
quit

# 出接口：源 NAT + 静态目的 NAT（公网 2.2.2.103:80 → 内网 192.168.20.2:8080）
interface GigabitEthernet3/0/0
 ip address 2.2.2.1 255.255.255.0
 nat outbound 2000 address-group 1
 nat static protocol tcp global 2.2.2.103 www inside 192.168.20.2 8080
quit
ip route-static 0.0.0.0 0.0.0.0 2.2.2.2

return

# 验证：display nat outbound / display nat static
```

## 9. OSPF 多区域（三区域，ABR 互联）

说明：自治系统划分 area 0/1/2，ABR 同时属于骨干与常规区域；AR 用全局 router id + ospf 进程下 area/network 宣告。参数按实际替换。（来源：华为AR产品文档"配置OSPF路由协议基本功能示例"）

```
# ===== RouterA（ABR：area 0 + area 1）=====
system-view
router id 1.1.1.1
interface GigabitEthernet1/0/0
 ip address 192.168.0.1 255.255.255.0
quit
interface GigabitEthernet2/0/0
 ip address 192.168.1.1 255.255.255.0
quit
ospf 1
 area 0.0.0.0
  network 192.168.0.0 0.0.0.255
 quit
 area 0.0.0.1
  network 192.168.1.0 0.0.0.255
 quit
quit
return

# ===== RouterB（ABR：area 0 + area 2）=====
system-view
router id 2.2.2.2
interface GigabitEthernet1/0/0
 ip address 192.168.0.2 255.255.255.0
quit
interface GigabitEthernet2/0/0
 ip address 192.168.2.1 255.255.255.0
quit
ospf 1
 area 0.0.0.0
  network 192.168.0.0 0.0.0.255
 quit
 area 0.0.0.2
  network 192.168.2.0 0.0.0.255
 quit
quit
return

# 区域内路由器（RouterC/D/E/F）只在所属 area 宣告直连网段，写法同上
# 验证：display ospf peer brief / display ospf routing
```

## 10. BGP 基本功能（EBGP + IBGP）

说明：bgp <AS号> 下 router-id、peer ... as-number 建邻居；ipv4-family unicast 下 network 宣告本地网段、peer ... enable 激活邻居；IBGP 邻居间可用 import-route direct 引入直连。参数按实际替换。（来源：华为AR产品文档"配置BGP的基本功能示例"）

```
# ===== RouterA（AS65008，与 AS65009 建 EBGP）=====
system-view
interface GigabitEthernet1/0/0
 ip address 8.1.1.1 255.0.0.0
quit
interface GigabitEthernet2/0/0
 ip address 200.1.1.2 255.255.255.0
quit
bgp 65008
 router-id 1.1.1.1
 peer 200.1.1.1 as-number 65009
 ipv4-family unicast
  undo synchronization
  network 8.0.0.0
  peer 200.1.1.1 enable
 quit
quit
return

# ===== RouterB（AS65009，IBGP + EBGP）=====
system-view
interface GigabitEthernet1/0/0
 ip address 9.1.1.1 255.255.255.0
quit
interface GigabitEthernet2/0/0
 ip address 200.1.1.1 255.255.255.0
quit
interface GigabitEthernet3/0/0
 ip address 9.1.3.1 255.255.255.0
quit
bgp 65009
 router-id 2.2.2.2
 peer 9.1.1.2 as-number 65009
 peer 9.1.3.2 as-number 65009
 peer 200.1.1.2 as-number 65008
 ipv4-family unicast
  undo synchronization
  import-route direct
  peer 9.1.1.2 enable
  peer 9.1.3.2 enable
  peer 200.1.1.2 enable
 quit
quit
return

# 验证：display bgp peer / display bgp routing-table
```

## 11. GRE 隧道 + 静态路由（私网穿越公网互通）

说明：Tunnel 接口 tunnel-protocol gre + source/destination（公网地址），隧道口配私网地址；两端静态路由指向 Tunnel 口；中间设备只需公网路由可达。参数按实际替换。（来源：华为AR产品文档"配置GRE通过静态路由实现IPv4协议互通示例"）

```
# ===== RouterA（隧道源端）=====
system-view
interface GigabitEthernet1/0/0
 ip address 20.1.1.1 255.255.255.0
quit
interface GigabitEthernet2/0/0
 ip address 10.1.1.2 255.255.255.0
quit
interface Tunnel0/0/1
 ip address 10.3.1.1 255.255.255.0
 tunnel-protocol gre
 source 20.1.1.1
 destination 30.1.1.2
quit
ospf 1
 area 0.0.0.0
  network 20.1.1.0 0.0.0.255
 quit
quit
ip route-static 10.2.1.0 255.255.255.0 Tunnel0/0/1
return

# ===== RouterC（隧道宿端）=====
system-view
interface GigabitEthernet1/0/0
 ip address 30.1.1.2 255.255.255.0
quit
interface GigabitEthernet2/0/0
 ip address 10.2.1.2 255.255.255.0
quit
interface Tunnel0/0/1
 ip address 10.3.1.2 255.255.255.0
 tunnel-protocol gre
 source 30.1.1.2
 destination 20.1.1.1
quit
ospf 1
 area 0.0.0.0
  network 30.1.1.0 0.0.0.255
 quit
quit
ip route-static 10.1.1.0 255.255.255.0 Tunnel0/0/1
return

# 中间 RouterB 仅运行公网 OSPF（宣告 20.1.1.0/24 与 30.1.1.0/24）
# 验证：display interface Tunnel0/0/1 / ping -a 10.3.1.1 10.3.1.2
```

## 12. IPSec VPN（IKE 协商，预共享密钥）

说明：五步：ACL 定义保护流 → ipsec proposal（ESP 算法）→ ike proposal（IKE 算法）→ ike peer（预共享密钥+对端地址）→ ipsec policy ... isakmp 关联前三者并挂公网出接口；两端 ACL 镜像、密钥一致。undo version 2 表示 IKEv1。参数按实际替换。（来源：华为AR产品文档"采用默认配置通过IKE协商方式建立IPSec隧道示例"）

```
# ===== RouterA（分支）=====
system-view
acl number 3101
 rule 5 permit ip source 10.1.1.0 0.0.0.255 destination 10.1.2.0 0.0.0.255
quit
ipsec proposal tran1
 esp authentication-algorithm sha2-256
 esp encryption-algorithm aes-128
quit
ike proposal 5
 encryption-algorithm aes-128
 dh group14
 authentication-algorithm sha2-256
 authentication-method pre-share
 integrity-algorithm hmac-sha2-256
 prf hmac-sha2-256
quit
ike peer spub
 undo version 2
 pre-shared-key cipher huawei@123
 ike-proposal 5
 remote-address 2.1.1.1
quit
ipsec policy map1 10 isakmp
 security acl 3101
 ike-peer spub
 proposal tran1
quit
interface GigabitEthernet1/0/0
 ip address 1.1.1.1 255.255.255.0
 ipsec policy map1
quit
interface GigabitEthernet2/0/0
 ip address 10.1.1.1 255.255.255.0
quit
ip route-static 2.1.1.0 255.255.255.0 1.1.1.2
ip route-static 10.1.2.0 255.255.255.0 1.1.1.2
return

# ===== RouterB（总部，镜像配置）=====
system-view
acl number 3101
 rule 5 permit ip source 10.1.2.0 0.0.0.255 destination 10.1.1.0 0.0.0.255
quit
ipsec proposal tran1
 esp authentication-algorithm sha2-256
 esp encryption-algorithm aes-128
quit
ike proposal 5
 encryption-algorithm aes-128
 dh group14
 authentication-algorithm sha2-256
 authentication-method pre-share
 integrity-algorithm hmac-sha2-256
 prf hmac-sha2-256
quit
ike peer spua
 undo version 2
 pre-shared-key cipher huawei@123
 ike-proposal 5
 remote-address 1.1.1.1
quit
ipsec policy use1 10 isakmp
 security acl 3101
 ike-peer spua
 proposal tran1
quit
interface GigabitEthernet1/0/0
 ip address 2.1.1.1 255.255.255.0
 ipsec policy use1
quit
interface GigabitEthernet2/0/0
 ip address 10.1.2.1 255.255.255.0
quit
ip route-static 1.1.1.0 255.255.255.0 2.1.1.2
ip route-static 10.1.1.0 255.255.255.0 2.1.1.2
return

# 验证：display ike sa / display ipsec sa
```

## 13. SNMPv3（认证+加密+ACL 限制）

说明：mib-view 限定可访问节点 → group v3 关联读/写/通知视图与 ACL → usm-user 建用户并归属组 → 分别配认证/加密（回车后交互式两次输入密码，8-64 位，密文存储）。原例用 md5/des56，版本支持时建议改用 sha/aes128 提升强度。参数按实际替换。（来源：华为AR产品文档"安全加固和维护指南-SNMP-配置维护方法"）

```
system-view

# 1) 限制网管来源
acl number 2001
 rule 5 deny source 10.138.20.123 0
 rule 10 permit source 10.138.90.111 0
quit

# 2) MIB 视图 + v3 组（privacy 表示认证且加密）
snmp-agent mib-view iso-view include iso
snmp-agent group v3 v3group privacy read-view iso-view write-view iso-view notify-view iso-view acl 2001

# 3) v3 用户：先建用户归组，再配认证/加密（交互式输入密码）
snmp-agent usm-user v3 v3user group v3group acl 2001
snmp-agent usm-user v3 v3user authentication-mode md5
snmp-agent usm-user v3 v3user privacy-mode des56
snmp-agent

return
save

# 验证：display current-configuration | include snmp / display snmp-agent usm-user
# 如需 Trap：snmp-agent trap enable + snmp-agent target-host trap address udp-domain <网管IP> params securityname v3user v3 privacy
```

## 14. NTP 客户端（单播服务器/客户端+认证）

说明：客户端 ntp-service unicast-server 指向服务器；启用认证时两端密钥 ID/算法/密码必须一致，服务器侧还需 ntp-service refclock-master 2 把本地时钟设为参考时钟。不带认证时只需 ntp-service unicast-server <IP> 一条。先保证到服务器三层可达。参数按实际替换。（来源：华为AR产品文档"配置通过带验证的单播NTP服务器/客户端模式实现时钟同步示例"）

```
system-view

# 1) NTP 认证（可选，与服务器端一致）
ntp-service authentication enable
ntp-service authentication-keyid 42 authentication-mode hmac-sha256 cipher Ntp@Key123
ntp-service reliable authentication-keyid 42

# 2) 指定 NTP 服务器（带认证密钥）
ntp-service unicast-server 10.2.2.2 authentication-keyid 42

return
save

# 验证：display ntp-service status（clock status: synchronized 即同步成功）
# 服务器端参考配置：ntp-service authentication enable / 同密钥 / ntp-service refclock-master 2
```

## 15. Syslog 日志主机

说明：AR 手册示例用通道 6 输出到日志主机：先命名通道、再按模块设级别、指定源接口与日志主机地址；只有高于等于所配级别的日志才会输出。需保证到日志主机路由可达（原例用静态路由）。接口 IP（原例 Eth1/0/0 为 11.1.1.1/24）按组网先配好。参数按实际替换。（来源：华为AR产品文档"配置向日志主机输出日志信息的示例"）

```
system-view
info-center channel 6 name loghost1
info-center source IP channel 6 log level warning
info-center loghost source Ethernet1/0/0
info-center loghost 10.1.1.1 channel 6

# 保证到日志主机可达（按实际组网调整）
ip route-static 10.1.1.1 255.255.255.255 Ethernet1/0/0 11.1.1.2

return
save

# 验证：display info-center（Log host 的 channel name 为 loghost1）
# 全模块输出可改：info-center source default channel 6 log level informational
```

## 16. PPPoE 拨号（Dialer 口+CHAP）

说明：四步：dialer-rule 定义拨号访问组 → Dialer 口配 PPP/CHAP 账号、IP 协商、dialer bundle → 物理口 pppoe-client dial-bundle-number 绑定同一 bundle → 缺省路由指向 Dialer 口。PAP 认证场景改用 ppp pap local-user <用户名> password cipher <密码>（见手册 PPPoE+DDNS 示例）。账号/密码由运营商提供，按实际替换。（来源：华为AR产品文档"配置远程拨号用户通过IPSec隧道接入总部的示例"拨号口配置部分）

```
system-view

# 1) 拨号访问组：允许所有 IPv4 报文触发拨号
dialer-rule
 dialer-rule 1 ip permit
quit

# 2) 拨号口：CHAP 认证 + 地址协商
interface Dialer1
 link-protocol ppp
 ppp chap user user@huawei.com
 ppp chap password cipher Huawei@2012
 ip address ppp-negotiate
 dialer user huawei
 dialer bundle 1
 dialer-group 1
quit

# 3) 物理口绑定拨号捆绑组，建立 PPPoE 会话
interface GigabitEthernet1/0/0
 pppoe-client dial-bundle-number 1
quit

# 4) 缺省路由指向拨号口
ip route-static 0.0.0.0 0.0.0.0 Dialer1

return
save

# 验证：display interface Dialer1（协议 UP 且协商到 IP）
# 内网口另配 IP（如 interface GigabitEthernet2/0/0 → ip address 10.1.1.1 255.255.255.0），私网地址上网还需配 NAT（见示例 3）
```

## 17. 策略路由（接口 PBR + 本地 PBR）

说明：AR 接口策略路由用 MQC 实现：流分类 if-match acl → 流行为 redirect ip-nexthop 重定向下一跳 → 流策略绑定（precedence 小的先匹配）→ 入接口 traffic-policy inbound。本地策略路由（仅对本机产生的报文生效，只能配一条）用 policy-based-route + if-match acl + apply ip-address next-hop，再用 ip local policy-based-route 使能。未匹配策略的报文仍按路由表转发。参数按实际替换。（来源：华为AR产品文档"配置接口策略路由的基本功能示例"及 policy-based-route/apply ip-address next-hop/ip local policy-based-route 命令）

```
system-view

# 1) ACL 匹配目标流量
acl number 3005
 rule 0 permit ip source 10.2.1.1 0
quit
acl number 3006
 rule 0 permit tcp destination-port eq www
quit

# 2) 流分类 + 流行为（重定向下一跳）
traffic classifier 10.2.1.1 operator or
 if-match acl 3005
quit
traffic classifier www operator or
 if-match acl 3006
quit
traffic behavior 10.2.1.1
 redirect ip-nexthop 10.5.1.2
quit
traffic behavior www
 redirect ip-nexthop 10.3.1.2
quit

# 3) 流策略绑定（precedence 值小的优先）
traffic policy pbr
 classifier 10.2.1.1 behavior 10.2.1.1 precedence 5
 classifier www behavior www precedence 10
quit

# 4) 入接口应用
interface GigabitEthernet2/0/0
 ip address 10.1.2.1 255.255.255.0
 traffic-policy pbr inbound
quit

return
save

# 验证：display traffic policy user-defined / display traffic-policy applied-record

# ===== 本地策略路由（可选，仅对本机产生的报文生效）=====
# policy-based-route policy1 permit node 10
#  if-match acl 2000
#  apply ip-address next-hop 1.1.1.1
# quit
# ip local policy-based-route policy1
# apply ip-address next-hop 可带两个下一跳负载分担；可加 apply ip-address backup-nexthop <IP> 做备份
```

> AI生成