# 票：发布授权范围

- 类型：grilling（HITL）
- 状态：closed（2026-12-04，v1.5.9 已发布）

## Question

提交、推送、GitHub Release 的授权范围如何划定？

## 决议

**v1.5.9 已按确认方案发布**（用户确认，2026-12-04）：

- 提交 `4839869`（fix: review batch P0-P3，22 修改文件 + GLOSSARY/ADR/wayfinder 文档 +
  CHANGELOG 修复），推送 `d4c8ab0..4839869 main`
- GitHub Release v1.5.9（tag 指向 main，非 draft/prerelease），三资产：
  - TIMDFT.exe 19126784 B `9d19ce32…`（与本地逐字节一致）
  - TIMDFT-amd64-installer.exe 19572183 B `7e06f359…`（一致）
  - checksums.txt 172 B `1e528963…`（一致，GNU sha256sum 格式、无 BOM）
- 自动更新端点 `releases/latest` 返回 v1.5.9
- 本地 HEAD == origin/main == 4839869，工作树干净
- 发布过程插曲：github.com:443 两次瞬时断连后重推成功；gh 需 git 在 PATH
