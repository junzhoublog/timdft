package mcp

import (
	"context"
	"testing"

	"github.com/junzhoublog/timdft/backend/netops"
)

// F66：网络工具箱与抓包工具的**只读**调用在所有档位都免命令审批；
// 写/危险动作仍按原策略确认。
func TestNetopsAndWiresharkReadToolsExemptFromApproval(t *testing.T) {
	for _, policy := range []Policy{PolicyConfirmAll, PolicyConfirmWrite, PolicyConfirmDangerous, PolicyBypass} {
		called := 0
		s := NewServer(Env{
			Policy:  func() Policy { return policy },
			Approve: func(req ApprovalRequest) error { called++; return nil },
			Netops:  &netops.Service{},
		})
		for _, tc := range []struct {
			command string
			risk    RiskClass
		}{
			{"timdft_netops_ping 192.168.99.254", RiskRead},
			{"timdft_netops_portscan 192.168.99.254 quick", RiskRead},
			{"timdft_netops_ipconflict 192.168.99.0/24", RiskRead},
			{"timdft_netops_lldpport port", RiskRead},
			{"wireshark_status", RiskRead},
			{"wireshark_analyze_pcap C:\\tmp\\a.pcapng", RiskRead},
			{"wireshark_analyze_errors C:\\tmp\\a.pcapng tcp", RiskRead},
		} {
			if err := s.gateExec(context.Background(), nil, "", tc.command, tc.risk); err != nil {
				t.Fatalf("policy=%v command=%s 只读应免审批，得到 err=%v", policy, tc.command, err)
			}
		}
		if called != 0 {
			t.Fatalf("policy=%v 只读工具不应弹审批，弹了 %d 次", policy, called)
		}
	}
}

// 危险/写类动作不享受豁免：压测、服务启停、WiFi 密码 show、全端口扫描、实时抓包。
func TestNetopsWriteActionsStillRequireApproval(t *testing.T) {
	called := 0
	s := NewServer(Env{
		Policy:  func() Policy { return PolicyConfirmDangerous },
		Approve: func(req ApprovalRequest) error { called++; return nil },
		Netops:  &netops.Service{},
	})
	for _, command := range []string{
		"timdft_netops_sessiontest 127.0.0.1:80",
		"timdft_netops_localservice start http",
		"timdft_netops_wifipassword show MyWifi",
		"timdft_netops_portscan 192.168.99.254 full",
		"timdft_netops_localsettings flush_dns",
		"timdft_netops_toolbox cmd",
		"timdft_netops_firewall enable conn-1",
		"timdft_netops_run session -ConfirmLoad",
		"wireshark_capture_live 4",
	} {
		if err := s.gateExec(context.Background(), nil, "", command, RiskDangerous); err != nil {
			t.Fatalf("command=%s 应弹审批且已同意，得到 err=%v", command, err)
		}
	}
	if called != 9 {
		t.Fatalf("危险动作应各弹一次审批，实际 %d 次（应为 9）", called)
	}
}

// 豁免只针对这两组工具：其它只读命令在 confirm_all 下仍需审批（回归保护）。
func TestOtherReadCommandsStillNeedApprovalInConfirmAll(t *testing.T) {
	called := 0
	s := NewServer(Env{
		Policy:  func() Policy { return PolicyConfirmAll },
		Approve: func(req ApprovalRequest) error { called++; return nil },
	})
	if err := s.gateExec(context.Background(), nil, "", "display version", RiskRead); err != nil {
		t.Fatalf("err = %v", err)
	}
	if called != 1 {
		t.Fatalf("其它只读命令在 confirm_all 下仍应弹审批，实际 %d 次", called)
	}
}
