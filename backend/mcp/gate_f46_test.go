package mcp

import (
	"context"
	"testing"
)

// F46: confirm_dangerous (高危指令确认) prompts for EXACT dangerous commands
// only. RiskUnknown (3) sits after RiskDangerous (2) numerically, so the old
// "risk >= RiskDangerous" check made any unknown-grade command (a display with
// a pipeline filter before the filter-verb fix) prompt under the dangerous-only
// tier. Unknown stays covered by confirm_write.
func TestGateConfirmDangerousPromptsDangerousOnly(t *testing.T) {
	s := newNetdevTestServer(newFakeDevice("<H3C>"))
	s.env.Policy = func() Policy { return PolicyConfirmDangerous }
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return nil }

	if err := s.gateExec(context.Background(), nil, "s1", "boguscommandxyz", RiskUnknown); err != nil {
		t.Fatalf("gateExec(unknown) under confirm_dangerous: %v", err)
	}
	if err := s.gateExec(context.Background(), nil, "s1", "vlan 10", RiskWrite); err != nil {
		t.Fatalf("gateExec(write) under confirm_dangerous: %v", err)
	}
	if approvals != 0 {
		t.Fatalf("confirm_dangerous must not prompt for write/unknown: approvals = %d", approvals)
	}
	if err := s.gateExec(context.Background(), nil, "s1", "erase", RiskDangerous); err != nil {
		t.Fatalf("gateExec(dangerous) under confirm_dangerous: %v", err)
	}
	if approvals != 1 {
		t.Fatalf("confirm_dangerous must prompt for dangerous: approvals = %d, want 1", approvals)
	}
}

// F46 companion: confirm_write still covers unknown-grade commands (they are
// never treated as read-only), while a filtered display is now read-level.
func TestGateConfirmWriteUnknownPromptsFilteredDisplayFree(t *testing.T) {
	s := newNetdevTestServer(newFakeDevice("<H3C>"))
	s.env.Policy = func() Policy { return PolicyConfirmWrite }
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return nil }

	pipeRead := classifyNetdevCommandFamily("display current-configuration | include local-user", false)
	if pipeRead != RiskRead {
		t.Fatalf("filtered display grade = %v, want RiskRead", pipeRead)
	}
	if err := s.gateExec(context.Background(), nil, "s1", "display current-configuration | include local-user", pipeRead); err != nil {
		t.Fatal(err)
	}
	if approvals != 0 {
		t.Fatalf("filtered display must be free under confirm_write: approvals = %d", approvals)
	}
	if err := s.gateExec(context.Background(), nil, "s1", "boguscommandxyz", RiskUnknown); err != nil {
		t.Fatal(err)
	}
	if approvals != 1 {
		t.Fatalf("unknown must still prompt under confirm_write: approvals = %d, want 1", approvals)
	}
}
