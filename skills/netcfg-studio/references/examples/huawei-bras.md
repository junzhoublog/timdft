# 华为 ME60 BRAS 参考示例库（多业务承载网 BRAS 接入）

> 来源：厂商命令大全《华为数通配置实例集V3》（ME60 配置举例）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图；用户接入在子接口 bas 视图下配置 access-type/authentication-method；域（domain）绑定认证计费方案、RADIUS 服务器组与地址池；注释用 #；除非必须要 quit，尽量减少 quit；按 y 确认的行单独一行且 y 前面不能有空格。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | PPPoEoVLAN 用户接入（RADIUS 认证计费 + 本地地址池） |
| 2 | IPoEoVLAN 绑定认证接入（DHCP 触发自动认证） |
| 3 | 以太网二层专线接入 |
| 4 | 以太网三层专线接入 |
| 5 | QoS 调度（路由器模式：队列/丢弃/调度/QoS 模板 + VP Group） |

## 1. PPPoEoVLAN 用户接入（RADIUS 认证计费 + 本地地址池）

说明：Virtual-Template 定义 PPP 认证方式；接入子接口 user-vlan 后 pppoe-server bind 虚模板，bas 视图 access-type layer2-subscriber + authentication-method ppp；isp 域绑定认证/计费方案、RADIUS 组、地址池。参数按实际替换。（来源：华为数通配置实例集V3"PPPoEoVLAN配置举例"）

```
system-view

# 1) 虚模板：PPP CHAP 认证
interface Virtual-Template 1
 ppp authentication-mode chap
quit

# 2) 认证/计费方案（RADIUS）
aaa
 authentication-scheme auth1
  authentication-mode radius
 quit
 accounting-scheme acct1
  accounting-mode radius
 quit
quit

# 3) RADIUS 服务器组
radius-server group rd1
 radius-server authentication 192.168.7.249 1645
 radius-server accounting 192.168.7.249 1646
 radius-server type plus11
 radius-server shared-key itellin
quit

# 4) 本地地址池
ip pool pool1 local
 gateway 172.82.0.1 255.255.0.0
 section 0 172.82.0.2 172.82.0.200
 dns-server 192.168.7.252
quit

# 5) isp 域：绑定方案/RADIUS 组/地址池
aaa
 domain isp1
  authentication-scheme auth1
  accounting-scheme acct1
  radius-server group rd1
  ip-pool pool1
 quit
quit

# 6) 接入子接口：用户 VLAN + 绑定虚模板 + BAS 属性
interface GigabitEthernet8/0/1.1
 user-vlan 1 2
 pppoe-server bind Virtual-Template 1
 bas
  access-type layer2-subscriber
  authentication-method ppp
 quit
quit

# 7) 上行接口
interface GigabitEthernet7/0/1
 ip address 192.168.7.1 255.255.255.0
quit

return

# 验证：display access-user / display domain isp1
```

## 2. IPoEoVLAN 绑定认证接入（DHCP 触发自动认证）

说明：绑定认证在用户获取 IP 时自动完成，无需认证前域；bas 视图 authentication-method bind + default-domain authentication；用户名按接入位置+域名自动生成，RADIUS 侧须按生成规则建用户。参数按实际替换。（来源：华为数通配置实例集V3"普通IPoEoVLAN配置举例"）

```
system-view

# 1) 认证/计费方案
aaa
 authentication-scheme auth3
  authentication-mode radius
 quit
 accounting-scheme acct3
  accounting-mode radius
 quit
quit

# 2) RADIUS 服务器组（标准协议，1812/1813）
radius-server group rd3
 radius-server authentication 192.168.8.249 1812
 radius-server accounting 192.168.8.249 1813
 radius-server type standard
 radius-server shared-key hello
quit

# 3) 本地地址池
ip pool pool3 local
 gateway 172.82.2.1 255.255.255.0
 section 0 172.82.2.2 172.82.2.200
 dns-server 192.168.8.252
quit

# 4) isp 域
aaa
 domain isp3
  authentication-scheme auth3
  accounting-scheme acct3
  radius-server group rd3
  ip-pool pool3
 quit
quit

# 5) BAS 接口：绑定认证 + 缺省认证域
interface GigabitEthernet8/0/2.1
 user-vlan 1 2
 bas
  access-type layer2-subscriber
  authentication-method bind
  default-domain authentication isp3
 quit
quit

# 6) 上行接口
interface GigabitEthernet7/0/2
 ip address 192.168.8.1 255.255.255.0
quit

return

# 验证：display access-user
```

## 3. 以太网二层专线接入

说明：二层专线子接口可配多个 user-vlan；bas 视图 access-type layer2-leased-line 并固定 user-name/密码与缺省认证域；AAA/RADIUS/地址池/域/上行口配置与 PPPoE 示例相同。参数按实际替换。（来源：华为数通配置实例集V3"以太网二层专线配置举例"）

```
system-view

# 1) 接入子接口 VLAN（二层专线可配多个 VLAN）
interface GigabitEthernet1/0/7.1
 user-vlan 1 100

# 2) BAS：二层专线，固定用户名/密码
 bas
  access-type layer2-leased-line user-name layer2lease1 hello default-domain authentication isp1
 quit
quit

return

# AAA/RADIUS/地址池/isp1 域/上行口配置同 PPPoE 示例
# 验证：display access-user
```

## 4. 以太网三层专线接入

说明：主接口 mode user-termination；子接口 control-vid + dot1q termination vid 终结单层 VLAN（三层专线只能配一个 VLAN）并配网关地址；bas 视图 access-type layer3-leased-line；到用户网段配静态路由。参数按实际替换。（来源：华为数通配置实例集V3"配置以太网三层专线接入示例"）

```
system-view

# 1) 主接口用户终结模式
interface GigabitEthernet1/0/6
 mode user-termination

# 2) 子接口 dot1q 终结 + 网关地址
interface GigabitEthernet1/0/6.1
 control-vid 1 dot1q-termination
 dot1q termination vid 3
 ip address 192.168.1.1 255.255.255.0

# 3) BAS：三层专线
 bas
  access-type layer3-leased-line user-name layer3lease1 hello default-domain authentication isp1
 quit
quit

# 4) 到专线用户网段的静态路由（下一跳为用户侧设备）
ip route-static 202.17.1.0 255.255.255.0 192.168.1.2

return

# AAA/RADIUS/isp1 域/上行口配置同 PPPoE 示例
# 验证：display access-user / display ip routing-table
```

## 5. QoS 调度（路由器模式：队列/丢弃/调度/QoS 模板 + VP Group）

说明：queue-profile 定义 8 队列调度风格与权重/长度，drop-profile 定义各业务尾丢弃阈值，scheduler-profile 用 gts cir/pir 整形，qos-profile 组合三者；主接口建 vp-group 绑定 qos-profile，子接口 qos vp-group 绑定。速率单位 kbit/s。参数按实际替换。（来源：华为数通配置实例集V3"路由器模式的QoS调度配置举例"）

```
system-view

# 1) 队列模板：8 队列 WRR，队列长度 60kbytes、权重按业务区分
queue-profile queue1
 scheduler-style wrr wrr wrr wrr wrr wrr wrr wrr
 queue-class ef
  queue length 60
  queue wrr-value 45
 quit
 queue-class af4
  queue length 60
  queue wrr-value 40
 quit
 queue-class af3
  queue length 60
  queue wrr-value 35
 quit
 queue-class af2
  queue length 60
  queue wrr-value 30
 quit
 queue-class af1
  queue length 60
  queue wrr-value 25
 quit
 queue-class cs6
  queue length 60
  queue wrr-value 20
 quit
 queue-class cs7
  queue length 60
  queue wrr-value 15
 quit
 queue-class be
  queue length 60
  queue wrr-value 10
 quit
quit

# 2) 丢弃模板：各业务尾丢弃阈值
drop-profile drop1
 taildrop-threshold ef 100
 taildrop-threshold af4 80
 taildrop-threshold af3 70
 taildrop-threshold af2 60
 taildrop-threshold af1 50
 taildrop-threshold cs6 40
 taildrop-threshold cs7 30
 taildrop-threshold be 20
quit

# 3) 调度模板：GTS 整形（CIR/PIR）
scheduler-profile sch1
 gts cir 100000 pir 500000 outbound
quit
scheduler-profile sch2
 gts cir 100000 pir 600000 outbound
quit

# 4) QoS 模板：组合调度/队列/丢弃模板
qos-profile pro1
 scheduler-profile sch1
 queue-profile queue1
 drop-profile drop1
quit
qos-profile pro2
 scheduler-profile sch2
 queue-profile queue1
 drop-profile drop1
quit

# 5) 主接口建 VP Group，子接口绑定
interface GigabitEthernet1/0/0
 vp-group group1 qos-profile pro1
 vp-group group2 qos-profile pro2
quit
interface GigabitEthernet1/0/0.1
 qos vp-group group1
quit
interface GigabitEthernet1/0/0.2
 qos vp-group group2
quit

return

# 验证：display qos-profile configuration
```

> AI生成