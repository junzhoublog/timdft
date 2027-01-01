package mcp

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerNetcfgTools installs the NetCfg pre-delivery validator: after AI
// generates a configuration, the result MUST be passed through this tool and
// its findings addressed before delivery (生成后自动预检回灌).
func (s *Server) registerNetcfgTools(srv *mcp.Server) {
	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_netcfg_validate",
		Description: "Pre-delivery validation of a generated network configuration. REQUIRED after generating any config: returns CRITICAL/WARNING/NOTE findings with line numbers and the final verdict. When accepted=true, pass validation_id with the identical script to timdft_script. The validation expires when the script or rules version changes. vendor may be huawei/h3c/ruijie/zte/maipu/tplink/telecom or empty for auto-detect. When vendor is empty and session_id is given, the vendor is read from the device's own version banner (display version) first — far more reliable than guessing from the script text.",
	}, s.toolNetcfgValidate)
	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_device_vendor",
		Description: "Read-only: identify the device's vendor (and, when recognisable, model and software version) from a device CLI session's " +
			"own version banner (display version; show version for Cisco-style prompts). Call this BEFORE generating a configuration " +
			"when a device session is open — pick the vendor's syntax rules and examples from it instead of guessing or asking.",
	}, s.toolDeviceVendor)
}

type deviceVendorIn struct {
	SessionID string `json:"session_id" jsonschema:"device CLI session id from list_sessions (serial / telnet / SSH)"`
}

type deviceVendorOut struct {
	Vendor  string `json:"vendor,omitempty"`
	Model   string `json:"model,omitempty"`
	Version string `json:"version,omitempty"`
	Note    string `json:"note,omitempty"`
}

// toolDeviceVendor reads the device's version banner (display version) so the
// generation layer can pick the vendor before writing a configuration, instead
// of guessing from the script keywords or asking the user.
func (s *Server) toolDeviceVendor(ctx context.Context, req *mcp.CallToolRequest, in deviceVendorIn) (*mcp.CallToolResult, deviceVendorOut, error) {
	sid := strings.TrimSpace(in.SessionID)
	if sid == "" {
		return nil, deviceVendorOut{}, fmt.Errorf("session_id is required")
	}
	if s.env.Foreground == nil || !s.netdevSession(sid) {
		return nil, deviceVendorOut{}, fmt.Errorf("session %s is not a network-device CLI session (serial / telnet / SSH device console)", sid)
	}
	banner := s.readVersionBanner(ctx, sid)
	if banner == "" {
		return nil, deviceVendorOut{}, fmt.Errorf("could not read the device version banner on session %s", sid)
	}
	vendor := vendorFromVersionOutput(banner)
	model, version := deviceVersionSummary(banner)
	if vendor != "" {
		key, _ := s.deviceKey(sid)
		s.rememberVendor(key, vendor)
	}
	out := deviceVendorOut{Vendor: vendor, Model: model, Version: version}
	if vendor == "" {
		out.Note = "vendor not recognised from the version banner — ask the user or pass vendor explicitly to timdft_netcfg_validate"
	}
	return nil, out, nil
}

type netcfgValidateIn struct {
	Vendor    string `json:"vendor,omitempty" jsonschema:"huawei/h3c/ruijie/zte/maipu/tplink/telecom or empty for auto-detect"`
	Script    string `json:"script" jsonschema:"configuration text to validate (commands only, no markdown fences)"`
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — a device CLI session (serial/telnet/SSH) to read the vendor from its version banner when vendor is empty"`
}

type NetcfgFinding struct {
	Severity string `json:"severity"`
	Line     int    `json:"line,omitempty"`
	Message  string `json:"message"`
}

type netcfgValidateOut struct {
	Report       string          `json:"report"`
	Accepted     bool            `json:"accepted"`
	ValidationID string          `json:"validation_id,omitempty"`
	ScriptHash   string          `json:"script_hash"`
	RulesVersion string          `json:"rules_version"`
	Vendor       string          `json:"vendor,omitempty"`
	VendorSource string          `json:"vendor_source,omitempty"`
	Findings     []NetcfgFinding `json:"findings"`
}

var findingLineNumber = regexp.MustCompile(`\[行(\d+)\]`)

func parseNetcfgFindings(report string) ([]NetcfgFinding, string) {
	findings := []NetcfgFinding{}
	vendor := ""
	for _, raw := range strings.Split(report, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "厂商识别:") {
			vendor = strings.TrimSpace(strings.TrimPrefix(line, "厂商识别:"))
		}
		if !strings.HasPrefix(line, "[") {
			continue
		}
		close := strings.Index(line, "]")
		if close < 0 {
			continue
		}
		severity := ""
		switch strings.TrimSpace(line[1:close]) {
		case "!!":
			severity = "CRITICAL"
		case "!":
			severity = "WARNING"
		case "i":
			severity = "INFO"
		}
		if severity == "" {
			continue
		}
		message := strings.TrimSpace(line[close+1:])
		finding := NetcfgFinding{Severity: severity, Message: message}
		if match := findingLineNumber.FindStringSubmatch(message); len(match) == 2 {
			if _, err := fmt.Sscanf(match[1], "%d", &finding.Line); err != nil {
				finding.Line = 0
			}
		}
		findings = append(findings, finding)
	}
	return findings, vendor
}

func (s *Server) toolNetcfgValidate(ctx context.Context, req *mcp.CallToolRequest, in netcfgValidateIn) (*mcp.CallToolResult, netcfgValidateOut, error) {
	if strings.TrimSpace(in.Script) == "" {
		return nil, netcfgValidateOut{}, fmt.Errorf("script is required")
	}
	if s.env.NetcfgValidate == nil {
		return nil, netcfgValidateOut{}, fmt.Errorf("netcfg validator is not available on this build")
	}
	vendor := strings.TrimSpace(in.Vendor)
	vendorSource := "param"
	if vendor == "" {
		// Prefer the device's own version banner over the script's keyword
		// table: a short H3C web-management snippet matched both Huawei and
		// H3C weak keywords and auto-detect fell to unknown (F55).
		vendor = s.vendorFromSession(ctx, strings.TrimSpace(in.SessionID))
		if vendor != "" {
			vendorSource = "device"
		} else {
			vendorSource = "script"
		}
	}
	report, err := s.env.NetcfgValidate(vendor, in.Script)
	if err != nil {
		return nil, netcfgValidateOut{}, err
	}
	accepted := netcfgAccepted(report)
	findings, detectedVendor := parseNetcfgFindings(report)
	out := netcfgValidateOut{Report: report, Accepted: accepted, ScriptHash: normalizedScriptHash(in.Script), RulesVersion: s.currentRulesVersion(), Vendor: detectedVendor, VendorSource: vendorSource, Findings: findings}
	if accepted {
		out.ValidationID = s.storeValidation(in.Script).ID
	}
	// F30: the ops row must reflect the verdict — a validator that could not
	// run (missing interpreter) or found CRITICAL problems was always logged
	// as "ok", so a later audit could not tell a pass from a failure.
	result := "ok"
	if !accepted {
		result = "failed"
	}
	vendorLabel := vendor
	if vendorLabel == "" {
		vendorLabel = detectedVendor
	}
	if vendorLabel == "" {
		vendorLabel = "auto"
	}
	s.opsAppend("timdft_netcfg_validate",
		fmt.Sprintf("%s accepted=%v findings=%d hash=%s", vendorLabel, accepted, len(findings), out.ScriptHash[:12]),
		result)
	return nil, out, nil
}

// vendorVersionPatterns maps a "display version" / "show version" banner to the
// validator's vendor names. Dashes are not part of these names (h3c/huawei/…).
var vendorVersionPatterns = []struct {
	vendor string
	re     *regexp.Regexp
}{
	{"h3c", regexp.MustCompile(`(?i)\bcomware\b|\bh3c\b`)},
	{"huawei", regexp.MustCompile(`(?i)versatile routing platform|\bvrp\b|\bhuawei\b`)},
	{"ruijie", regexp.MustCompile(`(?i)\brgos\b|\bruijie\b`)},
	{"zte", regexp.MustCompile(`(?i)\bzxros\b|\bzte\b`)},
	{"maipu", regexp.MustCompile(`(?i)\bmypower\b|\bmaipu\b`)},
	{"tplink", regexp.MustCompile(`(?i)tp-?link`)},
}

// vendorFromVersionOutput maps a device version banner to the validator's
// vendor name ("" when no supported vendor matches).
func vendorFromVersionOutput(out string) string {
	for _, p := range vendorVersionPatterns {
		if p.re.MatchString(out) {
			return p.vendor
		}
	}
	return ""
}

// readVersionBanner runs the vendor's version command on a CLI session and
// returns the banner text ("" when unavailable).
func (s *Server) readVersionBanner(ctx context.Context, sessionID string) string {
	if sessionID == "" || s.env.Foreground == nil || !s.netdevSession(sessionID) {
		return ""
	}
	cmds := []string{"display version", "show version"}
	if isCiscoStylePrompt(s.capturePrompt(sessionID)) {
		cmds = []string{"show version", "display version"}
	}
	for _, cmd := range cmds {
		out, err := s.runForeground(ctx, sessionID, cmd, 20000)
		if err != nil || discipline.LooksLikeVendorError(out) {
			continue
		}
		return out
	}
	return ""
}

// rememberVendor caches the vendor identified for a device key.
func (s *Server) rememberVendor(key, vendor string) {
	if key == "" || vendor == "" {
		return
	}
	s.vendorMu.Lock()
	if s.vendorByDevice == nil {
		s.vendorByDevice = map[string]string{}
	}
	s.vendorByDevice[key] = vendor
	s.vendorMu.Unlock()
}

// vendorFromSession reads the device's own version banner (display version;
// show version for Cisco-style prompts) to identify the vendor accurately.
// Only network-device CLI sessions are probed; the answer is cached per device
// key so repeated validations do not re-run the command.
func (s *Server) vendorFromSession(ctx context.Context, sessionID string) string {
	if sessionID == "" || s.env.Foreground == nil || !s.netdevSession(sessionID) {
		return ""
	}
	key, _ := s.deviceKey(sessionID)
	if key != "" {
		s.vendorMu.Lock()
		cached := s.vendorByDevice[key]
		s.vendorMu.Unlock()
		if cached != "" {
			return cached
		}
	}
	banner := s.readVersionBanner(ctx, sessionID)
	if banner == "" {
		return ""
	}
	vendor := vendorFromVersionOutput(banner)
	if vendor == "" {
		return ""
	}
	s.rememberVendor(key, vendor)
	return vendor
}

// deviceVersionSummary pulls a best-effort model and software version line out
// of a version banner ("" when nothing recognisable). The command echo line
// ("<H3C>display version") has no version number after the word and must not
// be taken for the version line; an H3C slot line ("Slot 0: RT-MSR1008 uptime
// is") wins over the chassis family line ("H3C MSR1000 uptime is").
func deviceVersionSummary(out string) (model, version string) {
	slotModel := ""
	for _, raw := range strings.Split(out, "\n") {
		l := strings.TrimSpace(raw)
		if l == "" {
			continue
		}
		if version == "" && versionLineRe.MatchString(l) {
			version = l
		}
		if slotModel == "" {
			if mm := slotModelRe.FindStringSubmatch(l); len(mm) > 1 {
				slotModel = mm[1]
			}
		}
		if model == "" {
			for _, re := range deviceModelRes {
				if mm := re.FindStringSubmatch(l); len(mm) > 1 {
					model = mm[1]
					break
				}
			}
		}
	}
	if slotModel != "" {
		model = slotModel
	}
	return
}

var slotModelRe = regexp.MustCompile(`(?i)^Slot\s+\d+:\s*(?:RT-)?(\S+)\s+uptime is\b`)

// versionLineRe matches a line that actually carries a version number
// ("Version 9.1.041", "version : RGOS 10.4"), not a bare command echo.
var versionLineRe = regexp.MustCompile(`(?i)\bversion\b[^0-9\n]{0,16}\d`)

var deviceModelRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*(?:H3C|HUAWEI)\s+(\S+)\s+.*\buptime is\b`),
	regexp.MustCompile(`(?i)\((RG-[A-Za-z0-9-]+)\)`),
	regexp.MustCompile(`(?i)\b(ZXR10\s+\S+)`),
}
