# 电信专属 OLT 开局配置规范示例

> 来源：四川电信《华为OLT开局配置规范（MA5680T/MA5608T/MA5800）》《中兴OLT开局配置规范C3XX》《烽火OLT开局配置规范（AN5516-01）》。
> 本文件是电信内部规范层，叠加在对应厂商 OLT 语法之上。参数按实际替换。

**适用设备**：华为 MA5680T/MA5608T/MA5800、中兴 C3XX/C600/C650/C680、烽火 AN5516-01。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | OLT 开局 — 网管 VLAN + IP + 路由（MA5680T 规范） |
| 2 | OLT — SNMP/TRAP 配置（电信规范） |
| 3 | OLT — VLAN 类型强制规范 |
| 4 | OLT — TELNET/SNMP 访问控制 |
| 5 | OLT — ONU 注册与业务端口（现网实战） |
| 6 | OLT 开局要点（C3XX/C600/C650/C680） |
| 7 | OLT 开局要点（AN5516-01） |

## 1. 华为 OLT 开局 — 网管 VLAN + IP + 路由（MA5680T 规范）

说明：先配网管 VLAN 和 IP，打通 OLT 网管通道。VLAN ID 和 IP 按实际分配。

```
# 网管 VLAN（3701 为本地网管，4010 为智能网管）
vlan 3701 standard
port vlan 3701 0/17 0
interface vlanif 3701
 ip address 172.28.8.38 24
quit
ip route-static 0.0.0.0 0.0.0.0 172.28.8.1

# 智能网管 VLAN（只上行到 BRAS/MSE，不到 SR）
vlan 4010 standard
port vlan 4010 0/17 0
interface vlanif 4010
 ip address 2.x.x.x 255.255.255.0
quit
# 全省统一目的地址 2.127.255.0/24，本地网关按实际替换
ip route-static 2.127.255.0 255.255.255.0 x.x.x.x
```

## 2. 华为 OLT — SNMP/TRAP 配置（电信规范）

说明：读写串字按实际分配；TRAP 服务器含本地网管 + 智能网管（全省固定 2.127.255.10）。

```
snmp-agent community read XXXXXX
snmp-agent community write XXXXXX

snmp-agent trap enable standard
snmp-agent target-host trap-hostname U2000 address x.x.x.x trap-paramsname U2000
snmp-agent target-host trap-paramsname U2000 v2 securityname XXXXX

# 智能网管 TRAP（全省固定 IP）
snmp-agent target-host trap-hostname ZNWG address 2.127.255.10 trap-paramsname ZNWG
snmp-agent target-host trap-paramsname ZNWG v2 securityname 2W0s1y5zx
undo sysman source trap
```

## 3. 华为 OLT — VLAN 类型强制规范

说明：电信规范强制要求不同业务使用不同 VLAN 类型。

| 业务类型 | VLAN 类型 | 示例 VLAN |
|---|---|---|
| 宽带上网 | QINQ + SMART | 2001 |
| ITMS | QINQ + SMART | 2201 |
| 语音 | QINQ + SMART | 2601 |
| IPTV | Stacking + SMART | 2401 |
| 组播 | SMART | 3990 |
| 到 BAS 专线 | QINQ + SMART | 2301 |
| 到 SR 专线 | QINQ + SMART | 2501 |
| 网管 | Standard（不向下透传） | 4010, 3701 |

```
vlan 2001 smart
vlan 2201 smart
vlan 2401 smart
vlan 2301 smart
vlan 2501 smart
vlan 2601 smart
vlan 3990 smart
vlan 4010 standard
vlan 3701 standard

vlan attrib 2001 q-in-q
vlan attrib 2201 q-in-q
vlan attrib 2401 stacking
vlan attrib 2601 q-in-q
vlan attrib 2301 q-in-q
vlan attrib 2501 q-in-q
```

## 4. 华为 OLT — TELNET/SNMP 访问控制

```
# 将需要访问 OLT 的地址段加入 ACL
sysman ip-access telnet X.X.X.X X.X.X.X
sysman ip-access snmp X.X.X.X X.X.X.X
sysman firewall telnet enable
sysman firewall snmp enable
```

## 5. 华为 OLT — ONU 注册与业务端口（现网实战）

说明：以下为 GPON 现网实战命令（§1-4 开局规范为 EPON 示例，二者命令族不同）。interface gpon / ont port native-vlan / multi-service-port 均为华为 GPON OLT 真实命令；严格按格式生成，包括空行、y、quit 不能省（multi-service-port 执行后需输 y 确认）。ONT ID/gemindex/VLAN/traffic-table index 等参数按实际替换。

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

## 6. 中兴 OLT 开局要点（C3XX/C600/C650/C680）

说明：以下命令提取自《ZXA10 C600&C650&C680 命令参考》（SJ-20190828154805-019），均为手册真实命令范例。中兴 OLT 用 enable → config terminal 进入全局配置；注释用 !。命令参考中 PON 口混用 epon-olt_1/1/1 与 epon_olt-1/1/1 两种写法，本文件统一为前者（与《中兴OLT开局配置规范C3XX》一致）。ONU 型号/SN/MAC/VLAN/带宽等参数按实际替换，ONU 型号用 show onu-type 查询。C3XX（C300/C320）开局用 smartgroup 聚合、vlan-smart-qinq、auto-write 等，与 C600 细节不同，以《中兴OLT开局配置规范C3XX》为准。

### 6.1 上行口 VLAN 透传

```
! 上行 GE 口：trunk 模式 + tag 透传业务 VLAN（trunk 口只能以 tag 形式加入 VLAN）
interface gei_1/19/1
switchport mode trunk
switchport vlan 100,102-110 tag
```

### 6.2 EPON：CTC 版本 + ONU 注册 + 带宽模板

```
! 电信 EPON OLT 协商版本 CTC3.0
interface epon-olt_1/7/1
oam-version ctc 3.0
! MAC 认证注册 ONU；LOID 认证用 onu <id> type <型号> loid <loid> [password <密码>]
interface epon-olt_1/3/1
onu 2 type ZTE-F420 mac 1111.1111.1111
exit
! EPON 带宽模板（epon 全局模式；示例为下行，上行用 upstream assured/maximum 参数）
epon
onu-sla-profile profile-set zte downstream maxburst 20000 maximum 1000000
exit
! 带宽模板应用到 ONU 的 vport
interface epon-onu_1/4/1:1
sla-profile zte vport 1
```

### 6.3 GPON：带宽模板 + ONU 注册 + T-CONT/GEM 绑定

```
! GPON T-CONT 带宽模板（gpon 全局模式；type 4=最大带宽，单位 kbps，type 3 用 assured+maximum）
gpon
profile tcont T4-100M type 4 maximum 100000
exit
! SN 认证注册 ONU（另支持 loid、sn+pw、loid+loidpw、rid 等认证方式）
interface gpon-olt_1/3/1
onu 1 type ZTE-F622 sn ZTEG00000001
exit
! ONU 接口：绑定带宽模板、创建 GEM port 并映射 vport
interface gpon-onu_1/3/1:1
! profile 可替换为已建模板名（如 T4-100M），default 为缺省模板
tcont 1 profile default
gemport 1 tcont 1
vport-mode gemport
vport-map 1 1 cos 1 vlan 200
```

### 6.4 GPON line/service 模板（onu-profile）

```
! pon 全局配置模式（config-pon）下创建 GPON line 模板
onu-profile gpon line zte
tcont 1 name a allocid 444 gap mode1
gemport 1 name abc portid 200 tcont 1 queue 1
vport 1 map-type cos
! 修改模板后提交，更新至应用了该模板的 ONU
commit-profile
exit
! GPON service 模板（同在 config-pon 模式下创建）
onu-profile gpon service zte
```

### 6.5 业务 VLAN（vport 业务流）+ 保存

```
! 用户侧 vport 业务流：user-vlan 1000 转换为 vlan 1000（多条流用 service-port 编号区分）
interface vport-1/8/1.1:1
service-port 1 user-vlan 1000 vlan 1000
service-port 2 user-vlan 100 vlan 100
exit
! untagged 用户流转换为 vlan 30（可加 user-etype PPPOE/IPOE、user-priority 精确匹配）
interface vport-1/6/1.1:1
service-port 1 user-vlan untagged vlan 30
```

```
! 先创建 VLAN，再建立用户口与上联口之间的 svlan+cvlan 连接
vlan 100
exit
vlan 1000
exit
vlan-connect svlan 100 cvlan 1000 interface vport-1/6/1.1:1 interface xgei-1/3/1
! 保存配置：write 将当前配置写入启动配置文件，重启后恢复
write
```

## 7. 烽火 OLT 开局要点（AN5516-01）

说明：以下命令提取自《烽火OLT开局配置规范（AN5516-01）》（该规范虽篇幅精简，但含完整开局命令）。烽火 AN5516-01 命令行风格与华为/中兴不同：采用 set/add/create 动词 + 分级模式（Admin# → Admin\service# / Admin\vlan# / Admin\card# / Admin\interface# / Admin\qinq# 等），不是 enable→config。参数按实际替换；注释用 !。

### 7.1 网管 VLAN + IP + 路由

```
! 厂家网管 VLAN（名称统一 MANAGER，上联口按现场；在 Admin\service# 下）
set manage vlan name MANAGER vid 3705 inputport 19:1 tagged
set manage vlan name MANAGER ip 10.1.178.184/24
! 智能网管 VLAN（名称统一 ZNWG，只上行到 BRAS/MSE，不到 SR）
set manage vlan name ZNWG vid 4010 inputport 19:1 tagged
set manage vlan name ZNWG ip 2.4.0.20/24
! 新增静态路由（全省统一目的 2.127.255.0/24，网关按实际；原有路由不变）
add static route destination 2.127.255.0 gateway 2.X.X.1 mask 255.255.255.0
```

### 7.2 板卡授权 + SNMP/TRAP + 访问控制

```
! 对所有板卡授权（固定命令，Admin# 下）
set card_all_auth
! SNMP 读写串字
set snmp community readonly XXXXXXXX
set snmp community readwrite XXXXXXXX
! 智能网管 TRAP（全省固定 2.127.255.10，标准格式）
set trap 2.127.255.10 version stdformat
set snmp trapreceiver add 2.127.255.10 version v2c community 2W0s1y5zx signaltrace_switch disable
! 厂家网管 TRAP（地址/串字分公司自定）
set snmp trapreceiver add x.x.x.x version v2c community xxxxx signaltrace_switch disable
! TELNET/SNMP 访问控制（条目 1-10 省公司专用，11-20 地市自由分配）
set telnet acl 1 ip 10.10.0.0 mask 255.255.0.0 enable
set acl 1 ip 10.10.0.0 mask 255.255.0.0 enable
```

### 7.3 业务 VLAN + 聚合口

```
! 业务 VLAN 索引（101-150 由 NOC 分配，分公司从 151 起；101 上网/102 语音/103 ITMS/104 IPTV/105 组播/106 SR-VPN/107 BAS-VPN；Admin\vlan# 下）
Create service_vlan 101
set service_vlan 101 PPPOE type data
set service_vlan 101 vlan_begin 3101 vlan_end 3111
! 聚合口（模式 LACP，最大成员数建议固定 12，第一个添加的为主端口；Admin\interface# 下）
set trunking groupno 1 mode lacp
set trunk 1 max-member-num 12
add trunk 1 slot 19 port 1
! VLAN 添加到上联口/业务槽位（VLAN 值按实际）
add vlan vlan_begin 10 vlan_end 20 tag TRUNK 1
add vlan vlan_begin 10 vlan_end 20 tag allslot 0
```

### 7.4 DBA 模板 + PON 认证 + 组播 + NTP + 自动保存

```
! DBA 模板（名称强制 LANXTELX-*****；公众保留10M最大400M，政企保留10M最大500M，挂测最大10000M）
add bandwidth prf 1 name LANXTELX-GZ up 409600 down 1000000 up_min 0 down_min 0 up_fix 0
add bandwidth prf 2 name LANXTELX-ZQ up 512000 down 1000000 up_min 0 down_min 0 up_fix 0
! PON 口认证模式（loid 逻辑标识认证，槽/口按现场；Admin\card# 下）
set pon_auth slot 1 pon 1 mode loid
set sys_apply_flag 0 apply_sence 1
! 组播（代理-代理模式，组播 VLAN 按实际；Admin\protocol\igmp# 下）
set igmp mode proxy-proxy
set igmp vlan 3900
! NTP（全省统一省公司服务器，校时周期 2^16~2^17）
set ntp mode enable
set ntp server-ip X.X.X.X primary
! 自动保存（每天凌晨5点且每隔1440分钟保存一次）
set auto_save enable period 1440 active_time hour 5 min 0
```

### 7.5 QinQ 业务流 + 绑定 PON 口 + 保存

```
! 创建 QinQ 域（PON0401 = 4槽1号PON口；Admin\qinq# 下）
create oltqinq_domain PON0401
set oltqinq PON0401 serv 7
! 上网业务（serv 1，QOS 优先级0；内层 1001-1064，外层 2003，按现场修改）
set oltqinq PON0401 1 up 7 1001 4 7 1064 3 serv 1
set oltqinq PON0401 1 down 6 2003 1
set oltqinq PON0401 1 vlan 1 null 0 transp 33024 null null vlan 2 null 0 add 33024 0 2003 vlan 3 null 0 transp 33024 null null vlan 4 null 0 transp 33024 null null
! 其余业务（语音 serv 2 内层45外层2202优先级6 / ITMS serv 3 内层46外层2402优先级5 / IPTV serv 7 内层43外层2802 等）按规范同格式配置，内外层 VLAN 与优先级按实际
! 绑定 QinQ 域到 PON 口（槽/口按实际）
set pon attach slot 4 pon 1 attach domain PON0401
! 保存配置到 Flash（Admin# 下）
save
```

> 注：烽火规范另含账号安全（新增最高级别强密码账号、删除默认账号 GEPON）、MIB 开关（set mib performance switch enable）等，按规范执行。

> AI生成