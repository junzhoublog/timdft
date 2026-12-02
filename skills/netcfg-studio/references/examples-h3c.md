# H3C Comware 参考示例库

> 来源：NetCfg Studio 示例库（内置 + 现网实战覆盖）。
> 示例仅作命令写法与视图层级参考：参数（IP、VLAN、用户名、密码、接口编号等）一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：H3C Comware：system-view 进入视图、interface GigabitEthernet1/0/1、display 查看

## 1. H3C S 系列交换机 · Bridge-Aggregation（LACP）

说明：成员口用 port link-aggregation group；聚合口与成员口属性需一致。

```
system-view

# 1) 创建聚合口
interface Bridge-Aggregation 1
 description to-CORE-SW-02
 link-aggregation mode dynamic
 port link-type trunk
 port trunk permit vlan 10 20 30 100
quit

# 2) 成员口加入聚合组
interface GigabitEthernet 1/0/1
 default
 port link-aggregation group 1
quit
interface GigabitEthernet 1/0/2
 default
 port link-aggregation group 1
quit

# 3) 最小激活链路数与负载分担
interface Bridge-Aggregation 1
 link-aggregation selected-port minimum 2
quit
link-aggregation load-sharing mode source-ip destination-ip
lacp system-priority 32768

return
save force

# 验证：display link-aggregation verbose / display interface Bridge-Aggregation 1
```

## 2. H3C S 系列交换机 · DHCP 服务器 + Snooping

说明：Comware V7 用 dhcp server ip-pool；网关在 VLAN 接口上。

```
system-view
dhcp enable

# 1) 网关
interface Vlan-interface 10
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 地址池
dhcp server ip-pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 forbidden-ip 192.168.10.1 192.168.10.20
 expired day 3
 option 66 ip-address 10.10.30.9
quit
interface Vlan-interface 10
 dhcp server apply ip-pool vlan10
quit

# 3) DHCP Snooping
dhcp snooping enable
interface GigabitEthernet 1/0/24
 dhcp snooping trust
quit
interface GigabitEthernet 1/0/1
 dhcp snooping enable
quit

return
save force

# 验证：display dhcp server ip-in-use / display dhcp snooping binding
```

## 3. H3C S 系列交换机 · NTP 客户端

说明：V7 语法：ntp-service enable + ntp-service unicast-server。

```
system-view
clock timezone Beijing add 08:00:00
ntp-service enable
ntp-service unicast-server 10.10.10.1
ntp-service source Vlan-interface 100
ntp-service authentication enable
ntp-service authentication-keyid 1 authentication-mode hmac-sha256 cipher Ntp@Key123
ntp-service reliable authentication-keyid 1

info-center timestamp log date precision-time millisecond
return
save force

# 验证：display ntp-service status / display clock
```

## 4. H3C S 系列交换机 · SNMPv3 与 Trap

说明：V7 用 snmp-agent usm-user v3 ... acl；查看用 display snmp-agent usm-user。

```
system-view
snmp-agent
snmp-agent sys-info version v3
snmp-agent mib-view include iso iso

# v3 用户：认证 SHA + 加密 AES128
snmp-agent usm-user v3 monitor_ro group ro-group
snmp-agent usm-user v3 monitor_ro authentication-mode sha
# 认证密码（示例 Snmp@Auth123）
snmp-agent usm-user v3 monitor_ro privacy-mode aes128
# 加密密码
snmp-agent group v3 ro-group privacy read-view iso
snmp-agent usm-user v3 monitor_ro acl 2000

# v2c 兼容（可选，必须限制来源）
snmp-agent sys-info version v3 v2c
snmp-agent community read cipher Snmp@Read123 acl 2000

# Trap 目的主机
snmp-agent target-host trap address udp-domain 10.10.10.2 params securityname monitor_ro v3 privacy
snmp-agent trap enable
snmp-agent trap source Vlan-interface 100

acl basic 2000
 rule 5 permit source 10.10.10.0 0.0.0.255
quit

return
save force

# 验证：display snmp-agent sys-info / display snmp-agent usm-user
```

## 5. H3C S 系列交换机 · 开启 SSH 登录

说明：注意华三密码要不小于10位，密码如果小于10位，提醒用户重新输入符合要求的密码

```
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
```

## 6. H3C S 系列交换机 · IRF 堆叠（两台）

说明：注意不要缺少脚本里面的y，不然刷脚本的时候没有y确认，脚本就不生效

```
交换机1(Master)

irf member 1 priority 32
interface range Ten-GigabitEthernet 1/0/27 to Ten-GigabitEthernet 1/0/28
 shutdown
 quit
irf-port 1/1
 port group interface Ten-GigabitEthernet 1/0/27
y
 port group interface Ten-GigabitEthernet 1/0/28
y
 quit
interface range Ten-GigabitEthernet 1/0/27 to Ten-GigabitEthernet 1/0/28
 undo shutdown
 quit
save force
irf-port-configuration active

交换机2(Slave)

irf member 1 renumber 2
y
quit
reboot

interface range Ten-GigabitEthernet 2/0/27 to Ten-GigabitEthernet 2/0/28
 shutdown
 quit
irf-port 2/2
 port group interface Ten-GigabitEthernet 2/0/27
y
 port group interface Ten-GigabitEthernet 2/0/28
y
 quit
interface range Ten-GigabitEthernet 2/0/27 to Ten-GigabitEthernet 2/0/28
 undo shutdown
 quit
save force
irf-port-configuration active

MAD BFD 检测配置
vlan 4000
 port GigabitEthernet 1/0/24 GigabitEthernet 2/0/24
 quit
interface vlan-interface 4000
 mad bfd enable
 mad ip add 192.168.253.1 24 member 1
 mad ip add 192.168.253.2 24 member 2
 quit
interface range GigabitEthernet 1/0/24 GigabitEthernet 2/0/24
 undo stp enable
 quit
save force
```

## 7. H3C S 系列交换机 · Syslog 日志主机

说明：V7 用 info-center loghost + info-center source。

```
system-view
info-center enable

# 日志主机
info-center loghost 10.10.10.2
info-center loghost 10.10.10.2 facility local5
info-center source default loghost level informational

# 时间戳 / 序列号 / 缓冲
info-center timestamp log date precision-time millisecond
info-center logbuffer size 1024

return
save force

# 验证：display info-center / display logbuffer
```

## 8. H3C S 系列交换机 · 开启 Web/HTTPS 管理

说明：用户角色用 network-admin，HTTPS 默认 443。

```
参考以下脚本开启华三交换机web管理，如果用户要求同时开启ssh，共用用户名密码，可合并配置脚本
ip http enable
ip https enable
local-user admin
 password simple Admin@1234
 authorization-attribute user-role network-admin
 service-type http https
 quit
user-interface vty 0 4
 authentication-mode scheme
 quit
```

> AI生成
