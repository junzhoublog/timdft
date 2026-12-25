# 锐捷 WLAN 无线控制器参考示例库（RG-WS6008 / WS6108 / WS7208 系列 AC，RGOS）

> 来源：V1.0 现网实战示例 + 厂商命令大全（锐捷 AC 通用写法）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、wlan-config 定义 WLAN 业务、ap-config 管理 AP、ap-group 的 interface-mapping 绑定 WLAN 与用户 VLAN、wlansec 配置无线加密/安全；show 查看、write 保存；注释用 !。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | AP 上线（DHCP Option 138 发现 AC） |
| 2 | WLAN 业务配置（SSID + 加密 + VLAN） |
| 3 | 射频管理（信道 / 功率） |
| 4 | 瘦 AP 单 WLAN 业务完整配置（AC + 核心交换机） |
| 5 | 多 WLAN 业务（多 SSID 关联不同 VLAN） |
| 6 | 射频管理（信道 / 功率 / 频宽） |
| 7 | WLAN 安全（端口安全 + ARP 检查 + 防网关 ARP 欺骗） |
| 8 | AP 接入用户数限制（sta-limit） |
| 9 | VAC 无线虚拟化（组网要点 + 验证） |

## 1. AP 上线（DHCP Option 138 发现 AC）

说明：锐捷 AP 通过 DHCP Option 138 获取 AC 地址；AP 管理 VLAN 的网关建议在 AC 或核心交换机上；AP 零配置上线后在 ap-config 中统一管理。

```
configure terminal

! 1) AP 管理 VLAN 与地址池
vlan 100
 exit
interface vlan 100
 ip address 192.168.100.1 255.255.255.0
 exit
service dhcp
ip dhcp pool ap-pool
 network 192.168.100.0 255.255.255.0
 default-router 192.168.100.1
 option 138 ip 192.168.100.1
 exit

end
write

! 注：WLAN 业务下发不经 ap-config，而是 ap-group default 下 interface-mapping <wlan-id> <用户vlan>（见示例2/4）
! 验证：show ap-config summary / show ac-config client by-ap-name
```

## 2. WLAN 业务配置（SSID + 加密 + VLAN）

说明：wlan-config <编号> <SSID> 创建业务（11.x 默认广播 SSID）；WPA2-PSK 加密在 wlansec 下用 security rsn 系列命令；业务 VLAN 经 ap-group default 的 interface-mapping 绑定（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110，无线加密/单WLAN业务章节）。

```
configure terminal

! 1) 创建 WLAN 业务（11.x 默认广播 SSID）
wlan-config 1 Office-WiFi
 enable-broad-ssid
 exit

! 2) WPA2-PSK 加密（wlansec 视图，密码不少于 8 位）
wlansec 1
 security rsn enable
 security rsn ciphers aes enable
 security rsn akm psk enable
 security rsn akm psk set-key ascii Admin@12345
 exit

! 3) 无线业务 VLAN 网关与地址池（本地转发时网关在核心交换机）
vlan 101
 exit
interface vlan 101
 ip address 192.168.101.1 255.255.255.0
 exit
ip dhcp pool sta-pool
 network 192.168.101.0 255.255.255.0
 default-router 192.168.101.1
 dns-server 114.114.114.114 223.5.5.5
 exit

! 4) WLAN 与用户 VLAN 绑定（默认所有 AP 属于 ap-group default）
ap-group default
 interface-mapping 1 101
 exit

end
write

! 验证：show wlan-config summary / show ac-config client by-ap-name
```

## 3. 射频管理（信道 / 功率）

说明：ap-config 下用 channel <信道> radio <id> 设信道、power local <百分比> radio <id> 设功率（radio 1=2.4G，radio 2=5G）；2.4G 建议信道 1/6/11 错开；手动配置的信道优先级最高（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110）。

```
configure terminal

! 对指定 AP 调整射频（ap-config 后跟 AP 名称；radio 1=2.4G，radio 2=5G）
ap-config AP-01
 channel 6 radio 1
 channel 149 radio 2
 power local 100 radio 1
 power local 100 radio 2
 exit

end
write

! 验证：show ap-config running <AP名> / show ap-config summary（查看信道与功率）
```

## 4. 瘦 AP 单 WLAN 业务完整配置（AC + 核心交换机）

说明：AC 建用户 VLAN/互联 VLAN、wlan-config 定义 SSID（11.x 默认广播）、ap-group default 用 interface-mapping 关联 WLAN 与用户 VLAN、loopback 0 作 option138 的 AC 地址；核心交换机建 AP 管理 VLAN 网关 + DHCP（option 138 指向 AC loopback）+ 回指路由（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110，无线瘦AP单个无线信号配置案例）。参数按实际替换。

```
! ===== AC（WS 系列无线控制器）=====
configure terminal
vlan 20
 exit
vlan 30
 exit
interface vlan 20
 ip address 192.168.20.2 255.255.255.0
 exit
wlan-config 1 Ruijie
 exit
ap-group default
 interface-mapping 1 20
 exit
interface vlan 30
 ip address 192.168.30.2 255.255.255.0
 exit
interface loopback 0
 ip address 1.1.1.1 255.255.255.0
 exit
ip route 0.0.0.0 0.0.0.0 192.168.30.1
interface GigabitEthernet 0/1
 switchport mode trunk
 exit
end
write

! ===== 核心交换机 SW1 =====
configure terminal
vlan 10
 exit
vlan 20
 exit
vlan 30
 exit
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit
interface vlan 20
 ip address 192.168.20.1 255.255.255.0
 exit
interface vlan 30
 ip address 192.168.30.1 255.255.255.0
 exit
interface GigabitEthernet 0/1
 switchport mode trunk
 exit
interface GigabitEthernet 0/2
 switchport mode trunk
 exit
service dhcp
ip dhcp pool ap_ruijie
 option 138 ip 1.1.1.1
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 exit
ip dhcp pool user_ruijie
 network 192.168.20.0 255.255.255.0
 default-router 192.168.20.1
 dns-server 8.8.8.8
 exit
ip route 1.1.1.1 255.255.255.255 192.168.30.2
end
write

! 说明：interface-mapping <wlan-id> <vlan-id>；AP 管理 VLAN 网关必须配地址否则 AP 获取不到 IP
! 验证：show ap-config summary / show wlan-config summary
```

## 5. 多 WLAN 业务（多 SSID 关联不同 VLAN）

说明：多个 wlan-config 定义多个 SSID，在一个 ap-group 下用多条 interface-mapping 分别关联不同用户 VLAN；不同 wlan-config 可关联相同 VLAN（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110）。参数按实际替换。

```
configure terminal
wlan-config 1 Ruijie1
 exit
wlan-config 2 Ruijie2
 exit
ap-group default
 interface-mapping 1 20
 interface-mapping 2 30
 exit
end
write

! 说明：默认所有 AP 关联 ap-group default；自定义 ap-group 需在 ap-config 下 ap-group xx 调用
! 验证：show wlan-config summary / show ap-group aps summary
```

## 6. 射频管理（信道 / 功率 / 频宽）

说明：ap-config 下 channel 设信道、power local 设功率百分比；可用 radio 802.11b/802.11a 批量配置 2.4G/5G（支持 power/chan-width/response-rssi/country 等）；2.4G 建议信道 1/6/11 错开（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110）。参数按实际替换。

```
configure terminal

! 1) 指定 AP 射频（radio 1=2.4G，radio 2=5G）
ap-config AP-01
 channel 6 radio 1
 channel 153 radio 2
 exit

! 2) 批量按频段配置功率（百分比）：2.4G=30%，5G=35%
ap-config AM5528
 power local 30 radio 802.11b
 power local 35 radio 802.11a
 exit

! 3) 智分+微AP按槽位 radio 设信道（先 show ap-config slot <ap> 查 radio ID）
ap-config AM5528
 channel 6 radio 5
 channel 149 radio 6
 exit

end
write

! 验证：show ap-config running / show ap auto-rf radio 1
```

## 7. WLAN 安全（端口安全 + ARP 检查 + 防网关 ARP 欺骗）

说明：wlansec <wlan-id> 下 ip verify source port-security（IP 防护）+ arp-check（ARP 检测）；防网关 ARP 欺骗用 anti-arp-spoofing ip <网关>（条目上限 64）；配合 dhcp snooping（上联口 trust）；开启 ARP 防护需让在线终端下线重关联（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110）。参数按实际替换。

```
configure terminal

! 1) DHCP Snooping（全局 + 上联信任口；DHCP 服务器在 AC 上则无需 trust）
ip dhcp snooping
interface GigabitEthernet 0/1
 ip dhcp snooping trust
 exit

! 2) WLAN 端口安全 + ARP 检查（未开 Web 认证时）
wlansec 1
 ip verify source port-security
 arp-check
 exit

! 3) 防网关 ARP 欺骗（填无线用户网关地址）
wlansec 1
 anti-arp-spoofing ip 192.168.20.1
 exit

end
write

! 验证：show ip dhcp snooping binding / 清除 ARP 表：clear arp-cache
```

## 8. AP 接入用户数限制（sta-limit）

说明：ap-config 下 sta-limit 限整机/单射频用户数；ac-controller 下 sta-limit 限 AC 总用户数；优先级 ap-config name > ap-group > ap-config all；整机限制须 ≥ 单射频限制，否则射频超限无法接入（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110）。参数按实际替换。

```
configure terminal

! 1) 所有 AP 默认限制
ap-config all
 sta-limit 256
 sta-limit 128 radio 1
 sta-limit 128 radio 2
 exit

! 2) 指定 AP 覆盖（ap-mac 绑定比名称匹配优先级更高）
ap-config AP630
 ap-mac 5869.6c20.c6b3
 ap-group ap630
 sta-limit 198
 sta-limit 128 radio 1
 sta-limit 70 radio 2
 exit

! 3) AC 整机总用户数限制
ac-controller
 sta-limit 1024
 exit

end
write

! 验证：show ap-config summary / show ac-config client by-ap-name
```

## 9. VAC 无线虚拟化（组网要点 + 验证）

说明：多台同型号 AC 虚拟化成一台 VAC；成员 AC 型号必须一致；上联交换机 VSL 口需 mtu 9216（VSL 封装头部不支持分片）+ 聚合口源目 IP 负载均衡（保证 AP 控制报文恒定送同一 AC，避免 AP 迁移）；AC 业务链路须接同一上联交换机或 VSU（来源：锐捷无线WLAN产品一本通【适用于11.X软件版本】20190110，VAC 实施指南）。

```
! VAC 组网必要条件（真实要点）：
! 1) 所有成员 AC 设备类型一致（如多台 WS6108；WS6108 与 WS6008/WS6816 不能组 VAC）
! 2) >2 台盒式 AC 时上联交换机需足够端口建 VSL，建议每 AC 2 条 VSL 互为备份；
!    2 台盒式 AC 可直连作 VSL（直连无需也无法配 mtu）
! 3) 上联交换机 VSL 口支持超长帧，mtu 9216
! 4) 上联交换机聚合口负载均衡须支持源IP 或 源IP+目的IP，
!    确保 AP 控制报文稳定送同一 AC
! 5) AC 业务链路须接同一上联交换机或 VSU；集中转发跨 WLAN 漫游当前不支持

! 上联交换机配套（锐捷交换机真实命令；mtu 命令随型号以 ? 帮助为准）：
configure terminal
aggregateport load-balance src-dst-ip
! VSL 口需 mtu 9216（超长帧），聚合口建议 2 条 VSL 互为备份
end
write

! 验证（主 AC enable 模式）：show virtual-ac topology
```

> AI生成