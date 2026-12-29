package netops

import (
	"strings"
	"sync"
	"time"
)

// HostPingSummary is per-host ping statistics for batch/subnet ping.
type HostPingSummary struct {
	Target   string  `json:"target"`
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	LossPct  float64 `json:"lossPct"`
	MinMs    float64 `json:"minMs"`
	MaxMs    float64 `json:"maxMs"`
	AvgMs    float64 `json:"avgMs"`
	JitterMs float64 `json:"jitterMs"`
	Alive    bool    `json:"alive"`
}

// expandPingTargets parses a host list (comma/space/semicolon/newline separated)
// or a CIDR (/24~/32 via cidrHosts), capped at 256 targets.
func expandPingTargets(targets string) []string {
	var list []string
	t := strings.TrimSpace(targets)
	if strings.Contains(t, "/") {
		if ips, err := cidrHosts(t); err == nil {
			list = ips
		}
	} else {
		for _, tok := range strings.FieldsFunc(t, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' }) {
			if tok != "" {
				list = append(list, tok)
			}
		}
	}
	if len(list) > 256 {
		list = list[:256]
	}
	return list
}

// pingHostSummary probes one host count times and computes loss/RTT/jitter.
// stop may be nil; once closed no further packets are sent (an in-flight probe
// still finishes within timeout), and Sent reflects the actual attempts.
func pingHostSummary(target string, count int, timeout time.Duration, sizeBytes int, stop chan struct{}) HostPingSummary {
	sum := HostPingSummary{Target: target, Sent: count}
	var rtts []float64
	attempts := 0
probe:
	for k := 0; k < count; k++ {
		select {
		case <-stop:
			break probe
		default:
		}
		attempts++
		if ms, ok := pingOnceSize(target, timeout, sizeBytes); ok {
			sum.Received++
			rtts = append(rtts, float64(ms))
		}
	}
	sum.Sent = attempts
	sum.Alive = sum.Received > 0
	if sum.Sent > 0 {
		sum.LossPct = 100 * float64(sum.Sent-sum.Received) / float64(sum.Sent)
	}
	if len(rtts) > 0 {
		sum.MinMs, sum.MaxMs = rtts[0], rtts[0]
		tot := 0.0
		for _, v := range rtts {
			tot += v
			if v < sum.MinMs {
				sum.MinMs = v
			}
			if v > sum.MaxMs {
				sum.MaxMs = v
			}
		}
		sum.AvgMs = tot / float64(len(rtts))
		if len(rtts) > 1 {
			j := 0.0
			for k := 1; k < len(rtts); k++ {
				d := rtts[k] - rtts[k-1]
				if d < 0 {
					d = -d
				}
				j += d
			}
			sum.JitterMs = j / float64(len(rtts)-1)
		}
	}
	return sum
}

// PingMulti pings many targets (csv list or CIDR) concurrently.
func (s *Service) PingMulti(targets string, count, timeoutMs, sizeBytes, concurrency int) []HostPingSummary {
	if count <= 0 {
		count = 4
	}
	if timeoutMs <= 0 {
		timeoutMs = 1000
	}
	if concurrency <= 0 || concurrency > 256 {
		concurrency = 32
	}
	list := expandPingTargets(targets)
	out := make([]HostPingSummary, len(list))
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	for i, target := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, target string) {
			defer wg.Done()
			defer func() { <-sem }()
			out[i] = pingHostSummary(target, count, time.Duration(timeoutMs)*time.Millisecond, sizeBytes, nil)
		}(i, target)
	}
	wg.Wait()
	return out
}
