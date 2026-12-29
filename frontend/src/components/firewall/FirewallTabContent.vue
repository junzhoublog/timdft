<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('firewall.title')"
    width="72%"
    :close-on-click-modal="false"
    :close-on-press-escape="false"
    destroy-on-close
    class="firewall-dialog"
    style="display:flex; flex-direction:column; height:88vh; border-radius:var(--radius-sm);"
    @update:model-value="(v: boolean) => {
      if (!v) handleDialogClose()
      emit('update:visible', v)
    }"
  >
    <div class="fw-content">
      <!-- ── Connection selector + status switches ── -->
      <div class="fw-hostbar">
        <div class="fw-host-left">
          <span class="fw-host-ic"><el-icon><Shield /></el-icon></span>
          <span class="ctl-label">{{ t('firewall.host') }}</span>
          <el-select
            v-model="selectedRemoteConn"
            class="fw-host-select"
            :placeholder="t('firewall.hostPlaceholder')"
            filterable
            @change="onRemoteConnChange"
          >
            <el-option
              v-for="conn in remoteConnections"
              :key="conn.id"
              :value="conn.id"
              :label="`${conn.name}  (${conn.user}@${conn.host})`"
            />
          </el-select>
          <el-button class="flat-btn" :disabled="!selectedRemoteConn || loading || busy" @click="refreshConfig">
            {{ t('firewall.refresh') }}
          </el-button>
          <el-button v-if="noPermission" class="flat-btn" @click="elevate">以管理员身份重启</el-button>
        </div>
        <div class="fw-host-switches">
          <div class="fw-switch-cell" :class="{ on: !!status && !!status.active }">
            <span class="fw-cell-dot" />
            <span class="fw-switch-label">{{ t('firewall.status') }}</span>
            <el-switch
              v-if="status"
              size="small"
              :model-value="status.active"
              :loading="busy"
              :disabled="!selectedRemoteConn || !canModify"
              @change="(v: boolean | string | number) => toggleEnabled(!!v)"
            />
            <span v-if="status" class="fw-state-word" :class="status.active ? 'on' : 'off'">
              {{ status.active ? t('firewall.on') : t('firewall.off') }}
            </span>
            <span
              v-if="status && status.backend"
              class="fw-backend"
              :class="{ 'fw-backend-on': status.active }"
            >{{ displayBackend(status.backend) }}</span>
          </div>
          <div class="fw-switch-cell">
            <span class="fw-switch-label">{{ t('firewall.autoStart') }}</span>
            <el-switch
              v-if="status"
              size="small"
              :model-value="status.autoStart"
              :loading="autostartBusy"
              :disabled="!selectedRemoteConn || !canModify"
              @change="(v: boolean | string | number) => toggleAutoStart(!!v)"
            />
          </div>
        </div>
      </div>

      <template v-if="selectedRemoteConn">
        <!-- ── Loading state (initial probe) ── -->
        <div v-if="loading && !status && !notInstalled && !noPermission" class="fw-loading-state">
          <span class="fw-spinner" />
        </div>

        <el-alert
          v-if="notInstalled"
          :title="t('firewall.notInstalled')"
          type="warning"
          :closable="false"
          show-icon
          class="fw-alert"
        />
        <el-alert
          v-else-if="noPermission"
          :title="t('firewall.noPermission')"
          type="error"
          :closable="false"
          show-icon
          class="fw-alert"
        />

        <template v-if="canManage">
          <!-- ── Allow port form ── -->
          <div class="fw-form srf">
            <div class="fw-form-head">
              <el-icon class="fw-head-ic"><Plus /></el-icon>
              <span class="t">{{ t('firewall.allowPortTitle') }}</span>
            </div>
            <div class="fw-form-row">
              <div class="fw-field fw-act">
                <span class="fw-field-label">{{ t('firewall.colActions') }}</span>
                <el-select v-model="formPort.action">
                  <el-option :value="'allow'" :label="t('firewall.allow')" />
                  <el-option :value="'deny'" :label="t('firewall.deny')" />
                </el-select>
              </div>
              <div class="fw-field fw-proto">
                <span class="fw-field-label">{{ t('firewall.colProto') }}</span>
                <el-select v-model="formPort.protocol">
                  <el-option value="tcp" label="TCP" />
                  <el-option value="udp" label="UDP" />
                </el-select>
              </div>
              <div class="fw-field fw-port">
                <span class="fw-field-label">{{ t('firewall.colPort') }}</span>
                <el-input v-model="formPort.port" :placeholder="t('firewall.portPlaceholder')" clearable />
              </div>
              <div class="fw-field fw-source">
                <span class="fw-field-label">{{ t('firewall.colSource') }}</span>
                <el-input v-model="formPort.source" :placeholder="t('firewall.sourcePlaceholder')" clearable />
              </div>
              <el-button
                type="primary"
                class="fw-add"
                :class="{ 'is-deny': formPort.action === 'deny' }"
                :disabled="!canAdd || busy"
                @click="addRule"
              >
                {{ formPort.action === 'allow' ? t('firewall.allow') : t('firewall.deny') }}
              </el-button>
            </div>
            <div class="fw-tip">{{ t('firewall.portHint') }} · {{ t('firewall.editHint') }}</div>
          </div>

          <!-- ── 规则工具条：搜索 / 仅工具箱规则 / 快捷模板 ── -->
          <div class="fw-tools srf">
            <el-input v-model="ruleSearch" size="small" class="fw-search" placeholder="搜索规则名或端口 / 协议" clearable />
            <el-checkbox v-model="toolboxOnly" size="small">仅工具箱规则</el-checkbox>
            <span class="fw-templates">
              <span class="fw-tpl-lab">快捷模板：</span>
              <el-button v-for="t in quickTemplates" :key="t.label" size="small" class="flat-btn" @click="applyTemplate(t)">{{ t.label }}</el-button>
            </span>
          </div>

          <!-- ── Rules list ── -->
          <div class="fw-rules srf">
            <div class="fw-rules-head">
              <span class="fw-rules-title">
                <el-icon class="fw-head-ic"><ScrollText /></el-icon>
                <span class="t">{{ t('firewall.rulesTitle') }}</span>
                <span class="fw-count">{{ rules.length }}</span>
              </span>
              <span v-if="hasUnsavedChanges" class="pill p-pending"><i class="pill-dot" />{{ t('firewall.unsaved') }}</span>
              <span v-else-if="needsApply" class="pill p-pending"><i class="pill-dot" />{{ t('firewall.savedNotApplied') }}</span>
            </div>
            <el-table :data="filteredRules" v-loading="loading" size="small" empty-text="" class="fw-table" height="100%">
              <template #empty>
                <div class="fw-table-empty">
                  <el-icon class="empty-ic"><Inbox /></el-icon>
                  <span class="dim-txt">{{ notInstalled ? t('firewall.notInstalled') : t('firewall.rulesEmpty') }}</span>
                </div>
              </template>
              <el-table-column :label="t('firewall.colPort')" prop="port" min-width="110">
                <template #default="{ row }">
                  <span class="mono fw-port-cell">{{ row.port }}</span>
                </template>
              </el-table-column>
              <el-table-column :label="t('firewall.colProto')" prop="protocol" width="90">
                <template #default="{ row }">
                  <span class="proto-chip" :class="row.protocol">{{ String(row.protocol).toUpperCase() }}</span>
                </template>
              </el-table-column>
              <el-table-column :label="t('firewall.colSource')" prop="source" min-width="130">
                <template #default="{ row }">
                  <span class="mono" :class="{ 'dim-txt': !row.source }">{{ row.source || t('firewall.any') }}</span>
                </template>
              </el-table-column>
              <el-table-column :label="t('firewall.colPersist')" width="100">
                <template #default="{ row }">
                  <span class="persist-pill" :class="row.persist === 'temporary' ? 'temp' : 'perm'">
                    {{ row.persist === 'temporary' ? t('firewall.temp') : t('firewall.perm') }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column :label="t('firewall.colActions')" width="80" align="center">
                <template #default="{ row }">
                  <el-button link type="danger" class="fw-del" @click="removeRule(row)">{{ t('firewall.delete') }}</el-button>
                </template>
              </el-table-column>
            </el-table>
          </div>

          <div class="fw-actions srf">
            <div class="fw-tip warn ssh-hint">
              <el-icon class="fw-tip-ic"><ShieldAlert /></el-icon>
              <span>
                <template v-if="isFirewalld">{{ t('firewall.sshCheckHint', { port: selectedSshPort }) }}</template>
                <template v-else>{{ t('firewall.ufwApplyHint', { port: selectedSshPort }) }}</template>
              </span>
            </div>
            <div class="fw-action-buttons">
              <el-button class="flat-btn" :loading="saving" :disabled="!hasUnsavedChanges || busy" @click="saveConfig">
                {{ t('firewall.saveConfig') }}
              </el-button>
              <el-button v-if="isFirewalld" type="primary" :loading="applying" :disabled="busy" @click="applyConfig">
                {{ t('firewall.applyConfig') }}
              </el-button>
            </div>
          </div>
        </template>
      </template>
      <template v-else>
        <div class="fw-empty">
          <span class="fw-empty-ic"><el-icon><Shield /></el-icon></span>
          <span class="dim-txt">{{ t('firewall.selectHostFirst') }}</span>
        </div>
      </template>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { Events } from '@wailsio/runtime'
import { Shield, ShieldAlert, Plus, ScrollText, Inbox } from '@lucide/vue'
import {
  FirewallProbe,
  FirewallSetEnabled,
  FirewallSetAutoStart,
  FirewallSaveConfig,
  FirewallApplyConfig,
  FirewallListRules,
  ElevateSelf
} from '../../../bindings/github.com/junzhoublog/timdft/app'
import { ElMessageBox } from 'element-plus'
import { msg } from '../../services/message'
import { useI18n } from '../../i18n'
import { useConnectionStore } from '../../stores/connectionStore'
import { useRemoteCaptureCredentials } from '../../composables/useRemoteCaptureCredentials'

defineOptions({ name: 'FirewallTabContent' })

defineProps<{ visible?: boolean }>()
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
}>()

const { t } = useI18n()
const connectionStore = useConnectionStore()
const { resolveRemoteCaptureCredentials, invalidRemoteCaptureCredentials } = useRemoteCaptureCredentials()

// ── State ──
const remoteConnections = computed(() => connectionStore.connections.filter(c => c.type === 'ssh'))
const selectedRemoteConn = ref('')
const status = ref<any>(null)
const rules = ref<any[]>([])
/* 规则搜索 / 仅工具箱规则 / 快捷模板（对齐参考防火墙页） */
const ruleSearch = ref('')
const toolboxOnly = ref(false)
const toolboxKeys = ref<Set<string>>(new Set())
const quickTemplates = [
  { label: 'RDP 3389', protocol: 'tcp', port: '3389' },
  { label: 'HTTP 80', protocol: 'tcp', port: '80' },
  { label: 'HTTPS 443', protocol: 'tcp', port: '443' },
  { label: 'DNS 53', protocol: 'udp', port: '53' },
  { label: 'TFTP 69', protocol: 'udp', port: '69' },
  { label: 'Syslog 514', protocol: 'udp', port: '514' },
]
const filteredRules = computed(() => {
  const kw = ruleSearch.value.trim().toLowerCase()
  return rules.value.filter(r => {
    if (toolboxOnly.value && !toolboxKeys.value.has(ruleKey(r))) return false
    if (!kw) return true
    return `${r.port} ${r.protocol} ${r.source || ''}`.toLowerCase().includes(kw)
  })
})
function applyTemplate(t: any) {
  formPort.value.action = 'allow'
  formPort.value.protocol = t.protocol
  formPort.value.port = t.port
  formPort.value.source = ''
}
const savedRules = ref<any[]>([])
const needsApply = ref(false)
const loading = ref(false)
const busy = ref(false)
const autostartBusy = ref(false)
const saving = ref(false)
const applying = ref(false)

// 权限/安装状态：由后端返回的错误推导。
const notInstalled = ref(false)
const noPermission = ref(false)

const formPort = ref({
  action: 'allow' as 'allow' | 'deny',
  protocol: 'tcp' as 'tcp' | 'udp',
  port: '',
  source: ''
})

const canManage = computed(() => !!selectedRemoteConn.value && !!status.value && !notInstalled.value && !noPermission.value)
const canModify = computed(() => !!selectedRemoteConn.value && !notInstalled.value && !noPermission.value)
const canAdd = computed(() => !!formPort.value.port.trim() && canManage.value)
const isFirewalld = computed(() => status.value?.backend === 'firewalld')
const selectedSshPort = computed(() => {
  const conn = remoteConnections.value.find(c => c.id === selectedRemoteConn.value)
  return Number(conn?.port) || 22
})

function ruleKey(rule: any): string {
  return [rule.direction, rule.protocol, rule.port, rule.source || ''].join('|')
}

function comparableRules(items: any[]): string {
  return items.map(ruleKey).sort().join('\n')
}

const hasUnsavedChanges = computed(() => comparableRules(rules.value) !== comparableRules(savedRules.value))

function displayBackend(backend: string): string {
  if (backend === 'firewalld') return 'firewalld'
  if (backend === 'ufw') return 'ufw'
  if (backend === 'none') return t('firewall.unsupported')
  return backend || t('firewall.unknown')
}

function handleDialogClose() {
  status.value = null
  rules.value = []
  savedRules.value = []
  needsApply.value = false
  selectedRemoteConn.value = ''
  notInstalled.value = false
  noPermission.value = false
}

// 认证失败判断、凭据重试，与远端抓包一致。
function isSshAuthError(e: any): boolean {
  const m = String(e?.message || e || '')
  return /unable to authenticate|handshake failed|authentication failed|no supported methods|permission denied by server/i.test(m)
}

async function withSshAuthRetry<T>(
  op: (cred: { user: string; password: string }) => Promise<T>
): Promise<T> {
  const connId = selectedRemoteConn.value
  for (let attempt = 0; attempt < 3; attempt++) {
    const cred = await resolveRemoteCaptureCredentials(connId)
    if (cred === null) throw new Error('cancel')
    try {
      return await op(cred)
    } catch (e: any) {
      if (isSshAuthError(e)) {
        invalidRemoteCaptureCredentials(connId)
        continue
      }
      throw e
    }
  }
  throw new Error('auth-retry-exhausted')
}

function classifyError(e: any) {
  const m = String(e?.message || e || '')
  notInstalled.value = /未安装支持的防火墙|no supported firewall/i.test(m)
  noPermission.value = /permission denied|operation not permitted|access denied|not a sudoers|must be root/i.test(m)
}

async function loadStatus() {
  if (!selectedRemoteConn.value) return
  const connId = selectedRemoteConn.value
  loading.value = true
  notInstalled.value = false
  noPermission.value = false
  status.value = null
  try {
    status.value = await withSshAuthRetry((cred) => FirewallProbe(connId, cred.user, cred.password))
    if (status.value && status.value.backend === 'none') {
      notInstalled.value = true
    }
  } catch (e: any) {
    if (e?.message === 'cancel') return
    classifyError(e)
    if (notInstalled.value) return
    if (!noPermission.value) {
      msg.error(e?.message || t('firewall.loadFailed'))
    }
  } finally {
    loading.value = false
  }
  if (status.value) await loadRules()
}

async function loadRules() {
  if (!selectedRemoteConn.value || !status.value || notInstalled.value) return
  const connId = selectedRemoteConn.value
  loading.value = true
  try {
    const persisted = (await withSshAuthRetry<any[]>((cred) => FirewallListRules(connId, cred.user, cred.password))) || []
    savedRules.value = persisted.map(rule => ({ ...rule }))
    rules.value = persisted.map(rule => ({ ...rule }))
  } catch (e: any) {
    if (e?.message !== 'cancel') classifyError(e)
  } finally {
    loading.value = false
  }
}

async function loadAll() {
  await loadStatus()
}

async function refreshConfig() {
  if (hasUnsavedChanges.value) {
    try {
      await ElMessageBox.confirm(t('firewall.discardConfirm'), t('firewall.unsaved'), {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel')
      })
    } catch {
      return
    }
  }
  await loadAll()
}

async function onRemoteConnChange() {
  status.value = null
  rules.value = []
  savedRules.value = []
  needsApply.value = false
  notInstalled.value = false
  noPermission.value = false
  await loadStatus()
}

async function toggleEnabled(enable: boolean) {
  if (!selectedRemoteConn.value) return
  const connId = selectedRemoteConn.value
  busy.value = true
  try {
    await withSshAuthRetry((cred) => FirewallSetEnabled(connId, cred.user, cred.password, enable))
    status.value = await withSshAuthRetry((cred) => FirewallProbe(connId, cred.user, cred.password))
    msg.success(enable ? t('firewall.enabledOk') : t('firewall.disabledOk'))
  } catch (e: any) {
    if (e?.message !== 'cancel') {
      classifyError(e)
      if (noPermission.value) msg.error(t('firewall.noPermission'))
      else msg.error(e?.message || t('firewall.opFailed'))
    }
  } finally {
    busy.value = false
  }
}

async function toggleAutoStart(enable: boolean) {
  if (!selectedRemoteConn.value) return
  const connId = selectedRemoteConn.value
  if (!enable) {
    // 关闭开机自启不影响当前已运行的防火墙，仅取消重启后的自动加载，需向用户说明。
    try {
      await ElMessageBox.confirm(t('firewall.autoStartOffConfirm'), t('firewall.autoStart'), {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel')
      })
    } catch {
      return
    }
  }
  autostartBusy.value = true
  try {
    await withSshAuthRetry((cred) => FirewallSetAutoStart(connId, cred.user, cred.password, enable))
    status.value = await withSshAuthRetry((cred) => FirewallProbe(connId, cred.user, cred.password))
    msg.success(enable ? t('firewall.autoStartOnOk') : t('firewall.autoStartOffOk'))
  } catch (e: any) {
    if (e?.message !== 'cancel') {
      classifyError(e)
      if (noPermission.value) msg.error(t('firewall.noPermission'))
      else msg.error(e?.message || t('firewall.opFailed'))
    }
  } finally {
    autostartBusy.value = false
  }
}

function addRule() {
  if (!canAdd.value || busy.value) return
  const rule = {
    direction: 'in',
    protocol: formPort.value.protocol,
    port: formPort.value.port.trim(),
    source: formPort.value.source.trim(),
    persist: 'permanent'
  }
  if (formPort.value.action === 'allow') {
    if (!rules.value.some(item => ruleKey(item) === ruleKey(rule))) {
      rules.value.push(rule)
      toolboxKeys.value.add(ruleKey(rule))
    }
  } else {
    rules.value = rules.value.filter(item => !(
      item.direction === rule.direction && item.protocol === rule.protocol && item.port === rule.port && (item.source || '') === (rule.source || '')
    ))
  }
  formPort.value.port = ''
  formPort.value.source = ''
}

function removeRule(row: any) {
  if (busy.value) return
  const key = ruleKey(row)
  rules.value = rules.value.filter(item => ruleKey(item) !== key)
}

async function saveConfig() {
  if (!selectedRemoteConn.value || !hasUnsavedChanges.value || busy.value) return
  const connId = selectedRemoteConn.value
  busy.value = true
  saving.value = true
  try {
    const desired = rules.value.map(rule => ({ ...rule, persist: 'permanent' }))
    await withSshAuthRetry((cred) => FirewallSaveConfig(connId, cred.user, cred.password, desired))
    savedRules.value = desired.map(rule => ({ ...rule }))
    needsApply.value = status.value?.backend === 'firewalld'
    msg.success(t(needsApply.value ? 'firewall.saveOk' : 'firewall.saveOkUfw'))
  } catch (e: any) {
    if (e?.message !== 'cancel') {
      classifyError(e)
      if (noPermission.value) msg.error(t('firewall.noPermission'))
      else msg.error(e?.message || t('firewall.opFailed'))
    }
  } finally {
    saving.value = false
    busy.value = false
  }
}

async function applyConfig() {
  if (!selectedRemoteConn.value || busy.value) return
  if (hasUnsavedChanges.value) {
    try {
      await ElMessageBox.confirm(t('firewall.applyUnsavedConfirm'), t('firewall.applyConfig'), {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel')
      })
    } catch {
      return
    }
  }
  const connId = selectedRemoteConn.value
  busy.value = true
  applying.value = true
  try {
    await withSshAuthRetry((cred) => FirewallApplyConfig(connId, cred.user, cred.password))
    needsApply.value = false
    msg.success(t('firewall.applyOk'))
  } catch (e: any) {
    if (e?.message !== 'cancel') {
      classifyError(e)
      if (noPermission.value) msg.error(t('firewall.noPermission'))
      else msg.error(e?.message || t('firewall.opFailed'))
    }
  } finally {
    applying.value = false
    busy.value = false
  }
}

// F27：非管理员上下文提供提权入口（UAC 确认后以管理员身份重启 TIMDFT）。
async function elevate() {
  try {
    await ElevateSelf()
    msg.success('已请求以管理员身份重启。UAC 通过后请关闭当前实例，使用新启动的管理员实例。')
  } catch (e: any) {
    msg.error(e?.message || String(e))
  }
}

let unsub: (() => void) | undefined
onMounted(() => {
  unsub = Events.On('firewall:error', () => { /* handled via call returns */ })
})
onUnmounted(() => {
  unsub?.()
})
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙仪表配色；浅色主题自动适配（与 PingTest 同一套 token 约定） */
.firewall-dialog {
  --fw-bg1: #0b1220;
  --fw-panel: #111c30;
  --fw-panel-2: #182741;
  --fw-line: rgba(148, 163, 184, .18);
  --fw-line-soft: rgba(148, 163, 184, .10);
  --fw-text: #e6edf7;
  --fw-muted: #8fa3bf;
  --fw-cyan: #2dd4bf;
  --fw-cyan-dim: rgba(45, 212, 191, .12);
  --fw-cyan-strong: #14b8a6;
  --fw-green: #34d399;
  --fw-amber: #fbbf24;
  --fw-orange: #fb923c;
  --fw-rose: #fb7185;
  --fw-font: var(--font-mono, 'JetBrains Mono Variable', monospace);

  background: var(--fw-bg1);
  border: 1px solid var(--fw-line);
  color: var(--fw-text);

  /* Element Plus 内部件跟随海军蓝面板 */
  --el-bg-color: var(--fw-panel);
  --el-bg-color-page: var(--fw-bg1);
  --el-bg-color-overlay: var(--fw-panel);
  --el-fill-color-blank: var(--fw-panel-2);
  --el-fill-color: var(--fw-panel-2);
  --el-fill-color-light: var(--fw-panel-2);
  --el-fill-color-lighter: var(--fw-panel-2);
  --el-text-color-primary: var(--fw-text);
  --el-text-color-regular: var(--fw-text);
  --el-text-color-secondary: var(--fw-muted);
  --el-text-color-placeholder: var(--fw-muted);
  --el-text-color-disabled: color-mix(in srgb, var(--fw-muted) 55%, transparent);
  --el-border-color: var(--fw-line);
  --el-border-color-light: var(--fw-line-soft);
  --el-border-color-lighter: var(--fw-line-soft);
  --el-border-color-hover: var(--fw-cyan);
  --el-color-primary: var(--fw-cyan-strong);
  --el-color-primary-light-3: color-mix(in srgb, var(--fw-cyan-strong) 70%, var(--fw-panel));
  --el-color-primary-light-5: color-mix(in srgb, var(--fw-cyan-strong) 50%, var(--fw-panel));
  --el-color-primary-light-7: color-mix(in srgb, var(--fw-cyan-strong) 30%, var(--fw-panel));
  --el-color-primary-light-8: color-mix(in srgb, var(--fw-cyan-strong) 20%, var(--fw-panel));
  --el-color-primary-light-9: color-mix(in srgb, var(--fw-cyan-strong) 10%, var(--fw-panel));
  --el-color-primary-dark-2: color-mix(in srgb, var(--fw-cyan-strong) 80%, black);
  --el-color-success: var(--fw-green);
  --el-color-warning: var(--fw-amber);
  --el-color-danger: var(--fw-rose);
  --el-color-error: var(--fw-rose);
  --el-color-info: var(--fw-muted);
  --el-mask-color: color-mix(in srgb, var(--fw-bg1) 72%, transparent);
  --el-disabled-bg-color: var(--fw-panel-2);
  --el-disabled-text-color: color-mix(in srgb, var(--fw-muted) 55%, transparent);
  --el-disabled-border-color: var(--fw-line-soft);
  --el-switch-on-color: var(--fw-cyan-strong);
  --el-switch-off-color: var(--fw-line);
}
:root[data-theme="light"] .firewall-dialog {
  --fw-bg1: #f4f6fa;
  --fw-panel: #ffffff;
  --fw-panel-2: #eef2f7;
  --fw-line: rgba(15, 23, 42, .14);
  --fw-line-soft: rgba(15, 23, 42, .08);
  --fw-text: #0f172a;
  --fw-muted: #5b6b82;
  --fw-cyan: #0d9488;
  --fw-cyan-dim: rgba(13, 148, 136, .10);
  --fw-cyan-strong: #0d9488;
  --fw-green: #059669;
  --fw-amber: #d97706;
  --fw-orange: #ea580c;
  --fw-rose: #e11d48;
}

.firewall-dialog :deep(.el-dialog__header) {
  margin: 0;
  padding: 0.75rem 1.125rem;
  background: linear-gradient(135deg, color-mix(in srgb, var(--fw-cyan) 7%, var(--fw-panel)), var(--fw-panel) 58%);
  border-bottom: 1px solid var(--fw-line-soft);
  flex-shrink: 0;
}
.firewall-dialog :deep(.el-dialog__title) {
  color: var(--fw-text);
  font-size: 0.9375rem;
  font-weight: 700;
  letter-spacing: 0.02em;
}
.firewall-dialog :deep(.el-dialog__headerbtn) {
  top: 0.5rem;
  right: 0.625rem;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-sm);
}
.firewall-dialog :deep(.el-dialog__headerbtn .el-dialog__close) { color: var(--fw-muted); font-size: 1rem; }
.firewall-dialog :deep(.el-dialog__headerbtn:hover .el-dialog__close) { color: var(--fw-cyan); }
.firewall-dialog :deep(.el-dialog__body) {
  flex: 1;
  min-height: 0;
  padding: 0.75rem 0.875rem 0.875rem;
  overflow: hidden;
  background: var(--fw-bg1);
}

.fw-content {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  height: 100%;
  min-height: 0;
  color: var(--fw-text);
  font-family: var(--font-ui);
}
.fw-hostbar, .fw-form, .fw-actions, .fw-alert { flex-shrink: 0; }

/* ── Host bar ── */
.fw-hostbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.625rem 0.75rem;
  padding: 0.625rem 0.75rem;
  background: linear-gradient(135deg, color-mix(in srgb, var(--fw-cyan) 6%, var(--fw-panel)), var(--fw-panel) 55%);
  border: 1px solid var(--fw-line-soft);
  border-radius: 0.75rem;
  box-shadow: var(--shadow-sm);
}
.fw-host-left { display: flex; align-items: center; gap: 0.5rem; min-width: 0; flex: 1; }
.fw-host-ic {
  flex-shrink: 0;
  display: flex; align-items: center; justify-content: center;
  width: 2rem; height: 2rem; border-radius: 0.5rem;
  background: var(--fw-cyan-dim);
  border: 1px solid color-mix(in srgb, var(--fw-cyan) 28%, transparent);
  color: var(--fw-cyan); font-size: 1rem;
}
.fw-host-select { flex: 1; min-width: 10rem; }
.fw-host-switches { display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem 1.25rem; flex-shrink: 0; }
.ctl-label { color: var(--fw-muted); font-size: 0.75rem; white-space: nowrap; }
.fw-switch-cell {
  display: flex; align-items: center; gap: 0.375rem;
  padding: 0.3125rem 0.625rem;
  border-radius: 0.5rem;
  border: 1px solid transparent;
  transition: border-color 0.15s ease, background 0.15s ease;
}
.fw-switch-cell.on {
  border-color: color-mix(in srgb, var(--fw-green) 28%, transparent);
  background: color-mix(in srgb, var(--fw-green) 6%, transparent);
}
.fw-cell-dot {
  width: 0.4375rem; height: 0.4375rem; border-radius: 50%;
  background: var(--fw-line); flex-shrink: 0;
}
.fw-switch-cell.on .fw-cell-dot {
  background: var(--fw-green);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--fw-green) 20%, transparent);
}
.fw-switch-label { font-size: 0.75rem; color: var(--fw-muted); white-space: nowrap; }
.fw-state-word { font-size: 0.75rem; font-weight: 600; white-space: nowrap; }
.fw-state-word.on { color: var(--fw-green); }
.fw-state-word.off { color: var(--fw-muted); }
.fw-backend {
  font-family: var(--fw-font); font-size: 0.6875rem;
  padding: 0.125rem 0.5rem; border-radius: 0.3125rem;
  border: 1px solid var(--fw-line-soft);
  background: var(--fw-panel-2); color: var(--fw-muted);
  white-space: nowrap;
}
.fw-backend-on {
  color: var(--fw-green);
  border-color: color-mix(in srgb, var(--fw-green) 30%, transparent);
  background: color-mix(in srgb, var(--fw-green) 8%, transparent);
}

/* ── Panels ── */
.srf {
  border: 1px solid var(--fw-line-soft);
  border-radius: 0.75rem;
  padding: 0.75rem 0.875rem;
  background: var(--fw-panel);
  box-shadow: var(--shadow-sm);
}
.t { color: var(--fw-text); font-weight: 700; font-size: 0.875rem; }
.dim-txt { color: var(--fw-muted); font-size: 0.8125rem; }
.mono { font-family: var(--fw-font); font-size: 0.75rem; }
.fw-head-ic { color: var(--fw-cyan); font-size: 0.9375rem; }

/* ── Alerts (error / not-installed states) ── */
.fw-alert { margin: 0; border-radius: 0.625rem; border: 1px solid transparent; }
.fw-alert :deep(.el-alert__title) { font-size: 0.8125rem; line-height: 1.5; }
.fw-alert.el-alert--warning {
  background: color-mix(in srgb, var(--fw-amber) 9%, var(--fw-panel));
  border-color: color-mix(in srgb, var(--fw-amber) 30%, transparent);
}
.fw-alert.el-alert--warning :deep(.el-alert__icon) { color: var(--fw-amber); }
.fw-alert.el-alert--warning :deep(.el-alert__title) { color: var(--fw-text); }
.fw-alert.el-alert--error {
  background: color-mix(in srgb, var(--fw-rose) 9%, var(--fw-panel));
  border-color: color-mix(in srgb, var(--fw-rose) 30%, transparent);
}
.fw-alert.el-alert--error :deep(.el-alert__icon) { color: var(--fw-rose); }
.fw-alert.el-alert--error :deep(.el-alert__title) { color: var(--fw-text); }

/* ── Allow-port form ── */
.fw-form-head { display: flex; align-items: center; gap: 0.4375rem; margin-bottom: 0.625rem; }
.fw-form-row { display: flex; align-items: flex-end; gap: 0.625rem 0.75rem; flex-wrap: wrap; }
.fw-field { display: flex; flex-direction: column; gap: 0.25rem; min-width: 0; }
.fw-field-label {
  font-size: 0.6875rem; font-weight: 600; color: var(--fw-muted);
  letter-spacing: 0.02em;
}
.fw-act { width: 7rem; }
.fw-proto { width: 6.5rem; }
.fw-port { width: 9rem; }
.fw-source { flex: 1; min-width: 11rem; }
.fw-add { flex-shrink: 0; font-weight: 700; }
.fw-tip {
  display: flex; align-items: flex-start; gap: 0.4375rem;
  margin-top: 0.625rem;
  font-size: 0.75rem; color: var(--fw-muted); line-height: 1.55;
  padding: 0.4375rem 0.75rem;
  border-radius: 0.375rem;
  background: var(--fw-cyan-dim);
  border-left: 3px solid var(--fw-cyan);
  overflow-wrap: anywhere;
}
.fw-tip.warn {
  background: color-mix(in srgb, var(--fw-orange) 9%, transparent);
  border-left-color: var(--fw-orange);
}
.fw-tip-ic { flex-shrink: 0; margin-top: 0.125rem; color: var(--fw-orange); font-size: 0.9375rem; }

/* ── Rules table ── */
.fw-rules { display: flex; flex: 1; flex-direction: column; min-height: 8rem; overflow: hidden; }
.fw-rules-head {
  display: flex; flex-shrink: 0; align-items: center; justify-content: space-between;
  gap: 0.5rem; margin-bottom: 0.5rem;
}
.fw-rules-title { display: flex; align-items: center; gap: 0.4375rem; min-width: 0; }
.fw-count {
  font-family: var(--fw-font); font-size: 0.6875rem; font-weight: 700;
  color: var(--fw-muted);
  padding: 0.0625rem 0.4375rem; border-radius: 999px;
  background: var(--fw-panel-2); border: 1px solid var(--fw-line-soft);
}
.pill {
  display: inline-flex; align-items: center; gap: 0.3125rem;
  padding: 0.125rem 0.625rem; border-radius: 999px;
  font-size: 0.75rem; font-weight: 600; white-space: nowrap;
}
.p-pending {
  background: color-mix(in srgb, var(--fw-amber) 12%, transparent);
  color: var(--fw-amber);
  border: 1px solid color-mix(in srgb, var(--fw-amber) 30%, transparent);
}
.pill-dot {
  width: 0.375rem; height: 0.375rem; border-radius: 50%;
  background: currentColor; flex-shrink: 0;
  animation: fw-pulse 2s ease infinite;
}
@keyframes fw-pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.45; } }

.fw-table {
  flex: 1;
  width: 100%;
  min-height: 0;
  --el-table-text-color: var(--fw-text);
  --el-table-header-text-color: var(--fw-muted);
  --el-table-header-bg-color: var(--fw-panel-2);
  --el-table-tr-bg-color: var(--fw-panel);
  --el-table-bg-color: var(--fw-panel);
  --el-table-border-color: var(--fw-line-soft);
  --el-table-row-hover-bg-color: color-mix(in srgb, var(--fw-cyan) 6%, var(--fw-panel));
  border-radius: 0.5rem;
  overflow: hidden;
}
.fw-table :deep(th.el-table__cell) {
  font-size: 0.6875rem; font-weight: 600; letter-spacing: 0.03em;
}
.fw-table :deep(.el-table__cell) { padding: 0.5rem 0.625rem; }
.fw-table :deep(.el-table__empty-block) { background: var(--fw-panel); }
.fw-table-empty {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 0.5rem; padding: 2rem 1.25rem;
}
.fw-table-empty .empty-ic { font-size: 1.75rem; color: color-mix(in srgb, var(--fw-muted) 45%, transparent); }
.fw-port-cell { font-weight: 700; color: var(--fw-text); }
.proto-chip {
  display: inline-flex; align-items: center;
  font-family: var(--fw-font); font-size: 0.6875rem; font-weight: 700;
  letter-spacing: 0.04em;
  padding: 0.125rem 0.5rem; border-radius: 0.3125rem;
  border: 1px solid var(--fw-line-soft);
  background: var(--fw-panel-2); color: var(--fw-muted);
}
.proto-chip.tcp {
  color: var(--fw-cyan);
  border-color: color-mix(in srgb, var(--fw-cyan) 30%, transparent);
  background: var(--fw-cyan-dim);
}
.proto-chip.udp {
  color: var(--fw-orange);
  border-color: color-mix(in srgb, var(--fw-orange) 30%, transparent);
  background: color-mix(in srgb, var(--fw-orange) 10%, transparent);
}
.persist-pill {
  display: inline-flex; align-items: center;
  font-size: 0.6875rem; font-weight: 600;
  padding: 0.125rem 0.5rem; border-radius: 999px;
}
.persist-pill.perm {
  color: var(--fw-green);
  background: color-mix(in srgb, var(--fw-green) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--fw-green) 25%, transparent);
}
.persist-pill.temp {
  color: var(--fw-amber);
  background: color-mix(in srgb, var(--fw-amber) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--fw-amber) 28%, transparent);
}
.fw-del.el-button { font-weight: 600; }

/* ── Actions bar ── */
.fw-actions { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
.fw-actions .ssh-hint { flex: 1; margin-top: 0; min-width: 0; }
.fw-action-buttons { display: flex; gap: 0.5rem; flex-shrink: 0; }

/* ── Empty / loading states ── */
.fw-empty {
  flex: 1;
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 0.75rem; padding: 2.5rem 1.25rem; text-align: center;
}
.fw-empty-ic {
  display: grid; place-items: center;
  width: 3.5rem; height: 3.5rem; border-radius: 50%;
  border: 1px dashed var(--fw-line);
  background: var(--fw-panel);
  color: var(--fw-muted); font-size: 1.5rem;
}
.fw-loading-state { flex: 1; display: flex; align-items: center; justify-content: center; }
.fw-spinner {
  width: 1.25rem; height: 1.25rem; border-radius: 50%;
  border: 2px solid var(--fw-line);
  border-top-color: var(--fw-cyan);
  animation: fw-spin 0.8s linear infinite;
}
@keyframes fw-spin { to { transform: rotate(360deg); } }

/* ── Element Plus 控件细节 ── */
.fw-content :deep(.el-input__wrapper),
.fw-content :deep(.el-select__wrapper) {
  background: var(--fw-panel-2);
  box-shadow: 0 0 0 1px var(--fw-line) inset;
}
.fw-content :deep(.el-input__wrapper.is-focus),
.fw-content :deep(.el-select__wrapper.is-focused) {
  box-shadow: 0 0 0 1px var(--fw-cyan) inset, 0 0 0 3px var(--fw-cyan-dim);
}
.fw-content :deep(.el-input__inner),
.fw-content :deep(.el-select__selected-item),
.fw-content :deep(.el-select__placeholder) { color: var(--fw-text); }
.fw-content :deep(.el-select__placeholder.is-transparent) { color: var(--fw-muted); }
.fw-content :deep(.el-input.is-disabled .el-input__wrapper) {
  background: color-mix(in srgb, var(--fw-panel-2) 55%, transparent);
  box-shadow: 0 0 0 1px var(--fw-line-soft) inset;
}
.fw-content :deep(.el-switch.is-disabled) { opacity: 0.55; }

.flat-btn.el-button {
  --el-button-bg-color: transparent;
  --el-button-border-color: var(--fw-line);
  --el-button-text-color: var(--fw-muted);
  --el-button-hover-bg-color: var(--fw-panel-2);
  --el-button-hover-border-color: var(--fw-cyan);
  --el-button-hover-text-color: var(--fw-text);
  --el-button-active-bg-color: var(--fw-panel-2);
  --el-button-active-border-color: var(--fw-cyan);
  --el-button-active-text-color: var(--fw-text);
  --el-button-disabled-bg-color: transparent;
  --el-button-disabled-border-color: var(--fw-line-soft);
  --el-button-disabled-text-color: color-mix(in srgb, var(--fw-muted) 50%, transparent);
  font-weight: 500;
}
.fw-content :deep(.el-button--primary) {
  --el-button-bg-color: var(--fw-cyan);
  --el-button-border-color: var(--fw-cyan);
  --el-button-text-color: #042f2e;
  --el-button-hover-bg-color: color-mix(in srgb, var(--fw-cyan) 85%, #ffffff);
  --el-button-hover-border-color: color-mix(in srgb, var(--fw-cyan) 85%, #ffffff);
  --el-button-hover-text-color: #042f2e;
  --el-button-active-bg-color: color-mix(in srgb, var(--fw-cyan) 85%, #000000);
  --el-button-active-border-color: color-mix(in srgb, var(--fw-cyan) 85%, #000000);
  --el-button-active-text-color: #042f2e;
  --el-button-disabled-bg-color: color-mix(in srgb, var(--fw-cyan) 30%, var(--fw-panel));
  --el-button-disabled-border-color: transparent;
  --el-button-disabled-text-color: color-mix(in srgb, #042f2e 55%, transparent);
  font-weight: 700;
}
.fw-content :deep(.el-button--primary.is-deny) {
  --el-button-bg-color: var(--fw-rose);
  --el-button-border-color: var(--fw-rose);
  --el-button-text-color: #ffffff;
  --el-button-hover-bg-color: color-mix(in srgb, var(--fw-rose) 85%, #ffffff);
  --el-button-hover-border-color: color-mix(in srgb, var(--fw-rose) 85%, #ffffff);
  --el-button-hover-text-color: #ffffff;
  --el-button-active-bg-color: color-mix(in srgb, var(--fw-rose) 85%, #000000);
  --el-button-active-border-color: color-mix(in srgb, var(--fw-rose) 85%, #000000);
  --el-button-active-text-color: #ffffff;
  --el-button-disabled-bg-color: color-mix(in srgb, var(--fw-rose) 30%, var(--fw-panel));
  --el-button-disabled-border-color: transparent;
  --el-button-disabled-text-color: color-mix(in srgb, #ffffff 60%, transparent);
}
:root[data-theme="light"] .fw-content :deep(.el-button--primary) {
  --el-button-text-color: #ffffff;
  --el-button-hover-text-color: #ffffff;
  --el-button-active-text-color: #ffffff;
  --el-button-disabled-text-color: color-mix(in srgb, #ffffff 70%, transparent);
}

/* ── 可访问性 ── */
.fw-content :is(button, [role="button"]):focus-visible {
  outline: 2px solid var(--fw-cyan);
  outline-offset: 2px;
}
.fw-content :deep(.el-button:focus-visible) {
  outline: 2px solid var(--fw-cyan);
  outline-offset: 2px;
}
.fw-content :deep(.el-switch__input:focus-visible ~ .el-switch__core) {
  outline: 2px solid var(--fw-cyan);
  outline-offset: 2px;
}
.firewall-dialog :deep(.el-dialog__headerbtn:focus-visible) {
  outline: 2px solid var(--fw-cyan);
  outline-offset: 2px;
}

/* ── 响应式 ── */
@media (max-width: 760px) {
  .fw-hostbar { align-items: stretch; flex-direction: column; }
  .fw-host-switches { justify-content: flex-start; }
  .fw-act, .fw-proto { flex: 1; width: auto; }
  .fw-port { flex: 1; width: auto; min-width: 8rem; }
  .fw-source { flex-basis: 100%; }
  .fw-add { align-self: stretch; }
  .fw-actions { align-items: flex-start; flex-direction: column; }
  .fw-action-buttons { align-self: flex-end; }
}

@media (prefers-reduced-motion: reduce) {
  .firewall-dialog,
  .firewall-dialog *,
  .firewall-dialog :deep(*) {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.01ms !important;
  }
}
.fw-tools { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin: 10px 0; }
.fw-search { max-width: 240px; }
.fw-templates { display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.fw-tpl-lab { font-size: 12px; color: var(--fw-muted, #8b9bb4); }
</style>