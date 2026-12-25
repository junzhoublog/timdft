package mcp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/wireshark"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegisterWiresharkToolsOutputSchemas(t *testing.T) {
	s := NewServer(Env{Wireshark: wireshark.NewService()})
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	s.registerWiresharkTools(srv)
}

func TestMainServersDoNotNativeRegisterWireshark(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(*Server) *sdkmcp.Server
	}{
		{name: "internal", make: (*Server).InternalToolServer},
		{name: "external", make: func(s *Server) *sdkmcp.Server {
			srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "external-test", Version: "1"}, nil)
			s.registerTools(srv)
			return srv
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(Env{Wireshark: wireshark.NewService()})
			toolServer := tc.make(s)
			st, ct := sdkmcp.NewInMemoryTransports()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := toolServer.Connect(ctx, st, nil); err != nil {
				t.Fatal(err)
			}
			client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1"}, nil)
			cs, err := client.Connect(ctx, ct, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			tools, err := cs.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, tool := range tools.Tools {
				if strings.HasPrefix(tool.Name, "wireshark_") {
					t.Errorf("native Wireshark tool still registered on main server: %s", tool.Name)
				}
			}
		})
	}
}

func TestStandaloneWiresharkToolServer(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(*Server) *sdkmcp.Server
	}{
		{name: "standalone", make: (*Server).WiresharkToolServer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TIMDFT_TSHARK_PATH", filepath.Join(t.TempDir(), "not-installed.exe"))
			s := NewServer(Env{
				Wireshark: wireshark.NewService(),
				Policy:    func() Policy { return PolicyConfirmWrite },
				Audit:     func(AuditEntry) {},
			})
			toolServer := tc.make(s)
			st, ct := sdkmcp.NewInMemoryTransports()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := toolServer.Connect(ctx, st, nil); err != nil {
				t.Fatal(err)
			}
			client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1"}, nil)
			cs, err := client.Connect(ctx, ct, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			tools, err := cs.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]bool{}
			for _, tool := range tools.Tools {
				got[tool.Name] = true
			}
			for _, name := range []string{
				"status", "capture_guide", "list_interfaces", "capture_live",
				"analyze_pcap", "get_protocols", "get_packet_statistics",
				"extract_fields", "analyze_protocols", "analyze_errors",
				"io_stat", "conversation_stats",
			} {
				if !got[name] {
					t.Errorf("default tool %s missing", name)
				}
			}

			// Missing Wireshark must not remove the tools or prevent startup.
			res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: "status"})
			if err != nil {
				t.Fatal(err)
			}
			if res.IsError {
				t.Fatalf("status returned MCP error: %+v", res)
			}
			raw, _ := json.Marshal(res.StructuredContent)
			var status wireshark.Result
			if err := json.Unmarshal(raw, &status); err != nil {
				t.Fatal(err)
			}
			if status.Status != "dependency_missing" || status.InstallURL == "" {
				t.Fatalf("status = %+v", status)
			}

			guide, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: "capture_guide"})
			if err != nil || guide.IsError {
				t.Fatalf("guide call failed: %+v, %v", guide, err)
			}
			raw, _ = json.Marshal(guide.StructuredContent)
			var guideOut wireshark.Result
			_ = json.Unmarshal(raw, &guideOut)
			if len(guideOut.Steps) < 5 {
				t.Fatalf("guide steps = %+v", guideOut.Steps)
			}
		})
	}
}
