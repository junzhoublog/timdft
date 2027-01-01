package mcp

import (
	"context"
	"reflect"
	"testing"

	"github.com/junzhoublog/timdft/backend/netops"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 工具箱 23 项 UI 功能必须都有对应工具（F64），且目录项字段合法。
func TestToolboxCatalogHas23Features(t *testing.T) {
	features := toolboxCatalog()
	if len(features) != 23 {
		t.Fatalf("catalog 应有 23 项 UI 功能，实际 %d", len(features))
	}
	newTools := []string{
		"timdft_netops_portscan", "timdft_netops_lanspeed", "timdft_netops_sessiontest",
		"timdft_netops_lldpport", "timdft_netops_loopdetect", "timdft_netops_dhcpdetect",
		"timdft_netops_ipconflict", "timdft_netops_wifianalysis", "timdft_netops_camera",
		"timdft_netops_wifipassword", "timdft_netops_localsettings", "timdft_netops_toolbox",
		"timdft_netops_localservice", "timdft_netops_firewall",
	}
	seen := map[string]bool{}
	for _, f := range features {
		if len(f.Tools) == 0 {
			t.Errorf("功能 %s 没有对应工具", f.Feature)
		}
		switch f.Coverage {
		case "full", "partial", "ui_only":
		default:
			t.Errorf("功能 %s coverage 非法: %s", f.Feature, f.Coverage)
		}
		switch f.Risk {
		case "read", "write", "dangerous", "mixed":
		default:
			t.Errorf("功能 %s risk 非法: %s", f.Feature, f.Risk)
		}
		for _, tool := range f.Tools {
			seen[tool] = true
		}
	}
	for _, name := range newTools {
		if !seen[name] {
			t.Errorf("新功能工具 %s 未进入能力目录", name)
		}
	}
}

// 新工具集必须能注册（MCP SDK 要求输出为对象，裸 slice 会 panic）。
func TestRegisterNetopsFeatureToolsOutputSchemas(t *testing.T) {
	s := NewServer(Env{
		Netops:               &netops.Service{},
		NetopsPSRun:          func(action, target, extra string) netops.PSResult { return netops.PSResult{Action: action} },
		NetopsCameraSnapshot: func(target, rtsp string) map[string]string { return map[string]string{"image": ""} },
		NetopsLocalService:   func(in LocalServiceRequest) (string, error) { return "srv-1", nil },
		NetopsFirewall:       func(action, connID string) (any, error) { return map[string]string{"action": action}, nil },
	})
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	s.registerNetopsFeatureTools(srv)
}

// 新增写/危险动作工具必须进规则回执名单；只读工具不进。
func TestFeatureToolsRulesReceiptClassification(t *testing.T) {
	gated := []string{
		"timdft_netops_sessiontest", "timdft_netops_localservice", "timdft_netops_localsettings",
		"timdft_netops_wifipassword", "timdft_netops_toolbox", "timdft_netops_firewall",
		"timdft_netops_portscan",
	}
	for _, name := range gated {
		if !requiresRulesReceipt(name) {
			t.Errorf("%s 应要求规则回执", name)
		}
	}
	readOnly := []string{
		"timdft_netops_lldpport", "timdft_netops_loopdetect", "timdft_netops_dhcpdetect",
		"timdft_netops_ipconflict", "timdft_netops_wifianalysis", "timdft_netops_lanspeed",
		"timdft_netops_camera", "timdft_toolbox_catalog",
	}
	for _, name := range readOnly {
		if requiresRulesReceipt(name) {
			t.Errorf("%s 是只读工具，不应要求规则回执", name)
		}
	}
}

// Ping 测试必须支持 UI 的 单个/连续/包长/TCP Ping 参数（F64）。
func TestNetopsPingInHasAdvancedFields(t *testing.T) {
	typ := reflect.TypeOf(netopsPingIn{})
	for _, field := range []string{"Target", "Count", "IntervalMs", "TimeoutMs", "SizeBytes", "TCPPort"} {
		if _, ok := typ.FieldByName(field); !ok {
			t.Errorf("netopsPingIn 缺字段 %s", field)
		}
	}
}

// PS 后端不可用时，新功能工具要给出明确错误而不是 panic。
func TestPSFeatureUnavailable(t *testing.T) {
	s := NewServer(Env{Netops: &netops.Service{}})
	_, _, err := s.toolPSFeature(context.Background(), nil, "timdft_netops_lldpport", "port", "", "")
	if err != errNetopsUnavailable {
		t.Fatalf("err = %v, want errNetopsUnavailable", err)
	}
}
