package mcp

import (
	"fmt"
	"strings"
	"testing"
)

// F65：12 个 wireshark_* 工具必须都有链式描述，且链A/链B 的环节与衔接完整。
func TestWiresharkChainDescriptions(t *testing.T) {
	if len(wiresharkChainDescriptions) != 12 {
		t.Fatalf("应有 12 个链式描述，实际 %d", len(wiresharkChainDescriptions))
	}
	chainA := []string{"status", "capture_guide", "list_interfaces", "capture_live"}
	for i, name := range chainA {
		desc := wiresharkChainDescriptions[name]
		if desc == "" {
			t.Fatalf("链A 缺 %s 的描述", name)
		}
		if !strings.Contains(desc, fmt.Sprintf("链A·第%d环", i+1)) {
			t.Errorf("%s 描述未标注链A·第%d环：%s", name, i+1, desc)
		}
	}
	// 链A 的衔接：每个工具都要提到下一环或 file_path 传递。
	for name, next := range map[string]string{
		"status":          "capture_guide",
		"capture_guide":   "list_interfaces",
		"list_interfaces": "capture_live",
	} {
		if !strings.Contains(wiresharkChainDescriptions[name], next) {
			t.Errorf("%s 描述未指向下一环 %s", name, next)
		}
	}
	if !strings.Contains(wiresharkChainDescriptions["capture_live"], "file_path") {
		t.Error("capture_live 未说明返回 file_path 供链B 使用")
	}

	chainB := []string{"get_packet_statistics", "io_stat", "conversation_stats", "analyze_errors", "analyze_pcap", "extract_fields", "analyze_protocols"}
	for i, name := range chainB {
		desc := wiresharkChainDescriptions[name]
		if desc == "" {
			t.Fatalf("链B 缺 %s 的描述", name)
		}
		if !strings.Contains(desc, "链B") {
			t.Errorf("%s 描述未标注链B：%s", name, desc)
		}
		_ = i
	}
	if !strings.Contains(wiresharkChainDescriptions["get_packet_statistics"], "io_stat") {
		t.Error("get_packet_statistics 未指向 io_stat")
	}
	if !strings.Contains(wiresharkChainDescriptions["analyze_errors"], "analyze_pcap") {
		t.Error("analyze_errors 未指向 analyze_pcap")
	}
	if !strings.Contains(wiresharkChainDescriptions["get_protocols"], "辅助") {
		t.Error("get_protocols 应标为辅助环节")
	}
}
