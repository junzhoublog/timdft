# huawei

**Type:** Image-based (华为网络设备图标库)  
**Product:** 拓智图内置  
**Total Icons:** 182  
**XML:** `public/drawio/libraries/huawei.xml`

左侧形状面板可拖拽使用。AI 对话必须用下方占位符，不要把 base64 写进 XML。

## How to use (IMPORTANT)

Do NOT embed base64. Use this placeholder style — the app expands it automatically:

```xml
<mxCell id="2" value="防火墙" style="shape=huawei;icon=防火墙;verticalLabelPosition=bottom;verticalAlign=top;aspect=fixed;" vertex="1" parent="1">
  <mxGeometry x="100" y="100" width="57" height="46" as="geometry"/>
</mxCell>
```

Rules:
- style MUST include `shape=huawei;icon=准确图标名`（必须是下面列表里的名字）
- **value** = 图上显示的设备名（如 `PC-01`）；**icon** = 库目录名（如 `pc`）——二者不同
- 禁止把编号写进 icon（错误：`icon=PC-01` / `icon=打印机-01`；正确：`icon=pc` / `icon=打印机`）
- default size ~57×46
- After listing names, call display_diagram directly

## Common endpoint icons

- PC / 电脑 → `pc`
- 笔记本 → `笔记本电脑`
- 打印机 → `打印机`
- IP电话 → `IP电话`
- 无线AP → `AP`
- 互联网/云 → `Internet` 或 `网络云1`

## Available icons

- `通用服务器`
- `邮件服务器`
- `打印服务器`
- `FTP服务器`
- `日志告警服务器`
- `存储服务器`
- `组播服务器`
- `SOC服务器`
- `计费服务器`
- `DHCP服务器`
- `Web服务器`
- `RADIUS服务器`
- `数据库`
- `存储阵列`
- `装在机柜中的存储阵列`
- `安全策略服务器`
- `软件服务器`
- `DPI`
- `IPTV`
- `Modem`
- `STB`
- `AeroScoutTag`
- `BITS`
- `HUB`
- `IPS`
- `分光器`
- `MSCG多业务控制网关`
- `MA5200/BRAS`
- `光纤`
- `地铁车头(右)`
- `地铁车头(左)`
- `地铁车头(左)`
- `老 板`
- `民  警`
- `网络摄像头`
- `摄像头`
- `隧  道`
- `Queue（队列）`
- `Packet（报文）`
- `Queue+packet`
- `通道`
- `研发部`
- `市场部`
- `行政部`
- `DSLAM`
- `UMG`
- `CX城域业务平台`
- `Node`
- `MME/SGW`
- `防病毒专家系统`
- `测试仪`
- `核心路由器`
- `办公楼`
- `银行`
- `公安局`
- `公检法`
- `教 育`
- `贸 易`
- `交 通`
- `电 力`
- `公共事业`
- `零售业`
- `金 融`
- `制造业`
- `政 府`
- `商业中心`
- `企 业`
- `酒 店`
- `小 区`
- `分支办公室`
- `能源行业`
- `ATM`
- `住 宅`
- `通用交换机`
- `通用交换机故障`
- `核心交换机`
- `核心交换机故障`
- `汇聚交换机`
- `汇聚交换机故障`
- `接入交换机`
- `接入交换机故障`
- `CE12800交换机`
- `CE12800交换机故障`
- `TOR交换机`
- `TOR交换机故障`
- `AC`
- `AC故障`
- `AP`
- `AP故障`
- `云AP`
- `云中心AP`
- `中心AP`
- `云中心AP示意图`
- `室内天线`
- `室外天线`
- `天线`
- `ACU2`
- `NGFW单板`
- `堆叠交换机`
- `堆叠CE交换机`
- `堆叠TOR交换机`
- `转发器`
- `防火墙`
- `RRU`
- `Beacon设备`
- `LAN Switch`
- `VSwitch+VM 1`
- `VSwitch+VM 2`
- `Vswitch 1`
- `Vswitch 2`
- `云计算`
- `开放网络`
- `封闭网络`
- `数据中心`
- `云管理平台`
- `业务型无线虚链路`
- `管理型无线虚链路`
- `故障链路`
- `无线网桥`
- `无线网卡`
- `通用网管`
- `内网小型网管`
- `大型网管`
- `管理员`
- `网络管理员`
- `虚拟化管理平台`
- `Agile controller`
- `个人网络用户`
- `企业网络用户`
- `WAN`
- `PSTN`
- `LAN`
- `Internet`
- `IP`
- `SAN`
- `网络云1`
- `网络云2`
- `网络云3`
- `网络云4`
- `信号传输`
- `Wifi信号`
- `笔记本电脑`
- `APPLE终端`
- `数码相机`
- `传真机`
- `蓝 牙`
- `电  视`
- `复印机`
- `音  箱`
- `电  话`
- `多媒体软终端`
- `pc`
- `SIM卡`
- `Rfid`
- `可视电话硬终端`
- `IP电话`
- `Wi-Fi`
- `显示屏`
- `平板`
- `手机`
- `打印机`
- `分光器`
- `OLT`
- `光猫`
- `ONT`
- `高端路由器`
- `核心路由器`
- `通用路由器`
- `通用路由器故障`
- `中低端路由器`
- `传输-网管`
- `传输-wdm`
- `传输-OXC`
- `传输-OTN`
- `传输-osn`
- `传输-mstp`
- `传输-cpe`
- `摄像头2`
- `摄像头1`
- `球形摄像头`
- `抱杆摄像头`
- `流量探针`
