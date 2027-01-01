package wireshark

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func stubService(out commandResult) (*Service, *[]string) {
	argsSeen := []string{}
	s := &Service{
		lookPath: func(string) (string, error) { return "fake-tshark", nil },
		runCommand: func(_ context.Context, _ string, args ...string) (commandResult, error) {
			argsSeen = append([]string{}, args...)
			return out, nil
		},
		runStream: func(_ context.Context, _ string, _ int, _ packetStreamMode, args ...string) (commandResult, error) {
			argsSeen = append([]string{}, args...)
			return out, nil
		},
	}
	return s, &argsSeen
}

func TestStatusReady(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	s, args := stubService(commandResult{stdout: "TShark (Wireshark) 4.6.0\n"})
	got := s.Status(context.Background())
	if got.Status != "ready" || got.Version != "TShark (Wireshark) 4.6.0" || got.TSharkPath != "fake-tshark" {
		t.Fatalf("status = %+v", got)
	}
	if !reflect.DeepEqual(*args, []string{"-v"}) {
		t.Fatalf("args = %v", *args)
	}
}

func TestMissingWiresharkReturnsInstallGuidance(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing-tshark.exe")
	t.Setenv("TIMDFT_TSHARK_PATH", missingPath)
	got := NewService().Status(context.Background())
	if got.Status != "dependency_missing" || got.InstallURL != InstallURL || got.NpcapURL != NpcapURL {
		t.Fatalf("missing status = %+v", got)
	}
	if !strings.Contains(got.Message, "无需单独安装 wireshark-mcp 或 Python") {
		t.Fatalf("missing guidance = %q", got.Message)
	}
}

func TestListInterfacesParsesTsharkOutput(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	s, _ := stubService(commandResult{stdout: `1. \Device\NPF_{1234} [Ethernet]
2. any
3. \Device\NPF_{5678} [Wi-Fi]`})
	got := s.ListInterfaces(context.Background())
	if got.Status != "success" || len(got.Interfaces) != 3 {
		t.Fatalf("interfaces = %+v", got)
	}
	first := got.Interfaces[0]
	if first.ID != "1" || first.Name != `\Device\NPF_{1234}` || first.Description != "Ethernet" {
		t.Fatalf("first interface = %+v", first)
	}
	if got.Interfaces[1].Name != "any" {
		t.Fatalf("second interface = %+v", got.Interfaces[1])
	}
}

func TestCaptureLiveBuildsBoundedShellFreeArguments(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	oldPath, oldActive, oldLaunch := wiresharkGuiPath, wiresharkGuiIsActive, launchGuiProcess
	t.Cleanup(func() { wiresharkGuiPath, wiresharkGuiIsActive, launchGuiProcess = oldPath, oldActive, oldLaunch })
	wiresharkGuiPath = "" // 不拉起真实 GUI
	s, args := stubService(commandResult{stdout: "[]"})
	got, err := s.CaptureLive(context.Background(), "2", 0, "host 192.0.2.10", 20)
	if err != nil || got.Status != "success" {
		t.Fatalf("capture = %+v, %v", got, err)
	}
	// 落盘 pcapng（F23）：参数里应带 -w <path>，且返回值回传同一路径供复读。
	gotPath := (*args)[5]
	if gotPath == "" || !strings.HasSuffix(gotPath, ".pcapng") {
		t.Fatalf("pcap path = %q", gotPath)
	}
	want := []string{"-i", "2", "-a", "duration:10", "-w", gotPath, "-T", "json", "-c", "20", "-f", "host 192.0.2.10"}
	if !reflect.DeepEqual(*args, want) {
		t.Fatalf("args = %v, want %v", *args, want)
	}
	if got.FilePath != gotPath {
		t.Fatalf("result file_path = %q, want %q", got.FilePath, gotPath)
	}
	if _, err := s.CaptureLive(context.Background(), "2", 46, "", 20); err == nil {
		t.Fatal("duration above 45 seconds must be rejected")
	}
	if _, err := s.CaptureLive(context.Background(), "2", 10, "", 5001); err == nil {
		t.Fatal("unbounded packet count must be rejected")
	}
	if _, err := s.CaptureLive(context.Background(), "", 10, "", 20); err == nil {
		t.Fatal("empty interface must be rejected")
	}
}

func TestAnalyzePCAPUsesDisplayFilterAsOneArgument(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	s, args := stubService(commandResult{stdout: "[]"})
	pcap := filepath.Join(t.TempDir(), "fault.pcapng")
	if err := os.WriteFile(pcap, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := s.AnalyzePCAP(context.Background(), pcap, "ip.addr==192.0.2.10 && tcp", 50)
	if err != nil {
		t.Fatal(err)
	}
	// O14：不再传 -c（tshark -c 只读前 N 帧），改由 stream 在读够 N 个匹配报文后停止。
	want := []string{"-r", pcap, "-T", "json", "-Y", "ip.addr==192.0.2.10 && tcp"}
	if !reflect.DeepEqual(*args, want) {
		t.Fatalf("args = %v, want %v", *args, want)
	}
}

func TestAnalyzeErrorsAndFieldsDropReadCapArgument(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	pcap := filepath.Join(t.TempDir(), "fault.pcapng")
	if err := os.WriteFile(pcap, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, args := stubService(commandResult{stdout: "[]"})
	if _, err := s.AnalyzeErrors(context.Background(), pcap, "tcp", 10); err != nil {
		t.Fatal(err)
	}
	want := []string{"-r", pcap, "-Y", "tcp.analysis.flags", "-T", "json"}
	if !reflect.DeepEqual(*args, want) {
		t.Fatalf("analyze_errors args = %v, want %v", *args, want)
	}
	s, args = stubService(commandResult{stdout: "1\n2\n"})
	if _, err := s.ExtractFields(context.Background(), pcap, []string{"frame.number"}, "tcp", 5); err != nil {
		t.Fatal(err)
	}
	want = []string{"-r", pcap, "-T", "fields", "-e", "frame.number", "-Y", "tcp"}
	if !reflect.DeepEqual(*args, want) {
		t.Fatalf("extract_fields args = %v, want %v", *args, want)
	}
}

func TestAnalysisRejectsUnsafeOrUnboundedInputs(t *testing.T) {
	pcap := filepath.Join(t.TempDir(), "fault.pcap")
	if err := os.WriteFile(pcap, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := stubService(commandResult{})
	if _, err := s.ExtractFields(context.Background(), pcap, []string{"ip.src;whoami"}, "", 10); err == nil {
		t.Fatal("invalid field name must be rejected")
	}
	if _, err := s.ConversationStats(context.Background(), pcap, "invalid", ""); err == nil {
		t.Fatal("invalid conversation type must be rejected")
	}
	if _, err := s.AnalyzeErrors(context.Background(), pcap, "invalid", 10); err == nil {
		t.Fatal("invalid error type must be rejected")
	}
}

func TestCappedBufferDiscardsExcessWithoutShortWrite(t *testing.T) {
	b := &cappedBuffer{limit: 4}
	n, err := b.Write([]byte("abcdef"))
	if err != nil || n != 6 || b.buf.String() != "abcd" || !b.truncated {
		t.Fatalf("n=%d err=%v output=%q truncated=%v", n, err, b.buf.String(), b.truncated)
	}
}

func TestCommandFailureIsActionable(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", "")
	s := &Service{
		lookPath: func(string) (string, error) { return "fake-tshark", nil },
		runCommand: func(context.Context, string, ...string) (commandResult, error) {
			return commandResult{stderr: "capture permission denied"}, errors.New("exit status 1")
		},
	}
	got := s.ListInterfaces(context.Background())
	if got.Status != "error" || !strings.Contains(got.Message, "permission denied") {
		t.Fatalf("error result = %+v", got)
	}
}

// F60: the old "Wireshark -k -r <pcapng>" never opened a window on Wireshark
// 4.4.7 (exit 1); the GUI is started in live-capture mode on the same
// interface / duration / filter.
func TestLaunchWiresharkGuiUsesLiveCaptureArgs(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("wireshark GUI launcher is Windows-only")
	}
	oldPath, oldActive, oldLaunch := wiresharkGuiPath, wiresharkGuiIsActive, launchGuiProcess
	t.Cleanup(func() { wiresharkGuiPath, wiresharkGuiIsActive, launchGuiProcess = oldPath, oldActive, oldLaunch })
	gui := filepath.Join(t.TempDir(), "Wireshark.exe")
	if err := os.WriteFile(gui, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	wiresharkGuiPath = gui
	wiresharkGuiIsActive = func() bool { return false }
	var gotArgs []string
	launchGuiProcess = func(_ string, args []string) { gotArgs = append([]string{}, args...) }

	launchWiresharkGui("9", 5, "tcp port 80")
	want := []string{"-k", "-i", "9", "-a", "duration:5", "-f", "tcp port 80"}
	if !reflect.DeepEqual(gotArgs, want) {
		t.Fatalf("gui args = %v, want %v", gotArgs, want)
	}
	gotArgs = nil
	launchWiresharkGui("9", 3, "  ")
	if !reflect.DeepEqual(gotArgs, []string{"-k", "-i", "9", "-a", "duration:3"}) {
		t.Fatalf("gui args without filter = %v", gotArgs)
	}
	// An already-running GUI must not get a second window.
	wiresharkGuiIsActive = func() bool { return true }
	gotArgs = nil
	launchWiresharkGui("9", 3, "")
	if gotArgs != nil {
		t.Fatalf("active GUI must not launch another window: %v", gotArgs)
	}
}
