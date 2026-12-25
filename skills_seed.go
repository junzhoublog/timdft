package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// builtinSkillsFS holds the three telecom I&M skills shipped with TIMDFT
// (netcfg-studio / serial-console-ops / survey-delivery-fault-kb), installed
// into <configDir>/skills/.system/ so they appear as built-in system skills
// in the Skills page and are usable by the built-in AI panel.

//go:embed all:skills
var builtinSkillsFS embed.FS

// Seed update propagation.
//
// The original seeder installed a skill only when its directory was absent,
// so a skill corrected in a later release never reached an existing install:
// the stale copy was read forever. That made content fixes inert in the field
// (2026-12-04: serial-console-ops still described the retired AITS bridge).
//
// Updates now propagate, while user edits are still preserved:
//
//   - absent            → install
//   - manifest matches  → the copy is verbatim vendor content, safe to update
//   - manifest differs  → the user edited it, leave it alone
//   - no manifest entry → legacy install of unknown provenance: keep a backup
//     under skills/.seed-backup/ first, then update
//
// The manifest records the content hash at install time, which is what makes
// "unmodified" decidable without guessing.
const seedManifestName = ".seed-manifest.json"

type seedManifest struct {
	Version int               `json:"version"`
	Skills  map[string]string `json:"skills"` // skill dir name → content hash
}

// installBuiltinSkills seeds or refreshes the embedded system skills. Returns
// the names installed or updated this run.
func installBuiltinSkills(configDir string) []string {
	root := filepath.Join(configDir, "skills", ".system")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil
	}
	entries, err := fs.ReadDir(builtinSkillsFS, "skills")
	if err != nil {
		return nil
	}
	man := loadSeedManifest(root)
	var changed []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		name := e.Name()
		src := "skills/" + name
		want, err := hashEmbeddedDir(src)
		if err != nil {
			continue
		}
		dst := filepath.Join(root, name)
		rollback := filepath.Join(root, ".seed-rollback-"+name)
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			if info, rollbackErr := os.Stat(rollback); rollbackErr == nil && info.IsDir() {
				if renameErr := os.Rename(rollback, dst); renameErr == nil {
					log.Printf("Recovered interrupted builtin skill update: %s", name)
				}
			}
		}
		if _, err := os.Stat(dst); err != nil {
			if copySkillDir(src, dst) {
				man.Skills[name] = want
				writeSeedComplete(root, name, want)
				changed = append(changed, name)
				log.Printf("Installed builtin skill: %s", name)
			}
			continue
		}
		have, err := hashDiskDir(dst)
		if err != nil {
			continue
		}
		if have == want {
			man.Skills[name] = want // already current; adopt into the manifest
			writeSeedComplete(root, name, want)
			continue
		}
		recorded, tracked := man.Skills[name]
		if tracked && recorded != have && seedCopyComplete(root, name, recorded) {
			// User edits on a COMPLETE copy: never overwrite. An interrupted
			// copy (no completion marker) is NOT a user edit — fall through and
			// update it instead of being stuck on a partial copy forever.
			log.Printf("Builtin skill %s locally modified — keeping user copy", name)
			continue
		}
		if !tracked || recorded != have {
			if err := backupSeedDir(configDir, name, dst); err != nil {
				log.Printf("Builtin skill %s: backup failed (%v) — keeping existing copy", name, err)
				continue
			}
		}
		if replaceEmbeddedSkillDir(src, dst, root, name, want) {
			man.Skills[name] = want
			writeSeedComplete(root, name, want)
			changed = append(changed, name)
			log.Printf("Updated builtin skill: %s", name)
		}
	}
	saveSeedManifest(root, man)
	return changed
}

// seedCompleteName marks a fully-written skill copy. Stored OUTSIDE the skill
// dir (a sibling of .system) so it never changes the skill's content hash.
const seedCompleteName = ".seed-complete"

func seedCompletePath(root, name string) string {
	return filepath.Join(root, seedCompleteName+"-"+name)
}

func writeSeedComplete(root, name, hash string) {
	_ = os.WriteFile(seedCompletePath(root, name), []byte(hash), 0o644)
}

// seedCopyComplete reports whether the on-disk copy was written completely
// (completion marker matches the manifest's recorded hash). Absence/mismatch
// means the copy was interrupted mid-write, not user-edited.
func seedCopyComplete(root, name, recorded string) bool {
	b, err := os.ReadFile(seedCompletePath(root, name))
	return err == nil && string(b) == recorded
}

// loadSeedManifest reads the manifest, tolerating absence or corruption.
func loadSeedManifest(root string) seedManifest {
	man := seedManifest{Version: 1, Skills: map[string]string{}}
	raw, err := os.ReadFile(filepath.Join(root, seedManifestName))
	if err != nil {
		return man
	}
	var got seedManifest
	if err := json.Unmarshal(raw, &got); err != nil || got.Skills == nil {
		return man
	}
	return got
}

func saveSeedManifest(root string, man seedManifest) {
	raw, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(root, seedManifestName), raw, 0o644)
}

// backupSeedDir preserves a legacy install of unknown provenance before it is
// replaced. Backups live outside .system so they are never scanned as skills.
func backupSeedDir(configDir, name, dst string) error {
	stamp := time.Now().Format("20060102-150405")
	backupRoot := filepath.Join(configDir, "skills", ".seed-backup")
	target := filepath.Join(backupRoot, name+"-"+stamp)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	return copyDiskDir(dst, target)
}

// copyDiskDir recursively copies an on-disk directory.
func copyDiskDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(dp, 0o755); err != nil {
				return err
			}
			if err := copyDiskDir(sp, dp); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(sp)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dp, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// hashEmbeddedDir hashes a skill directory inside the embedded FS.
func hashEmbeddedDir(root string) (string, error) {
	h := sha256.New()
	var paths []string
	err := fs.WalkDir(builtinSkillsFS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	for _, p := range paths {
		data, err := fs.ReadFile(builtinSkillsFS, p)
		if err != nil {
			return "", err
		}
		rel := strings.TrimPrefix(p, root+"/")
		h.Write([]byte(rel))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// hashDiskDir hashes an installed skill directory the same way, so the two
// are directly comparable.
func hashDiskDir(root string) (string, error) {
	h := sha256.New()
	var paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// replaceEmbeddedSkillDir stages and verifies a complete copy before replacing
// the current one. A staging/copy/hash failure leaves the current copy intact.
// The rollback directory is dot-prefixed so a crash remnant is never scanned as
// a skill; on the next run an absent destination is handled as a fresh install.
func replaceEmbeddedSkillDir(src, dst, root, name, want string) bool {
	staging := filepath.Join(root, ".seed-staging-"+name)
	rollback := filepath.Join(root, ".seed-rollback-"+name)
	if info, err := os.Stat(staging); err == nil {
		if !info.IsDir() {
			log.Printf("Builtin skill %s: staging path is not a directory — keeping current copy", name)
			return false
		}
		if err := os.RemoveAll(staging); err != nil {
			return false
		}
	} else if !os.IsNotExist(err) {
		return false
	}
	if !copySkillDir(src, staging) {
		_ = os.RemoveAll(staging)
		return false
	}
	got, err := hashDiskDir(staging)
	if err != nil || got != want {
		_ = os.RemoveAll(staging)
		return false
	}
	if err := os.RemoveAll(rollback); err != nil {
		_ = os.RemoveAll(staging)
		return false
	}
	if err := os.Rename(dst, rollback); err != nil {
		_ = os.RemoveAll(staging)
		return false
	}
	if err := os.Rename(staging, dst); err != nil {
		_ = os.Rename(rollback, dst)
		return false
	}
	if err := os.RemoveAll(rollback); err != nil {
		log.Printf("Builtin skill %s: rollback cleanup failed: %v", name, err)
	}
	return true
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
