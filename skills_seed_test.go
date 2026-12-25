package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junzhoublog/timdft/backend/store"
)

// seedSkillNames are the embedded system skills, discovered from the FS so the
// tests do not hardcode a list that drifts.
func seedSkillNames(t *testing.T) []string {
	t.Helper()
	entries, err := builtinSkillsFS.ReadDir("skills")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	if len(out) == 0 {
		t.Fatal("no embedded skills")
	}
	return out
}

func readSeedFile(t *testing.T, configDir, name, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(configDir, "skills", ".system", name, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestInstallBuiltinSkillsFreshInstall seeds an empty config dir.
func TestInstallBuiltinSkillsFreshInstall(t *testing.T) {
	dir := t.TempDir()
	got := installBuiltinSkills(dir)
	names := seedSkillNames(t)
	if len(got) != len(names) {
		t.Fatalf("installed %v, want %v", got, names)
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(dir, "skills", ".system", n, "SKILL.md")); err != nil {
			t.Fatalf("%s not installed: %v", n, err)
		}
	}
	man := loadSeedManifest(filepath.Join(dir, "skills", ".system"))
	for _, n := range names {
		if man.Skills[n] == "" {
			t.Fatalf("manifest missing %s", n)
		}
	}
}

// TestInstallBuiltinSkillsIdempotent: a second run with no drift changes nothing.
func TestInstallBuiltinSkillsIdempotent(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	if got := installBuiltinSkills(dir); len(got) != 0 {
		t.Fatalf("second run changed %v, want none", got)
	}
}

// TestInstallBuiltinSkillsPropagatesVendorUpdate is the regression for the
// field defect: a corrected skill must reach an already-installed copy.
// The old vendor content is simulated by rewriting the installed file and
// recording its hash in the manifest (i.e. "this is what we installed").
func TestInstallBuiltinSkillsPropagatesVendorUpdate(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := seedSkillNames(t)[0]
	root := filepath.Join(dir, "skills", ".system")
	target := filepath.Join(root, name, "SKILL.md")

	original := readSeedFile(t, dir, name, "SKILL.md")
	stale := original + "\n<!-- stale vendor content -->\n"
	if err := os.WriteFile(target, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	staleHash, err := hashDiskDir(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	man := loadSeedManifest(root)
	man.Skills[name] = staleHash
	saveSeedManifest(root, man)

	got := installBuiltinSkills(dir)
	found := false
	for _, n := range got {
		if n == name {
			found = true
		}
	}
	if !found {
		t.Fatalf("vendor update did not propagate; changed=%v", got)
	}
	if now := readSeedFile(t, dir, name, "SKILL.md"); now != original {
		t.Fatal("installed copy was not refreshed to the embedded content")
	}
}

// TestInstallBuiltinSkillsKeepsUserEdits: a tracked copy the user modified is
// never overwritten.
func TestInstallBuiltinSkillsKeepsUserEdits(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := seedSkillNames(t)[0]
	target := filepath.Join(dir, "skills", ".system", name, "SKILL.md")
	original := readSeedFile(t, dir, name, "SKILL.md")
	edited := original + "\n<!-- my own notes -->\n"
	if err := os.WriteFile(target, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// Manifest still records the pristine hash → disk differs → user edit.
	if got := installBuiltinSkills(dir); len(got) != 0 {
		t.Fatalf("user edit was overwritten; changed=%v", got)
	}
	if now := readSeedFile(t, dir, name, "SKILL.md"); now != edited {
		t.Fatal("user edits lost")
	}
}

// TestInstallBuiltinSkillsLegacyInstallBacksUp: an install predating the
// manifest is preserved under .seed-backup before being refreshed.
func TestInstallBuiltinSkillsLegacyInstallBacksUp(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := seedSkillNames(t)[0]
	root := filepath.Join(dir, "skills", ".system")
	target := filepath.Join(root, name, "SKILL.md")
	original := readSeedFile(t, dir, name, "SKILL.md")
	legacy := original + "\n<!-- legacy install -->\n"
	if err := os.WriteFile(target, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	// Remove the manifest entirely: provenance unknown.
	if err := os.Remove(filepath.Join(root, seedManifestName)); err != nil {
		t.Fatal(err)
	}

	if got := installBuiltinSkills(dir); len(got) == 0 {
		t.Fatal("legacy install was not refreshed")
	}
	if now := readSeedFile(t, dir, name, "SKILL.md"); now != original {
		t.Fatal("legacy copy not refreshed")
	}
	backups, err := os.ReadDir(filepath.Join(dir, "skills", ".seed-backup"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("no backup kept for legacy install: %v", err)
	}
	preserved := false
	for _, b := range backups {
		raw, err := os.ReadFile(filepath.Join(dir, "skills", ".seed-backup", b.Name(), "SKILL.md"))
		if err == nil && string(raw) == legacy {
			preserved = true
		}
	}
	if !preserved {
		t.Fatal("legacy content not preserved in backup")
	}
}

// TestSeedBackupDirIsNotScannedAsSkill: dot-prefixed backup dirs must stay out
// of the skill list.
func TestSeedBackupDirIsNotScannedAsSkill(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	backup := filepath.Join(dir, "skills", ".seed-backup", "fake-20260101-000000")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "SKILL.md"),
		[]byte("---\nname: fake\ndescription: fake\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "skills"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == ".seed-backup" && (!e.IsDir() || e.Name()[0] != '.') {
			t.Fatal("backup dir must be a dot-prefixed directory so scanDir skips it")
		}
	}
	metas, err := store.NewSkillsStore(dir).List()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range metas {
		if m.Name == "fake" {
			t.Fatal("backup content leaked into the skill list")
		}
	}
}

func TestInstallBuiltinSkillsAdoptedCopyKeepsLaterUserEdits(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := "netcfg-studio"
	root := filepath.Join(dir, "skills", ".system")
	marker := seedCompletePath(root, name)
	// A legacy copy whose content already matches is adopted into the manifest.
	// Simulate an install predating the completion-marker mechanism.
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if changed := installBuiltinSkills(dir); len(changed) != 0 {
		t.Fatalf("adoption changed %v", changed)
	}
	target := filepath.Join(root, name, "SKILL.md")
	edited := readSeedFile(t, dir, name, "SKILL.md") + "\n<!-- later user edit -->\n"
	if err := os.WriteFile(target, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed := installBuiltinSkills(dir); len(changed) != 0 {
		t.Fatalf("later user edit triggered update: %v", changed)
	}
	if got := readSeedFile(t, dir, name, "SKILL.md"); got != edited {
		t.Fatal("later user edit on an adopted copy was overwritten")
	}
}

func TestInstallBuiltinSkillsStagingFailureKeepsCurrentCopy(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := "netcfg-studio"
	root := filepath.Join(dir, "skills", ".system")
	target := filepath.Join(root, name, "SKILL.md")
	current := readSeedFile(t, dir, name, "SKILL.md")
	previous := current + "\n<!-- previous vendor copy -->\n"
	if err := os.WriteFile(target, []byte(previous), 0o644); err != nil {
		t.Fatal(err)
	}
	previousHash, err := hashDiskDir(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	man := loadSeedManifest(root)
	man.Skills[name] = previousHash
	saveSeedManifest(root, man)
	writeSeedComplete(root, name, previousHash)
	// A non-directory staging obstruction makes the update fail before any
	// deletion. The previous known-good copy must remain untouched.
	staging := filepath.Join(root, ".seed-staging-"+name)
	if err := os.WriteFile(staging, []byte("obstruction"), 0o644); err != nil {
		t.Fatal(err)
	}
	installBuiltinSkills(dir)
	if got := readSeedFile(t, dir, name, "SKILL.md"); got != previous {
		t.Fatal("current copy was deleted or replaced despite staging failure")
	}
}

func TestInstallBuiltinSkillsLegacyManifestWithoutMarkerBacksUpUserEdits(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := "netcfg-studio"
	root := filepath.Join(dir, "skills", ".system")
	if err := os.Remove(seedCompletePath(root, name)); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, name, "SKILL.md")
	edited := readSeedFile(t, dir, name, "SKILL.md") + "\n<!-- edit made by an older release -->\n"
	if err := os.WriteFile(target, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	installBuiltinSkills(dir)
	backups, err := os.ReadDir(filepath.Join(dir, "skills", ".seed-backup"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("legacy user edit was replaced without a backup: %v", err)
	}
	preserved := false
	for _, backup := range backups {
		raw, err := os.ReadFile(filepath.Join(dir, "skills", ".seed-backup", backup.Name(), "SKILL.md"))
		if err == nil && string(raw) == edited {
			preserved = true
		}
	}
	if !preserved {
		t.Fatal("legacy user edit was not found in any backup")
	}
}

func TestInstallBuiltinSkillsRestoresInterruptedSwap(t *testing.T) {
	dir := t.TempDir()
	installBuiltinSkills(dir)
	name := "netcfg-studio"
	root := filepath.Join(dir, "skills", ".system")
	if err := os.Rename(filepath.Join(root, name), filepath.Join(root, ".seed-rollback-"+name)); err != nil {
		t.Fatal(err)
	}
	installBuiltinSkills(dir)
	if _, err := os.Stat(filepath.Join(root, ".seed-rollback-"+name)); !os.IsNotExist(err) {
		t.Fatalf("rollback directory was not recovered: %v", err)
	}
	if got := readSeedFile(t, dir, name, "SKILL.md"); len(got) == 0 {
		t.Fatal("restored skill is empty")
	}
}
