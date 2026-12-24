package netops

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// GeoInfo is the ownership/location (归属地) of an IP address.
type GeoInfo struct {
	IP      string  `json:"ip"`
	Label   string  `json:"label,omitempty"`
	Country string  `json:"country,omitempty"`
	Region  string  `json:"region,omitempty"`
	City    string  `json:"city,omitempty"`
	ISP     string  `json:"isp,omitempty"`
	AS      string  `json:"as,omitempty"`
	Org     string  `json:"org,omitempty"`
	Lat     float64 `json:"lat,omitempty"`
	Lon     float64 `json:"lon,omitempty"`
	Local   bool    `json:"local,omitempty"`
	Note    string  `json:"note,omitempty"`
}

var geoCache sync.Map // ip -> GeoInfo

// isLocalIP reports whether an address is private/loopback/link-local/CGNAT.
func isLocalIP(ip string) bool {
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	if p.IsLoopback() || p.IsPrivate() || p.IsLinkLocalUnicast() || p.IsUnspecified() {
		return true
	}
	if v4 := p.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true // carrier-grade NAT
	}
	return false
}

// Geo resolves 归属地 for one IP. Local addresses are labelled without any
// network access; public addresses use ip-api.com (zh-CN) and are cached.
func (s *Service) Geo(ip string) GeoInfo {
	ip = strings.TrimSpace(ip)
	g := GeoInfo{IP: ip}
	if ip == "" {
		return g
	}
	if isLocalIP(ip) {
		g.Local = true
		g.Label = "局域网"
		return g
	}
	if v, ok := geoCache.Load(ip); ok {
		return v.(GeoInfo)
	}
	g = geoFetch(ip)
	geoCache.Store(ip, g)
	return g
}

func geoFetch(ip string) GeoInfo {
	g := GeoInfo{IP: ip}
	if net.ParseIP(ip) == nil {
		g.Note = "无效 IP"
		return g
	}
	url := "http://ip-api.com/json/" + ip + "?lang=zh-CN&fields=status,message,country,regionName,city,isp,as,org,lat,lon"
	c := &http.Client{Timeout: 4 * time.Second}
	if resp, err := c.Get(url); err == nil {
		b, rerr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body.Close()
		if rerr == nil {
			if g2, ok := geoParseJSON(b, ip); ok {
				return g2
			}
		}
	}
	// Go's HTTP client only reads HTTP(S)_PROXY env vars, not the Windows
	// system proxy. PowerShell inherits it, so retry through PowerShell before
	// giving up (matches how the rest of the toolbox reaches the network).
	if out := runPS(geoPSScript(ip)); out != "" {
		if g2, ok := geoParseJSON([]byte(out), ip); ok {
			return g2
		}
	}
	g.Note = "归属地查询失败（离线或被网络策略拦截）"
	return g
}

func geoPSScript(ip string) string {
	return "$ErrorActionPreference='Stop'; try { (Invoke-WebRequest -UseBasicParsing -TimeoutSec 6 -Uri 'http://ip-api.com/json/" + ip + "?lang=zh-CN&fields=status,message,country,regionName,city,isp,as,org,lat,lon').Content } catch { '' }"
}

// geoParseJSON decodes an ip-api.com payload; ok=false means "try another path".
func geoParseJSON(b []byte, ip string) (GeoInfo, bool) {
	g := GeoInfo{IP: ip}
	var r struct {
		Status     string  `json:"status"`
		Message    string  `json:"message"`
		Country    string  `json:"country"`
		RegionName string  `json:"regionName"`
		City       string  `json:"city"`
		ISP        string  `json:"isp"`
		AS         string  `json:"as"`
		Org        string  `json:"org"`
		Lat        float64 `json:"lat"`
		Lon        float64 `json:"lon"`
	}
	if json.Unmarshal(b, &r) != nil || r.Status == "" {
		return g, false
	}
	if r.Status != "success" {
		g.Note = r.Message
		if g.Note == "" {
			g.Note = "无归属地记录"
		}
		return g, true
	}
	g.Country, g.Region, g.City = r.Country, r.RegionName, r.City
	g.ISP, g.AS, g.Org, g.Lat, g.Lon = r.ISP, r.AS, r.Org, r.Lat, r.Lon
	seen := map[string]bool{}
	var parts []string
	for _, v := range []string{r.Country, r.RegionName, r.City} {
		if v != "" && !seen[v] {
			seen[v] = true
			parts = append(parts, v)
		}
	}
	g.Label = strings.Join(parts, "·")
	return g, true
}

// enrichHopsGeo fills 归属地/ISP/AS for hop IPs concurrently (bounded + cached).
func (s *Service) enrichHopsGeo(hops []TracertHop) {
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range hops {
		ip := hops[i].IP
		if ip == "" {
			continue
		}
		if isLocalIP(ip) {
			hops[i].Geo = "局域网"
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			g := s.Geo(ip)
			hops[i].Geo = g.Label
			hops[i].ISP = g.ISP
			hops[i].AS = g.AS
			if hops[i].Geo == "" && g.Note != "" {
				hops[i].Geo = g.Note
			}
		}(i, ip)
	}
	wg.Wait()
}