package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/junzhoublog/timdft/backend/log"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const validationTTL = 2 * time.Hour

type validationRecord struct {
	ID           string `json:"id"`
	ScriptHash   string `json:"script_hash"`
	RulesVersion string `json:"rules_version"`
	CreatedAt    int64  `json:"created_at"`
}

type changeRecord struct {
	ID           string `json:"id"`
	SessionID    string `json:"session_id"`
	ScriptHash   string `json:"script_hash"`
	ValidationID string `json:"validation_id"`
	ApprovalID   string `json:"approval_id"`
	State        string `json:"state"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	// DeviceKey identifies the physical device, so two sessions to the same
	// device share one active-change slot. DeviceIdentified is false when the
	// name could not be resolved and the key fell back to the session id.
	DeviceKey        string `json:"device_key,omitempty"`
	DeviceIdentified bool   `json:"device_identified,omitempty"`
	// BaselineHash fingerprints the running configuration at approval time.
	// Empty means the read-back was unavailable; BaselineNote says why, so the
	// missing drift protection is visible instead of silent.
	BaselineHash string `json:"baseline_hash,omitempty"`
	BaselineNote string `json:"baseline_note,omitempty"`
}

// deviceKey resolves the physical device behind a session. DeviceName is parsed
// from the vendor prompt; when it is unknown we conservatively fall back to the
// session id (the previous per-session behaviour) and report that the device
// was not identified, so the caller can surface the weaker guarantee.
// It goes through s.deviceName so a transient parsing miss reuses the session's
// last known device name instead of degrading to a session-scoped key (F47).
func (s *Server) deviceKey(sessionID string) (string, bool) {
	if name := strings.TrimSpace(s.deviceName(sessionID)); name != "" {
		return "device:" + strings.ToLower(name), true
	}
	return "session:" + sessionID, false
}

// captureConfigBaseline fingerprints the running configuration so execution can
// detect drift. A capture failure is recorded, not fatal: shells and sessions
// without a foreground engine cannot be read back, and refusing to approve
// would break those flows. The note travels to the caller.
func (s *Server) captureConfigBaseline(ctx context.Context, sessionID string) (hash, note string) {
	if s.env.Foreground == nil || !s.netdevSession(sessionID) {
		return "", "not a network-device console with a foreground engine"
	}
	text, _, err := s.readLiveConfig(ctx, sessionID, "")
	if err != nil {
		return "", err.Error()
	}
	return discipline.ConfigFingerprint(text, readCommandOrDefault("")), ""
}

type persistedChangeState struct {
	Validations []validationRecord `json:"validations"`
	Changes     []*changeRecord    `json:"changes"`
}

var criticalSummary = regexp.MustCompile(`检查结果:\s*(\d+)\s*严重`)

func normalizedScriptHash(script string) string {
	normalized := strings.TrimSpace(strings.ReplaceAll(script, "\r\n", "\n"))
	digest := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(digest[:])
}

func (s *Server) currentRulesVersion() string {
	digest := sha256.Sum256([]byte(s.buildInstructions()))
	return hex.EncodeToString(digest[:])
}

func netcfgAccepted(report string) bool {
	if strings.Contains(report, "(validator exit:") || strings.Contains(report, "结论: 存在严重问题") {
		return false
	}
	if match := criticalSummary.FindStringSubmatch(report); len(match) == 2 && match[1] != "0" {
		return false
	}
	return strings.TrimSpace(report) != ""
}

func (s *Server) changeStatePath() string {
	if s.env.StateDir == nil || strings.TrimSpace(s.env.StateDir()) == "" {
		return ""
	}
	return filepath.Join(s.env.StateDir(), "agent-changes.json")
}

func (s *Server) persistChangesLocked() {
	path := s.changeStatePath()
	if path == "" {
		return
	}
	state := persistedChangeState{}
	for _, record := range s.validations {
		state.Validations = append(state.Validations, record)
	}
	for _, record := range s.changes {
		state.Changes = append(state.Changes, record)
	}
	sort.Slice(state.Validations, func(i, j int) bool { return state.Validations[i].ID < state.Validations[j].ID })
	sort.Slice(state.Changes, func(i, j int) bool { return state.Changes[i].ID < state.Changes[j].ID })
	data, err := json.Marshal(state)
	if err != nil {
		log.Writef("mcp: marshal change state: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		log.Writef("mcp: create change state dir: %v", err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		log.Writef("mcp: write change state: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Writef("mcp: replace change state: %v", err)
		_ = os.Remove(tmp)
	}
}

func (s *Server) loadPersistedChanges() {
	path := s.changeStatePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var state persistedChangeState
	if err := json.Unmarshal(data, &state); err != nil {
		log.Writef("mcp: invalid change state; existing IDs remain unusable: %v", err)
		return
	}
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	s.validations = make(map[string]validationRecord, len(state.Validations))
	s.changes = make(map[string]*changeRecord, len(state.Changes))
	for _, record := range state.Validations {
		s.validations[record.ID] = record
	}
	for _, record := range state.Changes {
		// A process restart cannot prove an in-flight step completed. Require a
		// fresh validated plan instead of resuming an uncertain device state.
		// The awaiting-save states (executed / diff_reviewed) are demoted too:
		// the session id is ephemeral — a restart reconnects under a NEW
		// session id, so changeForSave's change_id/session check can never
		// match again and the device interlock (deviceKey) would stay taken
		// forever (F37, 2026-12-31). After a restart the operator re-runs the
		// change from a fresh validation.
		// "approved" is demoted for the same reason (F42, 2027-01-01): an
		// approved-but-never-executed plan is bound to the dead session id, so
		// executeApprovedChange's session check could never pass either —
		// without the demotion an abandoned dry_run locked the device across
		// restarts with no way out short of editing agent-changes.json.
		switch record.State {
		case "approving", "approved", "executing", "executed", "diff_reviewed":
			record.State = "failed"
			record.UpdatedAt = time.Now().Unix()
		}
		// Records written before device-level mutex have no key: backfill the
		// session-scoped one so they still interlock instead of colliding with
		// every other keyless record.
		if record.DeviceKey == "" {
			record.DeviceKey = "session:" + record.SessionID
		}
		s.changes[record.ID] = record
	}
}

func (s *Server) storeValidation(script string) validationRecord {
	record := validationRecord{
		ID: uuid.NewString(), ScriptHash: normalizedScriptHash(script),
		RulesVersion: s.currentRulesVersion(), CreatedAt: time.Now().Unix(),
	}
	s.changeMu.Lock()
	if s.validations == nil {
		s.validations = make(map[string]validationRecord)
	}
	s.validations[record.ID] = record
	s.persistChangesLocked()
	s.changeMu.Unlock()
	return record
}

func (s *Server) validationFor(script, validationID string) (validationRecord, error) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	record, ok := s.validations[validationID]
	if !ok {
		return validationRecord{}, fmt.Errorf("validation_id is unknown or expired; run timdft_netcfg_validate again")
	}
	if record.CreatedAt > 0 && time.Since(time.Unix(record.CreatedAt, 0)) > validationTTL {
		delete(s.validations, validationID)
		s.persistChangesLocked()
		return validationRecord{}, fmt.Errorf("validation_id expired; run timdft_netcfg_validate again")
	}
	if record.ScriptHash != normalizedScriptHash(script) {
		return validationRecord{}, fmt.Errorf("script hash differs from the validated content; run validation again")
	}
	if record.RulesVersion != s.currentRulesVersion() {
		return validationRecord{}, fmt.Errorf("rules version changed; run validation again")
	}
	return record, nil
}

func (s *Server) createChange(sessionID, script, validationID string) (*changeRecord, error) {
	validation, err := s.validationFor(script, validationID)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	deviceKey, identified := s.deviceKey(sessionID)
	change := &changeRecord{
		ID: uuid.NewString(), SessionID: sessionID, ScriptHash: validation.ScriptHash,
		ValidationID: validation.ID, State: "planned", CreatedAt: now, UpdatedAt: now,
		DeviceKey: deviceKey, DeviceIdentified: identified,
	}
	s.changeMu.Lock()
	if s.changes == nil {
		s.changes = make(map[string]*changeRecord)
	}
	s.changes[change.ID] = change
	s.persistChangesLocked()
	s.changeMu.Unlock()
	return change, nil
}

func activeChangeState(state string) bool {
	switch state {
	case "approving", "approved", "executing", "executed", "diff_reviewed":
		return true
	default:
		return false
	}
}

// approveChange finalises a dry_run plan into an approved change record.
//
// 计划级审批已取消（产品决定，v1.5.51）：dry_run 不再弹「Approve complete
// NetCfg plan」窗，审批统一交给 4 档命令审批策略——执行阶段由
// execNetdevCommand 对每条命令 gateExec（全部确认 / 写指令确认 / 高危指令确认 /
// 全部免确认）。这里只做设备互斥检查、采基线指纹并生成 approval_id（执行时仍须
// change_id + approval_id + validation_id 三 ID 绑定校验）。
func (s *Server) approveChange(ctx context.Context, req *sdkmcp.CallToolRequest, change *changeRecord, _ scriptPlanOut) error {
	if change == nil {
		return fmt.Errorf("change is required")
	}
	s.changeMu.Lock()
	for _, other := range s.changes {
		if other.ID != change.ID && other.DeviceKey == change.DeviceKey && activeChangeState(other.State) {
			s.changeMu.Unlock()
			return fmt.Errorf("another active change %s already owns this device (%s)", other.ID, change.DeviceKey)
		}
	}
	if change.State != "planned" {
		state := change.State
		s.changeMu.Unlock()
		return fmt.Errorf("change is not awaiting approval (state=%s)", state)
	}
	change.State = "approving"
	change.UpdatedAt = time.Now().Unix()
	s.persistChangesLocked()
	s.changeMu.Unlock()

	// Capture the baseline outside the lock: a live read-back can take tens of
	// seconds and must not block other change operations.
	baseline, note := s.captureConfigBaseline(ctx, change.SessionID)

	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	// Re-check the device interlock: another plan may have been approved while
	// the read-back ran.
	for _, other := range s.changes {
		if other.ID != change.ID && other.DeviceKey == change.DeviceKey && activeChangeState(other.State) {
			change.State = "rejected"
			change.UpdatedAt = time.Now().Unix()
			s.persistChangesLocked()
			return fmt.Errorf("another active change %s already owns this device (%s)", other.ID, change.DeviceKey)
		}
	}
	// approval_id 只是执行绑定的内部分配符；不再对应任何计划级弹窗。
	change.ApprovalID = uuid.NewString()
	change.BaselineHash = baseline
	change.BaselineNote = note
	change.State = "approved"
	change.UpdatedAt = time.Now().Unix()
	s.persistChangesLocked()
	return nil
}

func (s *Server) changeForExecution(ctx context.Context, changeID, validationID, approvalID, sessionID, script string) (*changeRecord, error) {
	if s.env.NetcfgValidate == nil {
		return nil, nil
	}
	if changeID == "" || validationID == "" || approvalID == "" {
		return nil, fmt.Errorf("execution requires validation_id, change_id and approval_id from an approved dry_run")
	}
	validation, err := s.validationFor(script, validationID)
	if err != nil {
		return nil, err
	}
	s.changeMu.Lock()
	change := s.changes[changeID]
	if change == nil || change.SessionID != sessionID || change.ScriptHash != validation.ScriptHash || change.ValidationID != validation.ID {
		s.changeMu.Unlock()
		return nil, fmt.Errorf("change_id does not match the validated session and script")
	}
	if change.ApprovalID == "" || change.ApprovalID != approvalID {
		s.changeMu.Unlock()
		return nil, fmt.Errorf("approval_id does not match the approved change plan")
	}
	if change.State != "approved" {
		state := change.State
		s.changeMu.Unlock()
		return nil, fmt.Errorf("change is not approved (state=%s); create a new validated dry_run", state)
	}
	baseline := change.BaselineHash
	s.changeMu.Unlock()

	// Drift check outside the lock. This is the optimistic-concurrency guard
	// that replaces a distributed lock: whoever changed the device since
	// approval — another instance, another session, or a human — the execute
	// step refuses to run on a stale plan.
	if baseline != "" {
		current, note := s.captureConfigBaseline(ctx, sessionID)
		if current == "" {
			return nil, fmt.Errorf("cannot re-verify the device configuration before execute (%s); re-run dry_run", note)
		}
		if current != baseline {
			s.changeMu.Lock()
			change.State = "stale"
			change.UpdatedAt = time.Now().Unix()
			s.persistChangesLocked()
			s.changeMu.Unlock()
			return nil, fmt.Errorf("device configuration changed since approval (baseline drift); re-validate and re-run dry_run before executing")
		}
	}

	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	// Re-check: another call may have consumed this change during the read-back.
	if change.State != "approved" {
		return nil, fmt.Errorf("change is not approved (state=%s); create a new validated dry_run", change.State)
	}
	change.State = "executing"
	change.UpdatedAt = time.Now().Unix()
	s.persistChangesLocked()
	return change, nil
}

func (s *Server) finishChange(change *changeRecord, failed bool) {
	if change == nil {
		return
	}
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	if failed {
		change.State = "failed"
	} else {
		change.State = "executed"
	}
	change.UpdatedAt = time.Now().Unix()
	s.persistChangesLocked()
}

func (s *Server) markDiffReviewed(changeID, sessionID string) error {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	change := s.changes[changeID]
	if change == nil || change.SessionID != sessionID {
		return fmt.Errorf("change_id does not match session_id")
	}
	if change.State != "executed" {
		return fmt.Errorf("change must be executed before ConfigDiff review (state=%s)", change.State)
	}
	change.State = "diff_reviewed"
	change.UpdatedAt = time.Now().Unix()
	s.persistChangesLocked()
	return nil
}

func (s *Server) changeForSave(changeID, sessionID string) error {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	if changeID == "" {
		for _, change := range s.changes {
			// Only an ACTIVE change blocks a direct save (F43): a failed /
			// planned / cancelled plan owns no pending review, so keeping the
			// operator from saving the commands that DID succeed would force a
			// whole new five-step change just to save. Active states still
			// require their own change_id after ConfigDiff.
			if change.SessionID == sessionID && activeChangeState(change.State) {
				return fmt.Errorf("this session has an unfinished change; save requires its change_id after ConfigDiff")
			}
		}
		return nil
	}
	change := s.changes[changeID]
	if change == nil || change.SessionID != sessionID {
		return fmt.Errorf("change_id does not match session_id")
	}
	if change.State != "diff_reviewed" {
		return fmt.Errorf("save requires a completed ConfigDiff review (state=%s)", change.State)
	}
	return nil
}

// dropPlannedChange removes a change record that never advanced past
// planned. A dry_run rejected by the device interlock used to leave its
// planned record behind in agent-changes.json (O5) — the record owns no
// device state and nothing can be done with it, so it is simply removed.
func (s *Server) dropPlannedChange(changeID string) {
	if changeID == "" {
		return
	}
	s.changeMu.Lock()
	if c := s.changes[changeID]; c != nil && c.State == "planned" {
		delete(s.changes, changeID)
		s.persistChangesLocked()
	}
	s.changeMu.Unlock()
}

// cancelChange abandons a change the operator decided not to proceed with
// (F42/F43). Only plans that never ran device commands (planned / approved) or
// stopped midway (failed / stale) can be cancelled: once commands ran, the
// device state still owes a ConfigDiff review and save, so executed /
// diff_reviewed / saved changes are refused. Cancelling releases the device
// interlock (cancelled is not an active state) and unblocks a direct save.
func (s *Server) cancelChange(changeID, sessionID string) (*changeRecord, error) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	change := s.changes[changeID]
	if change == nil {
		return nil, fmt.Errorf("change_id is unknown")
	}
	// session_id is optional so a plan left over from a previous session (or a
	// restart) can still be abandoned; when given it must own the change.
	if sessionID != "" && change.SessionID != sessionID {
		return nil, fmt.Errorf("change_id does not match session_id")
	}
	switch change.State {
	case "planned", "approved", "failed", "stale":
		change.State = "cancelled"
		change.UpdatedAt = time.Now().Unix()
		s.persistChangesLocked()
		return change, nil
	case "executed", "diff_reviewed":
		return nil, fmt.Errorf("change cannot be cancelled in state=%s; run timdft_config_diff (change_id) and then timdft_save_gate", change.State)
	case "saved":
		return nil, fmt.Errorf("change cannot be cancelled: it is already saved")
	default:
		return nil, fmt.Errorf("change cannot be cancelled in state=%s", change.State)
	}
}

func (s *Server) markSaved(changeID string) {
	if changeID == "" {
		return
	}
	s.changeMu.Lock()
	if change := s.changes[changeID]; change != nil {
		change.State = "saved"
		change.UpdatedAt = time.Now().Unix()
		s.persistChangesLocked()
	}
	s.changeMu.Unlock()
}
