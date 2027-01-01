package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// allowLocalPath restricts external MCP file access to the app data directory
// when StateDir is configured. Tests without StateDir preserve the legacy fake
// filesystem behavior. Symlinks are resolved when the target already exists.
func (s *Server) allowLocalPath(path string) error {
	if s.env.StateDir == nil {
		return nil
	}
	root := strings.TrimSpace(s.env.StateDir())
	if root == "" {
		return nil
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return err
	}
	within := func(base, target string) bool {
		rel, relErr := filepath.Rel(base, target)
		return relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
	}
	if !within(rootAbs, targetAbs) {
		return fmt.Errorf("local path is outside the TIMDFT data directory")
	}
	if resolvedRoot, resolveErr := filepath.EvalSymlinks(rootAbs); resolveErr == nil {
		resolvedTarget := targetAbs
		if resolved, targetErr := filepath.EvalSymlinks(targetAbs); targetErr == nil {
			resolvedTarget = resolved
		} else if os.IsNotExist(targetErr) {
			if parent, parentErr := filepath.EvalSymlinks(filepath.Dir(targetAbs)); parentErr == nil {
				resolvedTarget = filepath.Join(parent, filepath.Base(targetAbs))
			}
		}
		if !within(resolvedRoot, resolvedTarget) {
			return fmt.Errorf("local path resolves outside the TIMDFT data directory")
		}
	}
	return nil
}

func (s *Server) readConfigFileAllowed(path string) (string, error) {
	if err := s.allowLocalPath(path); err != nil {
		return "", err
	}
	return readConfigFile(path)
}
