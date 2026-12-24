package main

import "github.com/junzhoublog/timdft/backend/netops"

var netopsSvc = &netops.Service{}

// NetOps toolbox bindings — shared by the UI panel and the timdft_netops_*
// MCP tools (built-in AI + external agents).

func (a *App) NetopsPing(target string, count int) netops.PingResult {
	return netopsSvc.Ping(target, count)
}

func (a *App) NetopsTracert(target string) netops.TracertResult {
	return netopsSvc.Tracert(target)
}

// NetopsTracertEx traceroute with hop/timeout limits and optional 归属地 lookup.
func (a *App) NetopsTracertEx(target string, maxHops, timeoutMs int, geo bool) netops.TracertResult {
	return netopsSvc.TracertEx(target, maxHops, timeoutMs, geo)
}

// NetopsGeo resolves 归属地/ISP/AS for one IP (local IPs need no network).
func (a *App) NetopsGeo(ip string) netops.GeoInfo {
	return netopsSvc.Geo(ip)
}

// NetopsTracertStart launches a streaming traceroute job (live hop list).
func (a *App) NetopsTracertStart(target string, maxHops, timeoutMs int, fast, geo bool) string {
	return netopsSvc.TracertStart(target, maxHops, timeoutMs, fast, geo)
}

// NetopsTracertStatus polls the live traceroute state.
func (a *App) NetopsTracertStatus(id string) netops.TracertState {
	return netopsSvc.TracertStatus(id)
}

// NetopsTracertStop cancels a running traceroute.
func (a *App) NetopsTracertStop(id string) {
	netopsSvc.TracertStop(id)
}

func (a *App) NetopsIPCheck(ip string) netops.IPCheckResult {
	return netopsSvc.IPCheck(ip)
}

func (a *App) NetopsSessions() netops.SessionStats {
	return netopsSvc.Sessions()
}

func (a *App) NetopsWifi() netops.WifiInfo {
	return netopsSvc.Wifi()
}

func (a *App) NetopsSpeedtest(url string) netops.SpeedResult {
	return netopsSvc.Speedtest(url)
}

// NetopsPSRun exposes the full common-netops-toolbox CLI (0-10 incl. Npcap
// loop/dhcp/port/camera) to the UI and timdft_netops_run.
func (a *App) NetopsPSRun(action, target, extra string) netops.PSResult {
	return netopsSvc.RunPS(a.dataDir, action, target, extra)
}

// Host discovery (主机发现) bindings.
func (a *App) NetopsHostScanStart(cidr, mode string, threads, timeoutMs int) string {
	return netopsSvc.StartHostScan(cidr, mode, threads, timeoutMs)
}

func (a *App) NetopsHostScanStatus(id string) netops.HostScanState {
	return netopsSvc.HostScanStatus(id)
}

func (a *App) NetopsHostScanStop(id string) {
	netopsSvc.StopHostScan(id)
}

// Live ping job bindings (rich Ping UI).
func (a *App) NetopsPingStart(target string, count, intervalMs, timeoutMs, sizeBytes, tcpPort int) string {
	return netopsSvc.StartPing(target, count, intervalMs, timeoutMs, sizeBytes, tcpPort)
}

func (a *App) NetopsPingStatus(id string) netops.PingState {
	return netopsSvc.PingStatus(id)
}

func (a *App) NetopsPingStop(id string) {
	netopsSvc.PingStop(id)
}

// NetopsPingMulti batch/subnet ping summaries.
func (a *App) NetopsPingMulti(targets string, count, timeoutMs, sizeBytes int) []netops.HostPingSummary {
	return netopsSvc.PingMulti(targets, count, timeoutMs, sizeBytes)
}

// NetopsWakeOnLan sends a WOL magic packet (远程唤醒).
func (a *App) NetopsWakeOnLan(mac, broadcast string) error {
	return netopsSvc.WakeOnLan(mac, broadcast)
}

// NetopsPortScan TCP port scan (migrated from 网络扫描).
func (a *App) NetopsPortScan(host, portsCsv string, timeoutMs int) []netops.PortResult {
	return netopsSvc.PortScan(host, portsCsv, timeoutMs)
}

// 实用工具 group bindings.
func (a *App) NetopsSubnetCalc(cidr string) netops.KV { return netopsSvc.SubnetCalc(cidr) }
func (a *App) NetopsIPInfo() netops.KV               { return netopsSvc.IPInfo() }
func (a *App) NetopsMacInfo(mac string) netops.KV    { return netopsSvc.MacInfo(mac) }
func (a *App) NetopsWifiProfiles() []string          { return netopsSvc.WifiProfiles() }
func (a *App) NetopsWifiPassword(name string) netops.KV { return netopsSvc.WifiPassword(name) }
func (a *App) NetopsRouteTable() string              { return netopsSvc.RouteTable() }
func (a *App) NetopsConnTest(host string, port, timeoutMs int) netops.KV {
	return netopsSvc.ConnTest(host, port, timeoutMs)
}
func (a *App) NetopsLocalSettings() netops.KV { return netopsSvc.LocalSettings() }
func (a *App) NetopsNetAction(action string) netops.KV { return netopsSvc.NetAction(action) }
func (a *App) NetopsOpenSystemTool(name string) error { return netopsSvc.OpenSystemTool(name) }