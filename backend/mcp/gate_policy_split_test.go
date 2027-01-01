package mcp

import (
	"context"
	"testing"
)

// F70: the built-in AI's approval policy and the external MCP policy are
// independent. Token-less calls (in-process built-in AI session +
// RunBuiltinRemoteTool) use BuiltinPolicy; calls carrying a client token
// (external MCP agents) use Policy.
func TestGateExecPolicySplit(t *testing.T) {
	cases := []struct {
		name       string
		ext        Policy
		builtin    Policy
		token      string
		risk       RiskClass
		wantPrompt bool
	}{
		{"builtin confirm_write prompts write", PolicyConfirmDangerous, PolicyConfirmWrite, "", RiskWrite, true},
		{"builtin confirm_write read no prompt", PolicyConfirmDangerous, PolicyConfirmWrite, "", RiskRead, false},
		{"external confirm_dangerous write no prompt", PolicyConfirmDangerous, PolicyConfirmWrite, "ext", RiskWrite, false},
		{"external confirm_dangerous dangerous prompts", PolicyConfirmDangerous, PolicyConfirmWrite, "ext", RiskDangerous, true},
		{"builtin confirm_dangerous write no prompt", PolicyConfirmDangerous, PolicyConfirmDangerous, "", RiskWrite, false},
		{"builtin bypass no prompt", PolicyConfirmAll, PolicyBypass, "", RiskDangerous, false},
		{"external confirm_all read prompts", PolicyConfirmAll, PolicyBypass, "ext", RiskRead, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prompts := 0
			s := &Server{env: Env{
				Policy:        func() Policy { return c.ext },
				BuiltinPolicy: func() Policy { return c.builtin },
				Approve:       func(ApprovalRequest) error { prompts++; return nil },
				Audit:         func(AuditEntry) {},
			}}
			ctx := context.Background()
			if c.token != "" {
				ctx = context.WithValue(ctx, tokenNameContextKey{}, c.token)
			}
			if err := s.gateExec(ctx, nil, "", "timdft_script dry run", c.risk); err != nil {
				t.Fatalf("gateExec: %v", err)
			}
			if (prompts > 0) != c.wantPrompt {
				t.Fatalf("prompts=%d want prompt=%v", prompts, c.wantPrompt)
			}
		})
	}
}

// F70: without BuiltinPolicy the previous single-policy behaviour is kept
// (existing servers and tests unaffected).
func TestGateExecBuiltinPolicyFallback(t *testing.T) {
	prompts := 0
	s := &Server{env: Env{
		Policy:  func() Policy { return PolicyConfirmWrite },
		Approve: func(ApprovalRequest) error { prompts++; return nil },
		Audit:   func(AuditEntry) {},
	}}
	if err := s.gateExec(context.Background(), nil, "", "timdft_script dry run", RiskWrite); err != nil {
		t.Fatal(err)
	}
	if prompts != 1 {
		t.Fatalf("fallback to Policy expected 1 prompt, got %d", prompts)
	}
}

// F70: gateConnect (used by external `connect`) follows the same split.
func TestGateConnectPolicySplit(t *testing.T) {
	for _, c := range []struct {
		name    string
		ext     Policy
		builtin Policy
		token   string
		want    bool
	}{
		{"external confirm policy prompts", PolicyConfirmDangerous, PolicyBypass, "ext", true},
		{"external bypass no prompt", PolicyBypass, PolicyConfirmDangerous, "ext", false},
		{"builtin bypass no prompt", PolicyConfirmDangerous, PolicyBypass, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			prompts := 0
			s := &Server{env: Env{
				Policy:        func() Policy { return c.ext },
				BuiltinPolicy: func() Policy { return c.builtin },
				Approve:       func(ApprovalRequest) error { prompts++; return nil },
				Audit:         func(AuditEntry) {},
			}}
			ctx := context.Background()
			if c.token != "" {
				ctx = context.WithValue(ctx, tokenNameContextKey{}, c.token)
			}
			if err := s.gateConnect(ctx, nil, "conn-1"); err != nil {
				t.Fatalf("gateConnect: %v", err)
			}
			if (prompts > 0) != c.want {
				t.Fatalf("prompts=%d want=%v", prompts, c.want)
			}
		})
	}
}
