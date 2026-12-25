# H3C 防火墙参考示例库（SecPath F1000 / F5000 系列，Comware V7）

> 来源：V1.0 现网实战示例 + 厂商命令大全（SecPath V7 防火墙）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、security-policy ip 安全策略、object-group 对象组；注释用 #；默认域间拒绝，需显式放行。注意定制固件语法漂移：nat global-policy 规则为 rule name 无序号（标准 V7 部分版本为 nat policy + 带序号 rule，刷入前先用 ? 确认）。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 安全策略（对象组 + 域间放行） |
| 2 | NAT（源 NAT + NAT Server） |
| 3 | 开启 SSH 登录（含 Local 域放行） |
| 4 | 接口与安全区域 |
| 5 | 安全域 + 域间实例（zone-pair + ASPF + 包过滤） |
| 6 | 对象组 + 对象策略（object-policy，按部门精细放行） |
| 7 | NAT 内部服务器（接口式 nat server，标准 V7 写法） |
| 8 | NAT hairpin（内网用户经公网地址访问内网服务器） |
| 9 | ASPF 应用层检测（状态化放行返回报文） |

## 1. 安全策略（对象组 + 域间放行）

说明：先建地址对象组，再在 security-policy ip 下建规则；源/目的安全区域 + 对象组 + action pass；规则按序号从小到大匹配。
> 版本注：security-policy ip 为现网定制固件/较新 V7 写法；R9115 手册用 zone-pair + object-policy/packet-filter（见示例 5/6）。两种风格均保留，刷入前以设备 ? 确认支持哪种。

```
system-view

# 1) 地址对象组
object-group ip address office-net
 network subnet 192.168.10.0 255.255.255.0
quit

# 2) 域间安全策略：内网 → 外网
security-policy ip
 rule 10 name trust_to_untrust
  source-zone Trust
  destination-zone Untrust
  source-ip office-net
  action pass
 quit
quit

return
save force

# 验证：display security-policy ip / display session table
# TODO：部分定制固件 rule 不带序号（rule name xxx），以设备 ? 帮助为准
```

## 2. NAT（源 NAT + NAT Server）

说明：按现网定制固件写法，源 NAT 用 nat global-policy + rule name（无序号）；easy-ip 复用出接口地址。NAT Server 发布内网服务器后，还需安全策略放行外网访问。

```
system-view

# 1) 源 NAT：内网出方向复用 WAN 口地址
nat global-policy
 rule name snat_office
  source-zone Trust
  destination-zone Untrust
  source-ip office-net
  action easy-ip GigabitEthernet1/0/0
 quit
quit

# 2) NAT Server：公网 8080 → 内网服务器 80
nat server protocol tcp global 202.100.1.10 8080 inside 192.168.10.100 80
# TODO：NAT Server 命令在不同 V7 版本/定制固件上写法有差异，先 nat server ? 确认

# 3) 放行外网访问发布的服务器
security-policy ip
 rule 20 name untrust_to_server
  source-zone Untrust
  destination-zone Trust
  destination-ip 192.168.10.100 32
  service tcp destination-port 80
  action pass
 quit
quit

return
save force

# 验证：display nat global-policy / display nat server
```

## 3. 开启 SSH 登录（含 Local 域放行）

说明：SSH 主体与 H3C 交换机一致（密码不小于 10 位）；防火墙差异：访问设备本身的流量属于 → Local 域，必须加安全策略放行，否则连不上。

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

# 放行管理流量到 Local 域（源区域按实际入接口所属区域改）
security-policy ip
 rule 30 name permit_ssh
  source-zone Trust
  destination-zone Local
  service ssh
  action pass
 quit
quit

return
save force

# 验证：display ssh server status / display local-user
```

## 4. 接口与安全区域

说明：防火墙业务接口必须加入安全区域才参与策略转发；默认区域 Trust/Untrust/DMZ/Local/Management。

```
system-view

# 1) 内网接口
interface GigabitEthernet1/0/1
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 外网接口
interface GigabitEthernet1/0/0
 ip address 202.100.1.10 255.255.255.252
quit

# 3) 接口加入安全区域
security-zone name Trust
 import interface GigabitEthernet1/0/1
quit
security-zone name Untrust
 import interface GigabitEthernet1/0/0
quit

return
save force

# 验证：display security-zone
```

## 5. 安全域 + 域间实例（zone-pair + ASPF + 包过滤）

说明：本手册（R9115）标准写法：接口加入安全域后，用 zone-pair security source X destination Y 建域间实例，实例上应用 packet-filter（ACL）与 aspf policy；未配域间实例的方向默认拒绝。与示例 1 的 security-policy ip 写法属不同版本风格，刷入前先用 ? 确认设备支持哪种。（来源：防火墙配置指导(V7) R9115「安全域典型配置举例」）

```
system-view

# 1) 接口加入安全域：内网 Trust、服务器 DMZ、外网 Untrust
security-zone name trust
 import interface gigabitethernet 1/0/1
quit
security-zone name dmz
 import interface gigabitethernet 1/0/2
quit
security-zone name untrust
 import interface gigabitethernet 1/0/3
quit

# 2) ACL 3500：允许 IP 流量
acl number 3500
 rule permit ip
quit

# 3) ASPF 策略 1：检测 FTP（多通道协议，按需替换 detect 协议）
aspf policy 1
 detect ftp
quit

# 4) Trust→Untrust 域间实例：放行内网访问外网，返回报文经 ASPF 会话通过
zone-pair security source trust destination untrust
 aspf apply policy 1
 packet-filter 3500
quit

# 5) Trust→DMZ 域间实例：放行内网访问服务器区
zone-pair security source trust destination dmz
 aspf apply policy 1
 packet-filter 3500
quit

# 验证：display security-zone / display zone-pair security / display aspf session ipv4
# 接口/ACL 编号均为原例值，按实际替换；外网主动访问内网/DMZ 默认被拒
```

## 6. 对象组 + 对象策略（object-policy，按部门精细放行）

说明：自定义安全域按部门划分；object-group ip address 建地址对象组、object-group service 建服务对象组；object-policy ip 下 rule pass/drop 引用对象组（可带 time-range）；zone-pair 域间实例上 object-policy apply ip 应用。本手册版本用对象策略而非 security-policy ip，先 ? 确认。（来源：防火墙配置指导(V7) R9115「对象策略典型配置举例-对象策略规则配置举例」）

```
system-view

# 1) 时间段：工作日 8:00-18:00
time-range work 08:00 to 18:00 working-day

# 2) 自定义安全域（按部门）
security-zone name president
 import interface gigabitethernet 1/0/2
quit
security-zone name finance
 import interface gigabitethernet 1/0/3
quit
security-zone name market
 import interface gigabitethernet 1/0/4
quit
security-zone name database
 import interface gigabitethernet 1/0/1
quit

# 3) 地址对象组 + 服务对象组
object-group ip address president
 network subnet 192.168.1.0 24
quit
object-group ip address finance
 network subnet 192.168.2.0 24
quit
object-group ip address market
 network subnet 192.168.3.0 24
quit
object-group ip address database
 network subnet 192.168.0.0 24
quit
object-group service web
 service 6 destination eq 8080
quit

# 4) 对象策略：总裁办任意时间放行；财务部仅工作时间；市场部拒绝
object-policy ip president-database
 rule pass source-ip president destination-ip database service web
quit
object-policy ip finance-database
 rule pass source-ip finance destination-ip database service web time-range work
quit
object-policy ip market-database
 rule drop source-ip market destination-ip database service web
quit

# 5) 域间实例应用对象策略
zone-pair security source president destination database
 object-policy apply ip president-database
quit
zone-pair security source finance destination database
 object-policy apply ip finance-database
quit
zone-pair security source market destination database
 object-policy apply ip market-database
quit

# 验证：display object-policy ip / display zone-pair security
# 网段/端口（原例 Web 服务为 8080）/接口均为原例值，按实际替换
```

## 7. NAT 内部服务器（接口式 nat server，标准 V7 写法）

说明：本手册标准 V7 写法在出接口下配 nat server（区别于示例 2 定制固件的 nat global-policy 风格）；知名服务可用 ftp/http/smtp 端口名。发布后仍需域间策略放行外网访问。（来源：防火墙配置指导(V7) R9115「NAT典型配置举例-外网用户通过外网地址访问内网服务器」）

```
system-view

# 出接口（接口 IP 按组网先配好，原例略）
interface gigabitethernet 1/0/2
 nat server protocol tcp global 202.38.1.1 21 inside 10.110.10.3 ftp
 nat server protocol tcp global 202.38.1.1 80 inside 10.110.10.1 http
 nat server protocol tcp global 202.38.1.1 8080 inside 10.110.10.2 http
 nat server protocol tcp global 202.38.1.1 smtp inside 10.110.10.4 smtp
quit

# 验证：display nat all（NAT internal server information，Config status: Active）
# 公网/内网地址与端口均为原例值，按实际替换；刷入前先 nat server ? 确认本设备写法
```

## 8. NAT hairpin（内网用户经公网地址访问内网服务器）

说明：外网侧接口配 nat server + Easy IP 出方向动态转换（nat outbound 绑 ACL）；内网侧接口使能 nat hairpin enable，实现内网主机用公网地址访问内网服务器（C/S 模式）。（来源：防火墙配置指导(V7) R9115「NAT典型配置举例-内网用户通过NAT地址访问内网服务器」）

```
system-view

# 1) ACL 2000：允许内网网段做地址转换
acl number 2000
 rule permit source 192.168.1.0 0.0.0.255
quit

# 2) 外网侧接口：内部服务器 + Easy IP 源转换
interface gigabitethernet 1/0/2
 nat server protocol tcp global 202.38.1.2 inside 192.168.1.4 ftp
 nat outbound 2000
quit

# 3) 内网侧接口：使能 NAT hairpin
interface gigabitethernet 1/0/1
 nat hairpin enable
quit

# 验证：display nat all
# 地址/接口均为原例值，按实际替换；内网主机用 202.38.1.2 访问内网 FTP 服务器
```

## 9. ASPF 应用层检测（状态化放行返回报文）

说明：包过滤（packet-filter）只按 ACL 静态放行；ASPF 为已放行连接创建会话表项，允许返回报文进入内网，并检测 FTP 等多通道协议的数据通道。aspf policy 下 detect 指定应用协议，域间实例上 aspf apply policy 应用。（来源：防火墙配置指导(V7) R9115「ASPF典型配置举例-安全域间实例上的ASPF典型配置举例」）

```
system-view

# 1) ACL 3500：允许内网 IP 流量出外网（可细化到具体应用）
acl number 3500
 rule permit ip
quit

# 2) 接口加入安全域
security-zone name trust
 import interface gigabitethernet 1/0/2
quit
security-zone name untrust
 import interface gigabitethernet 1/0/1
quit

# 3) ASPF 策略 1：检测 FTP
aspf policy 1
 detect ftp
quit

# 4) 域间实例：先包过滤放行，再应用 ASPF
zone-pair security source trust destination untrust
 packet-filter 3500
 aspf apply policy 1
quit

# 验证：display aspf session ipv4（可见内网发起连接的会话表项）
# 外网主动发起的连接被拒；内网发起的 FTP 连接返回报文经会话表放行
```

> AI生成