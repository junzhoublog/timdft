package mcp

import (
	"encoding/json"
	"os"
	"testing"
)

// riskContract is the shared vector set also asserted by the frontend guard
// (frontend/src/services/localRisk.contract.test.ts). Go RE2 has no lookahead
// while JS does, so the two classifiers cannot share regexes — they share these
// vectors instead, which is what keeps the danger vocabulary from drifting.
type riskContract struct {
	Dangerous         []string `json:"dangerous"`
	Write             []string `json:"write"`
	Read              []string `json:"read"`
	DivergentByDesign []struct {
		Command  string `json:"command"`
		Frontend string `json:"frontend"`
		Backend  string `json:"backend"`
		Reason   string `json:"reason"`
	} `json:"divergentByDesign"`
}

func loadRiskContract(t *testing.T) riskContract {
	t.Helper()
	raw, err := os.ReadFile("testdata/risk_contract.json")
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	var c riskContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parse contract: %v", err)
	}
	if len(c.Dangerous) == 0 {
		t.Fatal("contract has no dangerous vectors")
	}
	return c
}

func TestRiskContractBackend(t *testing.T) {
	c := loadRiskContract(t)
	name := map[RiskClass]string{RiskRead: "read", RiskWrite: "write", RiskDangerous: "dangerous"}
	for _, group := range []struct {
		want string
		cmds []string
	}{
		{"dangerous", c.Dangerous},
		{"write", c.Write},
		{"read", c.Read},
	} {
		for _, cmd := range group.cmds {
			if got := name[classifyCommand(cmd)]; got != group.want {
				t.Errorf("classifyCommand(%q) = %s, contract wants %s", cmd, got, group.want)
			}
		}
	}
	// The intentional default-policy difference is locked, not accidental.
	for _, d := range c.DivergentByDesign {
		if got := name[classifyCommand(d.Command)]; got != d.Backend {
			t.Errorf("classifyCommand(%q) = %s, contract locks backend=%s (%s)", d.Command, got, d.Backend, d.Reason)
		}
	}
}
