package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/netops"
)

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

// NetopsPSStart 以异步作业运行内嵌 CLI（会话压测等长耗时动作可轮询与停止，F25）。
func (a *App) NetopsPSStart(action, target, extra string) string {
	return netopsSvc.PSStart(a.dataDir, action, target, extra)
}

func (a *App) NetopsPSStatus(id string) netops.PSJobState {
	st, _ := netopsSvc.PSStatus(id)
	return st
}

func (a *App) NetopsPSStop(id string) { netopsSvc.PSStop(id) }

// NetopsSessionStart/Status/Stop 为 V9.2 形态的会话压测作业（R5 重做）。
func (a *App) NetopsSessionStart(target, server string, delayMs, threads, maxConn, failLimit int) string {
	return netopsSvc.SessionStart(target, server, delayMs, threads, maxConn, failLimit)
}

func (a *App) NetopsSessionStatus(id string) netops.SessionState {
	return netopsSvc.SessionStatus(id)
}

func (a *App) NetopsSessionStop(id string) { netopsSvc.SessionStop(id) }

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
func (a *App) NetopsPingMulti(targets string, count, timeoutMs, sizeBytes, concurrency int) []netops.HostPingSummary {
	return netopsSvc.PingMulti(targets, count, timeoutMs, sizeBytes, concurrency)
}

// NetopsPingMultiStart launches a batch/subnet ping job with live per-host progress
// (reference sping:cell/progress); poll NetopsPingMultiStatus and stop with NetopsPingMultiStop.
func (a *App) NetopsPingMultiStart(targets string, count, timeoutMs, sizeBytes, concurrency int) string {
	return netopsSvc.StartPingMulti(targets, count, timeoutMs, sizeBytes, concurrency)
}

func (a *App) NetopsPingMultiStatus(id string) netops.PingMultiState {
	return netopsSvc.PingMultiStatus(id)
}

func (a *App) NetopsPingMultiStop(id string) {
	netopsSvc.PingMultiStop(id)
}

// NetopsCameraSnapshot 抓取摄像头单帧 JPEG 快照（只读，经内嵌 CLI + ffmpeg）。
// 返回 image=base64 JPEG；RTSP 中的凭证不会写入日志或返回的 raw（统一脱敏为 ***）。
func (a *App) NetopsCameraSnapshot(target, rtsp string) map[string]string {
	rtsp = strings.TrimSpace(rtsp)
	if rtsp == "" {
		return map[string]string{"error": "RTSP 地址不能为空"}
	}
	out := filepath.Join(os.TempDir(), fmt.Sprintf("timdft-cam-%d.jpg", time.Now().UnixNano()))
	defer os.Remove(out)
	r := netopsSvc.RunPS(a.dataDir, "camera", strings.TrimSpace(target), "-Rtsp "+rtsp+" -Out "+out)
	raw := rtspCredRe.ReplaceAllString(r.Raw, "://***@")
	if r.Error != "" {
		return map[string]string{"error": r.Error, "raw": raw}
	}
	b, err := os.ReadFile(out)
	if err != nil || len(b) == 0 {
		return map[string]string{"error": "快照未生成：鉴权失败、RTSP 不可达或本机缺少 ffmpeg", "raw": raw}
	}
	return map[string]string{"image": base64.StdEncoding.EncodeToString(b), "raw": raw}
}

var rtspCredRe = regexp.MustCompile(`://[^/@\s]+@`)

// NetopsWakeOnLan sends a WOL magic packet (远程唤醒).
func (a *App) NetopsWakeOnLan(mac, broadcast string) error {
	return netopsSvc.WakeOnLan(mac, broadcast)
}

// NetopsSubnetDetail full IPv4/IPv6 subnet breakdown.
func (a *App) NetopsSubnetDetail(cidr string) netops.SubnetDetail {
	return netopsSvc.SubnetDetail(cidr)
}

// NetopsSubnetSplit divides a base CIDR into blocks of newPrefix.
func (a *App) NetopsSubnetSplit(base string, newPrefix int) []netops.SubnetDetail {
	return netopsSvc.SubnetSplit(base, newPrefix)
}

// NetopsVLSMAlloc allocates variable-length subnets for named host requirements.
func (a *App) NetopsVLSMAlloc(base string, reqs []netops.VLSMReq) []map[string]string {
	return netopsSvc.VLSMAlloc(base, reqs)
}

// NetopsRouteSummarize aggregates IPv4 CIDRs into supernets.
func (a *App) NetopsRouteSummarize(cidrs []string) []netops.RouteSummary {
	return netopsSvc.RouteSummarize(cidrs)
}

// NetopsMaskConvert converts between prefix / mask / wildcard.
func (a *App) NetopsMaskConvert(input string) netops.KV {
	return netopsSvc.MaskConvert(input)
}

// NetopsIPInfoDetail hostname + local addresses + public egress + geo.
func (a *App) NetopsIPInfoDetail() map[string]any {
	return netopsSvc.IPInfoDetail()
}

// NetopsIPQuery resolves 归属地 for an arbitrary IP.
func (a *App) NetopsIPQuery(ip string) map[string]any {
	return netopsSvc.IPQuery(ip)
}

// NetopsMacQuery vendor + four MAC formats.
func (a *App) NetopsMacQuery(mac string) netops.KV {
	return netopsSvc.MacQuery(mac)
}

// NetopsMacArp local ARP table with vendor lookup.
func (a *App) NetopsMacArp() []map[string]string {
	return netopsSvc.MacArp()
}

// NetopsWifiAllProfiles every saved WiFi profile with auth and key.
func (a *App) NetopsWifiAllProfiles() []netops.WifiProfileRow {
	return netopsSvc.WifiAllProfiles()
}

// NetopsRouteTableFull IPv4 + IPv6 routing tables.
func (a *App) NetopsRouteTableFull() map[string]any {
	return netopsSvc.RouteTableFull()
}

// NetopsDnsLookup system-resolver DNS lookup.
func (a *App) NetopsDnsLookup(domain string) map[string]any {
	return netopsSvc.DnsLookup(domain)
}

// NetopsSiteTest TCP probes a fixed site list plus an optional custom host.
func (a *App) NetopsSiteTest(custom string) []map[string]any {
	return netopsSvc.SiteTest(custom)
}

// NetopsMtuProbe path-MTU discovery via don't-fragment pings.
func (a *App) NetopsMtuProbe(host string) map[string]any {
	return netopsSvc.MtuProbe(host)
}

// NetopsSslCheck inspects a host's TLS certificate.
func (a *App) NetopsSslCheck(host string) map[string]any {
	return netopsSvc.SslCheck(host)
}

// NetopsConnStats connection statistics by state / remote / service.
func (a *App) NetopsConnStats() map[string]any {
	return netopsSvc.ConnStats()
}

// NetopsPortProcess ports with owning process and service/risk classification.
func (a *App) NetopsPortProcess() []map[string]any {
	return netopsSvc.PortProcess()
}

// NetopsSpeedNodes lists selectable WAN speed-test nodes.
func (a *App) NetopsSpeedNodes() []netops.SpeedNode {
	return netopsSvc.SpeedNodes()
}

// NetopsSpeedStart launches a WAN speed test (latency/jitter + multi-stream download + optional upload).
func (a *App) NetopsSpeedStart(nodeKey, uploadURL string, streams int) string {
	return netopsSvc.SpeedStart(nodeKey, uploadURL, streams)
}

// NetopsSpeedStatus polls the live WAN speed test state.
func (a *App) NetopsSpeedStatus(id string) netops.SpeedState {
	return netopsSvc.SpeedStatus(id)
}

// NetopsSpeedStop cancels a running WAN speed test.
func (a *App) NetopsSpeedStop(id string) {
	netopsSvc.SpeedStop(id)
}

// NetopsLanEngineReport reports built-in engines and whether iperf3 is installed.
func (a *App) NetopsLanEngineReport() map[string]string {
	return netopsSvc.LanEngineReport()
}

// NetopsLanServerStart starts the built-in LAN test server.
func (a *App) NetopsLanServerStart(bind string, port int, engine string) string {
	return netopsSvc.LanServerStart(bind, port, engine)
}

// NetopsLanServerStatus polls the LAN server state.
func (a *App) NetopsLanServerStatus(id string) netops.LanServerState {
	return netopsSvc.LanServerStatus(id)
}

// NetopsLanServerStop stops the LAN test server.
func (a *App) NetopsLanServerStop(id string) {
	netopsSvc.LanServerStop(id)
}

// NetopsLanSpeedStart runs the LAN speed test client (mode: down/up/both).
func (a *App) NetopsLanSpeedStart(target string, port, durationS, streams int, mode, engine string) string {
	return netopsSvc.LanSpeedStart(target, port, durationS, streams, mode, engine)
}

// NetopsLanSpeedStatus polls the live LAN speed test state.
func (a *App) NetopsLanSpeedStatus(id string) netops.LanState {
	return netopsSvc.LanSpeedStatus(id)
}

// NetopsLanSpeedStop cancels a running LAN speed test.
func (a *App) NetopsLanSpeedStop(id string) {
	netopsSvc.LanSpeedStop(id)
}

// NetopsPortScanStart launches a streaming port scan with service/banner/risk identification.
func (a *App) NetopsPortScanStart(target, rangeSpec string, threads, timeoutMs int) string {
	return netopsSvc.PortScanStart(target, rangeSpec, threads, timeoutMs)
}

// NetopsPortScanStatus polls the live port scan state.
func (a *App) NetopsPortScanStatus(id string) netops.PortScanState {
	return netopsSvc.PortScanStatus(id)
}

// NetopsPortScanStop cancels a running port scan.
func (a *App) NetopsPortScanStop(id string) {
	netopsSvc.PortScanStop(id)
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