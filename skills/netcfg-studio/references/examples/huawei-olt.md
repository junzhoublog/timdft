# 华为 OLT 参考示例库（MA5680T / MA5608T / MA5800）

> 来源：V1.0 现网实战示例 + 电信专属 OLT 开局配置规范。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换。
> 手册核实说明：所附电信 OLT 开局规范（MA5680T/MA5608T/MA5800）为 EPON 口径（interface epon、ont add loid-auth oam、service-port ... epon、traffic table ip index、vlan smart、port vlan）。示例 1/2 的 GPON 命令（interface gpon、ont add sn-auth omci、multi-service-port、ont port native-vlan、gemport/gemindex）为现网实战/标准 GPON 写法，EPON 规范未覆盖，保留不改。示例 3 EPON 的 ont-auto-find/ont add/service-port/vlan smart/port vlan 格式与规范一致。

**本设备语法要求**：enable → config 进入配置模式；PON 接口 interface gpon 0/1 或 interface epon 0/1；按 y 确认的行单独一行且前面无空格；quit 不能省（OLT 视图层级严格）。

## 1. GPON ONU 业务端口配置（现网实战）

说明：严格按示例格式生成，包括空行、y、quit 不能省，前面不能有空格。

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

## 2. OLT 开局基本流程（电信规范）

说明：按电信专属规范，先配上行口 → 再配 PON 口 → 注册 ONU → 配业务 VLAN → 配带宽模板。

```
# 1) 上行口配置
interface giu 0/9
 native-vlan 100
quit

# 2) PON 口使能
interface gpon 0/1
 port 0 ont-auto-find enable
quit

# 3) ONU 注册（SN 认证）
interface gpon 0/1
 ont add 0 1 sn-auth 48575443XXXXXXXX omci ont-lineprofile-id 1 ont-srvprofile-id 1
quit

# 4) 业务 VLAN 与 GEM 映射
vlan 100 smart
port vlan 100 0/9 0
service-port vlan 100 gpon 0/1/0 ont 1 gemport 1 multi-service user-vlan 100 tag-transform translate
y

# 5) 带宽模板（按电信规范使用系统视图单条命令）
traffic table ip index 6 cir 10240 pir 20480
```

## 3. EPON ONU 注册与业务配置

```
interface epon 0/1
 port 0 ont-auto-find enable
 ont add 0 1 mac-auth XXXX-XXXX-XXXX oam ont-lineprofile-id 1 ont-srvprofile-id 1
quit

vlan 200 smart
port vlan 200 0/9 0
service-port vlan 200 epon 0/1/0 ont 1 multi-service user-vlan 200 tag-transform translate
y
```

> AI生成