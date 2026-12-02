拓智图 draw.io CLI —— Skill + CLI + 在线预览（单文件版）
=======================================================================

【本副本说明】本目录是 AITS 技能（serial-console-ops）内置的绘图小工具，随技能分发；
与独立的「拓智图CLI绘图」技能同源同版本，升级引擎时两边同步。以下说明对两者通用。

【这是什么】
拓智图 draw.io 全功能绘图命令行工具 + TeleAgent 技能包（单文件版，面向平台上架）。

核心能力：
  1. CLI 绘图：自然语言 → 校验 XML → 生成/编辑 draw.io 图
  2. 在线预览：本地 HTTP 服务 + 浏览器实时渲染（draw.io 画布）
  3. 导出三件套：可编辑 .drawio 源文件 + 纯白底高清 PNG + 本地 PDF

【本版说明】
多文件拆分包：全部代码与依赖经 esbuild 打包+压缩+分包，每个文件均 <1MB，
总文件数约 40，无 node_modules/dist 目录。PDF 转换代码按需从 chunks\ 懒加载。
运行依赖系统已安装的 Node.js（≥18）。运行前请确认：`node --version` 有输出。
注意：cli.mjs 与 chunks\ 必须保持在同一目录下（相对引用，不可分开存放）。

【目录结构】
  cli.mjs                   CLI 入口（引擎+依赖已打包压缩）
  chunks\engine-*.js        PDF 转换懒加载 chunk（2 个小文件）
  resources\               图标库文档与 XML（31 个库，含华为）
  refs\绘图规则完整版.md     15 章绘图标准
  使用说明见 AITS 技能 serial-console-ops 的 SKILL.md「内置小工具：拓扑绘图」章节。

---------------------------------------------------------------
一、快速自测（两步）
---------------------------------------------------------------
1. 把文件夹放到任意位置（建议纯英文路径，无空格，兼容性最好）。
2. 确认系统有 Node，然后：
     node cli.mjs info
     node cli.mjs rules
   看到 JSON 输出即正常。

--------------------------------------------------------------
二、常用命令（用系统 node 运行）
--------------------------------------------------------------
  校验图：    node cli.mjs validate --file <图.drawio>
  生成新图：  node cli.mjs create --file <源.drawio> --out <新.drawio>
  载入查看：  node cli.mjs load --file <图.drawio>
  单元格编辑：node cli.mjs edit --file <图.drawio> --ops <操作.json> [--page 2]
  列出多页：  node cli.mjs list-pages --file <图.drawio>
  增加一页：  node cli.mjs add-page --file <图.drawio> --name 备份方案 [--xml <起始mxGraphModel>]
  重命名页：  node cli.mjs rename-page --file <图.drawio> --page 1 --new-name 新名
  删除一页：  node cli.mjs delete-page --file <图.drawio> --page 1
  在线预览：  node cli.mjs preview --file <图.drawio> --port 6010
  导出源文件：node cli.mjs export --file <图.drawio> --format drawio --out <名> [--page 1]
  导出图片：  node cli.mjs export --file <图.drawio> --format png --out <名> [--page 1]
  一键三件套：node cli.mjs deliverables --file <图.drawio> --basename <交付名> [--page 1]
  列出图标库：node cli.mjs libraries
  读某图标库：node cli.mjs library --id huawei

  页选择器 --page：<纯数字>（索引0起）| id:页id | name:页名 或直接写页名

（若需免装 Node 的完整版（内置 node.exe），另见完整包/说明。）

AI生成
