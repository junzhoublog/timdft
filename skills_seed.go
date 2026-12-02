package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// builtinSkillsFS holds the three telecom I&M skills shipped with TIMDFT
// (netcfg-studio / serial-console-ops / survey-delivery-fault-kb), installed
// into <configDir>/skills/.system/ on first run so they appear as built-in
// system skills in the Skills page and are usable by the built-in AI panel.

//go:embed all:skills
var builtinSkillsFS embed.FS

// installBuiltinSkills copies every embedded skill into
// <configDir>/skills/.system/<name>/ when it is not already present. Existing
// installs are never overwritten (user edits stay user edits). Returns the
// names installed this run.
func installBuiltinSkills(configDir string) []string {
	root := filepath.Join(configDir, "skills", ".system")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil
	}
	var installed []string
	entries, err := fs.ReadDir(builtinSkillsFS, "skills")
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dst := filepath.Join(root, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue // already installed — keep user edits
		}
		if copySkillDir("skills/"+e.Name(), dst) {
			installed = append(installed, e.Name())
			log.Printf("Installed builtin skill: %s", e.Name())
		}
	}
	return installed
}

// copySkillDir recursively copies one embedded skill directory to dst.
func copySkillDir(src, dst string) bool {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return false
	}
	entries, err := fs.ReadDir(builtinSkillsFS, src)
	if err != nil {
		return false
	}
	for _, e := range entries {
		sp := src + "/" + e.Name()
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if !copySkillDir(sp, dp) {
				return false
			}
			continue
		}
		data, err := fs.ReadFile(builtinSkillsFS, sp)
		if err != nil {
			return false
		}
		if err := os.WriteFile(dp, data, 0o644); err != nil {
			return false
		}
	}
	return true
}
