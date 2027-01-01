package mcp

import (
	"fmt"
	"strings"
	"testing"
)

// fakeSkillDocs gives each skill a full text with a distinguishable tail and a
// distinguishable core section, so a test can tell full text from core section.
func fakeSkillDocs() func(string, string) (string, error) {
	docs := map[string]string{
		"netcfg-studio":            "# NetCfg\n\n## 工作流（每次生成必走四步）\nGEN-CORE\n\n## 红线\nRED\n\nGEN-TAIL-DETAIL\n",
		"survey-delivery-fault-kb": "# KB\n\n## 检索策略\nKB-CORE\n\n## 数据边界\nBOUND\n\nKB-TAIL-DETAIL\n",
		"serial-console-ops":       "# Serial\n\n## 改配置五步法\nFIVE\n\n## 回退不等于复原\nROLLBACK\n\n## 批量脚本\nBATCH\n\nSERIAL-TAIL-DETAIL\n",
	}
	return func(name, relPath string) (string, error) {
		if md, ok := docs[name]; ok {
			return md, nil
		}
		return "", fmt.Errorf("unknown skill %s", name)
	}
}

// The primary layer gets full text. Supporting layers get a pointer only: their
// core sections are already in the shared instructions injected every turn, so
// repeating them would duplicate thousands of characters per turn.
func TestBuildSkillContextGivesPrimaryFullTextWithoutDuplicatingSupporting(t *testing.T) {
	s := NewServer(Env{SkillRead: fakeSkillDocs()})
	for _, test := range []struct {
		input        string
		wantFullTail string
		wantPointer  string
		notWant      []string
	}{
		{
			input: "生成华为交换机配置脚本", wantFullTail: "GEN-TAIL-DETAIL",
			wantPointer: "survey-delivery-fault-kb",
			notWant:     []string{"KB-CORE", "KB-TAIL-DETAIL", "SERIAL-TAIL-DETAIL"},
		},
		{
			input: "排查断网故障", wantFullTail: "KB-TAIL-DETAIL",
			wantPointer: "serial-console-ops",
			notWant:     []string{"FIVE", "ROLLBACK", "SERIAL-TAIL-DETAIL", "BATCH"},
		},
		{
			input: "帮我把配置下发到设备", wantFullTail: "SERIAL-TAIL-DETAIL",
			wantPointer: "survey-delivery-fault-kb",
			notWant:     []string{"KB-CORE", "KB-TAIL-DETAIL"},
		},
	} {
		route := ClassifyAgentTask(test.input)
		ctx := s.BuildSkillContext(route)
		if !strings.Contains(ctx.Text, test.wantFullTail) {
			t.Errorf("%q: primary layer full text missing (%s)", test.input, test.wantFullTail)
		}
		if !strings.Contains(ctx.Text, test.wantPointer) || !strings.Contains(ctx.Text, "不重复下发") {
			t.Errorf("%q: supporting layers must be named in a non-duplicating pointer", test.input)
		}
		for _, notWant := range test.notWant {
			if strings.Contains(ctx.Text, notWant) {
				t.Errorf("%q: duplicated supporting content (%s)", test.input, notWant)
			}
		}
		if ctx.Chars != len([]rune(ctx.Text)) || ctx.Chars == 0 {
			t.Errorf("%q: chars = %d", test.input, ctx.Chars)
		}
	}
}

func TestBuildSkillContextGeneralIsEmpty(t *testing.T) {
	s := NewServer(Env{SkillRead: fakeSkillDocs()})
	ctx := s.BuildSkillContext(ClassifyAgentTask("查看当前终端内容"))
	if ctx.Text != "" || ctx.Chars != 0 {
		t.Fatalf("general task context = %+v", ctx)
	}
}

// Without readable skill files the primary layer falls back to the same core
// text the shared instructions use; supporting layers still only get a pointer.
func TestBuildSkillContextFallsBackToSharedCoreText(t *testing.T) {
	s := NewServer(Env{})
	ctx := s.BuildSkillContext(ClassifyAgentTask("排查断网故障"))
	if !strings.Contains(ctx.Text, strings.TrimSpace(knowledgeFallback)) {
		t.Fatal("primary KB layer must fall back to the shared knowledge fallback")
	}
	if strings.Contains(ctx.Text, strings.TrimSpace(disciplineInstructionsFallback)) {
		t.Fatal("supporting discipline core text must not be duplicated")
	}
	if !strings.Contains(ctx.Text, "serial-console-ops") {
		t.Fatal("supporting layer must still be named")
	}
}
