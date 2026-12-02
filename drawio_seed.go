package main

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// drawioToolFS holds the 拓智图 draw.io CLI bundled inside the serial-console-ops
// skill (cli.mjs + chunks + resources). Materialized to <configDir>/drawio/ on
// first use so the CLI's relative chunk references resolve.
//
//go:embed all:skills/serial-console-ops/tools/drawio
var drawioToolFS embed.FS

// materializeDrawioTool copies the embedded draw.io CLI into
// <configDir>/drawio/ when absent (cli.mjs requires its chunks/ siblings in
// the same directory). Existing installs are kept as-is.
func materializeDrawioTool(configDir string) string {
	dst := filepath.Join(configDir, "drawio")
	if _, err := os.Stat(filepath.Join(dst, "cli.mjs")); err == nil {
		return dst // already materialized
	}
	src := "skills/serial-console-ops/tools/drawio"
	err := fs.WalkDir(drawioToolFS, src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, src+"/")
		if rel == "" {
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(drawioToolFS, path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return ""
	}
	return dst
}
