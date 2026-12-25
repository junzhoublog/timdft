# 华为 WLAN 无线控制器参考示例库（AC6005 / AC6508 / AirEngine 系列 AC）

> 来源：V1.0 现网实战示例 + 厂商命令大全（华为 AC V200R019 及以上版本通用写法）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、wlan 视图集中管理 AP/模板、ap-id 指定 AP、vap-profile 定义无线业务；注释用 #；CAPWAP 源接口用 capwap source interface。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | AP 上线（MAC 认证 + CAPWAP 源 + DHCP Option 43） |
| 2 | WLAN 业务配置（SSID + VLAN + 安全策略） |
| 3 | 射频管理（信道 / 功率 / 国家码） |
| 4 | 直连二层组网直接转发（AP 上线 + WLAN 业务完整流程） |
| 5 | 旁挂三层组网隧道转发（Option43 + DHCP 中继 + VLAN pool） |
| 6 | 射频调优（自动信道/功率 + 手动/定时调优 + 固定信道功率） |
| 7 | 频谱导航（5G 优先）+ RRM 模板 |
| 8 | 面板 AP 有线口接入（有线无线统一接入） |

## 1. AP 上线（MAC 认证 + CAPWAP 源 + DHCP Option 43）

说明：AP 通过 DHCP Option 43（子选项 3）发现 AC；ap auth-mode mac-auth 按 MAC 放行；AP 的 MAC 在设备铭牌上。

```
system-view

# 1) AP 管理 VLAN 与地址池
vlan batch 100 101
interface Vlanif100
 ip address 192.168.100.1 255.255.255.0
 dhcp select global
quit
ip pool ap-pool
 network 192.168.100.0 mask 255.255.255.0
 gateway-list 192.168.100.1
 dns-list 114.114.114.114
 option 43 sub-option 3 ascii 192.168.100.1
quit

# 2) CAPWAP 源接口
capwap source interface Vlanif100

# 3) AP 认证与注册
wlan
 ap auth-mode mac-auth
 ap-id 1 ap-mac 00e0-fc12-3456
  ap-name AP-01
  ap-group ap-group1
 quit
quit

return
save

# 验证：display ap all（State 为 nor 表示正常上线）
```

## 2. WLAN 业务配置（SSID + VLAN + 安全策略）

说明：三件套模板：security-profile（加密）、ssid-profile（名称）、vap-profile（业务 VLAN+转发模式+绑定前两者）；最后挂到 ap-group 的射频上。tunnel 转发时业务 VLAN 网关在 AC 上。

```
system-view

# 1) 无线业务 VLAN 网关与地址池（tunnel 转发需要）
interface Vlanif101
 ip address 192.168.101.1 255.255.255.0
 dhcp select global
quit
ip pool sta-pool
 network 192.168.101.0 mask 255.255.255.0
 gateway-list 192.168.101.1
 dns-list 114.114.114.114 223.5.5.5
quit

# 2) 安全模板：WPA2-PSK + AES
wlan
 security-profile name sec-office
  security wpa2 psk pass-phrase Admin@12345 aes
 quit

# 3) SSID 模板
 ssid-profile name ssid-office
  ssid Office-WiFi
 quit

# 4) VAP 模板：隧道转发 + 业务 VLAN
 vap-profile name vap-office
  forward-mode tunnel
  service-vlan vlan-id 101
  ssid-profile ssid-office
  security-profile sec-office
 quit

# 5) 应用到 AP 组的 2.4G/5G 射频
 ap-group name ap-group1
  vap-profile vap-office wlan 1 radio 0
  vap-profile vap-office wlan 1 radio 1
 quit
quit

return
save

# 验证：display vap all / display station all
```

## 3. 射频管理（信道 / 功率 / 国家码）

说明：2.4G 建议 20MHz 带宽、信道 1/6/11 错开；5G 可用 40MHz/80MHz；eirp 为等效全向辐射功率（dBm）；国家码决定可用信道。

```
system-view
wlan

# 1) 国家码（决定可用信道与功率上限）
 regulatory-domain-profile name default
  country-code CN
 quit

# 2) 2.4G 射频模板
 radio-2g-profile name radio2g
  channel 20mhz 6
  eirp 127
 quit

# 3) 5G 射频模板
 radio-5g-profile name radio5g
  channel 40mhz-plus 149
  eirp 127
 quit

# 4) 绑定到 AP 组
 ap-group name ap-group1
  radio-2g-profile radio2g radio 0
  radio-5g-profile radio5g radio 1
 quit
quit

return
save

# 验证：display radio all / display ap-config-summary ap-id 1
# TODO：部分老版本（V200R008 及以前）射频模板命令有差异，以设备 ? 帮助为准
```

## 4. 直连二层组网直接转发（AP 上线 + WLAN 业务完整流程）

说明：AC 接口地址池为 AP/STA 供地址；AP 组 + 域管理模板（国家码）+ CAPWAP 源接口 + MAC 认证离线导入 AP；业务三模板后挂 AP 组射频。直接转发时业务 VLAN 需透传到 AP 直连交换机口，网关在上行路由器。V200R021 起配 capwap source 前需按提示设置 DTLS PSK 与 AP 登录凭证，先开 capwap dtls no-auth enable 让 AP 上线、上线后关闭。参数按实际替换。（来源：华为WLAN V200R026C00 产品文档"配置直连二层组网直接转发示例（命令行）"）

```
system-view
vlan batch 100 101

# 1) AC 互联口（下行接接入交换机，上行接出口路由器）
interface GigabitEthernet0/0/1
 port link-type trunk
 port trunk allow-pass vlan 100 101
quit
interface GigabitEthernet0/0/2
 port link-type trunk
 port trunk allow-pass vlan 101
quit

# 2) 接口地址池：VLAN100 为 AP、VLAN101 为 STA
dhcp enable
interface Vlanif100
 ip address 10.23.100.1 255.255.255.0
 dhcp select interface
quit
interface Vlanif101
 ip address 10.23.101.1 255.255.255.0
 dhcp select interface
 dhcp server excluded-ip-address 10.23.101.2
quit
ip route-static 0.0.0.0 0.0.0.0 10.23.101.2

# 3) AP 组与国家码
wlan
 ap-group name ap-group1
 quit
 regulatory-domain-profile name default
  country-code cn
 quit
 ap-group name ap-group1
  regulatory-domain-profile default
y
 quit
quit

# 4) CAPWAP 源接口（按提示输入 DTLS PSK、AP 登录用户名/密码等）
capwap source interface vlanif 100
capwap dtls no-auth enable

# 5) 离线导入 AP（MAC 认证）
wlan
 ap auth-mode mac-auth
 ap-id 0 ap-mac 00e0-fc76-e360
  ap-name area_1
  ap-group ap-group1
y
 quit
quit
undo capwap dtls no-auth enable

# 6) WLAN 业务：安全模板 + SSID 模板 + VAP 模板（直接转发）
wlan
 security-profile name wlan-net
  security wpa-wpa2 psk pass-phrase YsHsjx_202206 aes
 quit
 ssid-profile name wlan-net
  ssid wlan-net
 quit
 vap-profile name wlan-net
  forward-mode direct-forward
  service-vlan vlan-id 101
  security-profile wlan-net
  ssid-profile wlan-net
 quit
 ap-group name ap-group1
  vap-profile wlan-net wlan 1 radio 0
  vap-profile wlan-net wlan 1 radio 1
 quit
quit

return

# 接入交换机直连 AP 口：trunk + port trunk pvid vlan 100 + allow-pass 100 101 + port-isolate enable
# 验证：display ap all（State=nor）/ display vap ssid wlan-net（Status=ON）
```

## 5. 旁挂三层组网隧道转发（Option43 + DHCP 中继 + VLAN pool）

说明：AP 与 AC 跨三层时，AP 地址池配 option 43 sub-option 3 ascii <AC源接口IP>；AP 网关交换机做 dhcp select relay 指向 AC；业务 VLAN 用 vlan pool 扩大地址容量；隧道转发时管理 VLAN 与业务 VLAN 不能相同，AP 与 AC 间只放通管理 VLAN。参数按实际替换。（来源：华为WLAN V200R026C00 产品文档"配置旁挂三层组网隧道转发示例（命令行）"）

```
# ===== AC =====
system-view
vlan batch 100 101 102

# 1) 与汇聚交换机互联 + 到 AP 管理网段的路由
interface GigabitEthernet0/0/1
 port link-type trunk
 port trunk allow-pass vlan 100 101 102
quit
interface Vlanif100
 ip address 10.23.100.1 255.255.255.0
quit
ip route-static 10.23.10.0 255.255.255.0 10.23.100.2

# 2) 全局地址池为 AP 供地址，Option43 通告 AC 地址
dhcp enable
ip pool huawei
 network 10.23.10.0 mask 255.255.255.0
 gateway-list 10.23.10.1
 option 43 sub-option 3 ascii 10.23.100.1
quit
interface Vlanif100
 dhcp select global
quit

# 3) VLAN pool 作业务 VLAN
vlan pool sta-pool
 vlan 101 102
 assignment hash
quit

# 4) AP 组/国家码/源接口/离线导入 AP
wlan
 ap-group name ap-group1
 quit
 regulatory-domain-profile name default
  country-code cn
 quit
 ap-group name ap-group1
  regulatory-domain-profile default
y
 quit
quit
capwap source interface vlanif 100
capwap dtls no-auth enable
wlan
 ap auth-mode mac-auth
 ap-id 0 ap-mac 00e0-fc76-e360
  ap-name area_1
  ap-group ap-group1
y
 quit
quit
undo capwap dtls no-auth enable

# 5) WLAN 业务：隧道转发 + 业务 VLAN 引用 VLAN pool
wlan
 security-profile name wlan-net
  security wpa-wpa2 psk pass-phrase YsHsjx_202206 aes
 quit
 ssid-profile name wlan-net
  ssid wlan-net
 quit
 vap-profile name wlan-net
  forward-mode tunnel
  service-vlan vlan-pool sta-pool
  security-profile wlan-net
  ssid-profile wlan-net
 quit
 ap-group name ap-group1
  vap-profile wlan-net wlan 1 radio 0
  vap-profile wlan-net wlan 1 radio 1
 quit
quit
return

# ===== 汇聚交换机 SwitchB（AP 地址中继 + STA 接口地址池）=====
system-view
vlan batch 10 100 101 102
dhcp enable
interface Vlanif10
 ip address 10.23.10.1 255.255.255.0
 dhcp select relay
 dhcp relay server-ip 10.23.100.1
quit
interface Vlanif100
 ip address 10.23.100.2 255.255.255.0
quit
interface Vlanif101
 ip address 10.23.101.1 255.255.255.0
 dhcp select interface
 dhcp server gateway-list 10.23.101.2
quit
interface Vlanif102
 ip address 10.23.102.1 255.255.255.0
 dhcp select interface
 dhcp server gateway-list 10.23.102.2
quit
return

# STA 网关指向出口路由器的 VLANIF101/102（10.23.101.2 / 10.23.102.2）
# 验证：display ap all / display station ssid wlan-net
```

## 6. 射频调优（自动信道/功率 + 手动/定时调优 + 固定信道功率）

说明：除高密场景外建议用自动调优；全部 AP 上线后手动触发一次 calibrate manual startup（可能短暂中断业务）；定时调优放在业务空闲时段。固定信道功率需先关自动调优，再按网规逐 AP 配置 channel/eirp。参数按实际替换。（来源：华为WLAN V200R026C00 产品文档"配置旁挂三层组网隧道转发示例（命令行）"射频调优部分）

```
system-view
wlan

# 1) 自动调优（缺省开启）
ap-group name ap-group1
 radio 0
  calibrate auto-channel-select enable
  calibrate auto-txpower-select enable
 quit
 radio 1
  calibrate auto-channel-select enable
  calibrate auto-txpower-select enable
 quit
quit

# 2) 手动触发一次调优
calibrate manual startup
y

# 3) 定时调优：每天 03:00
calibrate enable schedule time 03:00:00

# 4) 如需固定信道功率：先关自动调优
ap-group name ap-group1
 radio 0
  calibrate auto-channel-select disable
  calibrate auto-txpower-select disable
 quit
 radio 1
  calibrate auto-channel-select disable
  calibrate auto-txpower-select disable
 quit
quit

# 5) 按网规为每台 AP 配置信道功率（2.4G 用 20mhz 1/6/11，5G 示例 149）
ap-id 0
 radio 0
  channel 20mhz 6
y
  eirp 127
 quit
 radio 1
  channel 20mhz 149
y
  eirp 127
 quit
quit
quit

return

# 验证：display radio all
```

## 7. 频谱导航（5G 优先）+ RRM 模板

说明：双频 AP 两个射频须配相同 SSID 与安全策略；VAP 模板下 undo band-steer disable 确保开启频谱导航；rrm-profile 调门限（起始用户数、5G 占比差值）；2G 射频模板引用 RRM 模板后挂 AP 组 radio 0。建议 5G 功率大于 2.4G。参数按实际替换。（来源：华为WLAN V200R026C00 产品文档"配置WLAN频谱导航（5G优先）示例（命令行）"）

```
system-view
wlan

# 1) VAP 模板使能频谱导航（缺省已使能）
vap-profile name wlan-net
 undo band-steer disable
quit

# 2) RRM 模板：接入用户数起始门限 15、5G/6G 用户占比门限 25%
rrm-profile name wlan-rrm
 band-steer balance start-threshold 15
 band-steer balance gap-threshold 25
quit

# 3) 2G 射频模板引用 RRM 模板
radio-2g-profile name radio2g
 rrm-profile wlan-rrm
quit

# 4) 应用到 AP 组的 2.4G 射频
ap-group name ap-group1
 radio-2g-profile radio2g radio 0
quit
quit

return

# 验证：display vap-profile name wlan-net / display rrm-profile name wlan-rrm
```

## 8. 面板 AP 有线口接入（有线无线统一接入）

说明：面板 AP 下行口接 PC/打印机，wired-port-profile 配 mode endpoint + vlan pvid/untagged + user-isolate l2，再按 AP 绑定到有线口（gigabitethernet 0）；有线业务 VLAN 与 AP 管理 VLAN 分开，AC 用接口地址池供地址。参数按实际替换。（来源：华为WLAN V200R026C00 产品文档"配置有线用户从AP有线口接入示例（命令行）"）

```
system-view
vlan batch 100 201

# 1) 接口地址池：VLAN100 管理 AP、VLAN201 有线用户
dhcp enable
interface Vlanif100
 ip address 10.23.100.1 255.255.255.0
 dhcp select interface
quit
interface Vlanif201
 ip address 10.23.201.1 255.255.255.0
 dhcp select interface
quit
interface GigabitEthernet1/0/1
 port link-type trunk
 port trunk allow-pass vlan 100 201
quit

# 2) CAPWAP 源接口 + AP 上线
capwap source interface vlanif 100
wlan
 ap-group name ap-group1
 quit
 regulatory-domain-profile name domain1
  country-code cn
 quit
 ap-group name ap-group1
  regulatory-domain-profile domain1
y
 quit
 ap auth-mode mac-auth
 ap-id 101 ap-mac 00e0-fc76-e360
  ap-name AP
  ap-group ap-group1
y
 quit

# 3) AP 有线口模板（面板 AP 下行口缺省 endpoint）
 wired-port-profile name wired1
  mode endpoint
  vlan pvid 201
  vlan untagged 201
  user-isolate l2
 quit

# 4) 绑定到 AP 的有线口 GE0
 ap-id 101
  wired-port-profile wired1 gigabitethernet 0
 quit
quit

return

# 交换机直连 AP 口：trunk + port trunk pvid vlan 100 + allow-pass 100 201 + port-isolate enable
# 验证：display ap all / display wired-port-profile name wired1
```

> AI生成