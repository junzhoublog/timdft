package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/junzhoublog/timdft/backend/discipline"
)

// F30: the ops-log row for timdft_netcfg_validate must reflect the verdict —
// a failed validator (missing interpreter, CRITICAL findings) was always
// logged as "ok".
func TestNetcfgValidateAuditReflectsVerdict(t *testing.T) {
	dir := t.TempDir()
	failReport := "厂商识别: h3c\n检查结果: 1 严重 / 0 警告 / 0 提示\n  [!!] [行1] reset saved-configuration — 清空保存配置\n结论: 存在严重问题，建议修复后再上生产。"
	okReport := "厂商识别: h3c\n检查结果: 0 严重 / 0 警告 / 0 提示\n结论: 预检通过（仍建议实验环境验证）。"

	s := &Server{env: Env{
		Policy:    func() Policy { return PolicyBypass },
		OpsLogDir: func() string { return dir },
		NetcfgValidate: func(vendor, script string) (string, error) {
			if strings.Contains(script, "reset") {
				return failReport, nil
			}
			return okReport, nil
		},
	}}

	_, failOut, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Vendor: "h3c", Script: "reset saved-configuration"})
	if err != nil {
		t.Fatalf("failed-verdict call error: %v", err)
	}
	if failOut.Accepted || failOut.ValidationID != "" {
		t.Fatalf("critical findings must not be accepted: %+v", failOut)
	}

	_, okOut, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Vendor: "h3c", Script: "vlan 100"})
	if err != nil {
		t.Fatalf("ok-verdict call error: %v", err)
	}
	if !okOut.Accepted || okOut.ValidationID == "" {
		t.Fatalf("clean script must be accepted with a validation id: %+v", okOut)
	}

	log := discipline.NewOpsLog(dir).ReadTail(20)
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected two ops rows, got %q", log)
	}
	failedRow := lines[len(lines)-2]
	passedRow := lines[len(lines)-1]
	if !strings.Contains(failedRow, "timdft_netcfg_validate") || !strings.HasSuffix(strings.TrimSpace(failedRow), "| failed") {
		t.Errorf("failed validation row = %q, want it recorded as failed", failedRow)
	}
	if !strings.Contains(failedRow, "accepted=false") {
		t.Errorf("failed row must carry accepted=false: %q", failedRow)
	}
	if !strings.HasSuffix(strings.TrimSpace(passedRow), "| ok") {
		t.Errorf("passed validation row = %q, want it recorded as ok", passedRow)
	}
	if !strings.Contains(passedRow, "accepted=true") {
		t.Errorf("passed row must carry accepted=true: %q", passedRow)
	}
}

func TestVendorFromVersionOutput(t *testing.T) {
	cases := []struct {
		out  string
		want string
	}{
		{"H3C Comware Software, Version 7.1.064, Release 0819P02\r\nCopyright (c) 2004-2020 New H3C Technologies Co., Ltd.", "h3c"},
		{"Huawei Versatile Routing Platform Software\r\nVRP (R) software, Version 5.170 (S5735 V200R019C10SPC500)", "huawei"},
		{"System description : Ruijie 10G routing switch By Ruijie Networks\r\nSystem software version : RGOS 10.4(2b12)", "ruijie"},
		{"ZTE ZXROS software, Version V2.00\r\nZTE Corporation", "zte"},
		{"Maipu MyPower software, Version 5.3.0", "maipu"},
		{"TP-LINK Technologies Co., Ltd. ...", "tplink"},
		{"nothing vendor-specific here", ""},
	}
	for _, c := range cases {
		if got := vendorFromVersionOutput(c.out); got != c.want {
			t.Errorf("vendorFromVersionOutput(%q) = %q, want %q", c.out, got, c.want)
		}
	}
}

type versionForeground struct {
	out   string
	cmd   string
	calls int
}

func (f *versionForeground) StartForeground(sessionID, command string, hardLimitMs int) (string, error) {
	f.cmd = command
	f.calls++
	return "j-version", nil
}

func (f *versionForeground) PollForeground(jobID string, offset, max int) ([]byte, []byte, int, string, error) {
	return []byte(f.out), nil, 0, StateExited, nil
}

func (f *versionForeground) InterruptForeground(jobID, signal string) error { return nil }

// F55: with vendor empty and a session_id given, the validator reads the
// device's own version banner (display version) to identify the vendor —
// instead of letting the ambiguous script keyword table decide.
func TestNetcfgValidateVendorFromDeviceVersion(t *testing.T) {
	fg := &versionForeground{out: "H3C Comware Software, Version 7.1.064, Release 0819P02\r\n<H3C>"}
	var usedVendor string
	s := &Server{env: Env{
		Policy:       func() Policy { return PolicyBypass },
		OpsLogDir:    func() string { return t.TempDir() },
		SessionShell: func(string) string { return "" },
		Foreground:   fg,
		DeviceName:   func(string) string { return "H3C" },
		NetcfgValidate: func(vendor, script string) (string, error) {
			usedVendor = vendor
			return "厂商识别: " + vendor + "\n检查结果: 0 严重 / 0 警告 / 0 提示\n结论: 预检通过（仍建议实验环境验证）。", nil
		},
	}}
	_, out, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{
		Script: "system-view\nlocal-user admin class manage\nquit", SessionID: "sess-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if usedVendor != "h3c" {
		t.Fatalf("validator received vendor %q, want h3c from the device version banner", usedVendor)
	}
	if out.VendorSource != "device" || out.Vendor != "h3c" {
		t.Fatalf("out = vendor %q source %q, want h3c/device", out.Vendor, out.VendorSource)
	}
	if fg.cmd != "display version" || fg.calls != 1 {
		t.Fatalf("expected one display version probe, got cmd=%q calls=%d", fg.cmd, fg.calls)
	}
	// Second call: the vendor is cached per device key — no new probe.
	fg.cmd = ""
	if _, _, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{
		Script: "system-view\nquit", SessionID: "sess-1",
	}); err != nil {
		t.Fatal(err)
	}
	if fg.calls != 1 {
		t.Fatalf("cached vendor must not re-run display version (calls=%d)", fg.calls)
	}
}

// F57: the generation layer can ask the device for its own vendor, model and
// version (display version) before writing a configuration.
func TestDeviceVendorToolReadsVersionBanner(t *testing.T) {
	fg := &versionForeground{out: "H3C Comware Software, Version 7.1.064, Release 0819P02\r\n" +
		"Copyright (c) 2004-2022 New H3C Technologies Co., Ltd.\r\n" +
		"H3C MSR1008 uptime is 0 weeks, 0 days, 19 hours\r\n<H3C>"}
	s := &Server{env: Env{
		Policy:       func() Policy { return PolicyBypass },
		OpsLogDir:    func() string { return t.TempDir() },
		SessionShell: func(string) string { return "" },
		Foreground:   fg,
		DeviceName:   func(string) string { return "H3C" },
	}}
	_, out, err := s.toolDeviceVendor(context.Background(), nil, deviceVendorIn{SessionID: "sess-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Vendor != "h3c" || out.Model != "MSR1008" || !strings.Contains(out.Version, "7.1.064") {
		t.Fatalf("device vendor out = %+v, want h3c / MSR1008 / version 7.1.064", out)
	}
	if fg.cmd != "display version" {
		t.Fatalf("command = %q, want display version", fg.cmd)
	}
}

// Real MSR1000/MSR1008 display version: the command echo line must not be
// taken for the version line, and the slot line (RT-MSR1008) wins over the
// chassis family line (H3C MSR1000).
func TestDeviceVersionSummaryRealH3CDisplayVersion(t *testing.T) {
	out := "<H3C>display version\r\n" +
		"H3C Comware Software, Version 9.1.041, Release 9119P12\r\n" +
		"Copyright (c) 2004-2022 New H3C Technologies Co., Ltd. All rights reserved.\r\n" +
		"H3C MSR1000 uptime is 0 weeks, 0 days, 21 hours, 13 minutes\r\n" +
		"Slot 0: RT-MSR1008 uptime is 0 week, 0 day, 21 hours, 13 minutes\r\n<H3C>"
	model, version := deviceVersionSummary(out)
	if model != "MSR1008" {
		t.Fatalf("model = %q, want MSR1008 (slot line wins)", model)
	}
	if !strings.Contains(version, "Version 9.1.041") {
		t.Fatalf("version = %q, want the Comware version line", version)
	}
	if strings.Contains(version, "display version") {
		t.Fatalf("version must not be the command echo line: %q", version)
	}
}

func TestDeviceVersionSummaryOtherVendors(t *testing.T) {
	huawei := "Huawei Versatile Routing Platform Software\r\nVRP (R) software, Version 5.170 (S5735 V200R019C10SPC500)\r\n" +
		"HUAWEI S5735-52P-SI Routing Switch uptime is 10 weeks\r\n<HUAWEI>"
	if v := vendorFromVersionOutput(huawei); v != "huawei" {
		t.Fatalf("vendor = %q, want huawei", v)
	}
	if model, version := deviceVersionSummary(huawei); model != "S5735-52P-SI" || !strings.Contains(version, "5.170") {
		t.Fatalf("huawei summary = model %q version %q", model, version)
	}
	ruijie := "System description : Ruijie 10G routing switch(RG-S5760C-24GT8XS-X) By Ruijie Networks\r\n" +
		"System software version : RGOS 10.4(2b12) Release(06151111)"
	if model, _ := deviceVersionSummary(ruijie); model != "RG-S5760C-24GT8XS-X" {
		t.Fatalf("ruijie model = %q", model)
	}
}
