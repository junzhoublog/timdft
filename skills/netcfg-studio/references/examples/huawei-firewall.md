# 华为 USG6000E 防火墙参考示例库

> 来源：V1.0 现网实战示例 + 厂商命令大全（USG6000E 系列）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、注释用 #；与交换机关键差异：aaa 下用 manager-user 而非 local-user；接口需 service-manage all permit 才能被管理访问；业务放行靠 security-policy 安全策略（默认拒绝）。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 开启 SSH 登录（防火墙版） |
| 2 | 安全策略（trust → untrust 放行内网上网） |
| 3 | NAT Server（内网服务器对外发布）+ 源 NAT |
| 4 | 接口配置与安全区域 |
| 5 | 安全策略（地址集 + 自定义服务集 + 时间段） |
| 6 | 源 NAT（Easy IP）+ 安全策略 + 缺省路由 |
| 7 | NAT Server 发布内网服务器（含 UNR 黑洞路由 + FTP ALG） |
| 8 | ASPF（FTP/TFTP 多通道协议 + Java 控件阻断） |
| 9 | 镜像模式双机热备（HRP） |

## 1. 开启 SSH 登录（防火墙版）

说明：SSH 主体与交换机一致，但 aaa 下换成 manager-user；管理接口必须加 service-manage all permit，否则 SSH 连不上（service-manage enable 缺省已开启，all 为合法选项）。
（手册核实）USG6000E V600R007 不使用 `ssh server-source all-interface`；缺省已允许所有接口登录，需要限定源接口时按手册使用 `-i loopback <编号>`。正例不默认添加源接口命令。

```
system-view
stelnet server enable
ssh client first-time enable
ssh authentication-type default password
ssh user admin
ssh user admin authentication-type password
ssh user admin service-type stelnet

aaa
 manager-user admin
  password cipher Admin@123
  service-type ssh
  level 15
  quit
 quit
user-interface vty 0 4
 authentication-mode aaa
 protocol inbound ssh
 quit

# 防火墙关键：管理接口放行管理服务
interface Vlanif1
 service-manage all permit
quit

return
save

# 验证：display ssh server status / display manager-user
```

## 2. 安全策略（trust → untrust 放行内网上网）

说明：USG6000E 默认所有域间拒绝，必须显式放行；rule name 自定义；源/目的安全区域 + 地址 + 服务 + action。

```
system-view

# 1) 地址对象（可选，便于复用）
ip address-set office-net type object
 address 0 192.168.10.0 mask 255.255.255.0
quit

# 2) 域间安全策略
security-policy
 rule name trust_to_untrust
  source-zone trust
  destination-zone untrust
  source-address address-set office-net
  action permit
 quit
quit

return
save

# 验证：display security-policy rule all / display firewall session table
```

## 3. NAT Server（内网服务器对外发布）+ 源 NAT

说明：防火墙 NAT Server 在全局配置（带名称）；源 NAT 用 nat-policy，easy-ip 复用出接口地址。发布后还需安全策略放行 untrust → trust 的访问。
（手册核实修正）安全策略规则内按协议+端口匹配须用 `service protocol tcp destination-port <端口>`，原 `service tcp destination-port 80` 缺 protocol 关键字，已修正。

```
system-view

# 1) NAT Server：公网 202.100.1.10:8080 → 内网 192.168.10.100:80
nat server natserver1 protocol tcp global 202.100.1.10 8080 inside 192.168.10.100 80

# 2) 源 NAT 策略（内网出方向复用出接口地址）
nat-policy
 rule name snat_office
  source-zone trust
  destination-zone untrust
  source-address 192.168.10.0 mask 255.255.255.0
  action source-nat easy-ip
 quit
quit

# 3) 放行外网访问发布的服务器
security-policy
 rule name untrust_to_server
  source-zone untrust
  destination-zone trust
  destination-address 192.168.10.100 mask 255.255.255.255
  service protocol tcp destination-port 80
  action permit
 quit
quit

return
save

# 验证：display nat server / display nat-policy rule all
```

## 4. 接口配置与安全区域

说明：防火墙接口必须加入安全区域（trust/untrust/dmz）才能参与策略转发；接口默认不响应管理报文，需 service-manage。

```
system-view

# 1) 内网接口
interface GigabitEthernet1/0/1
 ip address 192.168.10.1 255.255.255.0
 service-manage all permit
quit

# 2) 外网接口
interface GigabitEthernet1/0/0
 ip address 202.100.1.10 255.255.255.252
quit

# 3) 接口加入安全区域
firewall zone trust
 add interface GigabitEthernet1/0/1
quit
firewall zone untrust
 add interface GigabitEthernet1/0/0
quit

return
save

# 验证：display zone / display ip interface brief
```

## 5. 安全策略（地址集 + 自定义服务集 + 时间段）

说明：零散 IP 用 ip address-set 集中管理；非知名端口必须建 ip service-set 自定义服务集；time-range 限定生效时间；策略按配置顺序匹配——先配拒绝特定 IP 的细化策略，再配放行网段的宽泛策略。参数按实际替换。（来源：华为USG6000E V600R007C20 产品文档"CLI举例：基于IP地址和端口的安全策略"）

```
system-view

# 1) 接口与安全区域（服务器在 DMZ，两个办公网段在 Trust）
interface GigabitEthernet0/0/1
 ip address 10.2.0.1 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 10.1.1.1 255.255.255.0
quit
interface GigabitEthernet0/0/3
 ip address 10.2.1.1 255.255.255.0
quit
firewall zone dmz
 add interface GigabitEthernet0/0/1
quit
firewall zone trust
 add interface GigabitEthernet0/0/2
 add interface GigabitEthernet0/0/3
quit

# 2) 地址集：禁止访问服务器的两台 PC
ip address-set server_deny type object
 address 0 10.1.1.2 mask 32
 address 1 10.2.1.2 mask 32
quit

# 3) 时间段：上班时间 08:00-17:00
time-range time_deny
 period-range 08:00:00 to 17:00:00 daily
quit

# 4) 自定义服务集（服务器非知名端口 TCP8888 / UDP6666）
ip service-set server1_port type object
 service 0 protocol tcp source-port 0 to 65535 destination-port 8888
quit
ip service-set server2_port type object
 service 0 protocol udp source-port 0 to 65535 destination-port 6666
quit

# 5) 安全策略：先拒绝特定 PC，再放行其余用户
security-policy
 rule name policy_sec_deny1
  source-zone trust
  destination-zone dmz
  source-address address-set server_deny
  destination-address 10.2.0.10 32
  service server1_port
  time-range time_deny
  action deny
 quit
 rule name policy_sec_deny2
  source-zone trust
  destination-zone dmz
  source-address address-set server_deny
  destination-address 10.2.0.11 32
  service server2_port
  time-range time_deny
  action deny
 quit
 rule name policy_sec_permit3
  source-zone trust
  destination-zone dmz
  destination-address 10.2.0.10 32
  service server1_port
  action permit
 quit
 rule name policy_sec_permit4
  source-zone trust
  destination-zone dmz
  destination-address 10.2.0.11 32
  service server2_port
  action permit
 quit
quit

return

# 验证：display security-policy rule all
```

## 6. 源 NAT（Easy IP）+ 安全策略 + 缺省路由

说明：只有一个公网地址时，nat-policy 动作用 source-nat easy-ip 借用出接口地址；必须同时配安全策略放行 trust→untrust，否则默认拒绝。参数按实际替换。（来源：华为USG6000E V600R007C20 产品文档"CLI举例：私网用户通过Easy IP访问Internet"）

```
system-view

# 1) 接口与安全区域
interface GigabitEthernet0/0/1
 ip address 10.1.1.1 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 1.1.1.1 255.255.255.0
quit
firewall zone trust
 add interface GigabitEthernet0/0/1
quit
firewall zone untrust
 add interface GigabitEthernet0/0/2
quit

# 2) 安全策略放行内网出方向
security-policy
 rule name policy1
  source-zone trust
  destination-zone untrust
  source-address 10.1.1.0 24
  action permit
 quit
quit

# 3) 缺省路由指向运营商
ip route-static 0.0.0.0 0.0.0.0 1.1.1.254

# 4) 源 NAT 策略：Easy IP
nat-policy
 rule name policy_nat1
  source-zone trust
  destination-zone untrust
  source-address 10.1.1.0 24
  action source-nat easy-ip
 quit
quit

return

# 验证：display nat-policy rule all / display firewall session table
```

## 7. NAT Server 发布内网服务器（含 UNR 黑洞路由 + FTP ALG）

说明：nat server <名称> protocol ... global <公网IP> <端口> inside <私网IP> <端口> unr-route；unr-route 自动生成黑洞路由防环（global 地址与公网口不同网段时必配）；安全策略目的地址写转换后的私网地址；FTP 等多通道协议需域间 detect ftp 开 ALG。参数按实际替换。（来源：华为USG6000E V600R007C20 产品文档"CLI举例：公网用户通过NAT Server访问内部服务器"）

```
system-view

# 1) 接口与安全区域（服务器在 DMZ）
interface GigabitEthernet0/0/1
 ip address 1.1.1.1 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 10.2.0.1 255.255.255.0
quit
firewall zone untrust
 add interface GigabitEthernet0/0/1
quit
firewall zone dmz
 add interface GigabitEthernet0/0/2
quit

# 2) 安全策略放行外网访问内网服务器（目的为私网网段）
security-policy
 rule name policy1
  source-zone untrust
  destination-zone dmz
  destination-address 10.2.0.0 24
  action permit
 quit
quit

# 3) NAT Server：Web(8080→80) 与 FTP(21→21)
nat server policy_web protocol tcp global 1.1.1.10 8080 inside 10.2.0.7 www unr-route
nat server policy_ftp protocol tcp global 1.1.1.10 ftp inside 10.2.0.8 ftp unr-route

# 4) FTP NAT ALG
firewall interzone dmz untrust
 detect ftp
quit

# 5) 缺省路由
ip route-static 0.0.0.0 0.0.0.0 1.1.1.254

return

# 运营商侧需有到 1.1.1.10 的路由指向本设备
# 验证：display nat server / display firewall server-map
```

## 8. ASPF（FTP/TFTP 多通道协议 + Java 控件阻断）

说明：FTP 为预定义协议，域间 detect ftp 即可；TFTP 无预定义，用 ACL 匹配后 detect user-defined <acl> outbound；detect java-blocking 可阻断危险 Java 控件。参数按实际替换。（来源：华为USG6000E V600R007C20 产品文档"CLI举例：配置FTP/TFTP协议的ASPF"）

```
system-view

# 1) 接口与安全区域（员工 Trust、服务器 DMZ、外网 Untrust）
interface GigabitEthernet0/0/1
 ip address 192.168.1.1 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 10.1.1.1 255.255.255.0
quit
interface GigabitEthernet0/0/3
 ip address 1.1.1.1 255.255.255.0
quit
firewall zone trust
 add interface GigabitEthernet0/0/1
quit
firewall zone dmz
 add interface GigabitEthernet0/0/2
quit
firewall zone untrust
 add interface GigabitEthernet0/0/3
quit

# 2) ACL 定义 TFTP 流量
acl number 3001
 rule 5 permit udp destination-port eq tftp
quit

# 3) 域间 ASPF：FTP 预定义 + TFTP 自定义
firewall interzone trust dmz
 detect ftp
 detect user-defined 3001 outbound
quit

# 4) 阻断外网危险 Java 控件（可选）
firewall interzone trust untrust
 detect java-blocking
quit

return

# 验证：display firewall interzone / display firewall session table
```

## 9. 镜像模式双机热备（HRP）

说明：先配心跳口/管理口（加入 DMZ）并放行 local↔DMZ 安全策略；hrp track interface 监控业务口，hrp interface ... remote 指定心跳口，hrp enable 启用；备机加 hrp standby-device；主机 hrp mirror config enable 开镜像模式、hrp mgt-interface 指定管理口，用户视图 hrp sync config 批量同步；镜像模式下业务接口/路由只需在一台配置，自动备份到另一台。参数按实际替换。（来源：华为USG6000E V600R007C20 产品文档"CLI举例：配置镜像模式双机热备（路由模式）"）

```
# ===== FW_A（主机）=====
system-view

# 1) 心跳口与双机管理口（业务口配置镜像模式后自动同步，此处不配）
interface GigabitEthernet0/0/7
 ip address 10.10.0.1 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 172.16.1.1 255.255.255.0
quit
firewall zone dmz
 add interface GigabitEthernet0/0/2
 add interface GigabitEthernet0/0/7
quit

# 2) 放行 local 与 DMZ 之间的心跳/管理流量
security-policy
 rule name ha_local_to_dmz
  source-zone local dmz
  destination-zone local dmz
  action permit
 quit
quit

# 3) VGMP 监控业务口 + 心跳口 + 启用 HRP
hrp track interface GigabitEthernet0/0/1
hrp track interface GigabitEthernet0/0/3
hrp interface GigabitEthernet0/0/7 remote 10.10.0.2
hrp enable

# 4) 镜像模式 + 双机管理口（自动备份到对端）
hrp mirror config enable
hrp mgt-interface GigabitEthernet0/0/2
return

# 5) 用户视图手工批量备份，同步两台配置
hrp sync config

# ===== FW_B（备机）=====
system-view
interface GigabitEthernet0/0/7
 ip address 10.10.0.2 255.255.255.0
quit
interface GigabitEthernet0/0/2
 ip address 172.16.1.2 255.255.255.0
quit
firewall zone dmz
 add interface GigabitEthernet0/0/2
 add interface GigabitEthernet0/0/7
quit
security-policy
 rule name ha_local_to_dmz
  source-zone local dmz
  destination-zone local dmz
  action permit
 quit
quit
hrp track interface GigabitEthernet0/0/1
hrp track interface GigabitEthernet0/0/3
hrp standby-device
hrp interface GigabitEthernet0/0/7 remote 10.10.0.1
hrp enable
return

# 验证：display hrp state
```

> AI生成