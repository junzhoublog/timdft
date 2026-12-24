package netops

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PortResult is one scanned port.
type PortResult struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Service string `json:"service"`
	State   string `json:"state"`
}

var portServices = map[int]string{
	21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP", 53: "DNS", 80: "HTTP",
	110: "POP3", 135: "RPC", 139: "NetBIOS", 143: "IMAP", 443: "HTTPS",
	445: "SMB", 993: "IMAPS", 995: "POP3S", 1433: "MSSQL", 1521: "Oracle",
	3306: "MySQL", 3389: "RDP", 5432: "PostgreSQL", 554: "RTSP", 6379: "Redis",
	8000: "HTTP-Alt", 8080: "HTTP-Proxy", 8443: "HTTPS-Alt", 8888: "HTTP-Alt",
	9100: "Printer", 27017: "MongoDB",
}

// PortScan TCP-connects the given ports on host concurrently.
func (s *Service) PortScan(host string, portsCsv string, timeoutMs int) []PortResult {
	host = strings.TrimSpace(host)
	if timeoutMs <= 0 {
		timeoutMs = 1500
	}
	var ports []int
	if strings.TrimSpace(portsCsv) == "" {
		for p := range portServices {
			ports = append(ports, p)
		}
	} else {
		for _, tok := range strings.FieldsFunc(portsCsv, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
			if p, err := strconv.Atoi(strings.TrimSpace(tok)); err == nil && p > 0 && p < 65536 {
				ports = append(ports, p)
			}
		}
	}
	out := []PortResult{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 64)
	to := time.Duration(timeoutMs) * time.Millisecond
	for _, p := range ports {
		wg.Add(1)
		sem <- struct{}{}
		go func(p int) {
			defer wg.Done()
			defer func() { <-sem }()
			c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), to)
			st := "closed"
			if err == nil {
				c.Close()
				st = "open"
			}
			svc := portServices[p]
			if svc == "" {
				svc = fmt.Sprintf("port-%d", p)
			}
			mu.Lock()
			out = append(out, PortResult{Host: host, Port: p, Service: svc, State: st})
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	// sort by port
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Port < out[i].Port {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}