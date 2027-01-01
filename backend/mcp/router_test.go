package mcp

import (
	"context"
	"strings"
	"testing"
)

func TestClassifyAgentTask(t *testing.T) {
	for _, test := range []struct {
		input string
		kind  string
		skill string
	}{
		{"生成华为交换机配置脚本", "netcfg", "netcfg-studio"},
		{"帮我把配置下发到设备", "device_change", "serial-console-ops"},
		{"排查断网故障", "kb", "survey-delivery-fault-kb"},
		{"查看当前终端内容", "general", ""},
	} {
		route := ClassifyAgentTask(test.input)
		if route.Kind != test.kind || route.Skill != test.skill {
			t.Errorf("route(%q) = %+v", test.input, route)
		}
	}
}

// KB and generation are cross-cutting capabilities, not mutually exclusive task
// classes. Fault intent takes precedence as the primary layer (查库定策先行), so a
// compound fault+generation task keeps KB full text instead of losing it to netcfg.
func TestClassifyAgentTaskCarriesCrossCuttingLayers(t *testing.T) {
	for _, test := range []struct {
		input      string
		kind       string
		wantLayers []string
	}{
		{"生成华为交换机配置脚本", "netcfg", []string{LayerGeneration, LayerKB}},
		{"排查断网并生成一份华为配置", "kb", []string{LayerKB, LayerGeneration, LayerDiscipline}},
		{"帮我把配置下发到设备", "device_change", []string{LayerDiscipline, LayerKB}},
		{"设备丢包，需要改配置", "kb", []string{LayerKB, LayerDiscipline}},
		{"排查断网故障", "kb", []string{LayerKB, LayerDiscipline}},
		{"生成配置并下发到设备", "netcfg", []string{LayerGeneration, LayerKB, LayerDiscipline}},
	} {
		route := ClassifyAgentTask(test.input)
		if route.Kind != test.kind {
			t.Errorf("route(%q) kind = %s, want %s", test.input, route.Kind, test.kind)
		}
		if len(route.Layers) != len(test.wantLayers) {
			t.Fatalf("route(%q) layers = %v, want %v", test.input, route.Layers, test.wantLayers)
		}
		for i, want := range test.wantLayers {
			if route.Layers[i] != want {
				t.Errorf("route(%q) layers = %v, want %v", test.input, route.Layers, test.wantLayers)
			}
			if route.Skills[i] != LayerSkill[want] {
				t.Errorf("route(%q) skills[%d] = %s, want %s", test.input, i, route.Skills[i], LayerSkill[want])
			}
		}
		if route.Skill != LayerSkill[test.wantLayers[0]] {
			t.Errorf("route(%q) primary skill = %s", test.input, route.Skill)
		}
		if route.Match != "intent" {
			t.Errorf("route(%q) match = %q, want intent", test.input, route.Match)
		}
	}
	if route := ClassifyAgentTask("查看当前终端内容"); len(route.Layers) != 0 || len(route.Skills) != 0 || route.Match != "" {
		t.Errorf("general task must not load skills: %+v", route)
	}
}

// Regression for the measured 54% miss rate: these natural maintenance phrasings
// all fell to general before the vocabulary was completed.
func TestRouteCoversNaturalMaintenanceWording(t *testing.T) {
	for _, test := range []struct {
		input string
		kind  string
	}{
		{"帮我看看这台设备为什么上不了网", "kb"},
		{"配置一下VLAN", "netcfg"},
		{"网速很慢，帮我看看", "kb"},
		{"给这台交换机划几个VLAN", "netcfg"},
		{"客户说WiFi连不上", "kb"},
		{"OLT下ONU注册失败", "kb"},
		{"帮我写一份华三防火墙的开局配置", "netcfg"},
	} {
		route := ClassifyAgentTask(test.input)
		if route.Kind != test.kind {
			t.Errorf("route(%q) kind = %s, want %s (layers=%v)", test.input, route.Kind, test.kind, route.Layers)
		}
		if route.Match != "intent" || len(route.Layers) == 0 {
			t.Errorf("route(%q) must be an intent hit with layers: %+v", test.input, route)
		}
	}
}

// The domain fallback catches maintenance wording no intent keyword covers, and
// is labelled so callers know it is a heuristic. Non-maintenance text stays general.
func TestRouteDomainFallback(t *testing.T) {
	for _, input := range []string{"这台交换机的序列号是多少", "光猫的型号是什么"} {
		route := ClassifyAgentTask(input)
		if route.Kind != "kb" || route.Match != "domain" {
			t.Errorf("route(%q) = %+v, want kb/domain fallback", input, route)
		}
		if len(route.Layers) == 0 || route.Layers[0] != LayerKB {
			t.Errorf("route(%q) must lead with the KB layer: %+v", input, route)
		}
	}
	for _, input := range []string{"查看当前终端内容", "今天天气怎么样", "帮我算一下 1+1", ""} {
		if route := ClassifyAgentTask(input); route.Kind != "general" || len(route.Layers) != 0 {
			t.Errorf("route(%q) must stay general: %+v", input, route)
		}
	}
}

// A compound task must expose every matched scenario, not just the primary one.
func TestRouteKindsPreservesAllScenarios(t *testing.T) {
	route := ClassifyAgentTask("排查断网并生成一份华为配置")
	joined := strings.Join(route.Kinds, "|")
	if !strings.Contains(joined, "kb") || !strings.Contains(joined, "netcfg") {
		t.Fatalf("kinds lost a matched scenario: %v", route.Kinds)
	}
	if route.Kinds[0] != "kb" || route.Kind != "kb" {
		t.Fatalf("fault intent must be primary: %+v", route)
	}
}

// netcfg-studio's own workflow has 知识库补充查询 as step 3; the router must not
// drop it, and change/fault workflows must start from 查库定策.
func TestRouteWorkflowsKeepKnowledgeBaseStep(t *testing.T) {
	for _, input := range []string{"生成华为交换机配置脚本", "帮我把配置下发到设备", "排查断网故障"} {
		route := ClassifyAgentTask(input)
		joined := strings.Join(route.Workflow, "|")
		if !strings.Contains(joined, "知识库") && !strings.Contains(joined, "查库") {
			t.Errorf("route(%q) workflow lost the KB step: %v", input, route.Workflow)
		}
	}
	change := ClassifyAgentTask("帮我把配置下发到设备")
	joined := strings.Join(change.Workflow, "|")
	for _, step := range []string{"备份", "校验", "dry_run", "ConfigDiff", "独立保存"} {
		if !strings.Contains(joined, step) {
			t.Errorf("device_change workflow missing %s: %v", step, change.Workflow)
		}
	}
}

// F54: a device web-UI task routes to the browser channel with only the KB
// layer — the CLI discipline / generation layers do not apply to the browser
// and must not be loaded.
func TestRouteBrowserWebUITask(t *testing.T) {
	for _, input := range []string{
		"通过 web 管理页面修改 H3C 路由器的管理地址",
		"在浏览器里打开设备网页看看系统信息",
		"在 web 界面里把 LAN 口地址改一下",
	} {
		route := ClassifyAgentTask(input)
		if route.Kind != "browser" {
			t.Fatalf("route(%q) kind = %s, want browser (%+v)", input, route.Kind, route)
		}
		if len(route.Layers) != 1 || route.Layers[0] != LayerKB {
			t.Fatalf("route(%q) layers = %v, want [kb] only", input, route.Layers)
		}
		if route.Skill != LayerSkill[LayerKB] {
			t.Fatalf("route(%q) skill = %s", input, route.Skill)
		}
		if joined := strings.Join(route.Workflow, "|"); !strings.Contains(joined, "browser_") {
			t.Fatalf("route(%q) workflow must mention browser tools: %v", input, route.Workflow)
		}
	}
	// A fault question about a web page still goes to kb first.
	if r := ClassifyAgentTask("web 页面打不开怎么办"); r.Kind != "kb" {
		t.Fatalf("web fault route = %+v, want kb", r)
	}
	// Writing a web-management config script is still a netcfg task.
	if r := ClassifyAgentTask("生成 web 管理配置脚本"); r.Kind != "netcfg" {
		t.Fatalf("web config generation route = %+v, want netcfg", r)
	}
}

func TestAgentRouteTool(t *testing.T) {
	s := NewServer(Env{})
	_, out, err := s.toolAgentRoute(context.Background(), nil, agentRouteIn{Input: "生成锐捷防火墙配置"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Kind != "netcfg" || out.Skill != "netcfg-studio" || len(out.Workflow) != 5 {
		t.Fatalf("route = %+v", out)
	}
	if len(out.Layers) != 2 || out.Layers[0] != LayerGeneration || out.Layers[1] != LayerKB {
		t.Fatalf("route layers = %v", out.Layers)
	}
	// O8: empty input must give the same answer as ClassifyAgentTask (general),
	// not a zero-value route with no kind at all.
	for _, input := range []string{"", "   "} {
		_, empty, err := s.toolAgentRoute(context.Background(), nil, agentRouteIn{Input: input})
		if err != nil {
			t.Fatal(err)
		}
		if empty.Kind != "general" {
			t.Fatalf("empty input route = %+v, want kind=general", empty)
		}
	}
}

// F63：排障工作流必须点名 TIMDFT 内置的抓包/探测工具（需抓包时先想到 wireshark_*，
// 而不是另找外部抓包软件），带「抓包/pcap/wireshark」字样的任务要能落入 kb 工作流。
func TestRouteFaultWorkflowMentionsBuiltInDiagnostics(t *testing.T) {
	route := ClassifyAgentTask("设备丢包，帮我抓包分析一下")
	if route.Kind != "kb" {
		t.Fatalf("route = %+v, want kb", route)
	}
	joined := strings.Join(route.Workflow, "|")
	for _, kw := range []string{"wireshark_capture_guide", "wireshark_capture_live", "timdft_netops"} {
		if !strings.Contains(joined, kw) {
			t.Fatalf("kb workflow missing %s: %v", kw, route.Workflow)
		}
	}
	for _, input := range []string{"帮我看下这个抓包文件", "抓包分析一下为什么丢包", "帮我 ping 一下 192.168.1.1", "tracert 一下看看哪跳断"} {
		if r := ClassifyAgentTask(input); r.Kind != "kb" {
			t.Fatalf("route(%q) = %+v, want kb", input, r)
		}
	}
}
