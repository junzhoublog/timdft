package main

import (
	"fmt"
	"os"
	"os/exec"
)

// ElevateSelf 以管理员身份重启 TIMDFT（F27：防火墙配置等需要管理员的功能）。
// 通过 PowerShell Start-Process -Verb RunAs 触发 UAC；用户确认后新实例以管理员
// 运行，本方法仅负责拉起，不自动关闭旧实例（由用户自行关闭或重启）。
func (a *App) ElevateSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("Start-Process -FilePath '%s' -Verb RunAs", exe))
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1")
	return cmd.Start()
}
