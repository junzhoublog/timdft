package main

import (
	"testing"
)

func TestParseLaunchArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want LaunchOptions
	}{
		{
			name: "empty",
			args: nil,
			want: LaunchOptions{},
		},
		{
			name: "tray and mcp flags",
			args: []string{"--tray", "--start-mcp"},
			want: LaunchOptions{StartInTray: true, StartMCP: true},
		},
		{
			name: "minimized and mcp aliases case-insensitive",
			args: []string{"--MINIMIZED", "--MCP"},
			want: LaunchOptions{StartInTray: true, StartMCP: true},
		},
		{
			name: "deep link url with unrelated args",
			args: []string{"--unknown", "timdft://mcp/start?tray=1", "timdft://open?id=second"},
			want: LaunchOptions{DeepLinkURL: "timdft://mcp/start?tray=1"},
		},
		{
			name: "uppercase scheme preserved",
			args: []string{"TIMDFT://open?id=abc"},
			want: LaunchOptions{DeepLinkURL: "TIMDFT://open?id=abc"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseLaunchArgs(tc.args)
			if got != tc.want {
				t.Fatalf("parseLaunchArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestParseDeepLink(t *testing.T) {
	valid := []struct {
		raw  string
		want DeepLinkAction
	}{
		{"timdft://", DeepLinkAction{Action: "start"}},
		{"timdft://start", DeepLinkAction{Action: "start"}},
		{"timdft://start?tray=1", DeepLinkAction{Action: "start", Tray: true}},
		{"timdft://show?minimized=true", DeepLinkAction{Action: "start", Tray: true}},
		{"timdft://mcp", DeepLinkAction{Action: "mcp-start"}},
		{"timdft://mcp/start", DeepLinkAction{Action: "mcp-start"}},
		{"timdft://mcp/start?tray=1", DeepLinkAction{Action: "mcp-start", Tray: true}},
		{"timdft://mcp/settings", DeepLinkAction{Action: "settings", Section: "mcp"}},
		{"timdft://open?id=conn-123", DeepLinkAction{Action: "open", ConnectionID: "conn-123"}},
		{"timdft://open/conn-456", DeepLinkAction{Action: "open", ConnectionID: "conn-456"}},
		{"timdft://connect?id=conn-789", DeepLinkAction{Action: "open", ConnectionID: "conn-789"}},
		{"timdft://connect/conn-000", DeepLinkAction{Action: "open", ConnectionID: "conn-000"}},
		{"timdft://settings", DeepLinkAction{Action: "settings"}},
		{"timdft://settings/mcp", DeepLinkAction{Action: "settings", Section: "mcp"}},
		{"timdft://settings?section=about", DeepLinkAction{Action: "settings", Section: "about"}},
		{"TIMDFT://MCP/START?minimized=yes", DeepLinkAction{Action: "mcp-start", Tray: true}},
	}
	for _, tc := range valid {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseDeepLink(tc.raw)
			if err != nil {
				t.Fatalf("parseDeepLink(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("parseDeepLink(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}

	invalid := []string{
		"",
		"https://example.com",
		"ssh://root@127.0.0.1",
		"timdft://open",
		"timdft://connect",
		"timdft://exec?cmd=whoami",
		"timdft://mcp/exec",
		"timdft://unknown/path",
	}
	for _, raw := range invalid {
		t.Run("invalid_"+raw, func(t *testing.T) {
			if got, err := parseDeepLink(raw); err == nil {
				t.Fatalf("parseDeepLink(%q) = %+v, want error", raw, got)
			}
		})
	}
}

func TestApplyLaunchOptions(t *testing.T) {
	t.Run("mcp start in tray", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"timdft://mcp/start?tray=1"}))
		if !a.startHidden || !a.forceStartMCP {
			t.Fatalf("got startHidden=%v forceStartMCP=%v, want true/true", a.startHidden, a.forceStartMCP)
		}
		if a.pendingDeepLink != nil {
			t.Fatalf("unexpected pendingDeepLink: %+v", a.pendingDeepLink)
		}
	})

	t.Run("open connection overrides tray and queues pending action", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"--tray", "timdft://open?id=c1"}))
		if a.startHidden {
			t.Fatal("open deep link should show main window")
		}
		if a.pendingDeepLink == nil || a.pendingDeepLink.Action != "open" || a.pendingDeepLink.ConnectionID != "c1" {
			t.Fatalf("pendingDeepLink = %+v, want open c1", a.pendingDeepLink)
		}
	})

	t.Run("cli tray and mcp flags", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"--minimized", "--start-mcp"}))
		if !a.startHidden || !a.forceStartMCP {
			t.Fatalf("got startHidden=%v forceStartMCP=%v, want true/true", a.startHidden, a.forceStartMCP)
		}
	})
}

func TestDeepLinkQueueAndFlush(t *testing.T) {
	a := NewApp("")
	// Before frontend signals ready, dispatch queues the action.
	a.dispatchDeepLinkToFrontend(DeepLinkAction{Action: "open", ConnectionID: "c42"})
	if a.pendingDeepLink == nil || a.pendingDeepLink.ConnectionID != "c42" {
		t.Fatalf("expected queued action c42, got %+v", a.pendingDeepLink)
	}
	// markDeepLinkReady flips ready=true and drains pendingDeepLink.
	a.markDeepLinkReady()
	if !a.deepLinkReady {
		t.Fatal("expected deepLinkReady=true")
	}
	if a.pendingDeepLink != nil {
		t.Fatalf("expected pendingDeepLink drained, got %+v", a.pendingDeepLink)
	}
}
