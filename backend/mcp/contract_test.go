package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/netops"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func contractTools(t *testing.T, srv *sdk.Server) map[string]*sdk.Tool {
	t.Helper()
	st, ct := sdk.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "contract", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*sdk.Tool{}
	for _, tool := range list.Tools {
		out[tool.Name] = tool
	}
	return out
}

func TestSharedTelecomCapabilityContract(t *testing.T) {
	s := newNetdevTestServer(newFakeDevice("<H3C>"))
	s.env.Netops = &netops.Service{}
	s.env.ExecMode = func() string { return ModeForeground }
	s.env.SkillsList = func() ([]SkillMeta, error) { return nil, nil }
	s.env.SkillRead = fakeSkillRead(t)
	s.env.BrowserPort = func(string) (int, error) { return 0, context.DeadlineExceeded }

	internal := contractTools(t, s.InternalToolServer())
	externalServer := sdk.NewServer(&sdk.Implementation{Name: "external", Version: "1"}, s.serverOptions())
	s.registerTools(externalServer)
	external := contractTools(t, externalServer)

	shared := []string{
		"timdft_agent_bootstrap", "timdft_agent_route",
		"timdft_exec", "uniterm_exec_result", "uniterm_interrupt", "uniterm_capture", "uniterm_collect_output", "uniterm_send_key",
		"timdft_script", "timdft_backup", "timdft_audit", "timdft_save_gate", "timdft_config_diff", "timdft_change_cancel",
		"timdft_kb_search", "timdft_kb_show", "timdft_kb_query", "timdft_kb_docs", "timdft_kb_images",
		"timdft_skill_list", "timdft_skill_read", "timdft_netcfg_validate", "timdft_device_vendor",
		"browser_open", "browser_snapshot", "browser_click", "browser_fill", "browser_press", "browser_screenshot",
		"timdft_netops_ping", "timdft_netops_tracert", "timdft_netops_pingmulti", "timdft_netops_geo", "timdft_netops_ipcheck",
		"timdft_netops_sessions", "timdft_netops_wifi", "timdft_netops_speedtest", "timdft_netops_hostscan", "timdft_netops_run",
		"timdft_netops_subnet", "timdft_netops_ipinfo", "timdft_netops_ipquery", "timdft_netops_mac", "timdft_netops_arp",
		"timdft_netops_routes", "timdft_netops_dns", "timdft_netops_ssl", "timdft_netops_mtu", "timdft_netops_sites",
		"timdft_netops_connstats", "timdft_netops_portproc", "timdft_netops_conntest",
		// F69: 拓扑绘图组与文件传输组此前只在外接服务器注册，内置 AI 也要有
		"timdft_topology", "timdft_topology_png", "timdft_topology_pdf", "timdft_topology_edit",
		"timdft_topology_pages", "timdft_topology_preview", "timdft_drawio_library",
		"list_remote_dir", "upload_file", "download_file",
	}
	for _, name := range shared {
		in, ok := internal[name]
		if !ok {
			t.Errorf("internal shared tool missing: %s", name)
			continue
		}
		ex, ok := external[name]
		if !ok {
			t.Errorf("external shared tool missing: %s", name)
			continue
		}
		inSchema, _ := json.Marshal(in.InputSchema)
		exSchema, _ := json.Marshal(ex.InputSchema)
		if string(inSchema) != string(exSchema) {
			t.Errorf("schema drift for %s:\ninternal=%s\nexternal=%s", name, inSchema, exSchema)
		}
	}
}

func TestRulesVersionStableAcrossEquivalentServers(t *testing.T) {
	a := NewServer(Env{SkillRead: fakeSkillRead(t)})
	b := NewServer(Env{SkillRead: fakeSkillRead(t)})
	first, err := a.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if first.RulesVersion != second.RulesVersion || first.Instructions != second.Instructions {
		t.Fatal("equivalent skill sources produced different rule contracts")
	}
}
