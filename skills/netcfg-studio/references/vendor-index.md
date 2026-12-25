# 厂商命令大全知识库索引

> 本索引列出全部文档的厂商/设备类型/提取状态，供快速定位。
> 检索命令：`python scripts/search_kb.py --vendor <厂商> --type <设备类型> --query "<关键词>"`
> 索引数据：厂商命令大全/.temp/kb_extracted/index.json（44 条，全部提取成功）。
> 路径探测：search_kb.py 自动向上查找"厂商命令大全/.temp/kb_extracted"，也可用 --kb-dir 或环境变量 NETCFG_KB_DIR 指定。

## 厂商代码对照

| 中文 | 代码 | 设备类型代码 |
|---|---|---|
| 华为 | huawei | switch / router / firewall / wlan / olt / bras-sr / reference |
| 华三 | h3c | switch / router / firewall / wlan |
| 锐捷 | ruijie | switch / router / firewall / wlan |
| 中兴 | zte | switch / router / olt |
| 迈普 | maipu | switch / router |
| TP-Link | tplink | switch / router / firewall / wlan |
| 电信专属 | telecom | bras-sr / olt / transport |

## 文档清单（44 个，全部提取成功）

### 华为（11 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| 华为数通配置实例集V3.chm | reference | CHM | 2933KB |
| 华为S12700, S12700E V200R020C00 产品文档.chm | switch | CHM | 30350KB |
| 华为AR100...AR3600 V200R010 产品文档.chm | router | CHM | 28223KB |
| 华为HUAWEI USG6000E V600R007C20 产品文档.chm | firewall | CHM | 25572KB |
| WLAN V200R026C00 产品文档.chm | wlan | CHM | 20201KB |
| 华为ME60 维护宝典.chm | bras-sr | CHM | 643KB |
| 华为NE40E 维护宝典.chm | reference | CHM | 664KB |
| 华为EVPN.pdf | reference | PDF | 61KB |
| 华为MPLS_VPN基础.pdf | reference | PDF | 20KB |
| 华为MPLS_VPN基础配置.pdf | reference | PDF | 23KB |
| 华为VPN_VPLS原理.pdf | reference | PDF | 10KB |

### 华三（5 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| H3C MSR 系列路由器 配置指导(V7)-6W103.chm | router | CHM | 3906KB |
| H3C S5830V2[S5820V2] 命令参考-R22XX-6W100.chm | switch | CHM | 2499KB |
| H3C S5830V2[S5820V2] 配置指导-R22XX-6W100.chm | switch | CHM | 2118KB |
| H3C 无线控制器产品 配置指导(R1608P01)-6W102-整本.pdf | wlan | PDF | 6719KB |
| H3C 防火墙产品 配置指导(V7)-6W104.chm | firewall | CHM | 2681KB |

### 锐捷（5 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| 锐捷交换产品实施一本通V5.1.chm | switch | CHM | 已提取 |
| 锐捷RSR系列路由器产品一本通(V5.4).chm | router | CHM | 已提取 |
| 锐捷RG-WALL 1600-Z 一本通(V3.4).chm | firewall | CHM | 754KB |
| 锐捷RG-WALL 1600-Z 维护宝典.pdf | firewall | PDF | 已提取 |
| 锐捷无线WLAN产品一本通【11.X】.chm | wlan | CHM | 1282KB |

### 中兴（4 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| ZXWT ISG系列路由器配置指导01.pdf | router | PDF | 860KB |
| ZXWT ISG系列路由器配置指导02.pdf | router | PDF | 941KB |
| ZXWT ISG系列路由器配置指导03.pdf | router | PDF | 620KB |
| ZXWT S5860-E系列（V3.07.04）配置指导.pdf | switch | PDF | 1732KB |

### 迈普（3 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| MP2900系列路由器命令手册V5.2.chm | router | CHM | 已提取 |
| MP2900系列路由器配置手册V5.2.chm | router | CHM | 已提取 |
| MyPower S4220-S4320系列交换机命令手册V5.1.chm | switch | CHM | 1501KB |

### TP-Link（4 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| TP-LINK ER系列企业VPN路由器 用户手册.pdf | router | PDF | 2KB（扫描件，正文少） |
| TP-LINK TL-AC500 用户手册.pdf | wlan | PDF | 161KB |
| TP-LINK 全千兆二层网管交换机 TL-SG 用户手册.pdf | switch | PDF | 415KB |
| TP-LINK 防火墙用户手册（TL-FW5900）.pdf | firewall | PDF | 300KB |

### 电信专属（12 个）

| 文件名 | 设备类型 | 格式 | 提取大小 |
|---|---|---|---|
| 1.四川电信IP城域网BRAS SR业务配置规范V2.1.5.pdf | bras-sr | PDF | 444KB |
| 2.四川电信IP城域网大二层配置规范V1.0.pdf | bras-sr | PDF | 64KB |
| 3.四川电信IP城域网配置规范V5.1.pdf | bras-sr | PDF | 已提取 |
| 4.中国电信IP RAN网络组网与策略规范（2016版）.pdf | bras-sr | PDF | 已提取 |
| 5.华为OLT开局配置规范（MA5680T）.pdf | olt | PDF | 已提取 |
| 6.华为OLT开局配置规范（MA5608T）.pdf | olt | PDF | 已提取 |
| 7.华为OLT开局配置规范（MA5800）.pdf | olt | PDF | 已提取 |
| 8.中兴OLT开局配置规范C3XX1.2.5.pdf | olt | PDF | 已提取 |
| 9.中兴OLT开局配置规范C3XX2.1.0.pdf | olt | PDF | 已提取 |
| 10.烽火OLT开局配置规范（AN5516-01）.pdf | olt | PDF | 10KB |
| 11.四川电信传输数据配置规范.pdf | transport | PDF | 25KB |
| SJ-...ZXA10 C600&C650&C680 命令参考.chm | olt | CHM | 3809KB |

## CHM 解包说明

全部 19 个 CHM 文件已成功解包提取。解包方法：复制到短路径（无中文）后 hh.exe -decompile，再用 BeautifulSoup 提取 HTML 文本。原始脚本 extract_vendor_kb.py 因中文路径导致 hh.exe 失败，修复版 fix_chm_extract.py 已解决。

> AI生成