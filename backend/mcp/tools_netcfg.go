package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerNetcfgTools installs the NetCfg pre-delivery validator: after AI
// generates a configuration, the result MUST be passed through this tool and
// its findings addressed before delivery (生成后自动预检回灌).
func (s *Server) registerNetcfgTools(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name: "timdft_netcfg_validate",
		Description: "Pre-delivery validation of a generated network configuration. REQUIRED after generating any config: returns CRITICAL/WARNING/NOTE findings with line numbers and the final verdict (严重/警告/提示). vendor may be huawei/h3c/ruijie/zte/maipu/tplink/telecom or empty for auto-detect. If CRITICAL exists, fix before delivering; otherwise deliver with the warnings explained.",
	}, s.toolNetcfgValidate)
}

type netcfgValidateIn struct {
	Vendor string `json:"vendor,omitempty" jsonschema:"huawei/h3c/ruijie/zte/maipu/tplink/telecom or empty for auto-detect"`
	Script string `json:"script" jsonschema:"configuration text to validate (commands only, no markdown fences)"`
}

type netcfgValidateOut struct {
	Report string `json:"report"`
}

func (s *Server) toolNetcfgValidate(ctx context.Context, req *mcp.CallToolRequest, in netcfgValidateIn) (*mcp.CallToolResult, netcfgValidateOut, error) {
	if strings.TrimSpace(in.Script) == "" {
		return nil, netcfgValidateOut{}, fmt.Errorf("script is required")
	}
	if s.env.NetcfgValidate == nil {
		return nil, netcfgValidateOut{}, fmt.Errorf("netcfg validator is not available on this build")
	}
	report, err := s.env.NetcfgValidate(in.Vendor, in.Script)
	if err != nil {
		return nil, netcfgValidateOut{}, err
	}
	s.opsAppend("timdft_netcfg_validate", in.Vendor, "ok")
	return nil, netcfgValidateOut{Report: report}, nil
}
