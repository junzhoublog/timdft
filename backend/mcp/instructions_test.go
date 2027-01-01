package mcp

import (
	"strings"
	"testing"
)

const sampleSkill = `# 串口控制台设备操作

## 改配置五步法（不可跳步）
1. 列清单
2. 等确认
3. 逐行执行
4. 回读验证
5. 单独 save

## 回退不等于复原（真机事故，务必看）
undo 删的是当前值，不是本次新增的值。回退前先取原值。

## 批量脚本：timdft_script（承接 NetCfg Studio 口径）
- dry_run 默认 true。
`

const sampleNetcfg = `# NetCfg Studio V2.0

## 工作流（每次生成必走四步）
### 第 1 步：判定厂商 + 设备类型 + 能力
### 第 2 步：读规范与示例
### 第 3 步：生成
### 第 4 步：预检

## 红线
- 不编造命令。
`

const sampleSurvey = `# 勘察设计与交付故障知识库

## 检索策略
1. 泛化问题优先 query 联合检索。
2. 多关键词收窄。

## 数据边界（回答时须遵守）
- 已脱敏。
`

func fakeSkillRead(t *testing.T) func(name, relPath string) (string, error) {
	return func(name, relPath string) (string, error) {
		switch name {
		case "serial-console-ops":
			return sampleSkill, nil
		case "netcfg-studio":
			return sampleNetcfg, nil
		case "survey-delivery-fault-kb":
			return sampleSurvey, nil
		}
		t.Fatalf("unexpected skill read %s/%s", name, relPath)
		return "", nil
	}
}

func TestBuildInstructionsFromSkillFile(t *testing.T) {
	s := NewServer(Env{SkillRead: fakeSkillRead(t)})
	got := s.buildInstructions()
	for _, kw := range []string{
		"改配置五步法（不可跳步）", "回退不等于复原（真机事故，务必看）", "回退前先取原值",
		"uniterm_send_key", "timdft_kb_search", "MCP initialize",
		"timdft_agent_bootstrap", "validation_id", "change_id", "approval_id",
		"生成配置规范（netcfg-studio", "判定厂商 + 设备类型 + 能力",
		"知识库检索策略（survey-delivery-fault-kb", "泛化问题优先 query 联合检索",
		// 本机诊断优先：抓包/探测工具指引必须随 initialize / bootstrap 下发。
		"wireshark_capture_guide", "wireshark_capture_live", "timdft_netops_ping", "timdft_netops_run",
		"不要另找外部抓包软件",
	} {
		if !strings.Contains(got, kw) {
			t.Fatalf("dynamic instructions missing %q", kw)
		}
	}
	if strings.Contains(got, "承接 NetCfg Studio 口径") {
		t.Fatal("section slicing leaked the next chapter")
	}
	if strings.Contains(got, "不编造命令") || strings.Contains(got, "数据边界") {
		t.Fatal("section slicing leaked sections beyond the intended range")
	}
}

func TestBootstrapRefreshesRulesVersionFromCurrentSkills(t *testing.T) {
	current := sampleSurvey
	s := NewServer(Env{SkillRead: func(name, relPath string) (string, error) {
		if name == "survey-delivery-fault-kb" {
			return current, nil
		}
		return fakeSkillRead(t)(name, relPath)
	}})
	first, err := s.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	current = strings.Replace(sampleSurvey, "多关键词收窄。", "多关键词收窄并记录数据版本。", 1)
	second, err := s.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if first.RulesVersion == second.RulesVersion {
		t.Fatal("rules version did not change after the skill changed")
	}
	if !strings.Contains(second.Instructions, "记录数据版本") {
		t.Fatal("bootstrap did not use the current skill content")
	}
}

func TestBuildInstructionsFallbackWhenSkillUnavailable(t *testing.T) {
	s := NewServer(Env{})
	got := s.buildInstructions()
	for _, kw := range []string{
		"五步法", "dry_run", "timdft_config_diff", "timdft_save_gate", "回退不等于复原",
		"timdft_skill_read", "生成配置（netcfg-studio）", "知识库检索（survey-delivery-fault-kb）",
		"wireshark_capture_guide", "timdft_netops_ping", "不要另找外部抓包软件",
	} {
		if !strings.Contains(got, kw) {
			t.Fatalf("fallback instructions missing %q", kw)
		}
	}
}
