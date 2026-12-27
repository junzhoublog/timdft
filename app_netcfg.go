package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/junzhoublog/timdft/backend/platform"
)

// netcfgValidate 生成后自动预检回灌：调用技能内 validate_config.py，
// 返回严重/警告/提示与行号及结论（生成后不再依赖 AI 自觉执行校验）。
func (a *App) netcfgValidate(vendor, script string) (string, error) {
	validator := a.findNetcfgValidator()
	if validator == "" {
		return "", fmt.Errorf("validate_config.py not found (netcfg-studio skill not seeded)")
	}
	tmp := filepath.Join(os.TempDir(), "timdft-netcfg-validate.txt")
	if err := os.WriteFile(tmp, []byte(script), 0o600); err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	args := []string{validator, tmp}
	if strings.TrimSpace(vendor) != "" {
		args = append(args, "--vendor", strings.TrimSpace(vendor))
	}
	cmd := exec.Command("python", args...)
	platform.HideConsoleWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		text += fmt.Sprintf("\n(validator exit: %v)", err)
	}
	return text, nil
}

// findNetcfgValidator 定位技能内的 validate_config.py（首启释放的技能目录优先，
// 其后是开发仓库路径）。
func (a *App) findNetcfgValidator() string {
	candidates := []string{
		filepath.Join(a.dataDir, "skills", ".system", "netcfg-studio", "scripts", "validate_config.py"),
		filepath.Join(a.dataDir, "skills", "netcfg-studio", "scripts", "validate_config.py"),
		`D:\TIMDFT\skills\netcfg-studio\scripts\validate_config.py`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
