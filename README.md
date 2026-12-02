<div align="center">

  <img src="build/appicon.png" alt="TIMDFT" width="128" height="128" />

  # TIMDFT

  **电信装维智能交付与故障处理终端**
  Telecom Installation & Maintenance · Delivery & Fault-handling Terminal

  一个串口/SSH/Telnet 会话，人与 AI 共用 —— 左边真终端给工程师看，
  右边 TeleAgent 经纪律引擎进同一会话，备份 / 审计 / 五步法全程兜底。

  基于 [uniTerm](https://github.com/ys-ll/uniterm)（Apache-2.0）fork 改造 · TeleAgent 生态执行终端

</div>

---

## TIMDFT 是什么

TIMDFT 面向电信装维交付场景（华为/H3C/锐捷/中兴交换机、路由器、OLT、防火墙的 Console/SSH/Telnet 运维），在 uniTerm 全协议终端底座之上叠加装维专属能力：

- 全协议底座（继承自 uniTerm）：串口 / SSH / Telnet / Mosh / Raw TCP、SFTP/SCP/FTP 文件传输、RDP/VNC 远程桌面、30+ 数据库客户端、K8s/容器管理
- 可视化真终端（xterm.js，分屏、工作区、连接管理、GB 串口编码）
- 内置 MCP Server：把已保存的连接暴露给 TeleAgent 等 AI 客户端，凭据不出应用
- 专属于装维的纪律层（分阶段建设中）：
  - **网络设备命令风险分级**：识别 reboot / reset saved-configuration / delete 等高危命令并弹窗确认
  - **厂商 CLI 识别**：华为/H3C/锐捷/中兴提示符检测、自动翻页（---- More ----）
  - **脚本纪律引擎**：dry_run 默认开启、注释行跳过、y 确认行、报错即停（规划中）
  - **首登自动备份 + 按日操作审计**（规划中）
  - **save 闸门**：保存配置单独确认，永不混入批量脚本（规划中）

## 与上游 uniTerm 的差异

| 方面 | uniTerm 上游 | TIMDFT |
|---|---|---|
| 定位 | 通用一站式终端 | 电信装维专属执行终端 |
| 界面语言 | 11 种 | 简体中文 + English |
| MCP server 名 | uniterm | timdft |
| 风险分级 | Linux Shell 导向 | 增加网络设备命令分级（建设中） |

## 从源码构建

依赖：Go 1.26+、Node.js 20+、wails3 CLI v3.1.0

```bash
cd frontend && npm install && cd ..
wails3 build
```

Windows 产物在 `build/bin/TIMDFT.exe`。

## 致谢与开源声明

- 本项目 fork 自 [ys-ll/uniterm](https://github.com/ys-ll/uniterm)（Apache License 2.0），感谢原作者及所有贡献者
- 上游许可证见 [LICENSE](LICENSE)，第三方声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)，改名与修改说明见 [NOTICE](NOTICE)

## License

Apache 2.0（继承自上游）

> AI生成
