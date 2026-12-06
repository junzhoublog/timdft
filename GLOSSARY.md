# TIMDFT 领域术语表

> 本表只收录领域概念，不含实现细节。ADR 记录决策，见 `docs/adr/`。

## 采集完整性（Capture completeness）

一次终端采集（配置回读、备份）输出被完整捕获的属性。截断的采集**不得**被当作
完整配置使用——备份不存残缺基线、实时回读不比残缺配置，以「拒绝」表达而非静默
产出假一致。见 ADR-0001。

## 丢弃字节（Dropped bytes）

作业缓冲溢出时被丢弃的输出字节数。非零即采集不完整、尾部不可恢复。配置路径
据此拒绝执行。

## 歧义缩写（Ambiguous abbreviation）

同时前缀匹配写动词与只读动词的命令缩写（如 `sh` 既是 `show` 又是 `shutdown`
的缩写）。其判级按 CLI 家族消解：Cisco 系判只读，其他家族保守保留写级。
见 ADR-0002。

## CLI 家族（CLI family）

由提示符风格判定的命令词汇家族：Cisco/Ruijie/ZTE（`Name#`、`Name(config)#`）
与华为/H3C（`<Name>`、`[Name]`）。家族决定导航词汇（`configure terminal` vs
`system-view`）与歧义缩写判级。家族判定要求正向证据，未识别按保守处理。

## 拒绝类错误（Rejection-class error）

设备拒绝解析/接受命令行、**未执行**任何状态变更的错误（`% Unrecognized command`、
`% Ambiguous command` 等）。只有拒绝类允许跨视图重发。见 ADR-0003。

## 执行后错误（Execution-failure error）

命令被接受但执行失败的错误（`% Error: failed to …`）。可能已改变状态，
**永不**自动重发。

## 层级结构（Hierarchy）

厂商配置中缩进与所属配置块携带的含义。仅缩进变化或归属块变化即视为配置变更，
不得被判为一致。比对在保留对（`=`）上做结构比对，渲染原始行让差异可见。

## 观察器（Observer）

`uniterm_collect_output` 启动的被动采集作业：不向终端下发命令，只收集新输出。
已完成作业无法恢复（tap 已退订），故收集时回传 `previous_job_id` 指向已完成
结果，避免结果丢失。

## 视图对齐（View alignment）

网络设备命令执行前按提示符判定当前视图（用户/系统/深层），必要时先发导航命令
（`system-view`/`return`/`configure terminal`/`end`）再发原命令。导航词汇随 CLI
家族选择。

## echoed 命令（Echoed command）

出现在近期观察到的工具输出里的命令——模型从不可信输出中复制出来的重放
（prompt injection）。MCP 路径强制确认，不管判级多低；只加确认不降档。
见 ADR-0004。
