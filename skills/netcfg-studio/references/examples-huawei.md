# 华为 VRP 参考示例库

> 来源：NetCfg Studio 示例库（内置 + 现网实战覆盖）。
> 示例仅作命令写法与视图层级参考：参数（IP、VLAN、用户名、密码、接口编号等）一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：华为VRP：除非必须要quit，尽量减少quit，比如interface range就需要quit退出，其他的尽量不要quit，有quit后，一旦命令出错，刷配置就退出登录框了，很麻烦；注意V600版本的接口为GE1/0/1这种格式，为了兼容，接口按用户提供的接口格式；在写脚本的时候，按y确认的行是单独的一行，且y前面不能有空格和其他字符，严格按照示例提供的格式，包括空行也不能删除，删除就可能报错

## 1. 华为 S 系列交换机 · Eth-Trunk（LACP）链路聚合

说明：成员口属性必须一致

```
interface GigabitEthernet0/0/1
 clear configuration this
interface GigabitEthernet0/0/2
 clear configuration this
interface Eth-Trunk1
 mode lacp-static
 port link-type trunk
 port trunk allow-pass vlan 10 20 30 100
interface GigabitEthernet0/0/1
 eth-trunk 1
interface GigabitEthernet0/0/2
 eth-trunk 1
quit
#
```

## 2. 华为 S 系列交换机 · DHCP 服务器 + Snooping

说明：网关地址需与 VLANIF 一致；Snooping 上行口设信任，接入口不信任。

```
system-view
dhcp enable

# 1) 先配网关
interface Vlanif10
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 地址池
ip pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 excluded-ip-address 192.168.10.1 192.168.10.20
 lease day 3 hour 0 minute 0
 option 66 ip-address 10.10.30.9
quit
interface Vlanif10
 dhcp select global
quit

# 3) DHCP Snooping 防私接
dhcp snooping enable
interface GigabitEthernet0/0/24
 dhcp snooping trusted
quit
interface GigabitEthernet0/0/1
 dhcp snooping enable
 dhcp snooping check dhcp-giaddr enable
quit
dhcp snooping user-bind check-item ip-address mac-address

return
save

# 验证：display ip pool / display dhcp snooping user-bind all
```

## 3. 华为 S 系列交换机 · NTP 客户端

说明：先保证到 NTP 服务器三层可达；建议与日志时间戳一起配。

```
system-view
clock timezone CST add 08:00:00

# 1) NTP 服务器与源接口
ntp-service unicast-server 10.10.10.1
ntp-service source-interface Vlanif100
ntp-service authentication enable
ntp-service authentication-keyid 1 authentication-mode hmac-sha256 cipher Ntp@Key123
ntp-service reliable authentication-keyid 1

# 2) 让日志带上时间
info-center timestamp log date precision-time millisecond

return
save

# 验证：display ntp status / display clock
```

## 4. 华为 · 配置OLT/ONU 示例

说明：严格按示例格式生成配置脚本，包括空行，y，这里quit不能省，前面不能有空格，需要替换用户提供的参数

```
interface gpon 0/1

ont port native-vlan 9 1 eth 1 vlan 8

ont port native-vlan 9 1 eth 2 vlan 17

ont port native-vlan 9 1 eth 3 vlan 7

ont port native-vlan 9 1 eth 4 vlan 18

quit

multi-service-port vlan 8 ont 0/1/9 1 gemindex 8 user-vlan 8 inbound traffic-table index 6 outbound traffic-table index 6
y
multi-service-port vlan 17 ont 0/1/9 1 gemindex 17 user-vlan 17 inbound traffic-table index 6 outbound traffic-table index 6
y
multi-service-port vlan 7 ont 0/1/9 1 gemindex 7 user-vlan 7 inbound traffic-table index 6 outbound traffic-table index 6
y
multi-service-port vlan 18 ont 0/1/9 1 gemindex 18 user-vlan 18 inbound traffic-table index 6 outbound traffic-table index 6
y
```

## 5. 华为 S 系列交换机 · SNMPv3 与 Trap

```
snmp-agent group v3 admin privacy read-view iso write-view iso notify-view iso
snmp-agent target-host host-name eSight trap address udp-domain 30.244.32.60 params securityname esight-admin v3 privacy
#
snmp-agent mib-view included iso iso
snmp-agent usm-user v3 esight-admin
snmp-agent usm-user v3 esight-admin group admin
snmp-agent usm-user v3 esight-admin authentication-mode sha2-256 
snmp-agent usm-user v3 esight-admin privacy-mode 

#
snmp-agent protocol source-interface Vlanif10
#
snmp-agent trap enable
#
```

## 6. 华为 S 系列交换机 · 开启 SSH 登录

说明：注意默认是V600版本，V600版本为新版本，V200版本为老版本

```
严格按照如下格式生成华为设备ssh配置脚本，当然需要替换用户提供的用户名和密码
stelnet server enable
ssh client first-time enable
ssh authentication-type default password
ssh user huawei
ssh user huawei authentication-type password
ssh user huawei service-type stelnet

aaa
local-aaa-user password policy administrator
undo password alert original
local-user huawei password ir Admin@123
local-user huawei service-type http ssh terminal
y
local-user huawei privilege level 3  #注意默认按V600版本，V200版本为level 15
y
quit
user-interface vty 0 4
authentication-mode aaa
protocol inbound ssh
quit
ssh server-source all-interface
y

注意：如果是华为防火墙，aaa下的配置换成这个,其他不变：
aaa
 manager-user admin
  password cipher Admin@123
  service-type ssh
  level 15
  quit
 quit
防火墙还需要在接口上加上service-manage，如下：
interface Vlanif1
service-manage all permit
```

## 7. 华为 S 系列交换机 · iStack 堆叠（两台）

说明：版本必须一致；改成员编号与优先级后需保存并重启；MAD 建议直连检测 + BFD。

```
# ===== 设备1（计划主）=====
system-view
stack slot 0 priority 200
stack slot 0 renumber 1
interface stack-port 0/1
 port interface XGigabitEthernet0/0/1 enable
 port interface XGigabitEthernet0/0/2 enable
quit
quit
save
reboot

# ===== 设备2（计划备）=====
system-view
stack slot 0 priority 100
stack slot 0 renumber 2
interface stack-port 0/2
 port interface XGigabitEthernet0/0/1 enable
 port interface XGigabitEthernet0/0/2 enable
quit
quit
save
reboot

# ===== 堆叠建立后：双主机检测（MAD）=====
system-view
interface Eth-Trunk10
 mode lacp-static
quit
interface GigabitEthernet1/0/23
 eth-trunk 10
quit
interface GigabitEthernet2/0/23
 eth-trunk 10
quit
mad detect mode relay
return
save

# 验证：display stack / display stack configuration / display mad verbose
```

## 8. 华为 S 系列交换机 · Syslog 日志主机

说明：日志级别 informational；配合 NTP 时间同步才能对上排障时间线。

```
system-view
info-center enable

# 1) 日志主机与级别
info-center loghost 10.10.10.2
info-center loghost 10.10.10.2 facility local5
info-center source default channel 2 log level informational

# 2) 时间戳、序列号与日志缓冲
info-center timestamp log date precision-time millisecond
info-center logbuffer size 1024
info-center format unix

# 3) 日志写入设备文件（便于取证）
info-center logfile size 8192
info-center source default channel 9 log level warning

return
save

# 验证：display info-center / display logbuffer
```

## 9. 华为 S 系列交换机 · 开启 Web/HTTPS 管理

说明：需设备已加载 web 包（display web package）；关闭明文 HTTP，仅管理网段可访问。

```
system-view

# 1) Web 用户
aaa
 local-user webadmin password irreversible-cipher Web@12345
 local-user webadmin privilege level 15
 local-user webadmin service-type http
quit

# 2) 加载证书（自签名，按提示填写国家/组织）
pki rsa local-key-pair create
pki realm default
 quit

# 3) 开启 HTTPS（默认端口 443），HTTP 仅用于跳转或直接关闭
http server enable
http secure-server enable
http server port 80
http secure-server port 443
undo http server enable

# 4) 限制访问来源
acl 2001
 rule 5 permit source 10.10.0.0 0.0.255.255
quit
http server acl 2001
http secure-server acl 2001

return
save

# 验证：display http server / display web users
```

> AI生成
