# H3C MSR 系列路由器参考示例库（MSR2600 / MSR3600 / MSR5600，Comware V7）

> 来源：V1.0 现网实战示例 + 厂商命令大全《H3C MSR 系列路由器 配置指导(V7)》。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、interface GigabitEthernet1/0/1、display 查看、save force 保存；注释用 #；与 H3C 交换机语法基本一致。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 开启 SSH 登录 |
| 2 | DHCP 服务器 |
| 3 | NAT 配置（Easy IP + NAT Server） |
| 4 | OSPF |
| 5 | 静态路由 |
| 6 | NAT 内部服务器（多服务器端口映射） |
| 7 | OSPF 多区域 + Stub 区域 |
| 8 | BGP 基本配置（EBGP + IBGP） |
| 9 | GRE over IPv4 隧道（私网跨公网互通） |
| 10 | IPsec VPN（IKE 主模式 + 预共享密钥） |
| 11 | PPP CHAP 单向认证（Serial 链路） |
| 12 | ACL（基本/高级+时间段+packet-filter） |
| 13 | SNMPv3（认证+加密+Trap） |
| 14 | NTP 客户端/服务器模式 |
| 15 | Syslog 日志主机 |
| 16 | PPPoE 拨号（Dialer 口+PAP/CHAP） |
| 17 | 策略路由（按源地址重定向下一跳） |

## 1. 开启 SSH 登录

说明：注意华三密码要不小于 10 位，密码如果小于 10 位，提醒用户重新输入符合要求的密码。
> 版本注：MSR V7（6W103）手册用 line vty 0 63 进入 VTY 用户线视图；user-interface vty 0 4 为较早版本/交换机写法，刷入前按设备 ? 确认。

```
system-view
ssh server enable
ssh user admin service-type stelnet authentication-type password
local-user admin
 password simple Admin@1234
 service-type ssh
 authorization-attribute user-role network-admin
 quit
user-interface vty 0 4
 authentication-mode scheme
 quit

return
save force

# 验证：display ssh server status / display local-user
```

## 2. DHCP 服务器

说明：Comware V7 用 dhcp server ip-pool；网关在三层接口上；接口下 dhcp server apply ip-pool 绑定。

```
system-view
dhcp enable

# 1) 内网网关接口
interface GigabitEthernet1/0/1
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 地址池
dhcp server ip-pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 forbidden-ip 192.168.10.1 192.168.10.20
 expired day 3
quit
interface GigabitEthernet1/0/1
 dhcp server apply ip-pool vlan10
quit

return
save force

# 验证：display dhcp server ip-in-use / display dhcp server statistics
```

## 3. NAT 配置（Easy IP + NAT Server）

说明：MSR 的 NAT 配在出接口上；nat outbound 绑定高级 ACL 做源 NAT；nat server 做端口映射。
> 版本注：MSR 手册用 acl number 3000 创建高级 ACL；acl advanced 3000 为较新版本写法。nat outbound 可绑基本/高级 ACL，current-interface 复用出接口地址合法。

```
system-view

# 1) 允许做 NAT 的内网网段
acl advanced 3000
 rule 5 permit ip source 192.168.10.0 0.0.0.255
quit

# 2) WAN 出接口：Easy IP + 端口映射
interface GigabitEthernet1/0/0
 ip address 202.100.1.10 255.255.255.252
 nat outbound 3000
 nat server protocol tcp global current-interface 8080 inside 192.168.10.100 80
quit

return
save force

# 验证：display nat all / display nat session
```

## 4. OSPF

说明：V7 的 OSPF 进程下 area + network 宣告（反掩码）；router-id 建议手工指定。

```
system-view
ospf 1 router-id 1.1.1.1
 area 0.0.0.0
  network 192.168.10.0 0.0.0.255
  network 10.0.0.0 0.0.0.3
 quit
quit

return
save force

# 验证：display ospf peer / display ospf routing
```

## 5. 静态路由

说明：缺省路由指向运营商网关；preference 值越大优先级越低，可做浮动备份。

```
system-view

# 1) 缺省路由
ip route-static 0.0.0.0 0 202.100.1.9

# 2) 明细路由
ip route-static 172.16.20.0 24 10.0.0.2

# 3) 浮动备份路由
ip route-static 172.16.20.0 24 10.0.0.6 preference 100

return
save force

# 验证：display ip routing-table
```

## 6. NAT 内部服务器（多服务器端口映射）

说明：出接口下 nat server protocol tcp global <公网IP> <端口> inside <内网IP> <服务>；知名服务可直接用 ftp/http/smtp 等端口名。与示例 3 的 current-interface 写法互补，本例用固定公网地址发布多台服务器。（来源：MSR 配置指导(V7)-6W103「NAT典型配置举例-外网用户通过外网地址访问内网服务器」）

```
system-view

# 出接口（接口 IP 按组网先配好，原例略）
interface gigabitethernet 2/1/2
 # FTP 服务器：公网 21 → 内网 10.110.10.3
 nat server protocol tcp global 202.38.1.1 21 inside 10.110.10.3 ftp
 # Web 服务器 1：公网 80 → 内网 10.110.10.1
 nat server protocol tcp global 202.38.1.1 80 inside 10.110.10.1 http
 # Web 服务器 2：公网 8080 → 内网 10.110.10.2 的 80
 nat server protocol tcp global 202.38.1.1 8080 inside 10.110.10.2 http
 # SMTP 服务器：公网 smtp 端口 → 内网 10.110.10.4
 nat server protocol tcp global 202.38.1.1 smtp inside 10.110.10.4 smtp
quit

# 验证：display nat all（NAT internal server information）
# 公网/内网地址与端口均为原例值，按实际替换
```

## 7. OSPF 多区域 + Stub 区域

说明：全局 router id + ospf 进程下 area/network（反掩码）宣告，A/B 为 ABR；Stub 区域内所有路由器都要配 stub，ABR 上可加 stub no-summary 进一步减少 Type3 LSA。接口 IP 按组网先配好（原例略）。（来源：MSR 配置指导(V7)-6W103「OSPF典型配置举例-配置OSPF基本功能/配置OSPF的Stub区域」）

```
# ---- Router A（ABR：Area 0 + Area 1）----
system-view
router id 10.2.1.1
ospf
 area 0
  network 10.1.1.0 0.0.0.255
 quit
 area 1
  network 10.2.1.0 0.0.0.255
 quit
quit

# ---- Router B（ABR：Area 0 + Area 2）----
system-view
router id 10.3.1.1
ospf
 area 0
  network 10.1.1.0 0.0.0.255
 quit
 area 2
  network 10.3.1.0 0.0.0.255
 quit
quit

# ---- Router C（Area 1 内部）----
system-view
router id 10.4.1.1
ospf
 area 1
  network 10.2.1.0 0.0.0.255
  network 10.4.1.0 0.0.0.255
 quit
quit

# ---- Router D（Area 2 内部）----
system-view
router id 10.5.1.1
ospf
 area 2
  network 10.3.1.0 0.0.0.255
  network 10.5.1.0 0.0.0.255
 quit
quit

# ---- 可选：Area 1 配为 Stub 区域（A 与 C 都要配）----
# Router A / Router C：
ospf
 area 1
  stub
 quit
quit
# 仅 ABR（Router A）上可再加，禁止向 Stub 区通告 Type3 LSA：
ospf
 area 1
  stub no-summary
 quit
quit

# 验证：display ospf peer verbose / display ospf routing / display ospf abr-asbr
# 网段与 router-id 均为原例值，按实际规划替换
```

## 8. BGP 基本配置（EBGP + IBGP）

说明：IBGP 用 Loopback 建邻必须 peer connect-interface 指定源接口，且 IGP（OSPF）保证 Loopback 路由可达；EBGP 一般用直连地址建邻；address-family ipv4 unicast 下 peer enable 激活对等体、network 宣告网段。Loopback 与互联接口 IP 先配好（原例略）。（来源：MSR 配置指导(V7)-6W103「BGP典型配置举例-BGP基本配置」）

```
# ---- Router B（AS 65009，IBGP + EBGP）----
system-view
bgp 65009
 router-id 2.2.2.2
 peer 3.3.3.3 as-number 65009
 peer 3.3.3.3 connect-interface loopback 0
 address-family ipv4 unicast
  peer 3.3.3.3 enable
 quit
quit
ospf 1
 area 0
  network 2.2.2.2 0.0.0.0
  network 9.1.1.0 0.0.0.255
 quit
quit
# EBGP 对等体（Router A，直连地址）
bgp 65009
 peer 3.1.1.2 as-number 65008
 address-family ipv4 unicast
  peer 3.1.1.2 enable
 quit
quit

# ---- Router C（AS 65009，IBGP）----
system-view
bgp 65009
 router-id 3.3.3.3
 peer 2.2.2.2 as-number 65009
 peer 2.2.2.2 connect-interface loopback 0
 address-family ipv4 unicast
  peer 2.2.2.2 enable
 quit
quit
ospf 1
 area 0
  network 3.3.3.3 0.0.0.0
  network 9.1.1.0 0.0.0.255
 quit
quit

# ---- Router A（AS 65008，EBGP，宣告直连网段）----
system-view
bgp 65008
 router-id 1.1.1.1
 peer 3.1.1.1 as-number 65009
 address-family ipv4 unicast
  peer 3.1.1.1 enable
  network 8.1.1.0 24
 quit
quit

# 验证：display bgp peer ipv4（State 为 Established）/ display bgp routing-table ipv4
# AS 号/地址均为原例值，按实际替换
```

## 9. GRE over IPv4 隧道（私网跨公网互通）

说明：interface tunnel 0 mode gre 创建隧道口；source/destination 为两端公网接口地址（需先路由可达）；隧道口配私网地址；去往对端私网的静态路由指向 Tunnel 口。两端对称配置。（来源：MSR 配置指导(V7)-6W103「GRE over IPv4隧道典型配置举例」）

```
# ---- Router A ----
system-view
interface tunnel 0 mode gre
 ip address 10.1.2.1 255.255.255.0
 source 1.1.1.1
 destination 2.2.2.2
quit
ip route-static 10.1.3.0 255.255.255.0 tunnel 0

# ---- Router B ----
system-view
interface tunnel 0 mode gre
 ip address 10.1.2.2 255.255.255.0
 source 2.2.2.2
 destination 1.1.1.1
quit
ip route-static 10.1.1.0 255.255.255.0 tunnel 0

# 验证：display interface tunnel 0（状态 UP）；ping -a 10.1.3.1 10.1.1.1
# source/destination 为公网口地址，隧道地址与私网网段按实际替换
```

## 10. IPsec VPN（IKE 主模式 + 预共享密钥）

说明：ACL 定义保护流；ipsec transform-set 配封装/协议/算法；ike keychain 配预共享密钥；ike profile 绑定 keychain 与身份；ipsec policy <name> <seq> isakmp 引用后在出接口 ipsec apply policy；需有到对端私网的路由。两端镜像配置（对端身份/密钥地址互换）。接口 IP 先配好（原例略）。（来源：MSR 配置指导(V7)-6W103「IKE主模式及预共享密钥认证典型配置举例」）

```
# ---- Device A（本端公网 1.1.1.1，保护 10.1.1.0/24 → 10.1.2.0/24）----
system-view
acl number 3101
 rule permit ip source 10.1.1.0 0.0.0.255 destination 10.1.2.0 0.0.0.255
quit
ipsec transform-set tran1
 encapsulation-mode tunnel
 protocol esp
 esp encryption-algorithm aes-cbc-128
 esp authentication-algorithm sha1
quit
ike keychain keychain1
 pre-shared-key address 2.2.2.2 255.255.255.0 key simple 123456TESTplat&!
quit
ike profile profile1
 keychain keychain1
 local-identity address 1.1.1.1
 match remote identity address 2.2.2.2 255.255.255.0
quit
ipsec policy map1 10 isakmp
 remote-address 2.2.2.2
 security acl 3101
 transform-set tran1
 ike-profile profile1
quit
interface gigabitethernet 2/1/1
 ipsec apply policy map1
quit
ip route-static 10.1.2.0 255.255.255.0 2.2.2.2

# ---- Device B（本端公网 2.2.2.2，保护流方向相反）----
system-view
acl number 3101
 rule permit ip source 10.1.2.0 0.0.0.255 destination 10.1.1.0 0.0.0.255
quit
ipsec transform-set tran1
 encapsulation-mode tunnel
 protocol esp
 esp encryption-algorithm aes-cbc-128
 esp authentication-algorithm sha1
quit
ike keychain keychain1
 pre-shared-key address 1.1.1.1 255.255.255.0 key simple 123456TESTplat&!
quit
ike profile profile1
 keychain keychain1
 local-identity address 2.2.2.2
 match remote identity address 1.1.1.1 255.255.255.0
quit
ipsec policy use1 10 isakmp
 remote-address 1.1.1.1
 security acl 3101
 transform-set tran1
 ike-profile profile1
quit
interface gigabitethernet 2/1/1
 ipsec apply policy use1
quit
ip route-static 10.1.1.0 255.255.255.0 1.1.1.1

# 验证：display ike sa / display ipsec sa / display ike proposal
# 预共享密钥为原例明文值，务必按实际替换且两端一致；使用缺省 IKE 提议
```

## 11. PPP CHAP 单向认证（Serial 链路）

说明：认证方为对端建 local-user（class network，service-type ppp），接口下 ppp authentication-mode chap domain system，ISP 域下 authentication ppp local；被认证方 ppp chap user 指定用户名。两端本地用户密码须一致。方法二（认证方不配用户名）：被认证方改用 ppp chap password simple <密码>。（来源：MSR 配置指导(V7)-6W103「PPP配置举例-CHAP单向认证举例」）

```
# ---- Router A（认证方）----
system-view
local-user userb class network
 password simple hello
 service-type ppp
quit
interface serial 2/1/0
 link-protocol ppp
 ppp chap user usera
 ppp authentication-mode chap domain system
 ip address 200.1.1.1 16
quit
domain system
 authentication ppp local
quit

# ---- Router B（被认证方）----
system-view
local-user usera class network
 password simple hello
 service-type ppp
quit
interface serial 2/1/0
 link-protocol ppp
 ppp chap user userb
 ip address 200.1.1.2 16
quit

# 验证：display interface serial 2/1/0（LCP opened, IPCP opened 即协商成功）
# 用户名/密码/地址均为原例值，按实际替换；link-protocol ppp 为缺省封装可省略
```

## 12. ACL（基本/高级+时间段+packet-filter）

说明：time-range 定义生效时间段；基本 ACL（2000-2999）只匹配源地址，高级 ACL（3000-3999）可匹配目的/协议/端口；规则按顺序匹配，先允许后拒绝；接口方向用 packet-filter <编号> inbound/outbound 应用。参数按实际替换。（来源：MSR 配置指导(V7)-6W103「时间段典型配置举例」与「ACL典型配置举例」）
> 版本注：6W103 手册用 acl number 2001 / acl number 3000 创建基本/高级 ACL；acl basic 2001 / acl advanced 3000 为较新版本写法（见示例 3 版本注）。

```
system-view

# 1) 时间段：每周工作日 8:00-18:00
time-range work 08:00 to 18:00 working-day

# 2) 基本 ACL 2001：时间段内仅允许指定主机
acl number 2001
 rule permit source 192.168.1.2 0 time-range work
 rule deny source any time-range work
quit
interface gigabitethernet 2/1/1
 packet-filter 2001 outbound
quit

# 3) 高级 ACL 3000：总裁办任意时间、财务部仅工作时间可访问财务服务器
acl number 3000
 rule permit ip source 192.168.1.0 0.0.0.255 destination 192.168.0.100 0
 rule permit ip source 192.168.2.0 0.0.0.255 destination 192.168.0.100 0 time-range work
 rule deny ip source any destination 192.168.0.100 0
quit
interface gigabitethernet 2/1/0
 packet-filter 3000 outbound
quit

return
save force

# 验证：display acl（规则匹配计数与 Active 状态）/ display time-range
# 网段/服务器地址/端口均为原例值，按实际替换
```

## 13. SNMPv3（认证+加密+Trap）

说明：mib-view 限定可读写节点（included）→ group v3 关联读/写视图（privacy 表示认证且加密）→ usm-user 单行配用户/认证/加密 → trap enable + target-host 上报网管。NMS 侧用户名/认证/加密参数必须与设备一致。密码为原例值，务必按实际替换。（来源：MSR 配置指导(V7)-6W103「SNMPv3典型配置举例」）
> 版本注：6W103 的 usm-user 为单行写法 snmp-agent usm-user v3 <用户> <组> simple authentication-mode sha <认证密码> privacy-mode aes128 <加密密码>（无 group 关键字，simple 后接明文密码）；mib-view 用 included/excluded。

```
system-view

# 1) MIB 视图：仅允许读写 snmp 节点（OID 1.3.6.1.2.1.11）
undo snmp-agent mib-view ViewDefault
snmp-agent mib-view included test snmp

# 2) v3 组 + 用户（SHA 认证 + AES128 加密）
snmp-agent group v3 managev3group privacy read-view test write-view test
snmp-agent usm-user v3 managev3user managev3group simple authentication-mode sha 123456TESTauth&! privacy-mode aes128 123456TESTencr&!

# 3) 维护信息（可选）
snmp-agent sys-info contact Mr.Wang-Tel:3306
snmp-agent sys-info location telephone-closet,3rd-floor

# 4) Trap 上报网管
snmp-agent trap enable
snmp-agent target-host trap address udp-domain 1.1.1.2 params securityname managev3user v3 privacy

return
save force

# 验证：display snmp-agent sys-info / display snmp-agent usm-user
# 需先保证与 NMS 路由可达；限制来源可给 group/usm-user 关联 acl
```

## 14. NTP 客户端/服务器模式

说明：V7 先 ntp-service enable；服务器用 ntp-service refclock-master <层数> 把本地时钟设为参考时钟；客户端 ntp-service unicast-server 指向服务器。同步后客户端层数比服务器大 1。先保证两端三层可达。参数按实际替换。（来源：MSR 配置指导(V7)-6W103「配置NTP客户端/服务器模式举例」）

```
# ---- Device A（NTP 服务器，本地时钟层数 2）----
system-view
ntp-service enable
ntp-service refclock-master 2
return
save force

# ---- Device B（NTP 客户端）----
system-view
ntp-service enable
ntp-service unicast-server 1.0.1.11
return
save force

# 验证：display ntp-service status（Clock status: synchronized）/ display ntp-service sessions
# 服务器地址按实际替换；带认证场景另配 ntp-service authentication enable/keyid/reliable（两端一致）
```

## 15. Syslog 日志主机

说明：info-center enable 开信息中心 → info-center loghost 指定日志主机与 facility → 先关闭 loghost 方向所有模块缺省输出，再按需逐模块开启（原例仅开 FTP 模块、级别 informational）。全模块输出可改用 info-center source default loghost level informational。需与日志主机路由可达，port/facility 与主机侧一致。参数按实际替换。（来源：MSR 配置指导(V7)-6W103「日志发送到Linux日志主机的配置举例」）

```
system-view
info-center enable
info-center loghost 1.2.0.1 facility local5

# 先关所有模块 loghost 方向输出，再按需开启
info-center source default loghost deny
info-center source ftp loghost level informational

return
save force

# 验证：display info-center / display logbuffer
# 日志主机地址/facility/模块/级别按实际替换
```

## 16. PPPoE 拨号（Dialer 口+PAP/CHAP）

说明：dialer-group 定义拨号访问控制条件 → Dialer 口开共享 DDR（dialer bundle enable）并关联拨号组、IP 协商、永久在线（dialer timer idle 0）、配 PPP 账号 → 物理口 pppoe-client dial-bundle-number 绑定同一 bundle → 缺省路由指向 Dialer 口。原例用 PAP；CHAP 认证改用 ppp chap user <用户名> + ppp chap password simple <密码>（两命令见手册 PPPoE Server/PPP CHAP 举例）。私网地址上网还需配 NAT（见示例 3）。账号/密码由运营商提供，按实际替换。（来源：MSR 配置指导(V7)-6W103「利用ADSL Modem将局域网接入Internet」PPPoE Client 配置）

```
system-view

# 1) 拨号访问组 1：允许所有 IP 报文
dialer-group 1 rule ip permit

# 2) Dialer 口：共享 DDR + 地址协商 + 永久在线 + PAP 账号
interface dialer 1
 dialer bundle enable
 dialer-group 1
 ip address ppp-negotiate
 dialer timer idle 0
 ppp pap local-user user1 password simple 123456
quit

# 3) 物理口绑定拨号捆绑组，建立 PPPoE 会话
interface gigabitethernet 1/0/1
 pppoe-client dial-bundle-number 1
quit

# 4) 内网口 + 缺省路由
interface gigabitethernet 1/0/2
 ip address 192.168.1.1 255.255.255.0
quit
ip route-static 0.0.0.0 0 dialer 1

return
save force

# 验证：display pppoe-client session summary（State 为 SESSION 即会话建立）
# CHAP 写法：把 ppp pap local-user 行换成 ppp chap user user1 + ppp chap password simple <密码>
```

## 17. 策略路由（按源地址重定向下一跳）

说明：ACL 匹配目标流量 → policy-based-route <名> permit node <节点> 下 if-match acl + apply next-hop 指定下一跳；不带 if-match 的节点匹配其余所有报文；入接口 ip policy-based-route <名> 应用，处理该接口接收的报文。未匹配策略的报文按路由表转发；下一跳需路由可达（对端配回程路由）。参数按实际替换。（来源：MSR 配置指导(V7)-6W103「基于报文源地址的转发策略路由的配置举例」）

```
system-view

# 1) ACL 匹配指定源地址
acl number 2000
 rule 10 permit source 192.168.10.2 0
quit

# 2) 策略：节点 0 匹配源 192.168.10.2 走 4.1.1.2；节点 1 其余流量走 5.1.1.2
policy-based-route aaa permit node 0
 if-match acl 2000
 apply next-hop 4.1.1.2
quit
policy-based-route aaa permit node 1
 apply next-hop 5.1.1.2
quit

# 3) 入接口应用（处理此接口接收的报文）
interface gigabitethernet 2/1/1
 ip address 192.168.10.1 24
 ip policy-based-route aaa
quit

return
save force

# 验证：display ip policy-based-route / display ip policy-based-route interface
# 出接口（原例 Serial2/1/0 为 4.1.1.1/24、Serial2/1/1 为 5.1.1.1/24）与对端回程路由按组网先配好
```

> AI生成