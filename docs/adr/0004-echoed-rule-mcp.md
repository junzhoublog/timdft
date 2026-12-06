# ADR-0004：MCP 执行路径采纳 echoed 规则（防注入重放）

- 状态：已接受（2026-12-06）
- 日期：2026-12-06

## 背景

MCP 智能体的判级（netdev 词表 + gateExec 策略）只看命令本身。一条命令若是被
模型从不可信的工具输出里**复制**出来的（prompt injection 重放），静态判级无法
识别——它看起来就是一条普通命令。内置 AI 面板有这道防线（UT-06：命令文本出现在
近期观察输出里 → 强制确认），MCP 路径此前没有。

## 决策

1. Server 维护**观察输出缓冲**（observedLines，64KB 滚动窗口）：每次 netdev
   命令执行后记录其输出（归一化去空白；产生它的命令自身的回显行剔除，
   防止「重跑自己的诊断」被误判为 echoed）。
2. gateExec 在策略判定**之后**叠加 echoed 检查：命令文本（归一化）出现在
   观察输出里 → 强制确认。**只加确认、不降档**——bypass 档保持 bypass
   （与面板 shouldConfirm 语义一致：echoed 只增确认）。
3. 匹配门槛：命令归一化后 ≥8 字符。面板的形状字符门槛（管道/重定向）不适用于 netdev 设备命令——纯 CLI 行没有 shell 语法，会导致规则在设备域永不触发；netdev 域只用长度门槛（"vlan 1"=5 字符不匹配，
   "interface Vlan-interface1" 匹配）。

## 不采纳的两项（如实）

- **default-closed 判级**（未知命令一律 dangerous）：netdev 词表是封闭的，
  但只读默认承重——`screen-length disable`、`display …` 等词表外命令靠
  read 默认才免确认执行。改成 write 默认会废掉合法只读命令。该规则是
  面板 shell 词表（rm -rf 语境）的概念，不硬套 netdev。
- **模型自声明 risk 取 max**：MCP 工具没有声明输入（判级纯本地），无从取 max。

## 后果

- 注入重放（模型被终端输出劫持后重放一条命令）在 MCP 路径第一次有防线。
- 单测覆盖：echoed→强制确认（bypass 档）、未 echoed→不确认、平凡命令不匹配、
  产生者回显剔除。
- 覆盖范围如实：netdev（设备 CLI）路径已接入观察记录；shell 路径
  （uniterm_exec 异步轮询取输出）未接入——异步结果路径拿不到产生命令，
  无法做回显剔除，留作已知限制。
