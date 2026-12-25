# H3C 无线控制器参考示例库（WX2500H / WX3500H / WAC380 系列，Comware V7）

> 来源：V1.0 现网实战示例 + 厂商命令大全（H3C AC V7 通用写法）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、wlan ap 定义 AP、wlan service-template 定义无线服务；注释用 #；AP 注册用 serial-id（设备序列号）；服务模板必须 service-template enable 才生效。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | AP 注册（CAPWAP 源 + 序列号认证） |
| 2 | 无线服务模板（SSID + VLAN + WPA2-PSK） |
| 3 | SSID 绑定 AP 射频与信道功率 |
| 4 | WLAN 接入完整组网（AP 组 + 集中转发 + 接入交换机） |
| 5 | 射频管理（射频模式 + 信道 + 功率） |
| 6 | 802.1X 无线接入认证（EAP 中继 + RADIUS） |
| 7 | 客户端 MAC 白名单 |
| 8 | 无线用户隔离（基于 SSID / 基于 VLAN / MAP 文件下发） |

## 1. AP 注册（CAPWAP 源 + 序列号认证）

说明：AC 用 wlan capwap source interface 指定隧道源；AP 通过 DHCP Option 43 或二层广播发现 AC；wlan auto-ap enable 允许自动创建 AP 条目。

```
system-view

# 1) AP 管理 VLAN 与地址池
vlan 100
quit
interface Vlan-interface100
 ip address 192.168.100.1 255.255.255.0
quit
dhcp enable
dhcp server ip-pool ap
 network 192.168.100.0 mask 255.255.255.0
 gateway-list 192.168.100.1
 # Option 43：03=子选项号，0d=长度13，后面是 AC IP "192.168.100.1" 的 ASCII 十六进制
 option 43 hex 030d3139322e3136382e3130302e31
 # TODO：Option 43 编码格式随 AP 型号/版本有差异（另有 IP 十六进制格式），以实际 AP 手册为准
quit

# 2) CAPWAP 源接口
wlan capwap source interface Vlan-interface100
# 版本注：R1608P01 手册示例未显式配置 CAPWAP 源（AC 以 VLAN 接口 IP 作为 CAPWAP 源）；wlan capwap source interface 为现网/部分版本显式指定写法，刷入前以设备 ? 确认

# 3) 自动 AP 与手工注册（二选一或并用）
wlan auto-ap enable
wlan ap ap1 model WA6320
 serial-id 219801A2XXXXXXXX
quit

return
save force

# 验证：display wlan ap all（State 为 R/M 表示已注册运行）
```

## 2. 无线服务模板（SSID + VLAN + WPA2-PSK）

说明：service-template 下配 ssid、业务 vlan、akm mode psk + 预共享密钥 + ccmp + rsn；最后必须 service-template enable。

```
system-view

# 1) 无线业务 VLAN 网关与地址池
vlan 101
quit
interface Vlan-interface101
 ip address 192.168.101.1 255.255.255.0
quit
dhcp server ip-pool sta
 network 192.168.101.0 mask 255.255.255.0
 gateway-list 192.168.101.1
 dns-list 114.114.114.114 223.5.5.5
quit

# 2) 无线服务模板
wlan service-template office
 ssid Office-WiFi
 vlan 101
 akm mode psk
 preshared-key pass-phrase simple Admin@12345
 cipher-suite ccmp
 security-ie rsn
 service-template enable
quit

return
save force

# 验证：display wlan service-template
```

## 3. SSID 绑定 AP 射频与信道功率

说明：在 wlan ap 的 radio 视图下绑 service-template 并 radio enable；一般 radio 1 为 2.4G、radio 2 为 5G（三频 AP 以设备实际为准）；2.4G 信道建议 1/6/11 错开。

```
system-view
wlan ap ap1 model WA6320
 radio 1
  service-template office
  channel 6
  radio enable
 quit
 radio 2
  service-template office
  channel 149
  radio enable
 quit
quit

return
save force

# 验证：display wlan ap name ap1 verbose / display wlan client
# TODO：max-power 等功率参数写法随版本有差异，以设备 ? 帮助为准
```

## 4. WLAN 接入完整组网（AP 组 + 集中转发 + 接入交换机）

说明：手册标准组网：AC 旁挂，Switch 做 DHCP server 为 AP/客户端分配地址；AP 管理 VLAN 100、业务 VLAN 200；服务模板配 PSK+CCMP+RSN 并 client forwarding-location ac 集中转发；大规模组网推荐在 AP 组（wlan ap-group）内按 ap-model 绑定服务模板到射频。与示例 1-3 的单 AP 写法互补。（来源：无线控制器配置指导 R1608P01「WLAN接入配置举例」）

```
# ---- AC ----
system-view
vlan 100
quit
interface vlan-interface 100
 ip address 192.168.1.2 24
quit
vlan 200
quit
interface gigabitethernet 1/0/1
 port link-type trunk
 port trunk permit vlan 100 200
quit

# 无线服务模板
wlan service-template 1
 ssid service
 vlan 200
 akm mode psk
 preshared-key pass-phrase simple 12345678
 cipher-suite ccmp
 security-ie rsn
 client forwarding-location ac
 service-template enable
quit

# 手工 AP（序列号认证）
wlan ap ap1 model WA6520
 serial-id 219801A28N819CE0002T
quit

# AP 组内绑定服务模板到射频
wlan ap-group group1
 ap ap1
 ap-model WA6520
  radio 2
   service-template 1
   radio enable
  quit
 quit
quit

# ---- Switch（DHCP server + PoE 接入）----
system-view
vlan 100
quit
interface vlan-interface 100
 ip address 192.168.1.1 24
quit
vlan 200
quit
interface vlan-interface 200
 ip address 192.168.2.1 24
quit
vlan 300
quit
interface vlan-interface 300
 ip address 192.168.3.1 24
quit
# 连 AC 口
interface gigabitethernet 1/0/1
 port link-type trunk
 port trunk permit vlan 100 200
quit
# 连 AP 口：PVID 100 + PoE 供电
interface gigabitethernet 1/0/2
 port link-type trunk
 port trunk permit vlan 100
 port trunk pvid vlan 100
 poe enable
quit
# 连 Internet 口
interface gigabitethernet 1/0/3
 port link-type access
 port access vlan 300
quit
ip route-static 0.0.0.0 0 192.168.3.2

# DHCP：AP 池 + 客户端池
dhcp enable
dhcp server ip-pool vlan100
 network 192.168.1.0 mask 255.255.255.0
 forbidden-ip 192.168.1.2
 gateway-list 192.168.1.1
quit
dhcp server ip-pool vlan200
 network 192.168.2.0 mask 255.255.255.0
 gateway-list 192.168.2.1
 dns-list 192.168.2.1
quit

# 验证：display wlan service-template verbose / display wlan client service-template 1
# SSID/密钥/序列号/网段均为原例值，按实际替换；AP 型号以实际为准
```

## 5. 射频管理（射频模式 + 信道 + 功率）

说明：AP 组 ap-model 的 radio 视图下：type 指定射频模式（如 dot11gn）、channel 指定信道、max-power 指定最大功率（dBm），再绑服务模板并 radio enable。补充示例 3 未覆盖的 type/max-power 写法。AP 注册与服务模板前置配置见示例 4。（来源：无线控制器配置指导 R1608P01「射频管理基本功能配置举例」）

```
system-view
wlan ap-group group1
 ap-model WA6520
  radio 2
   type dot11gn
   channel 11
   max-power 19
   service-template 1
   radio enable
  quit
 quit
quit

# 验证：display wlan ap name ap1 verbose（Radio 2: Channel 11 / Max power 19 dBm）
# 原例 radio 2 配 802.11gn（2.4G）；射频编号/模式/信道/功率按实际 AP 与规划替换
```

## 6. 802.1X 无线接入认证（EAP 中继 + RADIUS）

说明：dot1x authentication-method eap 配 EAP 中继；服务模板 akm mode dot1x + client-security authentication-mode dot1x；radius scheme 配认证/计费服务器与共享密钥、nas-ip；ISP 域下 authentication/authorization/accounting lan-access 引用 RADIUS 方案并设为默认域。RADIUS 服务器需先建好用户账号。AP/射频绑定与 Switch/DHCP 配置同示例 4。（来源：无线控制器配置指导 R1608P01「802.1X身份认证与密钥管理模式配置举例」）

```
system-view

# 1) 802.1X 认证方法：EAP 中继
dot1x
dot1x authentication-method eap

# 2) 服务模板：AKM 与接入认证均为 802.1X
wlan service-template 1
 ssid service
 vlan 200
 akm mode dot1x
 cipher-suite ccmp
 security-ie rsn
 client-security authentication-mode dot1x
 client forwarding-location ac
 service-template enable
quit

# 3) RADIUS 方案
radius scheme radius1
 primary authentication 192.168.1.3 1812
 primary accounting 192.168.1.3 1813
 key authentication simple 12345
 key accounting simple 12345
 user-name-format without-domain
 nas-ip 192.168.1.2
quit

# 4) ISP 域引用 RADIUS 方案，设为默认域
domain dom1
 authentication lan-access radius-scheme radius1
 authorization lan-access radius-scheme radius1
 accounting lan-access radius-scheme radius1
quit
domain default enable dom1

# 5) AP 注册与射频绑定（同示例 4）
wlan ap ap1 model WA6520
 serial-id 219801A28N819CE0002T
quit
wlan ap-group group1
 ap ap1
 ap-model WA6520
  radio 2
   service-template 1
   radio enable
  quit
 quit
quit

# 验证：display wlan service-template 1 verbose（AKM mode: 802.1X）/ display wlan client
# 服务器地址/密钥/用户名格式均为原例值，按实际替换；user-name-format 与服务器侧约定一致
```

## 7. 客户端 MAC 白名单

说明：wlan whitelist mac-address 将客户端 MAC 加入白名单后，仅白名单内客户端可接入无线网络。无线接入基础配置（服务模板/AP/射频）见示例 4。（来源：无线控制器配置指导 R1608P01「白名单配置举例」）

```
system-view
wlan whitelist mac-address 0000-000f-1211

# 验证：display wlan whitelist
# MAC 为原例值，按实际客户端 MAC 替换；可多次执行添加多个 MAC
```

## 8. 无线用户隔离（基于 SSID / 基于 VLAN / MAP 文件下发）

说明：同一 SSID 下用户互访隔离用服务模板视图 user-isolation enable（本地转发场景）；集中转发场景按 VLAN 隔离，需先把网关 MAC 加入允许转发列表再开启；本地转发按 VLAN 隔离可通过 map-configuration 向 AP 下发配置文件（apcfg.txt 内容为 system-view + user-isolation 命令）。（来源：无线控制器配置指导 R1608P01「用户隔离配置举例」1.7.2/1.7.3/1.7.4）

```
system-view

# 方式一：本地转发，基于 SSID 隔离（同 SSID 用户不能互访）
wlan service-template service1
 user-isolation enable
quit

# 方式二：集中转发，基于 VLAN 隔离（先放行网关 MAC，再开启）
user-isolation vlan 100 permit-mac 000f-e212-7788
user-isolation vlan 100 enable

# 方式三：本地转发，基于 VLAN 隔离（MAP 文件下发到 AP）
# apcfg.txt 内容：
#   system-view
#   user-isolation vlan 100 permit-mac 000f-e212-7788
#   user-isolation vlan 100 enable
wlan ap ap1 model WA6520
 map-configuration apcfg.txt
quit

# 验证：隔离后同 VLAN/SSID 无线用户互 ping 不通，访问网关/Internet 正常
# 服务模板名/VLAN/网关 MAC 均为原例值，按实际替换；三种方式按转发场景选用
```

> AI生成