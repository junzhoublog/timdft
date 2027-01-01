package main

import (
	"fmt"
	"strings"

	"github.com/junzhoublog/timdft/backend/mcp"
)

// mcpLocalService 是 timdft_netops_localservice 的实现：启停内置本地服务。
// 只暴露 App 已有的 StartXxxServer/StopLocalServer，不新增网络行为。
func (a *App) mcpLocalService(in mcp.LocalServiceRequest) (string, error) {
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "stop":
		if strings.TrimSpace(in.ServerID) == "" {
			return "", fmt.Errorf("stop 需要 serverId（start 返回的 id）")
		}
		a.StopLocalServer(in.ServerID)
		return in.ServerID, nil
	case "", "start":
	default:
		return "", fmt.Errorf("action 仅支持 start | stop")
	}

	svc := strings.ToLower(strings.TrimSpace(in.Service))
	port := func(def int) int {
		if in.Port > 0 {
			return in.Port
		}
		return def
	}
	switch svc {
	case "http":
		return a.StartHTTPServer(in.RootDir, port(8080), in.ListDir, in.TimeoutSeconds)
	case "tftp":
		return a.StartTFTPServer(in.RootDir, port(69), in.BlockSize, in.TimeoutSeconds)
	case "syslog":
		return a.StartSyslogServer(port(514), in.Bind, in.TimeoutSeconds)
	case "dhcp":
		return a.StartDHCPServer(port(67), in.Bind, in.PoolStart, in.PoolEnd, in.Netmask, in.Gateway, in.DNS, in.LeaseSeconds, in.TimeoutSeconds)
	case "radius":
		return a.StartRADIUSServer(port(1812), in.Bind, in.Secret, in.Accounts, in.TimeoutSeconds)
	case "ftp":
		return a.StartFTPServer(in.RootDir, port(21), in.Username, in.Password, in.Anonymous, true, in.TimeoutSeconds)
	case "ssh":
		return a.StartSSHServer(in.RootDir, port(22), in.Username, in.Password, in.TimeoutSeconds)
	case "telnet":
		return a.StartTelnetServer(port(23), in.Password, in.TimeoutSeconds)
	case "nfs":
		return a.StartNFSServer(port(2049), in.TimeoutSeconds)
	case "s3":
		return a.StartS3Server(in.RootDir, port(9000), in.AccessKey, in.SecretKey, in.TimeoutSeconds)
	default:
		return "", fmt.Errorf("service 仅支持 http | tftp | syslog | dhcp | radius | ftp | ssh | telnet | nfs | s3")
	}
}

// mcpFirewall 是 timdft_netops_firewall 的实现：用已保存连接的凭据操作远端
// firewalld/ufw，不接收内联密码（connID 走连接配置）。
func (a *App) mcpFirewall(action, connID string) (any, error) {
	if strings.TrimSpace(connID) == "" {
		return nil, fmt.Errorf("connId 必填：已保存连接 id")
	}
	switch action {
	case "probe":
		return a.FirewallProbe(connID, "", "")
	case "list_rules":
		return a.FirewallListRules(connID, "", "")
	case "enable":
		return nil, a.FirewallSetEnabled(connID, "", "", true)
	case "disable":
		return nil, a.FirewallSetEnabled(connID, "", "", false)
	case "autostart_on":
		return nil, a.FirewallSetAutoStart(connID, "", "", true)
	case "autostart_off":
		return nil, a.FirewallSetAutoStart(connID, "", "", false)
	case "apply":
		return nil, a.FirewallApplyConfig(connID, "", "")
	default:
		return nil, fmt.Errorf("action 仅支持 probe | list_rules | enable | disable | autostart_on | autostart_off | apply")
	}
}
