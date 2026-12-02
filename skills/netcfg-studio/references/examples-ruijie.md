# 锐捷 RGOS 参考示例库

> 来源：NetCfg Studio 示例库（内置 + 现网实战覆盖）。
> 示例仅作命令写法与视图层级参考：参数（IP、VLAN、用户名、密码、接口编号等）一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：锐捷 RGOS：configure terminal 进入、interface GigabitEthernet 0/1、show running-config 查看、write 保存；注释用 !

## 1. 锐捷 RG-S 系列交换机 · AggregatePort（LACP）

说明：锐捷聚合口叫 AggregatePort；成员口用 port-group 加入。

```
configure terminal

! 1) 创建聚合口
interface AggregatePort 1
 description to-CORE-SW-02
 switchport mode trunk
 switchport trunk allowed vlan 10,20,30,100
 exit

! 2) 成员口加入（LACP 动态）
interface range GigabitEthernet 0/1-2
 port-group 1 mode active
 exit

! 3) 负载分担与最小链路
aggregateport load-balance src-dst-ip
interface AggregatePort 1
 lacp short-timeout
 exit

end
write

! 验证：show aggregatePort summary / show lacp summary
```

## 2. 锐捷 RG-S 系列交换机 · DHCP 服务器 + Snooping

说明：锐捷用 service dhcp + ip dhcp pool；Snooping 上行口设 trust。

```
configure terminal
service dhcp

! 1) 网关
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit

! 2) 地址池
ip dhcp pool vlan10
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 dns-server 114.114.114.114 223.5.5.5
 lease 3 0 0
 option 66 ip 10.10.30.9
 exit
ip dhcp excluded-address 192.168.10.1 192.168.10.20

! 3) DHCP Snooping
ip dhcp snooping
interface GigabitEthernet 0/24
 ip dhcp snooping trust
 exit
interface range GigabitEthernet 0/1-20
 ip dhcp snooping limit rate 20
 exit

end
write

! 验证：show ip dhcp binding / show ip dhcp snooping binding
```

## 3. 锐捷 RG-S 系列交换机 · NTP 客户端

说明：锐捷 ntp server 指定服务器；clock timezone 设北京时间。

```
configure terminal
clock timezone BJ add 8 0
ntp authentication-key 1 md5 Ntp@Key123
ntp authenticate
ntp trusted-key 1
ntp server 10.10.10.1 key 1
ntp source vlan 100
exit
end
write

! 验证：show ntp status / show clock
```

## 4. 锐捷 RG-S 系列交换机 · SNMPv3 与 Trap

说明：锐捷 v3 用 snmp-server user ... auth sha priv aes；团体字方案仅作兼容。

```
configure terminal
snmp-server enable traps
snmp-server view iso-view iso included

! 1) v3 用户：认证 SHA + 加密 AES
snmp-server group ro-group v3 priv read iso-view
snmp-server user monitor_ro ro-group v3 auth sha Snmp@Auth123 priv aes Snmp@Priv123

! 2) v2c 兼容（可选，必须限制来源）
snmp-server community Snmp@Read123 ro MGMT-ACL

! 3) Trap 目的主机
snmp-server host 10.10.10.2 traps version 3 priv monitor_ro
snmp-server trap-source vlan 100

! 4) 限制来源 ACL
ip access-list standard MGMT-ACL
 permit 10.10.10.0 0.0.0.255
 deny any
 exit

end
write

! 验证：show snmp / show snmp user
```

## 5. 锐捷 RG-S 系列交换机 · 开启 SSH 登录

说明：先 enable secret 再开 SSH；VTY 用 login local 走本地账号。

```
configure terminal
hostname CORE-SW-01

! 1) 管理 VLAN 与地址
vlan 100
 name MGMT
exit
interface vlan 100
 ip address 192.168.100.2 255.255.255.0
exit
ip route 0.0.0.0 0.0.0.0 192.168.100.1

! 2) 特权密码与本地用户
enable secret level 15 Admin@12345
username netadmin privilege 15 password Admin@12345

! 3) 开启 SSH 服务
enable service ssh-server
crypto key generate rsa modulus 2048
ip ssh version 2
ip ssh authentication-retries 3
ip ssh time-out 60

! 4) VTY 只允许 SSH 登录
line vty 0 4
 login local
 transport input ssh
 exec-timeout 10 0
exit

! 5) 限制来源并关闭 Telnet
ip access-list standard MGMT-ACL
 permit 10.10.0.0 0.0.255.255
 deny any
exit
line vty 0 4
 access-class MGMT-ACL in
exit
no enable service telnet-server

end
write

! 验证：show ip ssh / show users
```

## 6. 锐捷 RG-S 系列交换机 · VSU 虚拟交换单元（两台）

说明：VSU 需要 switch virtual domain + 成员优先级 + VSL 端口；BFD 做双主机检测。

```
! ===== 设备1（计划主）=====
configure terminal
switch virtual domain 10
 switch 1
  switch 1 priority 200
  switch 1 description SW1
 exit
 vsl-port
  port-member interface TenGigabitEthernet 0/49,0/50
 exit
exit
vsl-port-configuration active
end
write
reload

! ===== 设备2（计划备）=====
configure terminal
switch virtual domain 10
 switch 2
  switch 2 priority 100
  switch 2 description SW2
 exit
 vsl-port
  port-member interface TenGigabitEthernet 0/49,0/50
 exit
exit
vsl-port-configuration active
end
write
reload

! ===== VSU 建立后：BFD 双主机检测 =====
configure terminal
interface TenGigabitEthernet 1/0/47
 no switchport
 ip address 1.1.1.1 255.255.255.252
 exit
interface TenGigabitEthernet 2/0/47
 no switchport
 ip address 1.1.1.2 255.255.255.252
 exit
switch virtual domain 10
 dual-active detection bfd
  bfd local ip 1.1.1.1 interface TenGigabitEthernet 1/0/47
  bfd neighbor ip 1.1.1.2
 exit
exit
end
write

! 验证：show switch virtual / show switch virtual dual-active summary
```

## 7. 锐捷 RG-S 系列交换机 · Syslog 日志主机

说明：锐捷用 logging server + logging buffered；级别 informational。

```
configure terminal
logging on

! 日志主机与级别
logging server 10.10.10.2
logging facility local5
logging trap informational
logging source-interface vlan 100

! 本地缓冲与时间戳
logging buffered 8192 informational
service timestamps log datetime msec localtime

end
write

! 验证：show logging
```

## 8. 锐捷 RG-S 系列交换机 · 开启 Web 管理

说明：Web 管理依赖 http 服务；HTTPS 需先导入或生成证书。

```
configure terminal

! 1) Web 用户与权限
username webadmin privilege 15 password Web@12345

! 2) 开启 HTTP / HTTPS
enable service http
enable service https
ip http port 80
ip http secure-port 443

! 3) 生成自签名证书
crypto pki trustpoint local
 enrollment selfsigned
 subject-name CN=CORE-SW-01
exit
crypto pki enroll local

! 4) 关闭明文 HTTP 并限制来源
no enable service http
ip access-list standard WEB-ACL
 permit 10.10.0.0 0.0.255.255
 deny any
exit
ip http access-class WEB-ACL

end
write

! 验证：show ip http / show web users
```

> AI生成
