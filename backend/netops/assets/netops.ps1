#requires -Version 5.1
<#
  网络维护常用工具箱 (common-netops-toolbox) - 本机运维诊断脚本
  覆盖 0-10：网络扫描 / ping / 追路由 / 环路启发式 / IP 冲突 / DHCP / 网速 / 会话 / 交换机端口定位 / WiFi / 摄像头
  用法： powershell -ExecutionPolicy Bypass -File netops.ps1 <命令> [参数]
  设计原则：只读、低风险优先；压测与固件升级等高风险动作必须显式授权。
#>
param(
  [Parameter(Position=0)][string]$Action = 'help',
  [Parameter(Position=1)][string]$Target = '',
  [string]$Iface = '',
  [string]$Ports = '',
  [int]$Count = 20,
  [int]$IntervalMs = 1000,
  [int]$TimeoutMs = 1000,
  [int]$TcpPort = 0,
  [int]$Duration = 6,
  [int]$MaxHops = 20,
  [switch]$Geo,
  [string]$Server = '',
  [string]$UploadUrl = '',
  [string]$SpeedUrl = '',
  [int]$LanPort = 9527,
  [int]$Streams = 4,
  [int]$Concurrency = 50,
  [int]$MaxConnections = 20000,
  [int]$Step = 0,
  [int]$StepSeconds = 2,
  [switch]$ConfirmLoad,
  [switch]$RandomPool,
  [int]$TotalSeconds = 120,
  [string]$Rtsp = '',
  [string]$Out = '',
  [string]$OuiFile = '',
  [double]$Rate = 0,
  [int]$Wait = 35,
  [string]$Auth = '',
  [string]$ChangePassword = '',
  [switch]$ConfirmChangePassword,
  [string]$Control = '',
  [switch]$ConfirmControl,
  [string]$Ptz = '',
  [string]$ApiPath = '',
  [string]$ApiMethod = 'GET',
  [string]$ApiBody = '',
  [string]$Firmware = '',
  [string]$Brand = 'auto',
  [switch]$ConfirmUpgrade,
  [switch]$Upgrade
)

try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}

# =========================================================
# Npcap (wpcap.dll) 抓包辅助：用于 环路(3) / DHCP(5) / LLDP(8)
# =========================================================
if (-not ('NetOpsPcap' -as [type])) {
  # F68：Npcap 未勾选 WinPcap 兼容模式时，System32 根目录可能残留旧 WinPcap 的 wpcap.dll
  # （4.1.x），DllImport("wpcap.dll") 会命中它，pcap_findalldevs 枚举为 0（误判未安装）。
  # 若 Npcap 目录下有 wpcap.dll，就把内嵌 C# 的库名解析为它的绝对路径。
  $wpcapLib = 'wpcap.dll'
  $npcapDll = 'C:\Windows\System32\Npcap\wpcap.dll'
  if (Test-Path -LiteralPath $npcapDll) { $wpcapLib = $npcapDll }
  try {
    $npcapSrc = @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;

public class NetOpsPcap {
  [StructLayout(LayoutKind.Sequential)] public struct bpf_program { public uint bf_len; public IntPtr bf_insns; }
  [StructLayout(LayoutKind.Sequential)] public struct pcap_if { public IntPtr next; public IntPtr name; public IntPtr description; public IntPtr addresses; public uint flags; }
  [DllImport(@"__WPCAP_LIB__", CharSet=CharSet.Ansi)] static extern IntPtr pcap_open_live(string dev, int snaplen, int promisc, int to_ms, StringBuilder errbuf);
  [DllImport(@"__WPCAP_LIB__", CharSet=CharSet.Ansi)] static extern int pcap_compile(IntPtr p, ref bpf_program fp, string filter, int optimize, uint netmask);
  [DllImport(@"__WPCAP_LIB__")] static extern int pcap_setfilter(IntPtr p, ref bpf_program fp);
  [DllImport(@"__WPCAP_LIB__")] static extern void pcap_freecode(ref bpf_program fp);
  [DllImport(@"__WPCAP_LIB__")] static extern int pcap_next_ex(IntPtr p, out IntPtr hdr, out IntPtr data);
  [DllImport(@"__WPCAP_LIB__")] static extern void pcap_close(IntPtr p);
  [DllImport(@"__WPCAP_LIB__")] static extern int pcap_sendpacket(IntPtr p, byte[] buf, int size);
  [DllImport(@"__WPCAP_LIB__", CharSet=CharSet.Ansi)] static extern int pcap_findalldevs(out IntPtr alldevs, StringBuilder errbuf);
  [DllImport(@"__WPCAP_LIB__")] static extern void pcap_freealldevs(IntPtr alldevs);

  public static string ListDevices() {
    IntPtr head; StringBuilder err = new StringBuilder(256);
    if (pcap_findalldevs(out head, err) != 0) return "ERR:" + err.ToString();
    StringBuilder sb = new StringBuilder(); IntPtr cur = head;
    while (cur != IntPtr.Zero) {
      pcap_if d = (pcap_if)Marshal.PtrToStructure(cur, typeof(pcap_if));
      string name = Marshal.PtrToStringAnsi(d.name);
      string desc = d.description == IntPtr.Zero ? "" : Marshal.PtrToStringAnsi(d.description);
      sb.AppendLine(name + "\t" + desc); cur = d.next;
    }
    pcap_freealldevs(head); return sb.ToString();
  }

  private IntPtr handle; private Thread worker; private volatile bool running; private object lk = new object();
  private Dictionary<uint,int> frameHash = new Dictionary<uint,int>();
  public int Total, Unicast, Broadcast, Multicast, Arp, Stp, Lldp, Cdp, Ipv4, Ipv6, DupFrames, MaxRepeat;
  public Dictionary<string,int> Talkers = new Dictionary<string,int>();
  public Dictionary<string,int> ArpClaims = new Dictionary<string,int>();
  public List<string> LldpInfo = new List<string>();
  public List<string> LldpHex = new List<string>();
  public List<string> CdpInfo = new List<string>();
  public List<string> DhcpHex = new List<string>();
  public string Error = "";

  public NetOpsPcap(string dev, string filter) {
    StringBuilder err = new StringBuilder(256);
    handle = pcap_open_live(dev, 65535, 1, 50, err);
    if (handle == IntPtr.Zero) { Error = err.ToString(); return; }
    if (filter != null && filter.Length > 0) {
      bpf_program fp = new bpf_program();
      if (pcap_compile(handle, ref fp, filter, 1, 0xffffffffu) == 0) { pcap_setfilter(handle, ref fp); pcap_freecode(ref fp); }
    }
    running = true; worker = new Thread(Loop); worker.IsBackground = true; worker.Start();
  }
  private void Loop() {
    while (running) {
      IntPtr hdr, data;
      int rc = pcap_next_ex(handle, out hdr, out data);
      if (rc == 0) continue;
      if (rc < 0) break;
      int caplen = Marshal.ReadInt32(hdr, 8);
      if (caplen < 14) continue;
      byte[] b = new byte[caplen]; Marshal.Copy(data, b, 0, caplen);
      try { Handle(b); } catch {}
    }
  }
  private static string Mac(byte[] b, int o) { return b[o].ToString("X2") + ":" + b[o+1].ToString("X2") + ":" + b[o+2].ToString("X2") + ":" + b[o+3].ToString("X2") + ":" + b[o+4].ToString("X2") + ":" + b[o+5].ToString("X2"); }
  private static string Ascii(byte[] b, int o, int n) { return Encoding.ASCII.GetString(b, o, n).Trim(); }
  private static string HexStr(byte[] b, int o, int n) { StringBuilder sb = new StringBuilder(); for (int i=0;i<n;i++) sb.Append(b[o+i].ToString("x2")); return sb.ToString(); }
  private static string ParseLldp(byte[] b) {
    StringBuilder sb = new StringBuilder(); int i = 14;
    while (i + 2 <= b.Length) {
      int h = (b[i]<<8)|b[i+1]; i += 2; int type = h >> 9; int len = h & 0x1FF;
      if (type == 0) break; if (i + len > b.Length) break;
      if (type == 1 || type == 2) {
        int sub = b[i]; string val;
        if ((sub == 4 && len == 7) || (sub == 3 && len == 7)) val = Mac(b, i+1);
        else if (sub == 4 && type == 2 && len >= 6) {
          int asub = b[i+1];
          if (asub == 1 && len == 6) val = b[i+2] + "." + b[i+3] + "." + b[i+4] + "." + b[i+5];
          else val = HexStr(b, i+1, len-1);
        }
        else if (sub == 1 || sub == 2 || sub == 5 || sub == 6 || sub == 7) val = Ascii(b, i+1, len-1).Replace(" ", "_");
        else val = HexStr(b, i+1, len-1);
        sb.Append(type==1 ? "chassis=" : "port=").Append(val).Append(" ");
      } else if (type == 5) { sb.Append("sysname=").Append(Ascii(b, i, len).Replace(" ", "_")).Append(" "); }
      else if (type == 4) { sb.Append("portdesc=").Append(Ascii(b, i, len).Replace(" ", "_")).Append(" "); }
      else if (type == 6) {
        string sd = Ascii(b, i, len).Replace("\r", " ").Replace("\n", " ").Trim();
        if (sd.Length > 120) sd = sd.Substring(0, 120);
        sb.Append("sysdesc=").Append(sd.Replace(" ", "_")).Append(" ");
      }
      else if (type == 8 && len >= 6) {
        int alen = b[i]; int sub = b[i+1];
        if (sub == 1 && alen == 5) sb.Append("mgmt=").Append(b[i+2]).Append(".").Append(b[i+3]).Append(".").Append(b[i+4]).Append(".").Append(b[i+5]).Append(" ");
      }
      i += len;
    }
    return sb.ToString();
  }
  private static string ParseCdp(byte[] b) {
    StringBuilder sb = new StringBuilder(); int i = 26;
    while (i + 4 <= b.Length) {
      int t = (b[i]<<8)|b[i+1]; int l = (b[i+2]<<8)|b[i+3];
      if (l < 4 || i + l > b.Length) break; int vl = l - 4;
      if (t == 1) sb.Append("deviceid=").Append(Ascii(b, i+4, vl).Replace(" ", "_")).Append(" ");
      else if (t == 3) sb.Append("portid=").Append(Ascii(b, i+4, vl).Replace(" ", "_")).Append(" ");
      else if (t == 6) sb.Append("platform=").Append(Ascii(b, i+4, vl).Replace(" ", "_")).Append(" ");
      else if (t == 5) sb.Append("software=").Append(Ascii(b, i+4, vl).Replace(" ", "_")).Append(" ");
      i += l;
    }
    return sb.ToString();
  }
  private void Handle(byte[] b) {
    lock (lk) {
      Total++;
      bool bcast = b[0]==0xFF && b[1]==0xFF && b[2]==0xFF && b[3]==0xFF && b[4]==0xFF && b[5]==0xFF;
      bool mcast = ((b[0] & 1) == 1) && !bcast;
      if (bcast) Broadcast++; else if (mcast) Multicast++; else Unicast++;
      if (bcast || mcast) { string sm = Mac(b,6); if (Talkers.ContainsKey(sm)) Talkers[sm]++; else Talkers[sm] = 1; }
      int et = (b[12]<<8)|b[13];
      if (et == 0x0806) {
        Arp++;
        if (b.Length >= 42) {
          string smac = Mac(b, 22);
          string sip = b[28] + "." + b[29] + "." + b[30] + "." + b[31];
          string key = sip + "|" + smac;
          if (ArpClaims.ContainsKey(key)) { ArpClaims[key]++; }
          else if (ArpClaims.Count < 400) { ArpClaims[key] = 1; }
        }
      }
      else if (et == 0x0800) {
        Ipv4++;
        int ihl = (b[14] & 0x0F) * 4;
        if (ihl >= 20 && b.Length >= 14 + ihl + 8) {
          int proto = b[14 + 9];
          if (proto == 17) {
            int sp = (b[14+ihl]<<8)|b[14+ihl+1]; int dp = (b[14+ihl+2]<<8)|b[14+ihl+3];
            if (sp == 67 || dp == 67 || sp == 68 || dp == 68) {
              int ul = ((b[14+ihl+4]<<8)|b[14+ihl+5]) - 8;
              if (ul > b.Length - (14+ihl+8)) ul = b.Length - (14+ihl+8);
              if (ul >= 240) DhcpHex.Add(HexStr(b, 14+ihl+8, ul));
            }
          }
        }
      }
      else if (et == 0x86DD) { Ipv6++; }
      else if (et == 0x88CC) { Lldp++; LldpInfo.Add(ParseLldp(b)); if (LldpHex.Count < 3) LldpHex.Add(HexStr(b, 0, b.Length)); }
      else if (et <= 1500) {
        if (Mac(b,0) == "01:80:C2:00:00:00") Stp++;
        if (b.Length >= 22 && b[14]==0xAA && b[15]==0xAA && b[16]==0x03 && b[17]==0 && b[18]==0 && b[19]==0x0C && ((b[20]<<8)|b[21])==0x2000) { Cdp++; CdpInfo.Add(ParseCdp(b)); }
      }
      uint hsh = 2166136261u; int lim = b.Length < 96 ? b.Length : 96;
      for (int k=0;k<lim;k++) { hsh = (hsh ^ b[k]) * 16777619u; }
      int cnt;
      if (frameHash.TryGetValue(hsh, out cnt)) { cnt++; if (cnt > 1) DupFrames++; if (cnt > MaxRepeat) MaxRepeat = cnt; frameHash[hsh] = cnt; } else frameHash[hsh] = 1;
    }
  }
  public int Send(byte[] frame) { if (handle == IntPtr.Zero) return -1; return pcap_sendpacket(handle, frame, frame.Length); }
  public string StopAndReport() {
    running = false; if (worker != null) worker.Join(2000);
    if (handle != IntPtr.Zero) { pcap_close(handle); handle = IntPtr.Zero; }
    StringBuilder sb = new StringBuilder();
    lock (lk) {
      sb.AppendLine("total=" + Total + " unicast=" + Unicast + " broadcast=" + Broadcast + " multicast=" + Multicast + " arp=" + Arp + " stp=" + Stp + " lldp=" + Lldp + " cdp=" + Cdp + " ipv4=" + Ipv4 + " ipv6=" + Ipv6 + " duplicate_frames=" + DupFrames + " max_same_frame=" + MaxRepeat);
      List<KeyValuePair<string,int>> tl = new List<KeyValuePair<string,int>>(Talkers);
      tl.Sort(delegate(KeyValuePair<string,int> a, KeyValuePair<string,int> c) { return c.Value.CompareTo(a.Value); });
      for (int i=0;i<tl.Count && i<5;i++) sb.AppendLine("TALKER " + tl[i].Key + " " + tl[i].Value);
      foreach (string s in LldpInfo) sb.AppendLine("LLDP " + s);
      foreach (string s in LldpHex) sb.AppendLine("LLDPHEX " + s);
      foreach (KeyValuePair<string,int> kv in ArpClaims) sb.AppendLine("ARPCLAIM " + kv.Key + " " + kv.Value);
      foreach (string s in CdpInfo) sb.AppendLine("CDP " + s);
      foreach (string s in DhcpHex) sb.AppendLine("DHCPHEX " + s);
    }
    return sb.ToString();
  }
}
'@
    $npcapSrc = $npcapSrc.Replace('__WPCAP_LIB__', $wpcapLib)
    Add-Type -TypeDefinition $npcapSrc -ErrorAction Stop
  } catch { }
}

function Get-PcapDeviceForIfIndex([int]$ifIndex) {
  try {
    if (-not ('NetOpsPcap' -as [type])) { return '' }
    $ad = Get-NetAdapter -InterfaceIndex $ifIndex -ErrorAction Stop | Select-Object -First 1
    $guid = ([string]$ad.InterfaceGuid).ToUpper()
    if (-not $guid) { return '' }
    $devs = [NetOpsPcap]::ListDevices()
    foreach ($l in ($devs -split "`r?`n")) {
      if ($l.ToUpper().Contains($guid)) { return (($l -split "`t")[0]) }
    }
  } catch { }
  return ''
}

function Get-NpcapStatus {
  $dll = ''
  foreach ($p in @('C:\Windows\System32\Npcap\wpcap.dll', 'C:\Windows\System32\wpcap.dll')) { if (Test-Path -LiteralPath $p) { $dll = $p; break } }
  $svcState = 'NotInstalled'
  try { $svc = Get-Service -Name 'npcap' -ErrorAction Stop; $svcState = [string]$svc.Status } catch {}
  $typeOk = [bool]('NetOpsPcap' -as [type])
  $devCount = 0
  if ($typeOk) { try { $devCount = @([NetOpsPcap]::ListDevices() -split "`r?`n" | Where-Object { $_ -match '^\\Device\\NPF' }).Count } catch {} }
  return [pscustomobject]@{ DllPath = $dll; DllExists = [bool]$dll; Service = $svcState; TypeLoaded = $typeOk; DeviceCount = $devCount; Ready = [bool]($dll -and $typeOk -and $devCount -gt 0) }
}

function Write-NpcapHint([string]$feature) {
  Write-Output ("[npcap] MISSING：功能 " + $feature + " 需要 Npcap（wpcap.dll），当前未检测到可用的 Npcap/抓包设备。")
  Write-Output '[npcap] 请按以下步骤安装（一次性，免费）：'
  Write-Output '[npcap]   1) 浏览器打开 https://npcap.com/#download 下载 Npcap 安装包（选 Latest release）。'
  Write-Output '[npcap]   2) 安装时勾选 “Install Npcap in WinPcap API-compatible Mode”（WinPcap 兼容模式）。'
  Write-Output '[npcap]   3) 安装完成后确认服务 npcap 为 Running（可运行 `netops.ps1 check` 复检）。'
  Write-Output '[npcap]   4) 重新运行本命令即可；如仍失败，尝试重新打开终端或重启后再试。'
  Write-Output '[npcap]   无法安装时：3/5/8 可改用 网络测试工具箱 V9.2 对应页面（同样需 Npcap）或交换机侧命令。'
}

function Invoke-Check {
  $isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
  Write-Output ("[check] ps_version=" + $PSVersionTable.PSVersion + " admin=" + $isAdmin + " os=" + [System.Environment]::OSVersion.VersionString)
  $n = Get-NpcapStatus
  Write-Output ("[check] npcap dll_exists=" + $n.DllExists + " dll=" + $n.DllPath + " service=" + $n.Service + " devices=" + $n.DeviceCount + " ready=" + $n.Ready)
  if (-not $n.Ready) { Write-NpcapHint 'loop / dhcp / port（3/5/8）' }
  $ff = Get-Command ffmpeg -ErrorAction SilentlyContinue
  $ffPath = ''
  if ($ff) { $ffPath = $ff.Source } elseif (Test-Path 'C:\Program Files\网络测试工具箱\ffmpeg.exe') { $ffPath = 'C:\Program Files\网络测试工具箱\ffmpeg.exe' }
  $ffText = 'missing'; if ($ffPath) { $ffText = $ffPath }
  Write-Output ("[check] ffmpeg=" + $ffText)
  $ip = $null
  $bundled = Join-Path $PSScriptRoot 'assets\iperf3.exe'
  if (Test-Path -LiteralPath $bundled) { $ip = $bundled }
  if (-not $ip) {
    $ipCmd = Get-Command iperf3 -ErrorAction SilentlyContinue
    if ($ipCmd) { $ip = $ipCmd.Source }
  }
  if (-not $ip -and (Test-Path 'C:\Windows\iperf3.exe')) { $ip = 'C:\Windows\iperf3.exe' }
  $ipText = 'missing (speed -Server 不可用，回退公网)'; if ($ip) { $ipText = $ip }
  Write-Output ("[check] iperf3=" + $ipText)
  $ou = ''
  foreach ($p in @('C:\Program Files\网络测试工具箱\oui.txt', (Join-Path $PSScriptRoot '..\assets\oui.txt'))) { if (Test-Path -LiteralPath $p) { $ou = $p; break } }
  $ouText = 'missing (vendor 为空)'; if ($ou) { $ouText = $ou }
  Write-Output ("[check] oui.txt=" + $ouText)
}

# =========================================================
# 通用工具
# =========================================================
function Fail([string]$msg) { Write-Output ("ERROR: " + $msg); exit 2 }

function Get-DefaultIPv4 {
  if ($Iface) {
    $ad0 = Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object { $_.Name -ieq $Iface -or $_.Name -like ('*' + $Iface + '*') -or $_.InterfaceDescription -like ('*' + $Iface + '*') } | Select-Object -First 1
    if (-not $ad0) { return $null }
    $ip0 = Get-NetIPAddress -InterfaceIndex $ad0.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -notlike '169.254.*' } | Select-Object -First 1
    if (-not $ip0) { return $null }
    $gw0 = ''
    $r0 = Get-NetRoute -DestinationPrefix '0.0.0.0/0' -InterfaceIndex $ad0.ifIndex -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($r0) { $gw0 = $r0.NextHop }
    return [pscustomobject]@{ IfIndex = [int]$ad0.ifIndex; Alias = $ad0.Name; Mac = ($ad0.MacAddress -replace '-', ':').ToUpper(); Ip = $ip0.IPAddress; Prefix = [int]$ip0.PrefixLength; Gateway = $gw0 }
  }
  $r = Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue |
       Sort-Object RouteMetric, InterfaceMetric | Select-Object -First 1
  if (-not $r) { return $null }
  $ad = Get-NetAdapter -InterfaceIndex $r.InterfaceIndex -ErrorAction SilentlyContinue | Select-Object -First 1
  $ip = Get-NetIPAddress -InterfaceIndex $r.InterfaceIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue |
        Where-Object { $_.IPAddress -notlike '169.254.*' } | Select-Object -First 1
  if (-not $ip -or -not $ad) { return $null }
  return [pscustomobject]@{
    IfIndex = [int]$r.InterfaceIndex
    Alias   = $ad.Name
    Mac     = ($ad.MacAddress -replace '-', ':').ToUpper()
    Ip      = $ip.IPAddress
    Prefix  = [int]$ip.PrefixLength
    Gateway = $r.NextHop
  }
}

function Convert-IPv4ToUInt32([string]$ip) {
  $b = [System.Net.IPAddress]::Parse($ip).GetAddressBytes()
  return [uint32]($b[0] * 16777216 + $b[1] * 65536 + $b[2] * 256 + $b[3])
}

function Convert-UInt32ToIPv4([uint32]$v) {
  return ("{0}.{1}.{2}.{3}" -f (($v -shr 24) -band 255), (($v -shr 16) -band 255), (($v -shr 8) -band 255), ($v -band 255))
}

function Expand-IPv4Target([string]$text) {
  $t = $text.Trim()
  if (-not $t) {
    $d = Get-DefaultIPv4
    if (-not $d) { Fail '无法确定本机默认 IPv4，请显式给出目标（如 192.168.1.0/24 或 192.168.1.10）' }
    $t = $d.Ip + '/' + $d.Prefix
  }
  if ($t -match '^(\d{1,3}(?:\.\d{1,3}){3})/(\d{1,2})$') {
    $base = $Matches[1]; $pref = [int]$Matches[2]
    if ($pref -lt 24) { Fail '范围过大：仅支持 /24 及更小范围（/24、/25…/32），避免误扫大网段' }
    if ($pref -eq 32) { return @($base) }
    $v = Convert-IPv4ToUInt32 $base
    $hostBits = 32 - $pref
    $size = [int][Math]::Pow(2, $hostBits)
    $step = [uint32]$size
    $net = $v - ($v % $step)
    $list = @()
    for ($i = 1; $i -lt $size - 1; $i++) { $list += Convert-UInt32ToIPv4 ($net + [uint32]$i) }
    return $list
  }
  $parts = $t -split '[,\s]+' | Where-Object { $_ }
  foreach ($p in $parts) {
    if ($p -notmatch '^\d{1,3}(?:\.\d{1,3}){3}$') { Fail ("非法目标: " + $p) }
    try { [void][System.Net.IPAddress]::Parse($p) } catch { Fail ("非法 IP: " + $p) }
  }
  return @($parts)
}

function Test-PrivateIPv4([string]$ip) {
  $b = [System.Net.IPAddress]::Parse($ip).GetAddressBytes()
  if ($b[0] -eq 10) { return $true }
  if ($b[0] -eq 172 -and $b[1] -ge 16 -and $b[1] -le 31) { return $true }
  if ($b[0] -eq 192 -and $b[1] -eq 168) { return $true }
  if ($b[0] -eq 127) { return $true }
  if ($b[0] -eq 169 -and $b[1] -eq 254) { return $true }
  return $false
}

# ---- 离线 OUI 厂商库（懒加载） ----
$script:Oui = @{}
$script:OuiLoaded = $false
$script:SmallRouterVendors = @(
  'TP-LINK','Tenda','MERCURY','NETCORE','HUAWEI','XIAOMI','Ruijie','H3C','FAST','D-Link','Zyxel','JCG','iKuai','UBNT','MikroTik','GL Technologies','Cisco','Juniper','Fortinet','Sangfor','H3C'
)
function Initialize-Oui {
  if ($script:OuiLoaded) { return }
  $script:OuiLoaded = $true
  $path = ''
  if ($OuiFile -and (Test-Path -LiteralPath $OuiFile)) { $path = $OuiFile }
  if (-not $path) {
    $cands = @(
      'C:\Program Files\网络测试工具箱\oui.txt',
      'C:\Program Files (x86)\网络测试工具箱\oui.txt',
      (Join-Path $PSScriptRoot '..\assets\oui.txt')
    )
    foreach ($c in $cands) { if (Test-Path -LiteralPath $c) { $path = $c; break } }
  }
  if ($path) {
    try {
      $rx = [regex]'^([0-9A-Fa-f]{6})\s+\(base 16\)\s+(.+)$'
      foreach ($line in [System.IO.File]::ReadLines($path)) {
        $m = $rx.Match($line)
        if ($m.Success) {
          $k = $m.Groups[1].Value.ToUpper()
          if (-not $script:Oui.ContainsKey($k)) { $script:Oui[$k] = $m.Groups[2].Value.Trim() }
        }
      }
    } catch { }
  }
}

function Get-OuiVendor([string]$mac) {
  if (-not $mac) { return '' }
  Initialize-Oui
  $hex = ($mac -replace '[^0-9A-Fa-f]', '').ToUpper()
  if ($hex.Length -lt 6) { return '' }
  $k = $hex.Substring(0, 6)
  if ($script:Oui.ContainsKey($k)) { return $script:Oui[$k] }
  return ''
}

function Test-SmallRouterVendor([string]$vendor) {
  if (-not $vendor) { return $false }
  foreach ($k in $script:SmallRouterVendors) { if ($vendor -like ('*' + $k + '*')) { return $true } }
  return $false
}

if (-not (Get-Command Get-NetIPAddress -ErrorAction SilentlyContinue)) {
  # 极老系统兜底，不影响主要流程
  Write-Output 'WARN: 未找到 NetTCPIP 模块，部分功能可能不可用'
}

# =========================================================
# 1) scan —— 网络扫描（Ping 存活 + ARP/MAC/OUI + TCP 端口 + HTTP 指纹）
# =========================================================
function Get-HttpBanner([string]$ip, [int]$port) {
  if ($port -eq 443) { return '' }
  $tc = New-Object System.Net.Sockets.TcpClient
  try {
    $ar = $tc.BeginConnect($ip, $port, $null, $null)
    if (-not $ar.AsyncWaitHandle.WaitOne(400, $false)) { return '' }
    try { $tc.EndConnect($ar) } catch { return '' }
    $ns = $tc.GetStream(); $ns.ReadTimeout = 600; $ns.WriteTimeout = 500
    $req = "GET / HTTP/1.0`r`nHost: $ip`r`nUser-Agent: NetOpsToolbox`r`n`r`n"
    $rb = [Text.Encoding]::ASCII.GetBytes($req); $ns.Write($rb, 0, $rb.Length)
    $buf = New-Object byte[] 2048; $n = 0
    try { $n = $ns.Read($buf, 0, 2048) } catch {}
    if ($n -le 0) { return '' }
    $s = [Text.Encoding]::UTF8.GetString($buf, 0, $n)
    $bad = 0; foreach ($ch in $s.ToCharArray()) { if ([int]$ch -eq 0xFFFD) { $bad++ } }
    if ($bad -ge 2) { try { $s = [Text.Encoding]::GetEncoding('GB18030').GetString($buf, 0, $n) } catch {} }
    $parts = @()
    $ms = [regex]::Match($s, '(?im)^Server\s*:\s*(.+)$'); if ($ms.Success) { $parts += $ms.Groups[1].Value.Trim() }
    $mt = [regex]::Match($s, '(?is)<title[^>]*>([^<]{0,60})</title>'); if ($mt.Success) { $parts += $mt.Groups[1].Value.Trim() }
    return (($parts -join ' | ') -replace '[\r\n]+', ' ')
  } catch { return '' } finally { try { $tc.Close() } catch {} }
}
function Test-TcpPort([string]$ip, [int]$port, [int]$timeoutMs = 600) {
  $c = New-Object System.Net.Sockets.TcpClient
  try {
    $ar = $c.BeginConnect($ip, $port, $null, $null)
    if ($ar.AsyncWaitHandle.WaitOne($timeoutMs, $false)) {
      try { $c.EndConnect($ar); return $true } catch { return $false }
    }
    return $false
  } catch { return $false } finally { try { $c.Close() } catch {} }
}

function Invoke-PingSweep([string[]]$ips, [int]$timeoutMs = 400, [int]$concurrency = 50) {
  $res = @{}
  $limit = [Math]::Max(1, [Math]::Min(256, $concurrency))
  for ($offset = 0; $offset -lt $ips.Count; $offset += $limit) {
    $jobs = @()
    $end = [Math]::Min($offset + $limit, $ips.Count)
    for ($i = $offset; $i -lt $end; $i++) {
      $p = New-Object System.Net.NetworkInformation.Ping
      try {
        $task = $p.SendPingAsync($ips[$i], $timeoutMs)
        $jobs += [pscustomobject]@{ Ip = $ips[$i]; Ping = $p; Task = $task }
      } catch { $p.Dispose() }
    }
    foreach ($j in $jobs) {
      $alive = $false; $rtt = ''
      try {
        if ($j.Task.Wait($timeoutMs + 300)) {
          $r = $j.Task.Result
          if ($r.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) { $alive = $true; $rtt = $r.RoundtripTime }
        }
      } catch {} finally { try { $j.Ping.Dispose() } catch {} }
      $res[$j.Ip] = [pscustomobject]@{ Alive = $alive; Rtt = $rtt }
    }
  }
  return $res
}

function Get-ArpTable {
  $t = @{}
  try {
    $lines = & arp.exe -a 2>$null
    foreach ($l in $lines) {
      if ($l -match '^\s*(\d{1,3}(?:\.\d{1,3}){3})\s+([0-9A-Fa-f]{2}(?:[-:][0-9A-Fa-f]{2}){5})') {
        $t[$Matches[1]] = $Matches[2].ToUpper().Replace('-', ':')
      }
    }
  } catch {}
  return $t
}

function Invoke-Scan {
  $ips = Expand-IPv4Target $Target
  $portList = @(80, 443, 22, 445, 3389, 554, 8000, 8080)
  if ($Ports) {
    $portList = @()
    foreach ($p in ($Ports -split '[,\s]+' | Where-Object { $_ })) {
      $n = 0
      if ([int]::TryParse($p, [ref]$n) -and $n -ge 1 -and $n -le 65535) { $portList += $n }
    }
  }
  Write-Output ("[scan] targets=" + $ips.Count + " ports=" + ($portList -join ',') + " (Ping + ARP + TCP，只读)")
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  $pingRes = Invoke-PingSweep $ips 400 $Concurrency
  $arp = Get-ArpTable
  $rows = @(); $aliveCount = 0
  foreach ($ip in $ips) {
    $alive = $pingRes[$ip].Alive
    $mac = ''
    if ($arp.ContainsKey($ip)) { $mac = $arp[$ip] }
    if (-not $alive -and -not $mac) { continue }
    if ($alive) { $aliveCount++ }
    $vendor = Get-OuiVendor $mac
    $open = @()
    if ($alive -or $mac) {
      foreach ($p in $portList) { if (Test-TcpPort $ip $p 500) { $open += $p } }
    }
    $banner = ''
    foreach ($bp in @($open | Where-Object { $_ -in @(80, 8080, 8000, 8005, 8888) })) {
      $hb = Get-HttpBanner $ip $bp
      if ($hb) { $banner += (" " + $bp + ":" + $hb) }
    }
    $row = [pscustomobject]@{ ip = $ip; alive = $alive; rtt_ms = $pingRes[$ip].Rtt; mac = $mac; vendor = $vendor; open_ports = ($open -join ','); banner = $banner.Trim() }
    $rows += $row
  }
  $sw.Stop()
  foreach ($r in ($rows | Sort-Object { [uint32](Convert-IPv4ToUInt32 $_.ip) })) {
    Write-Output ("{0,-15} alive={1,-5} rtt_ms={2,-5} mac={3,-17} vendor={4} open=[{5}] banner={6}" -f $r.ip, $r.alive, $r.rtt_ms, $r.mac, $r.vendor, $r.open_ports, $r.banner)
  }
  Write-Output ("[scan] hosts_listed=" + $rows.Count + " ping_alive=" + $aliveCount + " elapsed_ms=" + $sw.ElapsedMilliseconds)
}

# =========================================================
# 2) ping —— 持续 Ping（丢包 / 时延 / 抖动）
# =========================================================
function Invoke-PingTest {
  if (-not $Target) { Fail '用法: netops.ps1 ping <host> [-Count 20] [-IntervalMs 1000] [-Tcp 443]' }
  if ($TcpPort -gt 0) {
    $portNum = $TcpPort
    Write-Output ("[ping] mode=tcp target=" + $Target + ":" + $portNum + " count=" + $Count + " interval_ms=" + $IntervalMs + " timeout_ms=" + $TimeoutMs)
    $times = New-Object System.Collections.ArrayList
    $sent = 0; $fail = 0
    for ($i = 1; $i -le $Count; $i++) {
      $sent++
      $tc = New-Object System.Net.Sockets.TcpClient
      $sw = [System.Diagnostics.Stopwatch]::StartNew()
      $ok = $false
      try {
        $ar = $tc.BeginConnect($Target, $portNum, $null, $null)
        if ($ar.AsyncWaitHandle.WaitOne($TimeoutMs, $false)) { try { $tc.EndConnect($ar); $ok = $true } catch { $ok = $false } }
      } catch { $ok = $false }
      $sw.Stop()
      try { $tc.Close() } catch {}
      if ($ok) {
        $msVal = [math]::Round($sw.Elapsed.TotalMilliseconds, 1)
        [void]$times.Add([double]$msVal)
        Write-Output ("  seq={0} open rtt_ms={1}" -f $i, $msVal)
      } else { $fail++; Write-Output ("  seq={0} fail (closed/timeout)" -f $i) }
      if ($i -lt $Count) { Start-Sleep -Milliseconds $IntervalMs }
    }
    $recv = $times.Count
    $loss = [math]::Round((($sent - $recv) / $sent) * 100, 2)
    $min = ''; $max = ''; $avg = ''; $jit = ''
    if ($recv -gt 0) {
      $min = ($times | Measure-Object -Minimum).Minimum
      $max = ($times | Measure-Object -Maximum).Maximum
      $avg = [math]::Round((($times | Measure-Object -Average).Average), 1)
      if ($recv -gt 1) {
        $sumSq = 0.0
        foreach ($x in $times) { $sumSq += [math]::Pow($x - $avg, 2) }
        $jit = [math]::Round([math]::Sqrt($sumSq / ($recv - 1)), 1)
      } else { $jit = 0 }
    }
    Write-Output ("[ping] mode=tcp target={0}:{1} sent={2} received={3} loss_pct={4} rtt_ms[min/avg/max]={5}/{6}/{7} jitter_stddev={8}" -f $Target, $portNum, $sent, $recv, $loss, $min, $avg, $max, $jit)
    return
  }
  $p = New-Object System.Net.NetworkInformation.Ping
  $times = New-Object System.Collections.ArrayList
  $sent = 0; $fail = 0; $dnsFail = 0
  Write-Output ("[ping] target=" + $Target + " count=" + $Count + " interval_ms=" + $IntervalMs + " timeout_ms=" + $TimeoutMs)
  for ($i = 1; $i -le $Count; $i++) {
    $sent++
    try {
      $r = $p.Send($Target, $TimeoutMs)
      if ($r.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) {
        [void]$times.Add([double]$r.RoundtripTime)
        Write-Output ("  seq={0} ok rtt_ms={1} ttl={2}" -f $i, $r.RoundtripTime, $r.Options.Ttl)
      } else {
        $fail++
        Write-Output ("  seq={0} fail status={1}" -f $i, $r.Status)
      }
    } catch {
      $fail++
      if ($_.Exception.Message -match '未知的主机|Unknown host|找不到') { $dnsFail++ }
      Write-Output ("  seq={0} error {1}" -f $i, $_.Exception.Message)
    }
    if ($i -lt $Count) { Start-Sleep -Milliseconds $IntervalMs }
  }
  $recv = $times.Count
  $loss = [math]::Round((($sent - $recv) / $sent) * 100, 2)
  $min = ''; $max = ''; $avg = ''; $jit = ''; $mad = ''
  if ($recv -gt 0) {
    $min = ($times | Measure-Object -Minimum).Minimum
    $max = ($times | Measure-Object -Maximum).Maximum
    $avg = [math]::Round((($times | Measure-Object -Average).Average), 1)
    if ($recv -gt 1) {
      $sumSq = 0.0; $sumAbs = 0.0
      foreach ($x in $times) { $sumSq += [math]::Pow($x - $avg, 2); $sumAbs += [math]::Abs($x - $avg) }
      $jit = [math]::Round([math]::Sqrt($sumSq / ($recv - 1)), 1)
      $mad = [math]::Round(($sumAbs / $recv), 1)
    } else { $jit = 0; $mad = 0 }
  }
  $quality = '优'
  if ($loss -gt 0 -or ($recv -gt 0 -and $avg -gt 50) -or ($recv -gt 0 -and $jit -gt 20)) { $quality = '良' }
  if ($loss -ge 5 -or ($recv -gt 0 -and $avg -gt 150) -or ($recv -gt 0 -and $jit -gt 60)) { $quality = '差' }
  Write-Output ("[ping] sent={0} received={1} loss_pct={2} rtt_ms[min/avg/max]={3}/{4}/{5} jitter_stddev_ms={6} jitter_avgdev_ms={7} quality={8}" -f $sent, $recv, $loss, $min, $avg, $max, $jit, $mad, $quality)
}

function Invoke-MtuTest {
  if (-not $Target) { Fail '用法: netops.ps1 mtu <host|ip> [-TimeoutMs 1000]' }
  $p = New-Object System.Net.NetworkInformation.Ping
  $o = New-Object System.Net.NetworkInformation.PingOptions(64, $true)
  try { $r0 = $p.Send($Target, $TimeoutMs) } catch { Write-Output ("[mtu] target=" + $Target + " 不可达: " + $_.Exception.Message); return }
  if ($r0.Status -ne [System.Net.NetworkInformation.IPStatus]::Success) { Write-Output ("[mtu] target=" + $Target + " unreachable status=" + $r0.Status); return }
  $lo = 1200; $hi = 1472; $best = 0
  while ($lo -le $hi) {
    $mid = [int](($lo + $hi) / 2)
    $buf = New-Object byte[] $mid
    $ok = $false
    try { $r = $p.Send($Target, $TimeoutMs, $buf, $o); if ($r.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) { $ok = $true } } catch {}
    if ($ok) { $best = $mid; $lo = $mid + 1 } else { $hi = $mid - 1 }
  }
  if ($best -gt 0) { Write-Output ("[mtu] target=" + $Target + " max_payload=" + $best + " mtu=" + ($best + 28) + " (DF ICMP 二分探测，路径 MTU 估计；隧道/PPPoE 环境以实际配置为准)") }
  else { Write-Output ("[mtu] target=" + $Target + " 1200 字节 DF 探测失败：路径 MTU < 1228 或对端禁止 DF/ICMP，需检查隧道/PPPoE 的 MTU/MSS") }
}

function Invoke-MacLookup {
  $m = $Target
  if (-not $m) { Fail '用法: netops.ps1 mac <MAC或前6位OUI>，例如 68-DD-B7-2F-B3-D7 或 68DD88' }
  $hex = ($m -replace '[^0-9A-Fa-f]', '')
  if ($hex.Length -lt 6) { Fail 'MAC 前缀不足 6 位十六进制' }
  $k = $hex.Substring(0, 6).ToUpper()
  $v = Get-OuiVendor $k
  $vtext = 'unknown (oui.txt 未命中)'; if ($v) { $vtext = $v }
  Write-Output ("[mac] input=" + $m + " oui=" + $k + " vendor=" + $vtext + " small_router=" + (Test-SmallRouterVendor $v) + " oui_entries=" + $script:Oui.Count)
}

# =========================================================
# 3) trace —— 路由追踪（+ 可选在线归属地）
# =========================================================
function Get-OnlineGeo([string]$ip) {
  try {
    $u = 'https://whois.pconline.com.cn/ipJson.jsp?ip=' + $ip + '&json=true'
    $resp = Invoke-WebRequest -Uri $u -UseBasicParsing -TimeoutSec 4
    $s = [string]$resp.Content
    $pro = ([regex]::Match($s, '"pro"\s*:\s*"([^"]*)"')).Groups[1].Value
    $city = ([regex]::Match($s, '"city"\s*:\s*"([^"]*)"')).Groups[1].Value
    $addr = ([regex]::Match($s, '"addr"\s*:\s*"([^"]*)"')).Groups[1].Value
    if ($pro -or $city) { return ($pro + $city) } elseif ($addr) { return $addr }
  } catch {}
  return ''
}

function Invoke-Trace {
  if (-not $Target) { Fail '用法: netops.ps1 trace <host|ip> [-MaxHops 20] [-Geo]' }
  Write-Output ("[trace] target=" + $Target + " max_hops=" + $MaxHops + " resolve_names=no (ICMP tracert，只读)")
  $lines = & tracert.exe -d -h $MaxHops -w 1200 $Target 2>$null
  $hops = @()
  foreach ($l in $lines) {
    if ($l -match '^\s*(\d+)\s+(.*)$') {
      $n = [int]$Matches[1]; $rest = $Matches[2]
      $ip = ''
      $m = [regex]::Match($rest, '\b(\d{1,3}(?:\.\d{1,3}){3})\b')
      if ($m.Success) { $ip = $m.Groups[1].Value }
      $rtts = @()
      foreach ($mm in [regex]::Matches($rest, '<?\s*(\d+)\s*(?:ms|毫秒)', 'IgnoreCase')) { $rtts += [int]$mm.Groups[1].Value }
      if ($rest -match '<\s*1') { $rtts = @($rtts | ForEach-Object { if ($_ -eq 0) { 0 } else { $_ } }) }
      $hops += [pscustomobject]@{ Hop = $n; Ip = $ip; Rtts = ($rtts -join '/'); Timeout = (-not $ip) }
    }
  }
  foreach ($h in $hops) {
    $line = "hop {0,2}  ip={1,-15} rtt_ms=[{2}]" -f $h.Hop, $h.Ip, $h.Rtts
    if ($h.Timeout) { $line += '  (timeout)' }
    if ($Geo -and $h.Ip -and -not (Test-PrivateIPv4 $h.Ip)) {
      $geoText = Get-OnlineGeo $h.Ip
      if ($geoText) { $line += ('  geo=' + $geoText) }
    }
    Write-Output $line
  }
  Write-Output ("[trace] hops=" + $hops.Count)
}

# =========================================================
# 4) loop —— 单环路启发式检测（广播/组播速率 + ARP 重复）
# =========================================================
function Invoke-LoopCheck {
  $secs = [Math]::Max(2, $Duration)
  $d = Get-DefaultIPv4
  $pcapDev = ''
  if ($d) { $pcapDev = Get-PcapDeviceForIfIndex $d.IfIndex }
  $sess = $null
  if ($pcapDev) {
    try { $sess = New-Object NetOpsPcap -ArgumentList $pcapDev, '' } catch { $sess = $null }
  }
  if ($sess -and $sess.Error) { Write-Output ("[loop] npcap open failed: " + $sess.Error); $sess = $null }
  if ($sess) { Write-Output ("[loop] mode=npcap+adapter_stats window_sec=" + $secs + " (抓 L2 广播/组播/STP/LLDP/CDP/重复帧 + 网卡计数，只读)") }
  else { Write-NpcapHint 'loop（3 环路检测）'; return }
  $adapters = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Up' -and $_.InterfaceDescription -notmatch 'Hyper-V|Loopback|Teredo|Tunnel|Bluetooth|WAN Miniport' })
  if ($adapters.Count -eq 0) { $adapters = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Up' }) }

  $s1 = @{}
  foreach ($a in $adapters) {
    try {
      $st = Get-NetAdapterStatistics -Name $a.Name -ErrorAction Stop
      $s1[$a.Name] = $st
    } catch {}
  }
  $arp1 = Get-ArpTable
  Start-Sleep -Seconds $secs

  # ---- Npcap 抓包结果（在等待窗口内同步采样）----
  $bcPps = 0.0; $maxSame = 0; $dupFrames = 0; $pcapBcast = 0; $pcapMcast = 0; $pcapArp = 0; $pcapStp = 0; $pcapLldp = 0; $pcapCdp = 0; $talkers = @()
  if ($sess) {
    try {
      $rep = $sess.StopAndReport()
    } catch { $rep = '' }
    $sess = $null
    foreach ($ln in ($rep -split "`r?`n")) {
      if ($ln -match '^total=(\d+) unicast=(\d+) broadcast=(\d+) multicast=(\d+) arp=(\d+) stp=(\d+) lldp=(\d+) cdp=(\d+) ipv4=\d+ ipv6=\d+ duplicate_frames=(\d+) max_same_frame=(\d+)') {
        $pcapBcast = [int]$Matches[3]; $pcapMcast = [int]$Matches[4]; $pcapArp = [int]$Matches[5]; $pcapStp = [int]$Matches[6]; $pcapLldp = [int]$Matches[7]; $pcapCdp = [int]$Matches[8]; $dupFrames = [int]$Matches[9]; $maxSame = [int]$Matches[10]
      } elseif ($ln -match '^TALKER (\S+) (\d+)') { $talkers += ($Matches[1] + '×' + $Matches[2]) }
      elseif ($ln -match '^LLDP (.+)$') { Write-Output ("[loop] pcap_lldp " + $Matches[1]) }
      elseif ($ln -match '^CDP (.+)$') { Write-Output ("[loop] pcap_cdp " + $Matches[1]) }
    }
    $bcPps = [math]::Round(($pcapBcast + $pcapMcast) / $secs, 1)
    Write-Output ("[loop] pcap broadcast={0} multicast={1} bcast_mcast_pps={2} arp={3} stp={4} lldp={5} cdp={6} duplicate_frames={7} max_same_frame={8}" -f $pcapBcast, $pcapMcast, $bcPps, $pcapArp, $pcapStp, $pcapLldp, $pcapCdp, $dupFrames, $maxSame)
    if ($talkers.Count -gt 0) { Write-Output ("[loop] pcap_top_talkers=" + ($talkers -join ' ')) }
  }

  $maxPps = 0.0; $maxPct = 0.0; $maxIf = ''
  foreach ($a in $adapters) {
    try {
      $st2 = Get-NetAdapterStatistics -Name $a.Name -ErrorAction Stop
      if (-not $s1.ContainsKey($a.Name)) { continue }
      $st1 = $s1[$a.Name]
      $rx1 = 0.0; $rx2 = 0.0; $nu1 = 0.0; $nu2 = 0.0; $rxTotal1 = 0.0; $rxTotal2 = 0.0
      if ($st1.PSObject.Properties['ReceivedUnicastPackets']) {
        $rx1 = [double]$st1.ReceivedUnicastPackets
        $rx2 = [double]$st2.ReceivedUnicastPackets
      }
      if ($st1.PSObject.Properties['ReceivedBroadcastPackets'] -or $st1.PSObject.Properties['ReceivedMulticastPackets']) {
        if ($st1.PSObject.Properties['ReceivedBroadcastPackets']) { $nu1 += [double]$st1.ReceivedBroadcastPackets; $nu2 += [double]$st2.ReceivedBroadcastPackets }
        if ($st1.PSObject.Properties['ReceivedMulticastPackets']) { $nu1 += [double]$st1.ReceivedMulticastPackets; $nu2 += [double]$st2.ReceivedMulticastPackets }
        $rxTotal1 = [double]$st1.ReceivedUnicastPackets + $nu1
        $rxTotal2 = [double]$st2.ReceivedUnicastPackets + $nu2
      }
      $nuPps = [math]::Round((($nu2 - $nu1) / $secs), 1)
      $nuDelta = $nu2 - $nu1; $totalDelta = $rxTotal2 - $rxTotal1
      $pct = 0.0
      if ($totalDelta -gt 0) { $pct = [math]::Round(($nuDelta / $totalDelta) * 100, 1) }
      Write-Output ("{0,-28} nonunicast_pps={1,-8} nonunicast_pct={2}" -f $a.Name, $nuPps, $pct)
      if ($nuPps -gt $maxPps) { $maxPps = $nuPps; $maxPct = $pct; $maxIf = $a.Name }
    } catch {}
  }

  # ARP 表重复 MAC（环路时常见同一主机多 IP/多端口泛洪）
  $arp2 = Get-ArpTable
  $dupMacs = @()
  $byMac = $arp2.Values | Where-Object { $_ -ne 'FF:FF:FF:FF:FF:FF' } | Group-Object | Where-Object { $_.Count -ge 2 -and $_.Count -le 10 }
  foreach ($g in $byMac) { $dupMacs += ($g.Name + '×' + $g.Count) }
  $gwFlap = 0
  foreach ($k in $arp1.Keys) { if ($arp2.ContainsKey($k) -and $arp2[$k] -ne $arp1[$k]) { $gwFlap++ } }

  $verdict = '未见明显广播风暴（不代表无环路；仅本机可见流量的启发式）'
  $suspect = $false; $high = $false
  if ($maxPps -ge 500 -or $maxPct -ge 20 -or $bcPps -ge 200 -or $maxSame -ge 15) { $suspect = $true }
  if ($maxPps -ge 2000 -or $maxPct -ge 40 -or $bcPps -ge 800 -or $maxSame -ge 30) { $high = $true }
  if ($suspect) { $verdict = '疑似广播/组播风暴（可能二层环路）：查接入交换机 STP/端口广播计数，逐段拔插定位' }
  if ($high) { $verdict = '高度疑似广播/组播风暴：优先排查环路/私接小路由' }
  Write-Output ("[loop] max_nonunicast_pps=" + $maxPps + " max_nonunicast_pct=" + $maxPct + " iface=" + $maxIf)
  Write-Output ("[loop] arp_mac_duplicates=" + ($(if ($dupMacs.Count) { $dupMacs -join ';' } else { 'none' })) + " arp_changed_entries=" + $gwFlap)
  if ($maxSame -ge 15) { Write-Output ("[loop] NOTE 检测到同一帧重复 max_same_frame=" + $maxSame + "，重复帧是环路/风暴特征") }
  Write-Output ("[loop] verdict=" + $verdict)
}

# =========================================================
# 5) conflict —— IP 冲突检测（SendARP + Ping 交叉）
# =========================================================
if (-not ('NetOps.Native' -as [type])) {
  try {
    Add-Type -Namespace NetOps -Name Native -MemberDefinition @'
[DllImport("iphlpapi.dll", ExactSpelling = true)]
public static extern int SendARP(uint destIp, uint srcIp, byte[] pMacAddr, ref uint phyAddrLen);
'@ -ErrorAction Stop
  } catch { }
}
function Get-MacBySendArp([string]$ip) {
  try {
    if (-not ('NetOps.Native' -as [type])) { return '' }
    $dest = Convert-IPv4ToUInt32 $ip
    $mac = New-Object byte[] 6
    $len = [uint32]6
    $rc = [NetOps.Native]::SendARP([uint32]$dest, [uint32]0, $mac, [ref]$len)
    if ($rc -eq 0 -and $len -ge 6) {
      return (($mac[0..5] | ForEach-Object { $_.ToString('X2') }) -join ':')
    }
  } catch {}
  return ''
}

function Invoke-ConflictCheck {
  $ips = Expand-IPv4Target $Target
  if ($ips.Count -gt 300) { Fail '目标过多，请缩小到 /24 或指定 IP 列表' }
  $d = Get-DefaultIPv4
  $gatewayIp = ''
  if ($d -and $d.Gateway) { $gatewayIp = $d.Gateway }
  Write-Output ("[conflict] targets=" + $ips.Count + " concurrency=" + [Math]::Max(1, $Concurrency) + " timeout_ms=" + [Math]::Max(50, $TimeoutMs) + " method=SendARP+Ping 交叉探测 + 网关冒充检测 (只读，免管理员)")
  $gwSess = $null; $hadPcap = $false
  if ($gatewayIp -and $d) {
    $gwPcapDev = Get-PcapDeviceForIfIndex $d.IfIndex
    if ($gwPcapDev) {
      try { $gwSess = New-Object NetOpsPcap -ArgumentList $gwPcapDev, '' } catch { $gwSess = $null }
      if ($gwSess -and $gwSess.Error) { $gwSess = $null }
      if ($gwSess) { $hadPcap = $true }
    }
    try { $null = (New-Object System.Net.NetworkInformation.Ping).Send($gatewayIp, 500) } catch {}
  }
  $conflicts = @(); $found = 0
  try {
    $arp0 = Get-ArpTable
    $pingRes = Invoke-PingSweep $ips ([Math]::Max(50, $TimeoutMs)) $Concurrency
    $arp = Get-ArpTable
    foreach ($ip in $ips) {
      $alive = $pingRes[$ip].Alive
      $m1 = ''; if ($arp0.ContainsKey($ip)) { $m1 = $arp0[$ip] }
      $m2 = ''; if ($arp.ContainsKey($ip)) { $m2 = $arp[$ip] }
      if (-not $alive -and -not $m1 -and -not $m2) { continue }
      $set = @()
      foreach ($m in @($m1, $m2)) { if ($m -and $m -ne '00:00:00:00:00:00' -and ($set -notcontains $m)) { $set += $m } }
      if ($set.Count -eq 0) {
        $sm = Get-MacBySendArp $ip
        if ($sm -and $sm -ne '00:00:00:00:00:00') { $set += $sm }
      }
      if ($set.Count -eq 0) { continue }
      $found++
      $state = 'ok'; $isConflict = $false
      if ($set.Count -ge 2) { $state = 'CONFLICT?'; $isConflict = $true }
      if ($d -and $ip -eq $d.Ip -and ($set -notcontains $d.Mac)) { $state = 'LOCAL-IP-CONFLICT'; $isConflict = $true }
      $vendor = Get-OuiVendor ($set | Select-Object -First 1)
      if ($isConflict) { $conflicts += $ip }
      $note = ''; if (-not $alive) { $note = ' (ARP-only)' }
      Write-Output ("{0,-15} alive={1,-5} state={2,-18} macs=[{3}] vendor={4}{5}" -f $ip, $alive, $state, ($set -join ' '), $vendor, $note)
    }
    if ($found -eq 0) { Write-Output '[conflict] 范围内无应答主机' }

    # ---- 网关冒充 / ARP 欺骗检测 ----
    if ($gatewayIp -and $d) {
      $gwMacNow = ''
      try {
        $nb = Get-NetNeighbor -InterfaceIndex $d.IfIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -eq $gatewayIp } | Select-Object -First 1
        if ($nb) { $gwMacNow = ($nb.LinkLayerAddress -replace '-', ':').ToUpper() }
      } catch {}
      try { $sarp = Get-MacBySendArp $gatewayIp; if ($sarp -and -not $gwMacNow) { $gwMacNow = $sarp } } catch {}
      $gwClaim = @{}
      if ($gwSess) {
        $rep = ''
        try { $rep = $gwSess.StopAndReport() } catch {}
        $gwSess = $null
        foreach ($ln in ($rep -split "`r?`n")) {
          if ($ln -match '^ARPCLAIM (\d+\.\d+\.\d+\.\d+)\|([0-9A-F:]{17}) (\d+)$') {
            if ($Matches[1] -eq $gatewayIp) {
              $mm = $Matches[2]; $cc = [int]$Matches[3]
              if (-not $gwClaim.ContainsKey($mm)) { $gwClaim[$mm] = 0 }
              $gwClaim[$mm] += $cc
            }
          }
        }
      }
      if ($arp.ContainsKey($gatewayIp) -and -not $gwClaim.ContainsKey($arp[$gatewayIp])) { $gwClaim[$arp[$gatewayIp]] = 0 }
      if ($gwMacNow -and -not $gwClaim.ContainsKey($gwMacNow)) { $gwClaim[$gwMacNow] = 0 }
      $gwList = @($gwClaim.Keys)
      $gwParts = @()
      foreach ($k in $gwList) { $gwParts += ($k + '×' + [string]$gwClaim[$k]) }
      $spoof = ($gwList.Count -ge 2)
      $vnote = ''
      if ($gwMacNow) { $vv = Get-OuiVendor $gwMacNow; if ($vv) { $vnote = $vv } }
      Write-Output ("[conflict] gateway_check ip=" + $gatewayIp + " resolved_mac=" + $gwMacNow + " vendor=" + $vnote + " observed=[" + ($gwParts -join ' ') + "] macs_count=" + $gwList.Count)
      if ($spoof) {
        Write-Output ("[conflict] gateway_verdict=疑似网关冒充/ARP 欺骗：观察到 " + $gwList.Count + " 个不同 MAC 声明为网关 IP " + $gatewayIp + "。建议立即在接入交换机核对该 IP/MAC 对应端口、启用 ARP 绑定（DAI/IP Source Guard），并抓包确认真实网关 MAC；注意 VRRP/双机热备会有多个合法 MAC。")
      } else {
        $modeText = '被动 ARP 监听 + SendARP/Ping 交叉'
        if (-not $hadPcap) { $modeText = '仅 SendARP/Ping 交叉（无 Npcap 抓包）' }
        Write-Output ("[conflict] gateway_verdict=未发现冒充网关（观测到 1 个网关 MAC；" + $modeText + "未发现多个 MAC）")
      }
    }
  } finally {
    if ($gwSess) { try { $null = $gwSess.StopAndReport() } catch {} }
  }
  Write-Output ("[conflict] inspected=" + $found + " conflict_count=" + $conflicts.Count + " (若 ARP 缓存刚变更，可间隔 30 秒重测一次确认)")
}

# =========================================================
# 6) dhcp —— DHCP 探测（Discover → 收集 Offer，识别私接 DHCP/小路由）
# =========================================================
function Get-UInt32BE([byte[]]$b, [int]$o) { return ([uint32]$b[$o] * 16777216 + [uint32]$b[$o + 1] * 65536 + [uint32]$b[$o + 2] * 256 + [uint32]$b[$o + 3]) }
function Get-IPv4FromBytes([byte[]]$b, [int]$o) { return ("{0}.{1}.{2}.{3}" -f $b[$o], $b[$o + 1], $b[$o + 2], $b[$o + 3]) }

function New-DhcpDiscoverPacket([byte[]]$mac) {
  $opt = New-Object System.Collections.ArrayList
  [void]$opt.AddRange([byte[]]@(53, 1, 1))                       # DHCP Message Type = Discover
  [void]$opt.AddRange([byte[]]@(61, 7, 1))                        # Client Identifier
  [void]$opt.AddRange($mac)
  [void]$opt.AddRange([byte[]]@(55, 7, 1, 3, 6, 15, 51, 58, 59)) # Parameter Request List
  [void]$opt.AddRange([byte[]]@(57, 2, 5, 220))                   # Max message size 1500
  [void]$opt.AddRange([byte[]]@(60, 8, 77, 83, 70, 84, 32, 53, 46, 48))   # Vendor Class "MSFT 5.0"
  [void]$opt.AddRange([byte[]]@(12, 14, 110, 101, 116, 111, 112, 115, 45, 116, 111, 111, 108, 98, 111, 120))  # Hostname "netops-toolbox"
  [void]$opt.AddRange([byte[]]@(255))
  $pkt = New-Object byte[] (240 + $opt.Count)
  $pkt[0] = 1; $pkt[1] = 1; $pkt[2] = 6
  $xid = [uint32](Get-Random -Minimum 100000 -Maximum 2000000000)
  $pkt[4] = [byte](($xid -shr 24) -band 255); $pkt[5] = [byte](($xid -shr 16) -band 255)
  $pkt[6] = [byte](($xid -shr 8) -band 255); $pkt[7] = [byte]($xid -band 255)
  $pkt[10] = 0x80   # broadcast flag
  for ($i = 0; $i -lt 6; $i++) { $pkt[28 + $i] = $mac[$i] }
  $pkt[236] = 99; $pkt[237] = 130; $pkt[238] = 83; $pkt[239] = 99
  $opt.CopyTo($pkt, 240)
  return $pkt
}

function Build-DhcpFrame([byte[]]$mac, [byte[]]$dhcp) {
  $frame = New-Object byte[] (14 + 20 + 8 + $dhcp.Length)
  for ($i = 0; $i -lt 6; $i++) { $frame[$i] = 0xFF }
  for ($i = 0; $i -lt 6; $i++) { $frame[6 + $i] = $mac[$i] }
  $frame[12] = 0x08; $frame[13] = 0x00
  $frame[14] = 0x45; $frame[15] = 0x00
  $tot = 20 + 8 + $dhcp.Length
  $frame[16] = [byte](($tot -shr 8) -band 255); $frame[17] = [byte]($tot -band 255)
  $frame[18] = 0x12; $frame[19] = 0x34; $frame[20] = 0x00; $frame[21] = 0x00
  $frame[22] = 0x40; $frame[23] = 17
  # IPv4 header checksum
  $sum = 0
  for ($i = 14; $i -lt 34; $i += 2) { $sum += (([int]$frame[$i] -shl 8) + [int]$frame[$i + 1]) }
  while (($sum -shr 16) -ne 0) { $sum = ($sum -band 0xFFFF) + ($sum -shr 16) }
  $sum = (-bnot $sum) -band 0xFFFF
  $frame[24] = [byte](($sum -shr 8) -band 255); $frame[25] = [byte]($sum -band 255)
  # src 0.0.0.0, dst 255.255.255.255 already zero
  $frame[33] = 0xFF; $frame[34 - 3] = 0xFF
  for ($i = 30; $i -lt 34; $i++) { $frame[$i] = 0xFF }
  # UDP header at 34
  $frame[34] = 0x00; $frame[35] = 68; $frame[36] = 0x00; $frame[37] = 67
  $ulen = 8 + $dhcp.Length
  $frame[38] = [byte](($ulen -shr 8) -band 255); $frame[39] = [byte]($ulen -band 255)
  [Array]::Copy($dhcp, 0, $frame, 42, $dhcp.Length)
  return $frame
}

function Parse-DhcpReply([byte[]]$d, [int]$len) {
  if ($len -lt 241 -or $d[0] -ne 2) { return $null }
  if (-not ($d[236] -eq 99 -and $d[237] -eq 130 -and $d[238] -eq 83 -and $d[239] -eq 99)) { return $null }
  $r = [ordered]@{
    xid = Get-UInt32BE $d 4; yiaddr = Get-IPv4FromBytes $d 16; siaddr = Get-IPv4FromBytes $d 20
    msg_type = 0; server_id = ''; mask = ''; gateway = ''; dns = ''; lease = 0
  }
  $i = 240
  while ($i -lt $len) {
    $code = $d[$i]
    if ($code -eq 255) { break }
    if ($code -eq 0) { $i++; continue }
    if ($i + 1 -ge $len) { break }
    $l = $d[$i + 1]
    if ($i + 2 + $l -gt $len) { break }
    $val = $d[($i + 2)..($i + 1 + $l)]
    switch ($code) {
      53 { $r.msg_type = [int]$val[0] }
      54 { if ($l -ge 4) { $r.server_id = (("{0}.{1}.{2}.{3}" -f $val[0], $val[1], $val[2], $val[3])) } }
      1  { if ($l -ge 4) { $r.mask = (("{0}.{1}.{2}.{3}" -f $val[0], $val[1], $val[2], $val[3])) } }
      3  { if ($l -ge 4) { $r.gateway = (("{0}.{1}.{2}.{3}" -f $val[0], $val[1], $val[2], $val[3])) } }
      6  { if ($l -ge 4) { $r.dns = (("{0}.{1}.{2}.{3}" -f $val[0], $val[1], $val[2], $val[3])) } }
      51 { if ($l -ge 4) { $r.lease = Get-UInt32BE $val 0 } }
    }
    $i += 2 + $l
  }
  return [pscustomobject]$r
}

function Invoke-DhcpCheck {
  $d = Get-DefaultIPv4
  if (-not $d) { Fail '无法确定本机默认网卡' }
  $macHex = ($d.Mac -replace '[^0-9A-Fa-f]', '')
  $mac = New-Object byte[] 6
  for ($i = 0; $i -lt 6; $i++) { $mac[$i] = [Convert]::ToByte($macHex.Substring($i * 2, 2), 16) }
  $pkt = New-DhcpDiscoverPacket $mac
  $xid = Get-UInt32BE $pkt 4
  $pcapDev = Get-PcapDeviceForIfIndex $d.IfIndex
  $waitSec = [Math]::Max(2, [Math]::Min(60, $Wait))
  $sess = $null
  if ($pcapDev) { try { $sess = New-Object NetOpsPcap -ArgumentList $pcapDev, '' } catch { $sess = $null } }
  if ($sess -and $sess.Error) { $sess = $null }
  if ($sess) { Write-Output ("[dhcp] mode=npcap_capture iface=" + $d.Alias + " local_ip=" + $d.Ip + " mac=" + $d.Mac + " wait_sec=" + $waitSec + " (UDP 68 发 Discover，Npcap 抓 Offer)") }
  else { Write-NpcapHint 'dhcp（5 DHCP 检测/私接小路由）'; return }
  $seen = @{}
  $udp = New-Object System.Net.Sockets.UdpClient
  try {
    $udp.Client.SetSocketOption([System.Net.Sockets.SocketOptionLevel]::Socket, [System.Net.Sockets.SocketOptionName]::ReuseAddress, $true)
    $udp.EnableBroadcast = $true
    $bound = $false
    try { $udp.Client.Bind((New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Parse($d.Ip), 68))); $bound = $true } catch {
      try { $udp.Client.Bind((New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Any, 68))); $bound = $true } catch { $bound = $false }
    }
    Write-Output ("[dhcp] udp68_bound=" + $bound)
    $ep = New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Broadcast, 67)
    $sentRaw = $false
    if ($sess) {
      try {
        $frame = Build-DhcpFrame $mac $pkt
        if ($sess.Send($frame) -eq 0) { $sentRaw = $true; Write-Output '[dhcp] raw_discover_sent_via_npcap (src 0.0.0.0 -> 255.255.255.255:67)' }
      } catch {}
    }
    if (-not $sentRaw) { [void]$udp.Send($pkt, $pkt.Length, $ep) }
    elseif ($sess) { try { [void]$udp.Send($pkt, $pkt.Length, $ep) } catch {} }
    if ($sess) {
      $sendCount = 1
      $deadline = (Get-Date).AddSeconds($waitSec)
      while ((Get-Date) -lt $deadline) {
        Start-Sleep -Milliseconds 1500
        if ($sendCount -lt 3) {
          $sendCount++
          try { if ($frame) { [void]$sess.Send($frame) } } catch {}
          try { [void]$udp.Send($pkt, $pkt.Length, $ep) } catch {}
        }
      }
      $rep = ''
      try { $rep = $sess.StopAndReport() } catch {}
      $sess = $null
      $dhcpFrames = 0
      foreach ($ln in ($rep -split "`r?`n")) {
        if ($ln -match '^DHCPHEX ([0-9a-fA-F]+)$') {
          $dhcpFrames++
          $hex = $Matches[1]
          $data = New-Object byte[] ($hex.Length / 2)
          for ($i = 0; $i -lt $data.Length; $i++) { $data[$i] = [Convert]::ToByte($hex.Substring($i * 2, 2), 16) }
          $r = Parse-DhcpReply $data $data.Length
          if (-not $r) { continue }
          if ($r.xid -ne $xid) { continue }
          if ($r.msg_type -ne 2 -and $r.msg_type -ne 5) { continue }
          $key = $r.server_id
          if (-not $key) { $key = $r.yiaddr }
          if ($seen.ContainsKey($key)) { continue }
          $seen[$key] = $r
          $mt = switch ($r.msg_type) { 2 { 'Offer' } 5 { 'Ack' } default { 'Type' + $r.msg_type } }
          Write-Output ("offer from={0} server_id={1} type={2} offered_ip={3} mask={4} gateway={5} dns={6} lease_secs={7}" -f $key, $r.server_id, $mt, $r.yiaddr, $r.mask, $r.gateway, $r.dns, $r.lease)
        }
      }
      Write-Output ("[dhcp] captured_dhcp_frames=" + $dhcpFrames + " (Npcap 看到的 DHCP 帧数，含本机发出)")
    } else {
      if (-not $bound) {
        Write-Output '[dhcp] 无法绑定 UDP 68（系统 DHCP Client 占用）且无 Npcap 抓包，无法接收 Offer；请用 网络测试工具箱 V9.2 → DHCP 检测页。'
      } else {
        $udp.Client.ReceiveTimeout = 500
        $deadline = (Get-Date).AddSeconds($waitSec)
        while ((Get-Date) -lt $deadline) {
          $remote = New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Any, 0)
          try { $data = $udp.Receive([ref]$remote) } catch { continue }
          if (-not $data -or $data.Length -lt 241) { continue }
          $r = Parse-DhcpReply $data $data.Length
          if (-not $r) { continue }
          if ($r.xid -ne $xid) { continue }
          $key = $r.server_id
          if (-not $key) { $key = $remote.Address.ToString() }
          if ($seen.ContainsKey($key)) { continue }
          $seen[$key] = $r
          $mt = switch ($r.msg_type) { 2 { 'Offer' } 5 { 'Ack' } 6 { 'Nak' } default { 'Type' + $r.msg_type } }
          Write-Output ("offer from={0} server_id={1} type={2} offered_ip={3} mask={4} gateway={5} dns={6} lease_secs={7}" -f $remote.Address.ToString(), $r.server_id, $mt, $r.yiaddr, $r.mask, $r.gateway, $r.dns, $r.lease)
        }
      }
    }
  } finally {
    try { if ($sess) { $null = $sess.StopAndReport() } } catch {}
    try { $udp.Close() } catch {}
  }
  if ($seen.Count -eq 0) {
    Write-Output '[dhcp] 未收到 Offer（可能：网络无 DHCP / 广播被隔离（跨 VLAN）/ Npcap 不可用且 UDP 68 收包受限）。建议改用 网络测试工具箱 V9.2 → DHCP 检测页 复核。'
  } else {
    $servers = @($seen.Keys)
    if ($servers.Count -gt 1) {
      Write-Output ("[dhcp] dhcp_servers=" + $servers.Count + " 发现多个 DHCP 服务器 " + ($servers -join ',') + ' —— 重点排查私接小路由/DHCP 盗用（以网关/预期服务器为准）')
    } else {
      Write-Output ("[dhcp] dhcp_servers=1 server=" + $servers[0] + '（如与预期不一致，疑似私接小路由）')
      $one = $seen[$servers[0]]
      if ($one.gateway -and $d.Gateway -and $one.gateway -ne $d.Gateway) { Write-Output ("[dhcp] WARN Offer 网关 " + $one.gateway + " 与本机默认网关 " + $d.Gateway + " 不一致，疑似私接/异常 DHCP（若为 DHCP 中继属正常，请核对）") }
      if ($one.server_id -and $d.Gateway -and $one.server_id -ne $d.Gateway) { Write-Output ("[dhcp] WARN DHCP 服务器 " + $one.server_id + " 非默认网关，请结合资产清单复核是否私接") }
    }
    Write-Output '[dhcp] 提示：用 OUI 查服务器 MAC 厂商；非网关等预期服务器的 Offer 需现场复核，勿在未知网络执行。'
  }
}

# =========================================================
# 7) speed —— 网速测试（公网 Cloudflare / 内网 iperf3）
# =========================================================
function Get-MirrorDownloadSpeed([string]$url, [long]$bytes = 5000000) {
  $req = [System.Net.HttpWebRequest]::Create($url)
  $req.UserAgent = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) NetOpsToolbox'
  $req.Timeout = 8000
  $req.ReadWriteTimeout = 15000
  $req.AddRange(0, ($bytes - 1))
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  $resp = $req.GetResponse()
  $st = $resp.GetResponseStream()
  $buf = New-Object byte[] 65536
  $total = 0L
  while ($total -lt $bytes) {
    $n = $st.Read($buf, 0, [int][Math]::Min([long]$buf.Length, ($bytes - $total)))
    if ($n -le 0) { break }
    $total += $n
  }
  $sw.Stop()
  try { $st.Close() } catch {}
  try { $resp.Close() } catch {}
  if ($total -lt 262144) { return $null }
  $secs = [Math]::Max(0.05, $sw.Elapsed.TotalSeconds)
  return [pscustomobject]@{ Bytes = $total; Seconds = [math]::Round($secs, 2); Mbps = [math]::Round($total * 8 / 1e6 / $secs, 1) }
}

function Invoke-CloudflareSpeed {
  $downBytes = 5000000; $upBytes = 1000000
  Write-Output '[speed] mode=domestic_public (下载：国内镜像 CDN 5MB Range；上传：需 -UploadUrl 指定国内可写测点，默认跳过；内网打流用 -Server)'
  $nodes = @()
  if ($SpeedUrl) { $nodes += [pscustomobject]@{ Name = 'custom'; Url = $SpeedUrl } }
  else {
    $nodes += [pscustomobject]@{ Name = 'tencent-mirror'; Url = 'https://mirrors.cloud.tencent.com/ubuntu/ls-lR.gz' }
    $nodes += [pscustomobject]@{ Name = 'tuna-mirror'; Url = 'https://mirrors.tuna.tsinghua.edu.cn/ubuntu/ls-lR.gz' }
    $nodes += [pscustomobject]@{ Name = 'aliyun-mirror'; Url = 'https://mirrors.aliyun.com/ubuntu/ls-lR.gz' }
  }
  $downMbps = ''; $downNode = ''
  foreach ($nd in $nodes) {
    try {
      $res = Get-MirrorDownloadSpeed $nd.Url $downBytes
      if ($res) {
        $downMbps = $res.Mbps; $downNode = $nd.Name
        Write-Output ("[speed] download node={0} url={1} bytes={2} time={3}s mbps={4}" -f $nd.Name, $nd.Url, $res.Bytes, $res.Seconds, $res.Mbps)
        break
      } else { Write-Output ("[speed] download node=" + $nd.Name + " 返回数据不足，尝试下一个节点") }
    } catch { Write-Output ("[speed] download node=" + $nd.Name + " 失败: " + $_.Exception.Message) }
  }
  $upMbps = ''
  if ($UploadUrl) {
    try {
      $rng = New-Object System.Random
      $body = New-Object byte[] $upBytes
      $rng.NextBytes($body)
      $sw2 = [System.Diagnostics.Stopwatch]::StartNew()
      $null = Invoke-WebRequest -Uri $UploadUrl -Method Post -Body $body -ContentType 'application/octet-stream' -UseBasicParsing -TimeoutSec 60
      $sw2.Stop()
      $upMbps = [math]::Round($upBytes * 8 / 1e6 / [Math]::Max(0.05, $sw2.Elapsed.TotalSeconds), 1)
      Write-Output ("[speed] upload node=" + $UploadUrl + " bytes=" + $upBytes + " mbps=" + $upMbps)
    } catch {
      Write-Output ('[speed] 上传测试失败: ' + $_.Exception.Message)
    }
  } else {
    Write-Output '[speed] up_mbps=skipped (国内无公开匿名上传测点；可用 -UploadUrl <国内可写URL> 测上传，或 -Server <对端> 用内置 lanserver 打流)'
  }
  $upText = 'skipped'; if ($upMbps -ne '') { $upText = [string]$upMbps }
  Write-Output ("[speed] down_mbps=" + $downMbps + " up_mbps=" + $upText + " download_node=" + $downNode + ' (国内镜像 CDN 口径，仅供参考；受 CDN 节点与并发影响)')
}

function Write-FFmpegHint {
  Write-Output '[ffmpeg] MISSING：RTSP 快照功能需要 ffmpeg.exe，当前未检测到可用的 ffmpeg。'
  Write-Output '[ffmpeg] 请按以下步骤安装（一次性，免费）：'
  Write-Output '[ffmpeg]   1) 浏览器打开 https://ffmpeg.org/download.html 下载 Windows 预编译包（选 Windows builds）。'
  Write-Output '[ffmpeg]   2) 解压后把 ffmpeg.exe 放到 PATH 目录（如 C:\Windows\）或技能目录 scripts\assets\ 下。'
  Write-Output '[ffmpeg]   3) 安装完成后重新运行本命令即可；如仍失败，尝试重新打开终端或重启后再试。'
  Write-Output '[ffmpeg]   无法安装时：RTSP 快照不可用，其他摄像头功能（发现/指纹/认证）不受影响。'
}

function Write-LanServerHint {
  $d = Get-DefaultIPv4
  $localText = '（未知）'
  if ($d) { $localText = $d.Ip + '/' + $d.Prefix }
  Write-Output ('[speed] 内网打流前置提示：对端设备需先准备好，否则测不到——')
  Write-Output ('[speed]   1) 到对端设备（与本机同网段，本机 ' + $localText + '）运行服务端：netops.ps1 lanserver（内置打流服务端，无需安装）；或安装 iperf3 后运行 iperf3 -s')
  Write-Output ('[speed]   2) 确认对端 IP 与本机同网段（本机 ' + $localText + ' → 对端应为同 /24 地址）')
  Write-Output ('[speed]   3) 对端防火墙放行 TCP ' + $LanPort + '（lanserver 默认端口）')
  Write-Output ('[speed]   4) 回到本机重跑：speed -Server <对端IP> -Duration 8 -Streams 4')
}

function Invoke-Iperf3Speed {
  $exe = $null
  $cmd = Get-Command iperf3 -ErrorAction SilentlyContinue
  if ($cmd) { $exe = $cmd.Source }
  if (-not $exe) {
    $local = Join-Path $PSScriptRoot 'assets\iperf3.exe'
    if (Test-Path -LiteralPath $local) { $exe = $local }
  }
  if (-not $exe -and (Test-Path 'C:\Windows\iperf3.exe')) { $exe = 'C:\Windows\iperf3.exe' }
  if (-not $exe) {
    Write-Output '[speed] 未找到 iperf3.exe，改用内置 TCP 打流（需对端运行 netops.ps1 lanserver）'
    Invoke-NativeLanSpeed
    return
  }
  Write-Output ("[speed] mode=iperf3 server=" + $Server + " duration=" + $Duration + " streams=" + $Streams)
  Write-LanServerHint
  try {
    $raw = & $exe -c $Server -t $Duration -P $Streams -J 2>$null
    $j = ($raw -join "`n") | ConvertFrom-Json
    if ($j.error) {
      Write-Output ("[speed] iperf3 报错: " + $j.error + "（本机 iperf3 为 3.1.3 Cygwin 老版本，可能无法建流；改用内置 TCP 打流）")
      Invoke-NativeLanSpeed
      return
    }
    $rx = $j.end.sum_received.bits_per_second
    $tx = $j.end.sum_sent.bits_per_second
    if (-not $rx -and -not $tx) { Write-Output '[speed] iperf3 未返回有效数据（服务端未启动/被拦截），改用内置 TCP 打流'; Invoke-NativeLanSpeed; return }
    Write-Output ("[speed] tcp send_mbps=" + ([math]::Round($tx / 1e6, 1)) + " receive_mbps=" + ([math]::Round($rx / 1e6, 1)) + ' (内网打流，需对端 iperf3 -s)')
  } catch {
    Write-Output ('[speed] iperf3 执行失败: ' + $_.Exception.Message + '；改用内置 TCP 打流')
    Invoke-NativeLanSpeed
  }
}

# ---- 内置 TCP 打流（不依赖 iperf3）：客户端 speed -Server，服务端 lanserver ----
function Invoke-NativeLanSpeed {
  $port = $LanPort
  $dur = [Math]::Max(2, $Duration)
  Write-Output ("[speed] mode=native_tcp server=" + $Server + ":" + $port + " duration=" + $dur + " streams=" + $Streams + " (内置打流，服务端为 netops.ps1 lanserver)")
  $clients = @()
  try {
    for ($i = 0; $i -lt $Streams; $i++) {
      $c = New-Object System.Net.Sockets.TcpClient
      try {
        $ar = $c.BeginConnect($Server, $port, $null, $null)
        if ($ar.AsyncWaitHandle.WaitOne(1500, $false)) { $c.EndConnect($ar); $clients += $c } else { $c.Close() }
      } catch { try { $c.Close() } catch {} }
    }
    if ($clients.Count -eq 0) {
      Write-Output ("[speed] 无法连接 " + $Server + ":" + $port + "（对端未启动服务端或被防火墙拦截）")
      Write-LanServerHint
      return
    }
    $buf = New-Object byte[] 262144
    (New-Object System.Random).NextBytes($buf)
    $sent = 0L
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $deadline = (Get-Date).AddSeconds($dur)
    $ws = @()
    foreach ($c in $clients) {
      $st = $c.GetStream()
      $ws += [pscustomobject]@{ Stream = $st; Task = $st.WriteAsync($buf, 0, $buf.Length) }
    }
    while ((Get-Date) -lt $deadline) {
      foreach ($w in $ws) {
        try {
          if ($w.Task.IsCompleted) {
            [void]$w.Task.GetAwaiter().GetResult()
            $sent += $buf.Length
            $w.Task = $w.Stream.WriteAsync($buf, 0, $buf.Length)
          }
        } catch {}
      }
    }
    $sw.Stop()
    $secs = [Math]::Max(0.5, $sw.Elapsed.TotalSeconds)
    Write-Output ("[speed] native_tcp send_mbps=" + ([math]::Round($sent * 8 / 1e6 / $secs, 1)) + " bytes=" + $sent + " streams=" + $clients.Count + " seconds=" + ([math]::Round($secs, 1)))
  } finally { foreach ($c in $clients) { try { $c.Close() } catch {} } }
}

function Invoke-LanProbe {
  if (-not $Target -or $Target -notmatch '^\d{1,3}(?:\.\d{1,3}){3}$') { Fail '用法: netops.ps1 lanprobe <对端IP> [-LanPort 9527]' }
  $port = $LanPort
  $d = Get-DefaultIPv4
  $localText = '（未知）'; if ($d) { $localText = $d.Ip + '/' + $d.Prefix }
  Write-Output ("[lanprobe] 探测对端 " + $Target + ":" + $port + "（本机 " + $localText + "）")
  $c = New-Object System.Net.Sockets.TcpClient
  $ok = $false
  try {
    $ar = $c.BeginConnect($Target, $port, $null, $null)
    if ($ar.AsyncWaitHandle.WaitOne(1200, $false)) { try { $c.EndConnect($ar); $ok = $true } catch { $ok = $false } }
  } catch { $ok = $false }
  try { $c.Close() } catch {}
  if ($ok) {
    Write-Output ("[lanprobe] ready=true 对端 " + $Target + ":" + $port + " 可连接，可运行 speed -Server " + $Target + " -Duration 8 -Streams 4")
  } else {
    Write-Output ("[lanprobe] ready=false 对端 " + $Target + ":" + $port + " 不可连接。请先到对端（与本机 " + $localText + " 同网段）准备：")
    Write-Output ('[lanprobe]   1) 对端运行 netops.ps1 lanserver（内置服务端，无需安装），或安装 iperf3 后运行 iperf3 -s')
    Write-Output ('[lanprobe]   2) 对端防火墙放行 TCP ' + $port)
    Write-Output ('[lanprobe]   3) 准备好后本机执行：speed -Server ' + $Target + ' -Duration 8 -Streams 4')
  }
}

function Invoke-LanServer {
  $port = $LanPort
  $listener = New-Object System.Net.Sockets.TcpListener([System.Net.IPAddress]::Any, $port)
  $listener.Start(512)
  Write-Output ("[lanserver] listening 0.0.0.0:" + $port + "（对端执行 speed -Server <本机IP> 打流；Ctrl+C 停止；请确认防火墙放行该端口）")
  $clients = New-Object System.Collections.ArrayList
  $acceptTask = $null
  $total = 0L
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    while ($true) {
      if ($null -eq $acceptTask) { $acceptTask = $listener.AcceptTcpClientAsync() }
      if ($acceptTask.IsCompleted) {
        try {
          $c = $acceptTask.Result
          $st = $c.GetStream()
          $buf = New-Object byte[] 262144
          $task = $st.ReadAsync($buf, 0, $buf.Length)
          [void]$clients.Add([pscustomobject]@{ Client = $c; Stream = $st; Buf = $buf; Task = $task })
          Write-Output ("[lanserver] client connected: " + $c.Client.RemoteEndPoint)
        } catch {}
        $acceptTask = $null
      }
      foreach ($cl in @($clients.ToArray())) {
        try {
          if ($cl.Task.IsCompleted) {
            $n = $cl.Task.Result
            if ($n -le 0) { try { $cl.Client.Close() } catch {}; [void]$clients.Remove($cl); continue }
            $total += $n
            $cl.Task = $cl.Stream.ReadAsync($cl.Buf, 0, $cl.Buf.Length)
          }
        } catch { try { $cl.Client.Close() } catch {}; [void]$clients.Remove($cl) }
      }
      if ($sw.Elapsed.TotalSeconds -ge 2) {
        Write-Output ("[lanserver] clients=" + $clients.Count + " window_mbps=" + ([math]::Round($total * 8 / 1e6 / $sw.Elapsed.TotalSeconds, 1)) + " total_bytes=" + $total)
        $total = 0L; $sw.Restart()
      }
      Start-Sleep -Milliseconds 10
    }
  } finally {
    foreach ($cl in $clients) { try { $cl.Client.Close() } catch {} }
    try { $listener.Stop() } catch {}
  }
}

# =========================================================
# 8) session —— 会话数观察 / 受控并发压测（高风险，需 -ConfirmLoad）
# =========================================================
function Get-SessionStats {
  $rows = @()
  try {
    $conns = Get-NetTCPConnection -ErrorAction Stop
    $est = @($conns | Where-Object { $_.State -eq 'Established' })
    Write-Output ("[session] local_tcp_total=" + @($conns).Count + " established=" + $est.Count + " (本机会话统计，只读)")
    $est | Group-Object RemoteAddress | Sort-Object Count -Descending | Select-Object -First 8 | ForEach-Object {
      Write-Output ("  remote {0,-40} established={1}" -f $_.Name, $_.Count)
    }
    $est | Group-Object OwningProcess | Sort-Object Count -Descending | Select-Object -First 5 | ForEach-Object {
      $pn = ''
      try { $pn = (Get-Process -Id ([int]$_.Name) -ErrorAction Stop).ProcessName } catch {}
      Write-Output ("  process {0} (pid {1}) established={2}" -f $pn, $_.Name, $_.Count)
    }
  } catch {
    $lines = & netstat.exe -ano -p tcp 2>$null
    $est = @($lines | Where-Object { $_ -match 'ESTABLISHED' })
    Write-Output ("[session] established=" + $est.Count + " (netstat 统计)")
  }
}

function Invoke-SessionRamp([string]$h, [int]$p) {
  $max = [Math]::Min([Math]::Max($MaxConnections, 1), 20000)
  $step = [Math]::Max(1, $Step)
  $stepSec = [Math]::Max(1, $StepSeconds)
  Write-Output ("[session] RAMP start target=" + $h + ':' + $p + ' step=' + $step + ' step_sec=' + $stepSec + ' max=' + $max + '（递增探测应用最大并发连接数；Ctrl+C 中止；结束自动释放）')
  if ($max -gt 1000) { Write-Output '[session] 注意：高并发探测可能耗尽本机临时端口/句柄并影响对端业务，建议分段提高（如 1000 → 5000 → 20000），出现卡顿立即 Ctrl+C。' }
  $open = New-Object System.Collections.ArrayList
  $peak = 0; $stable = 0; $attempts = 0; $fail = 0; $stopReason = ''
  $target = 0
  $deadline = (Get-Date).AddSeconds(120)
  $badBatches = 0
  try {
    while ($target -lt $max -and (Get-Date) -lt $deadline) {
      $target = [Math]::Min($max, $target + $step)
      $roundFail = 0
      # 批量异步建连直到达到目标并发（不再用每级时间盒限制填充速度）
      while ($open.Count -lt $target -and (Get-Date) -lt $deadline) {
        $need = [Math]::Min(50, $target - $open.Count)
        $pending = @()
        for ($i = 0; $i -lt $need; $i++) {
          $tc = New-Object System.Net.Sockets.TcpClient
          try {
            $ar = $tc.BeginConnect($h, $p, $null, $null)
            $pending += [pscustomobject]@{ C = $tc; A = $ar }
            $attempts++
          } catch { try { $tc.Close() } catch {}; $roundFail++; $fail++ }
        }
        if ($pending.Count -eq 0) { break }
        Start-Sleep -Milliseconds 300
        $batchFail = 0
        foreach ($x in $pending) {
          $ok = $false
          try { if ($x.A.AsyncWaitHandle.WaitOne(300, $false)) { $x.C.EndConnect($x.A); $ok = $true } } catch {}
          if ($ok) { [void]$open.Add($x.C) } else { try { $x.C.Close() } catch {}; $batchFail++; $roundFail++; $fail++ }
        }
        if ($batchFail -ge [Math]::Max(5, [int]($pending.Count * 0.5))) { $badBatches++ } else { $badBatches = 0 }
        if ($badBatches -ge 3) { break }
      }
      if ($open.Count -gt $peak) { $peak = $open.Count }
      Write-Output ("  level={0} open={1} round_new_fail={2}" -f $target, $open.Count, $roundFail)
      if ($roundFail -ge [Math]::Max(5, [int]($target * 0.2))) { $stopReason = 'connect_failures'; break }
      if ($open.Count -lt [int]($target * 0.8)) { $stopReason = 'open_below_target'; break }
      $stable = $open.Count
      Start-Sleep -Seconds $stepSec
    }
    if (-not $stopReason) { if ($target -ge $max) { $stopReason = 'reached_max' } else { $stopReason = 'time_limit' } }
  } finally {
    foreach ($c in $open) { try { $c.Close() } catch {} }
  }
  Write-Output ("[session] RAMP done target={0}:{1} max_app_connections={2} peak_concurrent={3} stop_reason={4} attempts={5} fail={6}" -f $h, $p, $stable, $peak, $stopReason, $attempts, $fail)
  Write-Output '[session] 口径说明：max_app_connections 为“最后稳定达成的并发 TCP 连接数”，是应用层估计值，不等于 NAT 会话表/设备规格上限；失败阈值随超时/限速变化，需要精确规格请结合设备文档。'
}

function Invoke-SessionRampRandom {
  $max = [Math]::Min([Math]::Max($MaxConnections, 1), 10000)
  $step = [Math]::Max(1, $Step)
  if ($max -gt 1000) { Write-Output '[session] 注意：高并发公网探测可能耗尽本机临时端口/句柄并触发公网风控，建议分段提高（如 1000 → 5000 → 10000），出现卡顿立即 Ctrl+C。' }
  $domains = @('www.baidu.com','www.qq.com','www.iqiyi.com','www.bilibili.com','www.taobao.com','www.jd.com','www.tmall.com','www.163.com','www.sina.com.cn','www.sohu.com','www.zhihu.com','www.douban.com','www.aliyun.com','www.189.cn','www.10086.cn','www.mi.com','www.xiaomi.com','www.pinduoduo.com','www.meituan.com','www.douyin.com','www.kuaishou.com','www.weibo.com','www.toutiao.com','www.xiaohongshu.com','www.ctyun.cn','www.chinatelecom.com.cn','www.qqmusic.com','www.kuwo.cn','www.youku.com','www.so.com')
  $pool = @()
  foreach ($dm in $domains) {
    try {
      $recs = @(Resolve-DnsName -Name $dm -Type A -ErrorAction Stop)
      foreach ($rec in $recs) { if ($rec.IPAddress) { $pool += $rec.IPAddress.ToString() } }
      if ($pool.Count -eq 0) {
        $recs6 = @(Resolve-DnsName -Name $dm -ErrorAction SilentlyContinue)
        foreach ($rec in $recs6) { if ($rec.IPAddress -and $rec.IPAddress -match ':') { $pool += $rec.IPAddress.ToString() } }
      }
    } catch {}
  }
  $pool = @($pool | Select-Object -Unique)
  if ($pool.Count -lt 3) { Fail '公网目标池解析失败（域名均不可解析），请检查 DNS 或稍后重试' }
  Write-Output ('[session] RANDOM_POOL start max=' + $max + ' step=' + $step + ' pool_size=' + $pool.Count + '（随机公网目标模拟真实应用并发；只建 TCP 连接不发数据；Ctrl+C 中止）')
  $open = New-Object System.Collections.ArrayList
  $usedTargets = New-Object System.Collections.Generic.HashSet[string]
  $peak = 0; $attempts = 0; $fail = 0; $stopReason = ''; $badBatches = 0
  $holdMs = if ($step -ge 100) { 1000 } else { 150 }
  $deadline = (Get-Date).AddSeconds([Math]::Max(10, $TotalSeconds))
  try {
    while ($open.Count -lt $max -and (Get-Date) -lt $deadline) {
      $need = [Math]::Min(50, $max - $open.Count)
      $pending = @()
      for ($i = 0; $i -lt $need; $i++) {
        $t = $pool | Get-Random
        $tc = New-Object System.Net.Sockets.TcpClient
        try { $ar = $tc.BeginConnect($t, 443, $null, $null); $pending += [pscustomobject]@{ C = $tc; A = $ar; T = $t }; $attempts++ }
        catch { try { $tc.Close() } catch {}; $fail++ }
      }
      if ($pending.Count -eq 0) { break }
      Start-Sleep -Milliseconds 300
      $batchFail = 0
      foreach ($x in $pending) {
        $ok = $false
        try { if ($x.A.AsyncWaitHandle.WaitOne(300, $false)) { $x.C.EndConnect($x.A); $ok = $true } } catch {}
        if ($ok) { [void]$open.Add($x.C); [void]$usedTargets.Add($x.T) } else { try { $x.C.Close() } catch {}; $batchFail++; $fail++ }
      }
      if ($batchFail -ge [Math]::Max(5, [int]($pending.Count * 0.5))) { $badBatches++ } else { $badBatches = 0 }
      if ($badBatches -ge 3) { break }
      if ($open.Count -gt $peak) { $peak = $open.Count }
      Write-Output ("  level={0} open={1} distinct_targets={2} batch_fail={3}" -f $open.Count, $open.Count, $usedTargets.Count, $batchFail)
      Start-Sleep -Milliseconds $holdMs
    }
    if (-not $stopReason) {
      if ($open.Count -ge $max) { $stopReason = 'reached_max' } elseif ($badBatches -ge 3) { $stopReason = 'connect_failures' } else { $stopReason = 'time_limit' }
    }
  } finally { foreach ($c in $open) { try { $c.Close() } catch {} } }
  Write-Output ("[session] RANDOM_POOL done max_app_connections={0} peak_concurrent={1} distinct_targets={2} stop_reason={3} attempts={4} fail={5}" -f $open.Count, $peak, $usedTargets.Count, $stopReason, $attempts, $fail)
  Write-Output '[session] 口径：随机公网池=本机 NAT/防火墙对“大量不同公网目标”的并发 TCP 连接容量（应用真实场景）；只建连不发数据；默认上限 10000，高并发建议分段提高。'
}

function Invoke-SessionLoad {
  if (-not $Target) {
    $d0 = Get-DefaultIPv4
    if ($d0 -and $d0.Gateway) { $Target = $d0.Gateway + ':80' }
    elseif ($d0) { $Target = $d0.Ip + ':80' }
    else { Fail '无法确定默认网卡/网关，请显式指定 -Target host:port' }
  }
  if ($Target -notmatch '^(.+):(\d+)$') { Fail '目标格式应为 host:port，例如 192.168.1.10:80' }
  if (-not $ConfirmLoad) {
    Write-Output '[session] 已拒绝：并发会话压测可能打满 NAT/防火墙/服务器会话表，影响业务。确认已获授权后加 -ConfirmLoad 再执行（默认上限 50 并发、10 秒）。'
    return
  }
  $h = $Matches[1]; $p = [int]$Matches[2]
  if ($Step -gt 0) { Invoke-SessionRamp $h $p; return }
  $c = [Math]::Min([Math]::Max($Concurrency, 1), 300)
  $d = [Math]::Min([Math]::Max($Duration, 1), 30)
  $rate = [Math]::Max(0, [int]$Rate)
  $rateText = if ($rate -gt 0) { [string]$rate } else { 'unlimited' }
  Write-Output ("[session] LOAD TEST start target=" + $h + ':' + $p + ' concurrency=' + $c + ' duration_sec=' + $d + ' rate_per_sec=' + $rateText + ' (Ctrl+C 可中止；连接结束后自动释放)')
  $open = New-Object System.Collections.ArrayList
  $peak = 0; $attempts = 0; $fail = 0
  $deadline = (Get-Date).AddSeconds($d)
  $tokens = [double]$rate; $lastRefill = Get-Date
  try {
    while ((Get-Date) -lt $deadline) {
      $made = 0
      $need = $c - $open.Count
      if ($rate -gt 0) {
        $now = Get-Date
        $tokens = [Math]::Min([double]$rate, $tokens + ($now - $lastRefill).TotalSeconds * $rate)
        $lastRefill = $now
      }
      for ($i = 0; $i -lt $need; $i++) {
        if ((Get-Date) -ge $deadline) { break }
        if ($rate -gt 0) { if ($tokens -lt 1) { break }; $tokens -= 1 }
        $attempts++
        $tc = New-Object System.Net.Sockets.TcpClient
        try {
          $ar = $tc.BeginConnect($h, $p, $null, $null)
          if ($ar.AsyncWaitHandle.WaitOne(300, $false)) {
            $tc.EndConnect($ar)
            [void]$open.Add($tc)
            $made++
            if ($open.Count -gt $peak) { $peak = $open.Count }
          } else { $tc.Close(); $fail++ }
        } catch { try { $tc.Close() } catch {}; $fail++ }
      }
      if ($open.Count -ge $c) { Start-Sleep -Milliseconds 200 }
      elseif ($rate -gt 0 -and $tokens -lt 1) { Start-Sleep -Milliseconds 100 }
      elseif ($made -eq 0) { Start-Sleep -Milliseconds 50 }
    }
  } finally {
    foreach ($tc in $open) { try { $tc.Close() } catch {} }
  }
  Write-Output ("[session] LOAD TEST done target=" + $h + ':' + $p + ' peak_concurrent=' + $peak + ' final_open=' + $open.Count + ' attempts=' + $attempts + ' fail=' + $fail)
}

# =========================================================
# 9) port —— 本机接入信息 / 定位交换机与端口（需 Npcap 或交换机凭据）
# =========================================================
function Invoke-PortInfo {
  $d = Get-DefaultIPv4
  if (-not $d) { Fail '无法确定本机默认网卡' }
  Write-Output ("[port] iface=" + $d.Alias + " local_ip=" + $d.Ip + '/' + $d.Prefix + " mac=" + $d.Mac + " gateway=" + $d.Gateway)
  $ad = Get-NetAdapter -InterfaceIndex $d.IfIndex -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($ad) {
    Write-Output ("[port] adapter=" + $ad.InterfaceDescription + " link_speed=" + $ad.LinkSpeed + " status=" + $ad.Status)
    if ($ad.InterfaceDescription -match 'Wi-?Fi|Wireless|802\.11|WLAN') {
      Write-Output '[port] 当前默认网卡为无线（Wi-Fi）：AP 通常不透传 LLDP/CDP，抓包大概率无邻居；定位端口建议有线接入或在交换机上按本机 MAC 查 MAC 表。'
    }
  }
  $gwMac = ''
  try {
    $nb = Get-NetNeighbor -InterfaceIndex $d.IfIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -eq $d.Gateway } | Select-Object -First 1
    if ($nb) { $gwMac = $nb.LinkLayerAddress }
  } catch {}
  if (-not $gwMac) { $a = Get-ArpTable; if ($a.ContainsKey($d.Gateway)) { $gwMac = $a[$d.Gateway] } }
  $gwMac = ($gwMac -replace '-', ':').ToUpper()
  Write-Output ("[port] gateway_mac=" + $gwMac)

  # 方式A：Npcap 抓 L2 LLDP/CDP（交换机 LLDP 周期约 30s）
  $pcapDev = Get-PcapDeviceForIfIndex $d.IfIndex
  $gotLldp = $false
  if ($pcapDev) {
    $sess = $null
    try { $sess = New-Object NetOpsPcap -ArgumentList $pcapDev, '' } catch { $sess = $null }
    if ($sess -and -not $sess.Error) {
      $waitSec = [Math]::Max(1, [Math]::Min($Wait, 60))
      Write-Output ("[port] npcap LLDP/CDP capture iface=" + $d.Alias + " wait_sec=" + $waitSec + " (交换机需开启 LLDP/CDP，通常每 30s 发一次)")
      $deadline = (Get-Date).AddSeconds($waitSec)
      while ((Get-Date) -lt $deadline) {
        if ($sess.Lldp -gt 0 -or $sess.Cdp -gt 0) { break }
        Start-Sleep -Milliseconds 500
      }
      Start-Sleep -Milliseconds 1200
      $rep = ''
      try { $rep = $sess.StopAndReport() } catch {}
      $sess = $null
      $rawHex = @(); $suspicious = $false
      foreach ($ln in ($rep -split "`r?`n")) {
        if ($ln -match '^LLDP (.+)$') {
          $txt = $Matches[1]
          Write-Output ("[port] lldp " + $txt); $gotLldp = $true
          if ($txt -match '\?') { $suspicious = $true }
        }
        elseif ($ln -match '^CDP (.+)$') { Write-Output ("[port] cdp " + $Matches[1]); $gotLldp = $true }
        elseif ($ln -match '^LLDPHEX (.+)$') { $rawHex += $Matches[1] }
      }
      if ($suspicious -and $rawHex.Count -gt 0) { foreach ($h in $rawHex) { Write-Output ("[port] lldp_raw_frame=" + $h) } }
      if ($gotLldp) { Write-Output '[port] 已收到 LLDP/CDP 邻居：对端 port/portid 即本机所接交换机端口（若中间经下联交换/AP，需到对应设备继续核对）' }
      else { Write-Output '[port] 未捕获到 LLDP/CDP 帧（交换机未开启 LLDP/CDP、中间有非透传设备或等待时间不足；可用 -Wait 增大到 40-60）' }
    } else { Write-Output '[port] Npcap 打开失败，跳过 LLDP 抓包'; Write-NpcapHint 'port（8 交换机端口定位）' }
  } else { Write-Output '[port] 未找到对应的 Npcap 抓包设备，跳过 LLDP 抓包'; Write-NpcapHint 'port（8 交换机端口定位）' }

  Write-Output '[port] 方式B：有交换机凭据时，SSH 登录交换机执行（MAC 已按各厂商格式给出）：'
  $macRaw = ($d.Mac -replace '[^0-9A-Fa-f]', '').ToLower()
  $macH = $macRaw; $macDot = $macRaw
  if ($macRaw.Length -eq 12) {
    $macH = $macRaw.Substring(0, 4) + '-' + $macRaw.Substring(4, 4) + '-' + $macRaw.Substring(8, 4)
    $macDot = $macRaw.Substring(0, 4) + '.' + $macRaw.Substring(4, 4) + '.' + $macRaw.Substring(8, 4)
  }
  Write-Output ("        华为:  display lldp neighbor brief   以及  display mac-address | include " + $macH)
  Write-Output ("        H3C :  display lldp neighbor-information   以及  display mac-address | include " + $macH)
  Write-Output ("        Cisco: show lldp neighbors detail   以及  show mac address-table address " + $macDot)
  Write-Output ("        锐捷:  show lldp neighbors   以及  show mac-address-table address " + $macDot)
  Write-Output '[port] 仅凭本机 Windows 用户态无法直接读取交换机端口（L2 协议），不要误信 ARP 网关 MAC 推断。'
}

# =========================================================
# 10) wifi —— WiFi 分析（netsh wlan 解析，受限于无 monitor 模式）
# =========================================================
function Invoke-WifiAnalyze {
  $ifaceOut = @(& netsh.exe wlan show interfaces 2>$null)
  if (-not $ifaceOut) { Write-Output '[wifi] 无法获取 WLAN 接口信息（可能无无线网卡或 WlanSvc 未运行）'; return }
  if ($Iface) {
    $selected = @(); $take = $false
    foreach ($l in $ifaceOut) {
      if ($l -match '^\s*(?:名称|Name)\s*:\s*(.*)$') {
        $name = $Matches[1].Trim()
        $take = ($name -ieq $Iface.Trim() -or $name -like ('*' + $Iface.Trim() + '*'))
      }
      if ($take) { $selected += $l }
    }
    if ($selected.Count -eq 0) { Fail ('未找到 WLAN 接口 ' + $Iface) }
    $ifaceOut = $selected
  }
  $cur = [ordered]@{ ssid = ''; bssid = ''; signal = ''; channel = ''; band = ''; radio = ''; state = '' }
  foreach ($l in $ifaceOut) {
    $s = $l.Trim()
    if ($s -match '^(?:SSID|SSID 名称)\s*:\s*(.*)$') { $cur.ssid = $Matches[1] }
    elseif ($s -match '^(?:AP\s*BSSID|BSSID)\s*:\s*(.*)$') { $cur.bssid = $Matches[1] }
    elseif ($s -match '^(?:信号|Signal)\s*:\s*(.*)$') { $cur.signal = $Matches[1] }
    elseif ($s -match '^(?:信道|Channel)\s*:\s*(.*)$') { $cur.channel = $Matches[1] }
    elseif ($s -match '^(?:频段|Band)\s*:\s*(.*)$') { $cur.band = $Matches[1] }
    elseif ($s -match '^(?:无线电类型|Radio type)\s*:\s*(.*)$') { $cur.radio = $Matches[1] }
    elseif ($s -match '^(?:状态|State)\s*:\s*(.*)$') { $cur.state = $Matches[1] }
  }
  Write-Output ("[wifi] current ssid=" + $cur.ssid + " bssid=" + $cur.bssid + " signal=" + $cur.signal + " channel=" + $cur.channel + " band=" + $cur.band + " radio=" + $cur.radio + " state=" + $cur.state)

  $wifiArgs = @('wlan', 'show', 'networks', 'mode=Bssid')
  if ($Iface) { $wifiArgs = @('wlan', 'show', 'networks', ('interface="' + $Iface.Replace('"', '') + '"'), 'mode=Bssid') }
  $wifiOut = & netsh.exe @wifiArgs 2>$null
  if (-not $wifiOut) { Write-Output '[wifi] 无扫描结果（需 WlanSvc 运行并允许 WLAN 扫描）'; return }
  $ssid = ''; $wifiAuth = ''; $enc = ''; $bss = ''; $sig = ''; $chan = ''; $band = ''; $radio = ''
  $list = New-Object System.Collections.ArrayList
  $applyBss = {
    if ($bss) {
      [void]$list.Add([pscustomobject]@{ Ssid = $ssid; Auth = $wifiAuth; Enc = $enc; Bssid = $bss; Signal = $sig; Channel = $chan; Band = $band; Radio = $radio })
    }
  }
  foreach ($l in $wifiOut) {
    $s = $l.Trim()
    if ($s -match '^SSID\s+\d+\s*:\s*(.*)$') { & $applyBss; $ssid = $Matches[1]; $wifiAuth = ''; $enc = ''; $bss = ''; $sig = ''; $chan = ''; $band = ''; $radio = '' }
    elseif ($s -match '^(?:身份验证|Authentication)\s*:\s*(.*)$') { $wifiAuth = $Matches[1] }
    elseif ($s -match '^(?:加密|Encryption)\s*:\s*(.*)$') { $enc = $Matches[1] }
    elseif ($s -match '^BSSID\s+\d+\s*:\s*([0-9A-Fa-f:]{17})') { & $applyBss; $bss = $Matches[1].ToUpper(); $sig = ''; $chan = ''; $band = ''; $radio = '' }
    elseif ($s -match '^(?:信号|Signal)\s*:\s*(\d+)%') { $sig = $Matches[1] }
    elseif ($s -match '^(?:信道|Channel)\s*:\s*(\d+)') { $chan = $Matches[1] }
    elseif ($s -match '^(?:频段|Band)\s*:\s*(.*)$') { $band = $Matches[1] }
    elseif ($s -match '^(?:无线电类型|Radio type)\s*:\s*(.*)$') { $radio = $Matches[1] }
  }
  & $applyBss
  if ($list.Count -eq 0) {
    $ssidOnly = @()
    foreach ($l in $wifiOut) { if ($l.Trim() -match '^SSID\s+\d+\s*:\s*(.+)$') { $ssidOnly += $Matches[1] } }
    if ($ssidOnly.Count -gt 0) {
      Write-Output ('[wifi] ssid_only（Windows 未返回 BSSID/信道明细，常见于系统“位置”权限关闭或 WLAN 扫描被限制；仅列出 SSID）: ' + ($ssidOnly -join ' | '))
    } else { Write-Output '[wifi] 未解析到 SSID/BSSID 条目' }
    return
  }
  Write-Output ('[wifi] bssid_count=' + $list.Count + ' (信号 % 为 Windows 上报；无 monitor 模式，无法给出空口利用率/非关联帧)')
  foreach ($a in $list) {
    Write-Output ("  ssid={0,-28} bssid={1,-17} signal={2,3}% ch={3,-4} band={4,-8} radio={5} auth={6}" -f $a.Ssid, $a.Bssid, $a.Signal, $a.Channel, $a.Band, $a.Radio, $a.Auth)
  }
  # 干扰粗算：2.4G 同/邻频（±4），5G 同频
  $chCount = @{}
  foreach ($a in $list) {
    $c = 0
    if ([int]::TryParse($a.Channel, [ref]$c)) {
      if ($c -le 14) { for ($x = [Math]::Max(1, $c - 4); $x -le [Math]::Min(13, $c + 4); $x++) { if (-not $chCount.ContainsKey($x)) { $chCount[$x] = 0 }; $chCount[$x]++ } }
      else { if (-not $chCount.ContainsKey($c)) { $chCount[$c] = 0 }; $chCount[$c]++ }
    }
  }
  $top = $chCount.GetEnumerator() | Sort-Object Value -Descending | Select-Object -First 5
  foreach ($t in $top) { Write-Output ("  interference channel=" + $t.Key + " overlapping_aps=" + $t.Value) }
  if ($cur.channel) {
    $curCh = 0
    if ([int]::TryParse($cur.channel, [ref]$curCh)) {
      if ($curCh -le 14) {
        $rec = if ($curCh -le 3) { 1 } elseif ($curCh -le 8) { 6 } else { 11 }
        Write-Output ("[wifi] 当前信道=" + $curCh + " 2.4G 建议在 1/6/11 中选干扰最少者；当前建议参考=" + $rec)
      }
    }
  }
  Write-Output '[wifi] 注意：不要用本技能读取已保存的 WiFi 密码；切换信道等变更需在 AC/路由器侧操作并先获授权。'
}

# =========================================================
# 11) camera —— 摄像头发现 / 指纹 / RTSP 快照（不执行固件升级）
# =========================================================
function Invoke-WsDiscovery([int]$waitSec = 5, [string]$unicastIp = '') {
  $soap = @'
<?xml version="1.0" encoding="UTF-8"?>
<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">
<e:Header><w:MessageID>uuid:8d1f2c00-0001-4000-8000-000000000001</w:MessageID><w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To><w:Action e:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>
<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>
'@
  $bytes = [System.Text.Encoding]::UTF8.GetBytes($soap)
  $udp = New-Object System.Net.Sockets.UdpClient
  $found = @{}
  try {
    $udp.EnableBroadcast = $true
    $udp.Client.SetSocketOption([System.Net.Sockets.SocketOptionLevel]::IP, [System.Net.Sockets.SocketOptionName]::MulticastTimeToLive, 4)
    $dests = @(
      (New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Parse('239.255.255.250'), 3702)),
      (New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Broadcast, 3702))
    )
    if ($unicastIp -match '^\d{1,3}(?:\.\d{1,3}){3}$') { $dests += (New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Parse($unicastIp), 3702)) }
    $t0 = Get-Date
    $sent = 0
    foreach ($dst in $dests) { try { [void]$udp.Send($bytes, $bytes.Length, $dst); $sent++ } catch {} }
    $udp.Client.ReceiveTimeout = 500
    $deadline = (Get-Date).AddSeconds($waitSec)
    $rounds = 1
    while ((Get-Date) -lt $deadline) {
      if ($rounds -lt 3 -and ((Get-Date) - $t0).TotalMilliseconds -gt ($rounds * 1500)) {
        $rounds++
        foreach ($dst in $dests) { try { [void]$udp.Send($bytes, $bytes.Length, $dst) } catch {} }
      }
      $remote = New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Any, 0)
      try { $data = $udp.Receive([ref]$remote) } catch { continue }
      try { $text = [System.Text.Encoding]::UTF8.GetString($data) } catch { continue }
      $ip = $remote.Address.ToString()
      if (-not $found.ContainsKey($ip)) {
        $name = ''
        $m = [regex]::Match($text, 'onvif://www\.onvif\.org/name/([^<\s]+)')
        if ($m.Success) { $name = [System.Uri]::UnescapeDataString($m.Groups[1].Value) }
        $hw = ''
        $m2 = [regex]::Match($text, 'onvif://www\.onvif\.org/hardware/([^<\s]+)')
        if ($m2.Success) { $hw = [System.Uri]::UnescapeDataString($m2.Groups[1].Value) }
        $xaddr = ''
        $m3 = [regex]::Match($text, '<[^>]*XAddrs[^>]*>([^<]+)<')
        if ($m3.Success) { $xaddr = ($m3.Groups[1].Value -split '\s+')[0] }
        $found[$ip] = [pscustomobject]@{ Ip = $ip; Name = $name; Hardware = $hw; XAddr = $xaddr; Raw = $text }
      }
    }
  } finally { try { $udp.Close() } catch {} }
  return $found
}

function Get-CameraHttpInfo([string]$ip, [int]$timeoutMs = 800, [int]$portExtra = 0, [int[]]$portList = @(80, 443, 8080)) {
  $out = [ordered]@{ server = ''; auth = ''; body_head = ''; text = '' }
  $ports = @($portList)
  if ($portExtra -gt 0) { $ports = @($portExtra) + $ports }
  foreach ($port in $ports) {
    $tc = New-Object System.Net.Sockets.TcpClient
    try {
      $ar = $tc.BeginConnect($ip, $port, $null, $null)
      if (-not $ar.AsyncWaitHandle.WaitOne($timeoutMs, $false)) { continue }
      try { $tc.EndConnect($ar) } catch { continue }
      $ns = $tc.GetStream(); $ns.ReadTimeout = $timeoutMs; $ns.WriteTimeout = $timeoutMs
      $req = "GET / HTTP/1.1`r`nHost: $ip`r`nUser-Agent: NetOpsToolbox`r`nConnection: close`r`n`r`n"
      $rb = [System.Text.Encoding]::ASCII.GetBytes($req); $ns.Write($rb, 0, $rb.Length)
      $buf = New-Object byte[] 4096; $sb = New-Object System.Text.StringBuilder; $total = 0
      while ($total -lt 4096) {
        $n = 0
        try { $n = $ns.Read($buf, 0, 4096 - $total) } catch { break }
        if ($n -le 0) { break }
        [void]$sb.Append([System.Text.Encoding]::ASCII.GetString($buf, 0, $n)); $total += $n
        if ($total -ge 512 -and $sb.ToString() -match "\r\n\r\n") { if ($total -ge 1536) { break } }
      }
      $text = $sb.ToString()
      $out.text += $text
      $ms = [regex]::Match($text, '(?im)^Server\s*:\s*(.+)$'); if ($ms.Success) { $out.server += ' ' + $ms.Groups[1].Value.Trim() }
      $ma = [regex]::Match($text, '(?im)^WWW-Authenticate\s*:\s*(.+)$'); if ($ma.Success) { $out.auth += ' ' + $ma.Groups[1].Value.Trim() }
      if ($text -match "\r\n\r\n([\s\S]{0,600})") { $out.body_head += ' ' + $Matches[1] }
      break
    } catch { } finally { try { $tc.Close() } catch {} }
  }
  return $out
}

function Get-CameraRtspInfo([string]$ip, [int]$timeoutMs = 800) {
  $text = ''
  $tc = New-Object System.Net.Sockets.TcpClient
  try {
    $ar = $tc.BeginConnect($ip, 554, $null, $null)
    if (-not $ar.AsyncWaitHandle.WaitOne($timeoutMs, $false)) { return '' }
    try { $tc.EndConnect($ar) } catch { return '' }
    $ns = $tc.GetStream(); $ns.ReadTimeout = $timeoutMs; $ns.WriteTimeout = $timeoutMs
    $req = "OPTIONS rtsp://" + $ip + ":554/ RTSP/1.0`r`nCSeq: 1`r`nUser-Agent: NetOpsToolbox`r`n`r`n"
    $rb = [System.Text.Encoding]::ASCII.GetBytes($req); $ns.Write($rb, 0, $rb.Length)
    $buf = New-Object byte[] 2048; $n = 0
    try { $n = $ns.Read($buf, 0, 2048) } catch { }
    if ($n -gt 0) { $text = [System.Text.Encoding]::ASCII.GetString($buf, 0, $n) }
  } catch { } finally { try { $tc.Close() } catch {} }
  return $text
}

function Get-CameraBrand([string]$text) {
  $t = '' + $text
  $l = $t.ToLower()
  if ($l -match 'hikvision|hik-?vision|dvrdvs|app-webs|dnvrs') { return 'Hikvision(海康)' }
  if ($l -match 'uniview|unv\b') { return 'Uniview(宇视)' }
  if ($l -match 'dahua|dh-|dvrip|dhhttpd') { return 'Dahua(大华)' }
  if ($l -match 'onvif') { return 'ONVIF' }
  if ($l -match 'tp-?link') { return 'TP-Link' }
  if ($l -match 'axis') { return 'Axis' }
  if ($l -match 'vstarcam|yi\b') { return 'YI/VSTARCAM' }
  return 'unknown'
}

function Get-OnvifDeviceInfo([string]$xaddr, [string]$user, [string]$pass) {
  try {
    $raw = New-Object byte[] 16
    (New-Object System.Random).NextBytes($raw)
    $nonceB64 = [Convert]::ToBase64String($raw)
    $created = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    $sha = [System.Security.Cryptography.SHA1]::Create()
    $t1 = New-Object System.Collections.Generic.List[byte]
    $t1.AddRange([byte[]][Text.Encoding]::UTF8.GetBytes($pass))
    $t1.AddRange([byte[]][Text.Encoding]::ASCII.GetBytes($created))
    $t1.AddRange([byte[]]$raw)
    $d1b64 = [Convert]::ToBase64String($sha.ComputeHash($t1.ToArray()))
    $t2 = New-Object System.Collections.Generic.List[byte]
    $t2.AddRange([byte[]][Text.Encoding]::UTF8.GetBytes($d1b64))
    $t2.AddRange([byte[]][Text.Encoding]::ASCII.GetBytes($created))
    $t2.AddRange([byte[]]$raw)
    $d2b64 = [Convert]::ToBase64String($sha.ComputeHash($t2.ToArray()))
    $xuser = [System.Security.SecurityElement]::Escape($user)
    $body = '<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Header><Security s:mustUnderstand="1" xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd"><UsernameToken><Username>' + $xuser + '</Username><Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">' + $d2b64 + '</Password><Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">' + $nonceB64 + '</Nonce><Created>' + $created + '</Created></UsernameToken></Security></s:Header><s:Body><GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/></s:Body></s:Envelope>'
    $resp = Invoke-WebRequest -Uri $xaddr -Method Post -Body ([Text.Encoding]::UTF8.GetBytes($body)) -ContentType 'application/soap+xml; charset=utf-8' -UseBasicParsing -TimeoutSec 6
    $s = [string]$resp.Content
    $out = @()
    foreach ($n in @('Manufacturer','Model','FirmwareVersion','SerialNumber','HardwareId')) {
      $m = [regex]::Match($s, '<(?:[A-Za-z0-9]+:)?' + $n + '>([^<]*)<')
      if ($m.Success) { $out += ($n + '=' + $m.Groups[1].Value) }
    }
    return ($out -join ' ')
  } catch { return '' }
}

function New-WsseEnvelope([string]$user, [string]$pass, [string]$bodyXml) {
  $raw = New-Object byte[] 16
  (New-Object System.Random).NextBytes($raw)
  $nonceB64 = [Convert]::ToBase64String($raw)
  $created = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
  $sha = [System.Security.Cryptography.SHA1]::Create()
  $t1 = New-Object System.Collections.Generic.List[byte]
  $t1.AddRange([Text.Encoding]::UTF8.GetBytes($pass)); $t1.AddRange([Text.Encoding]::ASCII.GetBytes($created)); $t1.AddRange([byte[]]$raw)
  $d1b64 = [Convert]::ToBase64String($sha.ComputeHash($t1.ToArray()))
  $t2 = New-Object System.Collections.Generic.List[byte]
  $t2.AddRange([Text.Encoding]::UTF8.GetBytes($d1b64)); $t2.AddRange([Text.Encoding]::ASCII.GetBytes($created)); $t2.AddRange([byte[]]$raw)
  $d2b64 = [Convert]::ToBase64String($sha.ComputeHash($t2.ToArray()))
  $xuser = [System.Security.SecurityElement]::Escape($user)
  return '<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Header><Security s:mustUnderstand="1" xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd"><UsernameToken><Username>' + $xuser + '</Username><Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">' + $d2b64 + '</Password><Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">' + $nonceB64 + '</Nonce><Created>' + $created + '</Created></UsernameToken></Security></s:Header><s:Body>' + $bodyXml + '</s:Body></s:Envelope>'
}

function Invoke-OnvifSoap([string]$xaddr, [string]$user, [string]$pass, [string]$bodyXml, [int]$timeoutSec = 10) {
  try {
    $envp = New-WsseEnvelope $user $pass $bodyXml
    $resp = Invoke-WebRequest -Uri $xaddr -Method Post -Body ([Text.Encoding]::UTF8.GetBytes($envp)) -ContentType 'application/soap+xml; charset=utf-8' -UseBasicParsing -TimeoutSec $timeoutSec
    return [string]$resp.Content
  } catch {
    $msg = $_.Exception.Message
    try { if ($_.Exception.Response) { $sr = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream()); $msg += ' | ' + $sr.ReadToEnd() } } catch {}
    return ('ERR:' + $msg)
  }
}

function Get-OnvifXAddr([string]$xaddr, [string]$user, [string]$pass, [string]$kind) {
  $r = Invoke-OnvifSoap $xaddr $user $pass '<GetServices xmlns="http://www.onvif.org/ver10/device/wsdl"><IncludeCapability>false</IncludeCapability></GetServices>'
  if ($r -like 'ERR:*') { return '' }
  foreach ($m in [regex]::Matches($r, '<(?:[A-Za-z0-9]+:)?Service>([\s\S]*?)</(?:[A-Za-z0-9]+:)?Service>')) {
    $blk = $m.Groups[1].Value
    $ns = [regex]::Match($blk, '<(?:[A-Za-z0-9]+:)?Namespace>([^<]+)<').Groups[1].Value
    $xa = [regex]::Match($blk, '<(?:[A-Za-z0-9]+:)?XAddr>([^<]+)<').Groups[1].Value
    if ($kind -eq 'ptz' -and $ns -match 'ptz') { return $xa }
    if ($kind -eq 'media' -and $ns -match 'media') { return $xa }
  }
  return ''
}

function Invoke-CameraAction {
  $authParts = @()
  if ($Auth) { $authParts = @($Auth -split ':', 2) }
  $imgUser = ''; $imgPass = ''
  if ($authParts.Count -eq 2) { $imgUser = $authParts[0]; $imgPass = $authParts[1] }

  $uc = ''
  if ($Target -and $Target -match '^\d{1,3}(?:\.\d{1,3}){3}$') { $uc = $Target }
  $found = Invoke-WsDiscovery 5 $uc
  $ips = @()
  foreach ($k in $found.Keys) { $ips += $k }
  if ($Target) {
    foreach ($t in (Expand-IPv4Target $Target)) { if ($ips -notcontains $t) { $ips += $t } }
  }
  if ($ips.Count -eq 0) { Write-Output '[camera] 未发现目标设备：请确保与摄像头同网段/开启 ONVIF，或用 Target 指定设备 IP'; return }

  # ---------- 改密 ----------
  if ($ChangePassword) {
    if (-not $ConfirmChangePassword) {
      Write-Output ("[camera] 已拒绝改密（预演）：将把 " + $ips.Count + " 台设备的口令改为新口令（不可回退）。确认后加 -ConfirmChangePassword 重跑；请先备份配置并逐台确认。")
      return
    }
    if ($authParts.Count -lt 2) { Write-Output '[camera] 改密需要 -Auth 旧用户名:旧密码，例如 -Auth admin:oldpass'; return }
    Write-Output ("[camera] ACTION change_password targets=" + $ips.Count + " (ONVIF SetUser，失败时海康 ISAPI 回退；逐台执行)")
    foreach ($ip in $ips) {
      $xa = ''; if ($found.ContainsKey($ip) -and $found[$ip].XAddr) { $xa = $found[$ip].XAddr }; if (-not $xa) { $xa = "http://$ip/onvif/device_service" }
      $ok = $false; $detail = ''
      $usersResp = Invoke-OnvifSoap $xa $imgUser $imgPass '<GetUsers xmlns="http://www.onvif.org/ver10/device/wsdl"/>'
      $level = ''
      if ($usersResp -like 'ERR:*') { $detail = $usersResp }
      else {
        foreach ($m in [regex]::Matches($usersResp, '<(?:[A-Za-z0-9]+:)?User>([\s\S]*?)</(?:[A-Za-z0-9]+:)?User>')) {
          $blk = $m.Groups[1].Value
          $un = [regex]::Match($blk, '<(?:[A-Za-z0-9]+:)?Username>([^<]*)<').Groups[1].Value
          if ($un -ieq $imgUser) { $level = [regex]::Match($blk, '<(?:[A-Za-z0-9]+:)?UserLevel>([^<]*)<').Groups[1].Value }
        }
        if (-not $level) { $level = 'Administrator' }
        $hadUser = ($level -ne 'Administrator' -or $usersResp -match 'Username')
        $body = '<SetUser xmlns="http://www.onvif.org/ver10/device/wsdl"><User><Username>' + [System.Security.SecurityElement]::Escape($imgUser) + '</Username><Password>' + [System.Security.SecurityElement]::Escape($ChangePassword) + '</Password><UserLevel>' + [System.Security.SecurityElement]::Escape($level) + '</UserLevel></User></SetUser>'
        $sr = Invoke-OnvifSoap $xa $imgUser $imgPass $body
        if (-not ($sr -like 'ERR:*') -and $sr -notmatch 'Fault') {
          $ok = $true; $detail = 'onvif_setuser'
          if (-not $hadUser) { $detail = 'onvif_setuser_unverified(GetUsers未返回用户，设备可能不校验ONVIF账号，改密可能未生效，务必用新口令验证)' }
        }
        else { $detail = 'onvif_failed ' + $(if ($sr -like 'ERR:*' -and $sr.Length -gt 160) { $sr.Substring(0, 160) } elseif ($sr -match 'Fault') { 'soap_fault' } else { '' }) }
      }
      if (-not $ok) {
        try {
          $sec = ConvertTo-SecureString $imgPass -AsPlainText -Force
          $cred = New-Object System.Management.Automation.PSCredential($imgUser, $sec)
          $u = "http://$ip/ISAPI/Security/users/1"
          $resp = Invoke-WebRequest -Uri $u -Method Get -Credential $cred -UseBasicParsing -TimeoutSec 6
          [xml]$ux = [string]$resp.Content
          $pwNode = $ux.SelectSingleNode("//*[local-name()='password']")
          if ($pwNode) {
            $pwNode.InnerText = $ChangePassword
            $r2 = Invoke-WebRequest -Uri $u -Method Put -Body ([Text.Encoding]::UTF8.GetBytes($ux.OuterXml)) -ContentType 'application/xml' -Credential $cred -UseBasicParsing -TimeoutSec 8
            if ($r2.StatusCode -ge 200 -and $r2.StatusCode -lt 300) { $ok = $true; $detail = $detail + ' | hikvision_isapi_setuser_ok' }
          } else { $detail = $detail + ' | isapi: password node not found' }
        } catch { $detail = $detail + ' | isapi: ' + $_.Exception.Message }
      }
      Write-Output ("  change_password ip={0} ok={1} detail={2}" -f $ip, $ok, $detail)
    }
    Write-Output '[camera] 改密完成；若 ok=False 请用厂商工具/本地控制台处理，勿反复重试造成账号锁定。'
    return
  }

  # ---------- 操控 ----------
  if ($Control) {
    $ctrl = $Control.ToLower()
    if (-not $ConfirmControl) {
      Write-Output ("[camera] 已拒绝操控（预演）：control=" + $ctrl + " targets=" + $ips.Count + "。确认授权后加 -ConfirmControl 重跑（reboot/ptz/api 会改变设备状态或中断业务）。")
      return
    }
    if ($ctrl -ne 'api' -and $authParts.Count -lt 2) { Write-Output '[camera] 操控需要 -Auth 用户名:密码'; return }
    Write-Output ("[camera] ACTION control=" + $ctrl + " targets=" + $ips.Count + " (逐台执行)")
    foreach ($ip in $ips) {
      $xa = ''; if ($found.ContainsKey($ip) -and $found[$ip].XAddr) { $xa = $found[$ip].XAddr }; if (-not $xa) { $xa = "http://$ip/onvif/device_service" }
      if ($ctrl -eq 'reboot') {
        $resp = Invoke-OnvifSoap $xa $imgUser $imgPass '<SystemReboot xmlns="http://www.onvif.org/ver10/device/wsdl"/>'
        $ok = (-not ($resp -like 'ERR:*')) -and ($resp -notmatch 'Fault')
        $d = 'onvif_system_reboot'; if ($resp -like 'ERR:*') { $d = $resp.Substring(0, [Math]::Min(160, $resp.Length)) }
        Write-Output ("  control_reboot ip={0} ok={1} detail={2}" -f $ip, $ok, $d)
      }
      elseif ($ctrl -eq 'ptz') {
        $ptzXa = Get-OnvifXAddr $xa $imgUser $imgPass 'ptz'
        if (-not $ptzXa) { $ptzXa = "http://$ip/onvif/PTZ" }
        $mediaXa = Get-OnvifXAddr $xa $imgUser $imgPass 'media'
        $token = ''
        if ($mediaXa) {
          $pr = Invoke-OnvifSoap $mediaXa $imgUser $imgPass '<GetProfiles xmlns="http://www.onvif.org/ver10/media/wsdl"/>'
          if ($pr -notlike 'ERR:*') { $mm = [regex]::Match($pr, '<(?:[A-Za-z0-9]+:)?Profiles[^>]*token="([^"]+)"'); if ($mm.Success) { $token = $mm.Groups[1].Value } }
        }
        if (-not $token) { $token = 'Profile_1' }
        $pvx = 0.0; $pvy = 0.0; $pvz = 0.0; $ms = 1000
        $volt = ('' + $Ptz).Trim().ToLower()
        $validPtz = $true
        if ($volt -eq 'left') { $pvx = -0.5 } elseif ($volt -eq 'right') { $pvx = 0.5 } elseif ($volt -eq 'up') { $pvy = 0.5 } elseif ($volt -eq 'down') { $pvy = -0.5 } elseif ($volt -match '^zoom-?in$') { $pvz = 0.3 } elseif ($volt -match '^zoom-?out$') { $pvz = -0.3 } elseif ($volt -eq 'stop') { } elseif ($volt -match '^(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?)(?:,(\d+))?$') { $pvx = [double]$Matches[1]; $pvy = [double]$Matches[2]; $pvz = [double]$Matches[3]; if ($Matches[4]) { $ms = [Math]::Max(100, [Math]::Min(30000, [int]$Matches[4])) } } else { $validPtz = $false }
        if (-not $validPtz) { Write-Output '[camera] -Ptz 取值: left|right|up|down|zoom-in|zoom-out|stop 或 "x,y,z,毫秒"（x/y/z 取 -1..1，毫秒 100-30000）'; return }
        $pbody = '<ContinuousMove xmlns="http://www.onvif.org/ver20/ptz/wsdl"><ProfileToken>' + [System.Security.SecurityElement]::Escape($token) + '</ProfileToken><Velocity><PanTilt x="' + $pvx + '" y="' + $pvy + '" xmlns="http://www.onvif.org/ver10/schema"/><Zoom x="' + $pvz + '" y="0" xmlns="http://www.onvif.org/ver10/schema"/></Velocity><Timeout>PT' + $ms + 'S</Timeout></ContinuousMove>'
        $resp = Invoke-OnvifSoap $ptzXa $imgUser $imgPass $pbody
        $ok = (-not ($resp -like 'ERR:*')) -and ($resp -notmatch 'Fault')
        $d = 'onvif_continuous_move ' + $volt; if ($resp -like 'ERR:*') { $d = $resp.Substring(0, [Math]::Min(160, $resp.Length)) } elseif ($resp -match 'Fault') { $d = 'soap_fault' }
        Write-Output ("  control_ptz ip={0} token={1} ok={2} detail={3}" -f $ip, $token, $ok, $d)
      }
      elseif ($ctrl -eq 'api') {
        if (-not $ApiPath) { Write-Output '[camera] -Control api 需要 -ApiPath（/ISAPI/... 或完整 URL）'; return }
        $url = ''
        if ($ApiPath -match '^https?://') { $url = $ApiPath } elseif ($ApiPath.StartsWith('/')) { $url = "http://$ip" + $ApiPath } else { $url = "http://$ip/" + $ApiPath }
        $params = @{ Uri = $url; Method = $ApiMethod.ToUpper(); UseBasicParsing = $true; TimeoutSec = 20 }
        if ($authParts.Count -ge 2) { $params.Credential = New-Object System.Management.Automation.PSCredential($imgUser, (ConvertTo-SecureString $imgPass -AsPlainText -Force)) }
        if ($ApiBody) { $params.Body = [Text.Encoding]::UTF8.GetBytes($ApiBody); $params.ContentType = 'application/xml' }
        try {
          $r = Invoke-WebRequest @params
          $txt = [string]$r.Content; if ($txt.Length -gt 240) { $txt = $txt.Substring(0, 240) }
          Write-Output ("  control_api ip={0} url={1} status={2} body={3}" -f $ip, $url, $r.StatusCode, ($txt -replace '[\r\n]+', ' '))
        } catch { Write-Output ("  control_api ip={0} url={1} ok=False detail={2}" -f $ip, $url, $_.Exception.Message) }
      }
      else { Write-Output ("  control ip=" + $ip + " 未支持的 control=" + $ctrl + "（支持 reboot|ptz|api）") }
    }
    return
  }

  # ---------- 批量固件升级 ----------
  if ($Upgrade) {
    if (-not $Firmware -or -not (Test-Path -LiteralPath $Firmware)) { Write-Output '[camera] 升级需要 -Firmware <固件文件路径>（配合 -Auth、Target，且需 -ConfirmUpgrade 显式确认）'; return }
    $fi = Get-Item -LiteralPath $Firmware
    $hash = (Get-FileHash -LiteralPath $Firmware -Algorithm SHA256).Hash
    if (-not $ConfirmUpgrade) {
      Write-Output ("[camera] 已拒绝批量升级（预演）：firmware=" + $fi.Name + " size=" + $fi.Length + " sha256=" + $hash + " targets=" + $ips.Count + " -> 确认型号/固件匹配、逐台授权并备份配置后，加 -ConfirmUpgrade 执行；固件不匹配可能变砖。")
      return
    }
    if ($authParts.Count -lt 2) { Write-Output '[camera] 升级需要 -Auth 用户名:密码'; return }
    Write-Output ("[camera] ACTION batch_upgrade targets=" + $ips.Count + " firmware=" + $fi.Name + " sha256=" + $hash + " (串行；仅自动适配海康 ISAPI PUT /ISAPI/System/updateFirmware，其他品牌标 unsupported)")
    foreach ($ip in $ips) {
      $bg = '' + $Brand
      if ($bg.ToLower() -eq 'auto') {
        $h1 = Get-CameraHttpInfo $ip; $r1 = Get-CameraRtspInfo $ip
        $bg = Get-CameraBrand (('' + $h1.text) + ' ' + $r1)
      }
      if ($bg -notmatch 'Hikvision') { Write-Output ("  upgrade ip=" + $ip + " brand=" + $bg + " result=skipped_unsupported (本 CLI 仅适配海康 ISAPI 固件上传；大华/宇视请用厂商工具或 V9.2 页面)"); continue }
      try {
        $sec = ConvertTo-SecureString $imgPass -AsPlainText -Force
        $cred = New-Object System.Management.Automation.PSCredential($imgUser, $sec)
        $r = Invoke-WebRequest -Uri ("http://$ip/ISAPI/System/updateFirmware") -Method Put -InFile $Firmware -ContentType 'application/octet-stream' -Credential $cred -UseBasicParsing -TimeoutSec 600
        Write-Output ("  upgrade ip=" + $ip + " brand=Hikvision status=" + $r.StatusCode + " result=submitted (设备将自行升级/重启，切勿断电；等待 3-10 分钟后用 camera 复测固件版本)")
      } catch { Write-Output ("  upgrade ip=" + $ip + " brand=Hikvision result=failed " + $_.Exception.Message) }
      Start-Sleep -Seconds 2
    }
    return
  }
}

function Test-TcpPortBatch([object[]]$pairs, [int]$timeoutMs = 600, [int]$concurrency = 50) {
  $openMap = @{}
  $limit = [Math]::Max(1, [Math]::Min(256, $concurrency))
  for ($offset = 0; $offset -lt $pairs.Count; $offset += $limit) {
    $jobs = @(); $end = [Math]::Min($offset + $limit, $pairs.Count)
    for ($i = $offset; $i -lt $end; $i++) {
      $tc = New-Object System.Net.Sockets.TcpClient
      try {
        $ar = $tc.BeginConnect($pairs[$i].Ip, $pairs[$i].Port, $null, $null)
        $jobs += [pscustomobject]@{ Client = $tc; Async = $ar; Key = $pairs[$i].Key }
      } catch { try { $tc.Close() } catch {} }
    }
    foreach ($j in $jobs) {
      try {
        if ($j.Async.AsyncWaitHandle.WaitOne($timeoutMs, $false)) {
          try { $j.Client.EndConnect($j.Async); $openMap[$j.Key] = $true } catch {}
        }
      } catch {} finally {
        try { $j.Async.AsyncWaitHandle.Close() } catch {}
        try { $j.Client.Close() } catch {}
      }
    }
  }
  return $openMap
}

function Invoke-CameraScan {
  if ($ChangePassword -or $Control -or $Upgrade) { Invoke-CameraAction; return }
  $uc = ''
  if ($Target -and $Target -match '^\d{1,3}(?:\.\d{1,3}){3}$') { $uc = $Target }
  $found = Invoke-WsDiscovery 5 $uc
  Write-Output ("[camera] onvif_ws_discovery_found=" + $found.Count + ' (ONVIF WS-Discovery + 端口/HTTP/RTSP 指纹，只读)')
  $ips = @()
  foreach ($k in $found.Keys) {
    $r = $found[$k]
    Write-Output ("  discovered ip={0} name={1} hardware={2} xaddr={3}" -f $r.Ip, $r.Name, $r.Hardware, $r.XAddr)
    $ips += $r.Ip
  }
  if ($Target) {
    $tlist = Expand-IPv4Target $Target
    foreach ($t in $tlist) { if (($ips -notcontains $t)) { $ips += $t } }
  }
  if ($ips.Count -eq 0) { Write-Output '[camera] 未发现 ONVIF 设备；若摄像头不在同一二层/未开 ONVIF，可用 -Target CIDR 指定范围做端口+指纹探测'; return }
  Write-Output ("[camera] targets=" + $ips.Count + " concurrency=" + $scanConcurrency + " timeout_ms=" + $scanTimeout + " ports=" + ($portList -join ','))
  $portMap = @{}; $pairs = @()
  foreach ($ip in $ips) {
    $xp = 0
    if ($found.ContainsKey($ip) -and $found[$ip].XAddr -and ($found[$ip].XAddr -match ':(\d+)/')) { $xp = [int]$Matches[1] }
    $candPorts = @($portList)
    if ($xp -gt 0 -and $candPorts -notcontains $xp) { $candPorts += $xp }
    $portMap[$ip] = $candPorts
    foreach ($p in $candPorts) { $pairs += [pscustomobject]@{ Ip = $ip; Port = $p; Key = ($ip + ':' + $p) } }
  }
  $openMap = Test-TcpPortBatch $pairs $scanTimeout $scanConcurrency
  foreach ($ip in $ips) {
    $xp = 0
    if ($found.ContainsKey($ip) -and $found[$ip].XAddr -and ($found[$ip].XAddr -match ':(\d+)/')) { $xp = [int]$Matches[1] }
    $open = @()
    foreach ($p in $portMap[$ip]) { if ($openMap.ContainsKey($ip + ':' + $p)) { $open += $p } }
    $httpPorts = @($open | Where-Object { $_ -ne 554 -and $_ -ne 3702 })
    if ($httpPorts.Count -eq 0) { $httpPorts = @($portMap[$ip] | Where-Object { $_ -ne 554 -and $_ -ne 3702 }) }
    $http = if ($httpPorts.Count -gt 0) { Get-CameraHttpInfo $ip $scanTimeout $xp $httpPorts } else { [ordered]@{ server = ''; auth = ''; body_head = ''; text = '' } }
    $rtspText = Get-CameraRtspInfo $ip $scanTimeout
    $allText = ('' + $http.text) + ' ' + $rtspText
    $brandGuess = Get-CameraBrand $allText
    $srv = ''; if ($http.server) { $srv = $http.server.Trim() }
    $httpAuth = ''; if ($http.auth) { $httpAuth = $http.auth.Trim() }
    $rserver = ''
    $mr = [regex]::Match($rtspText, '(?im)^Server\s*:\s*(.+)$'); if ($mr.Success) { $rserver = $mr.Groups[1].Value.Trim() }
    $rauth = ''
    $mr2 = [regex]::Match($rtspText, '(?im)^WWW-Authenticate\s*:\s*(.+)$'); if ($mr2.Success) { $rauth = $mr2.Groups[1].Value.Trim() }
    Write-Output ("  candidate ip={0,-15} open_ports=[{1}] http_server='{2}' http_auth='{3}' rtsp_server='{4}' rtsp_auth='{5}' brand_guess={6}" -f $ip, ($open -join ','), $srv, $httpAuth, $rserver, $rauth, $brandGuess)
    if ($Auth) {
      $xaddr = ''
      if ($found.ContainsKey($ip) -and $found[$ip].XAddr) { $xaddr = $found[$ip].XAddr }
      if (-not $xaddr) { $xaddr = "http://$ip/onvif/device_service" }
      $parts = $Auth -split ':', 2
      if ($parts.Count -eq 2) {
        $info = Get-OnvifDeviceInfo $xaddr $parts[0] $parts[1]
        if ($info) { Write-Output ("  onvif_auth ip=$ip " + $info) } else { Write-Output ("  onvif_auth ip=$ip failed (认证失败/ONVIF 未开放) ") }
      }
    }
  }
  if ($Rtsp) {
    $ff = $null
    $c = Get-Command ffmpeg -ErrorAction SilentlyContinue
    if ($c) { $ff = $c.Source }
    if (-not $ff -and (Test-Path 'C:\Program Files\网络测试工具箱\ffmpeg.exe')) { $ff = 'C:\Program Files\网络测试工具箱\ffmpeg.exe' }
    if (-not $ff) { Write-FFmpegHint; return }
    if (-not $Out) { $Out = Join-Path $env:TEMP ('cam_snapshot_' + (Get-Date -Format 'yyyyMMdd_HHmmss') + '.jpg') }
    $args = @('-hide_banner', '-loglevel', 'error', '-rtsp_transport', 'tcp', '-y', '-i', $Rtsp, '-frames:v', '1', '-q:v', '2', $Out)
    $proc = Start-Process -FilePath $ff -ArgumentList $args -PassThru -WindowStyle Hidden
    if (-not $proc.WaitForExit(15000)) { try { $proc.Kill() } catch {}; Write-Output '[camera] RTSP 快照超时（15s），请检查地址/账号/网络' }
    else {
      if (Test-Path -LiteralPath $Out) { Write-Output ('[camera] snapshot_saved=' + $Out) }
      else { Write-Output '[camera] 快照未生成（鉴权失败或 RTSP 不可达）' }
    }
    Write-Output '[camera] 实时预览请用 网络测试工具箱 V9.2 摄像头页面（内置 FFmpeg 解码渲染）；操控/改密/批量升级需逐台授权。'
  }
}

# =========================================================
# help & dispatch
# =========================================================
function Show-Help {
  Write-Output '网络维护常用工具箱 (0-10) —— 本机只读诊断脚本'
  Write-Output '用法: powershell -ExecutionPolicy Bypass -File netops.ps1 <命令> [Target] [参数]'
  Write-Output ''
  Write-Output '  0) scan     [CIDR|IP列表] [-Ports 80,443,554,8000]      Ping 存活 + ARP/MAC/OUI + TCP 端口'
  Write-Output '  1) ping     <host> [-Count 20] [-IntervalMs 1000] [-TimeoutMs 1000] [-Tcp 443]   丢包/时延/抖动；-Tcp 为 TCP 端口 ping'
  Write-Output '      mtu      <host|ip>                                DF 二分探测路径 MTU（对齐 V9.2 mtu_test）'
  Write-Output '      mac      <MAC/OUI>                                 离线 OUI 厂商查询（对齐 V9.2 mac_lookup）'
  Write-Output '  2) trace    <host|ip> [-MaxHops 20] [-Geo]              路由追踪；-Geo 在线查归属地'
  Write-Output '  3) loop     [-Duration 6]                              环路检测：Npcap 抓包（广播/组播/STP/重复帧）+ 网卡计数'
  Write-Output '  4) conflict [CIDR|IP列表]                              IP 冲突（SendARP+Ping 交叉）'
  Write-Output '  5) dhcp                                                DHCP Discover 收集 Offer（Npcap 抓包，找私接 DHCP）'
  Write-Output '  6) speed    [-Server iperf3对端] [-Duration 8] [-Streams 4]  公网（国内镜像 CDN）或内网打流（iperf3→内置 lanserver）'
  Write-Output '      speed -UploadUrl <国内可写URL>                        可选：测上传（POST 1MB）；-SpeedUrl <URL> 可自定义下载节点'
  Write-Output '      lanprobe <对端IP> [-LanPort 9527]                       探测对端是否已跑服务端（配合内网测速前确认）'
  Write-Output '  7) session  [host:port] [-ConfirmLoad] [-Concurrency 50] [-Duration 10] [-Rate 20]  默认只统计本机会话'
  Write-Output '      session -RandomPool [-Step 10] [-MaxConnections 10000] [-TotalSeconds 300]  随机公网池探测（默认上限 10000，总时长可 -TotalSeconds 调）'
  Write-Output '  8) port     [-Wait 35]                                Npcap 抓 LLDP/CDP 邻居 + 交换机查询命令'
  Write-Output '  9) wifi                                               WiFi 扫描解析（SSID/BSSID/信号/信道/干扰）'
  Write-Output ' 10) camera   [CIDR] [-Auth user:pass] [-Rtsp rtsp://...] [-Out x.jpg]   ONVIF 发现 + 指纹 + 认证信息 + RTSP 快照'
  Write-Output '      camera 写操作（高风险，均默认预演，需二次确认参数）：'
  Write-Output '      camera <IP> -Auth user:old -ChangePassword newpass -ConfirmChangePassword   改密（ONVIF SetUser/海康 ISAPI）'
  Write-Output '      camera <IP> -Auth user:pass -Control reboot|ptz|api -ConfirmControl [-Ptz left|right|up|down|zoom-in|zoom-out|stop|x,y,z,ms] [-ApiPath /ISAPI/... -ApiMethod PUT -ApiBody xml]'
  Write-Output '      camera <CIDR> -Auth user:pass -Upgrade -Firmware fw.bin -ConfirmUpgrade [-Brand hikvision]   批量固件升级（仅海康 ISAPI）'
  Write-Output '  *) check    依赖自检（Npcap / ffmpeg / iperf3 / oui.txt）；缺 Npcap 时自动显示安装步骤'
  Write-Output ''
  Write-Output '安全红线：session -ConfirmLoad 为压力测试；摄像头改密/操控/批量升级均需用户逐台授权，分别加 -ConfirmChangePassword / -ConfirmControl / -ConfirmUpgrade 才会执行。'
}

try {
  $act = if ($Action) { $Action.ToLower() } else { 'help' }
  switch ($act) {
    'scan'                 { Invoke-Scan }
    'ping'                 { Invoke-PingTest }
    'mtu'                  { Invoke-MtuTest }
    'mac'                  { Invoke-MacLookup }
    'trace'                { Invoke-Trace }
    'traceroute'           { Invoke-Trace }
    'loop'                 { Invoke-LoopCheck }
    'conflict'             { Invoke-ConflictCheck }
    'dhcp'                 { Invoke-DhcpCheck }
    'speed'                { if ($Server) { Invoke-Iperf3Speed } else { Invoke-CloudflareSpeed } }
    'lanserver'            { Invoke-LanServer }
    'lanprobe'             { Invoke-LanProbe }
    'session'              { if ($RandomPool) { Invoke-SessionRampRandom } elseif ($Target -or $ConfirmLoad -or ($Step -gt 0)) { Invoke-SessionLoad } else { Get-SessionStats } }
    'port'                 { Invoke-PortInfo }
    'wifi'                 { Invoke-WifiAnalyze }
    'camera'               { Invoke-CameraScan }
    'check'                { Invoke-Check }
    'doctor'               { Invoke-Check }
    default                { Show-Help }
  }
} catch {
  Write-Output ('ERROR: ' + $_.Exception.Message)
  exit 1
}