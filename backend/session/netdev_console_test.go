package session

import "testing"

// 串口 / Telnet / SSH 三类接入在网络设备上的生效路径必须一致：
// 串口与 Telnet 恒定为厂商控制台；SSH 未识别 shell 时同样按厂商控制台处理，
// 已识别 shell 的会话保持原 shell 完成回执，不受影响。
func TestNetdevConsoleAcrossTransports(t *testing.T) {
	if !NewSerialSession("s1").NetdevConsole() {
		t.Fatal("serial session must be a netdev console")
	}
	if !NewTCPSession("t1").NetdevConsole() {
		t.Fatal("tcp/telnet session must be a netdev console")
	}
	if !NewSSHSession("h1").NetdevConsole() {
		t.Fatal("SSH session without a detected shell must be a netdev console")
	}
	sh := NewSSHSession("h2")
	sh.detectedShell = "/bin/bash"
	if sh.NetdevConsole() {
		t.Fatal("SSH session with a detected POSIX shell must not be forced into netdev mode")
	}
}
