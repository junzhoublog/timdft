package wireshark

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestRealTsharkMatchesBeyondReadCap 用真实 tshark 复现 O14 场景：同一 pcap 里
// 第 24 帧的 SYN 重传在 max_packets=10 时也必须被找到（旧实现 tshark -c 10 只读
// 前 10 帧，filter 返回 []）。只有设置了 TIMDFT_TEST_PCAP 才跑。
func TestRealTsharkMatchesBeyondReadCap(t *testing.T) {
	pcap := os.Getenv("TIMDFT_TEST_PCAP")
	if pcap == "" {
		t.Skip("set TIMDFT_TEST_PCAP to a pcap with a retransmission after frame 10")
	}
	s := NewService()
	got, err := s.AnalyzeErrors(context.Background(), pcap, "tcp", 10)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "success" || !strings.Contains(got.Output, `"tcp.analysis.retransmission"`) {
		t.Fatalf("analyze_errors tcp max_packets=10 missed the later match: %+v", got)
	}
	frames, err := s.AnalyzePCAP(context.Background(), pcap, "tcp", 5)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(frames.Output, `"_index"`); n != 5 {
		t.Fatalf("analyze_pcap tcp max_packets=5 returned %d packets, want 5", n)
	}
}

// jsonCaptureText 生成与 tshark -T json 相同形状的抓包文本（n 个报文）。
func jsonCaptureText(n int) string {
	var b strings.Builder
	b.WriteString("[\n")
	for i := 1; i <= n; i++ {
		b.WriteString("  {\n    \"_index\": \"packets-2027-01-01\",\n    \"_type\": \"doc\",\n    \"_score\": null,\n    \"_source\": {\n      \"layers\": {\n        \"frame\": {\n          \"frame.number\": \"")
		b.WriteString(strconv.Itoa(i))
		b.WriteString("\"\n        }\n      }\n    }\n  }")
		if i < n {
			b.WriteString(",\n")
		} else {
			b.WriteString("\n")
		}
	}
	b.WriteString("]\n")
	return b.String()
}

// O14：max_packets 必须是「匹配报文数」。tshark -c 只读前 N 帧（过滤器只在
// 这 N 帧里生效），带过滤器时后面的匹配帧会被漏掉；collectLimited 读到第
// limit 个匹配报文后停止，并保证 JSON 输出在截断处仍是合法数组。
func TestCollectLimitedJSONStopsAtMatchingPacketCount(t *testing.T) {
	text := jsonCaptureText(3)
	out, packets, truncated, stopped, err := collectLimited(strings.NewReader(text), 2, streamJSON, 1<<20)
	if err != nil || truncated || !stopped || packets != 2 {
		t.Fatalf("packets=%d truncated=%v stopped=%v err=%v", packets, truncated, stopped, err)
	}
	var docs []struct {
		Source struct {
			Layers struct {
				Frame map[string]string `json:"frame"`
			} `json:"layers"`
		} `json:"_source"`
	}
	if err := json.Unmarshal([]byte(out), &docs); err != nil {
		t.Fatalf("截断后的 JSON 不合法: %v\n%s", err, out)
	}
	if len(docs) != 2 || docs[0].Source.Layers.Frame["frame.number"] != "1" || docs[1].Source.Layers.Frame["frame.number"] != "2" {
		t.Fatalf("docs = %+v", docs)
	}
}

// 匹配报文少于 limit 时，输出必须保持 tshark 原样（完整数组，不补 ]）。
func TestCollectLimitedJSONKeepsWholeOutputWhenFewerMatches(t *testing.T) {
	text := jsonCaptureText(2)
	out, packets, truncated, stopped, err := collectLimited(strings.NewReader(text), 5, streamJSON, 1<<20)
	if err != nil || truncated || stopped || packets != 2 {
		t.Fatalf("packets=%d truncated=%v stopped=%v err=%v", packets, truncated, stopped, err)
	}
	if out != text {
		t.Fatalf("output changed when no truncation needed:\n%q\nwant\n%q", out, text)
	}
}

func TestCollectLimitedFieldsStopsAfterLimitLines(t *testing.T) {
	in := "1\r\n2\r\n20\r\n22\r\n24\r\n"
	out, packets, truncated, stopped, err := collectLimited(strings.NewReader(in), 2, streamFields, 1<<20)
	if err != nil || truncated || !stopped || packets != 2 {
		t.Fatalf("packets=%d truncated=%v stopped=%v err=%v", packets, truncated, stopped, err)
	}
	if out != "1\r\n2\r\n" {
		t.Fatalf("out = %q", out)
	}
}

// 字段全空的匹配报文会输出空行，也算一个匹配报文。
func TestCollectLimitedFieldsCountsBlankLines(t *testing.T) {
	out, packets, _, stopped, err := collectLimited(strings.NewReader("\n\n\n"), 2, streamFields, 1<<20)
	if err != nil || !stopped || packets != 2 || out != "\n\n" {
		t.Fatalf("out=%q packets=%d stopped=%v err=%v", out, packets, stopped, err)
	}
}

func TestCollectLimitedTruncatesAtByteCap(t *testing.T) {
	out, _, truncated, stopped, err := collectLimited(strings.NewReader("aaaaaaaa\nbbbbbbbb\ncccccccc\n"), 10, streamFields, 12)
	if err != nil || !truncated || !stopped {
		t.Fatalf("truncated=%v stopped=%v err=%v out=%q", truncated, stopped, err, out)
	}
	if out != "aaaaaaaa\n" {
		t.Fatalf("out = %q", out)
	}
}

// 只有截断（不是超字节）时才改 JSON 收尾；截断造成的不完整 JSON 不强行补 ]。
func TestCollectLimitedJSONDoesNotCloseTruncatedOutput(t *testing.T) {
	text := jsonCaptureText(3)
	out, _, truncated, stopped, err := collectLimited(strings.NewReader(text), 5, streamJSON, 80)
	if err != nil || !truncated || !stopped {
		t.Fatalf("truncated=%v stopped=%v err=%v", truncated, stopped, err)
	}
	if strings.HasSuffix(out, "]") {
		t.Fatalf("truncated output must stay partial: %q", out)
	}
}
