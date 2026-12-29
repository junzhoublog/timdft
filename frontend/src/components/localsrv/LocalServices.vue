<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('localsrv.title')"
    width="80%"
    :close-on-click-modal="false"
    destroy-on-close
    class="localsrv-dialog"
    style="display:flex; flex-direction:column; height:80vh; max-height:80vh; border-radius:var(--radius-sm);"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
  >
    <div class="localsrv-body">
      <!-- ── Status strip ── -->
      <div class="ls-toolbar">
        <span class="ls-live" :class="{ on: runningCount > 0 }" />
        <span class="ls-stat" :class="{ muted: runningCount === 0 }">
          <span class="ls-stat-label">RUNNING</span>{{ runningCount }} / {{ services.length }}
        </span>
      </div>

      <!-- ── Service cards ── -->
      <div class="svc-nav">
        <div
          v-for="svc in services"
          :key="svc.key"
          class="svc-tab"
          role="button"
          tabindex="0"
          :class="{ on: selected === svc.key, run: isRunning(svc.key) }"
          :style="{ '--svc-accent': serviceMeta[svc.key].color }"
          @click="selectService(svc.key)"
          @keydown.enter.prevent="selectService(svc.key)"
          @keydown.space.prevent="selectService(svc.key)"
        >
          <span class="avatar">{{ serviceMeta[svc.key].abbr }}</span>
          <span class="tab-body">
            <span class="tab-name">{{ t(`localsrv.${svc.key}.name`) }}</span>
            <span class="tab-sub">
              <i class="dot" :class="{ live: isRunning(svc.key) }" />
              <span>:{{ config[svc.key].port }}</span>
              <span class="tab-state">{{ isRunning(svc.key) ? '运行' : '停止' }}</span>
            </span>
            <span v-if="hasRoot(svc.key)" class="tab-root">{{ config[svc.key].rootDir || '未设根目录' }}</span>
          </span>
          <span class="tab-actions">
            <button
              v-if="!isRunning(svc.key)"
              class="action-btn play"
              :title="t('localsrv.start')"
              @click.stop="startServer(svc.key)"
            >
              <el-icon><Play /></el-icon>
            </button>
            <button
              v-else
              class="action-btn stop"
              :title="t('localsrv.stop')"
              @click.stop="stopServer(svc.key)"
            >
              <el-icon><Pause /></el-icon>
            </button>
          </span>
        </div>
      </div>

      <!-- ── Config panel + log panel ── -->
      <div class="main-body">
        <section class="panel cfg-panel">
          <div class="cfg-top" :style="{ '--svc-accent': selectedMeta.color }">
            <div class="cfg-title-row">
              <span class="cfg-badge">{{ selectedMeta.abbr }}</span>
              <div class="cfg-title-text">
                <h2>{{ t(`localsrv.${selected}.name`) }}</h2>
                <p v-if="selectedMeta.hint">{{ selectedMeta.hint ? t(selectedMeta.hint) : '' }}</p>
              </div>
            </div>
            <div class="cfg-status" :class="{ on: isRunning(selected) }">
              <span class="status-dot" />
              <span class="status-word">{{ isRunning(selected) ? 'RUNNING' : 'STOPPED' }}</span>
              <code>{{ selectedAddr }}</code>
            </div>
          </div>

          <div class="form-cap">{{ t('localsrv.settings') }}</div>

          <div class="form-grid">
            <!-- Root directory (file-sharing services only) -->
            <div v-if="['http','tftp','ssh','ftp','s3'].includes(selected)" class="field span2">
              <span class="field-label">{{ t('localsrv.rootDir') }}</span>
              <div class="input-group">
                <el-input
                  v-model="config[selected].rootDir"
                  :placeholder="t('localsrv.rootDir')"
                  :disabled="isRunning(selected)"
                />
                <button class="browse-btn" :disabled="isRunning(selected)" :title="t('localsrv.rootDir')" @click="browseDir(selected)">
                  <el-icon><FolderOpen /></el-icon>
                </button>
              </div>
            </div>

            <!-- HTTP settings -->
            <template v-if="selected === 'http'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.http.port" :min="1" :max="65535" :disabled="isRunning('http')" controls-position="right" />
              </div>
              <div class="field check-field">
                <el-checkbox v-model="config.http.listDir" :disabled="isRunning('http')">{{ t('localsrv.http.listDir') }}</el-checkbox>
              </div>
            </template>

            <!-- TFTP settings -->
            <template v-if="selected === 'tftp'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.tftp.port" :min="1" :max="65535" :disabled="isRunning('tftp')" controls-position="right" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.tftp.blockSize') }}</span>
                <el-input-number v-model="config.tftp.blockSize" :min="512" :max="65464" :disabled="isRunning('tftp')" controls-position="right" />
              </div>
            </template>

            <!-- SSH/SFTP settings -->
            <template v-if="selected === 'ssh'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.ssh.port" :min="1" :max="65535" :disabled="isRunning('ssh')" controls-position="right" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.ssh.username') }}</span>
                <el-input v-model="config.ssh.username" :disabled="isRunning('ssh')" :placeholder="t('localsrv.ssh.userPlaceholder')" />
              </div>
              <div class="field span2">
                <span class="field-label">{{ t('localsrv.ssh.password') }}</span>
                <el-input v-model="config.ssh.password" type="password" show-password :disabled="isRunning('ssh')" :placeholder="t('localsrv.ssh.passPlaceholder')" />
              </div>
            </template>

            <!-- FTP settings -->
            <template v-if="selected === 'ftp'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.ftp.username') }}</span>
                <el-input v-model="config.ftp.username" :disabled="isRunning('ftp')" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.ftp.password') }}</span>
                <el-input v-model="config.ftp.password" type="password" show-password :disabled="isRunning('ftp')" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.ftp.port" :min="1" :max="65535" :disabled="isRunning('ftp')" controls-position="right" />
              </div>
              <div class="field check-field">
                <el-checkbox v-model="config.ftp.anonymous" :disabled="isRunning('ftp')">{{ t('localsrv.ftp.anonymous') }}</el-checkbox>
              </div>
              <div class="field check-field span2">
                <el-checkbox v-model="config.ftp.utf8" :disabled="isRunning('ftp')">{{ t('localsrv.ftp.utf8') }}</el-checkbox>
              </div>
            </template>

            <!-- Telnet settings -->
            <template v-if="selected === 'telnet'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.telnet.port" :min="1" :max="65535" :disabled="isRunning('telnet')" controls-position="right" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.telnet.password') }}</span>
                <el-input v-model="config.telnet.password" type="password" show-password :disabled="isRunning('telnet')" :placeholder="t('localsrv.telnet.passPlaceholder')" />
              </div>
            </template>

            <!-- NFS settings -->
            <template v-if="selected === 'nfs'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.nfs.port" :min="1" :max="65535" :disabled="isRunning('nfs')" controls-position="right" />
              </div>
            </template>

            <!-- S3 settings -->
            <template v-if="selected === 's3'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.s3.port" :min="1" :max="65535" :disabled="isRunning('s3')" controls-position="right" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.s3.accessKey') }}</span>
                <el-input v-model="config.s3.accessKey" :disabled="isRunning('s3')" :placeholder="t('localsrv.s3.keyPlaceholder')" />
              </div>
              <div class="field span2">
                <span class="field-label">{{ t('localsrv.s3.secretKey') }}</span>
                <el-input v-model="config.s3.secretKey" type="password" show-password :disabled="isRunning('s3')" :placeholder="t('localsrv.s3.keyPlaceholder')" />
              </div>
            </template>

            <!-- Syslog settings -->
            <template v-if="selected === 'syslog'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.bind') }}</span>
                <el-input v-model="config.syslog.bind" :disabled="isRunning('syslog')" placeholder="0.0.0.0" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.syslog.port" :min="1" :max="65535" :disabled="isRunning('syslog')" controls-position="right" />
              </div>
            </template>

            <!-- DHCP settings -->
            <template v-if="selected === 'dhcp'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.bind') }}</span>
                <el-input v-model="config.dhcp.bind" :disabled="isRunning('dhcp')" placeholder="0.0.0.0" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.dhcp.port" :min="1" :max="65535" :disabled="isRunning('dhcp')" controls-position="right" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.poolStart') }}</span>
                <el-input v-model="config.dhcp.poolStart" :disabled="isRunning('dhcp')" placeholder="192.168.1.100" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.poolEnd') }}</span>
                <el-input v-model="config.dhcp.poolEnd" :disabled="isRunning('dhcp')" placeholder="192.168.1.200" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.netmask') }}</span>
                <el-input v-model="config.dhcp.netmask" :disabled="isRunning('dhcp')" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.gateway') }}</span>
                <el-input v-model="config.dhcp.gateway" :disabled="isRunning('dhcp')" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.dns') }}</span>
                <el-input v-model="config.dhcp.dns" :disabled="isRunning('dhcp')" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.dhcp.leaseSeconds') }}</span>
                <el-input-number v-model="config.dhcp.leaseSeconds" :min="60" :max="604800" :disabled="isRunning('dhcp')" controls-position="right" />
              </div>
            </template>

            <!-- RADIUS settings -->
            <template v-if="selected === 'radius'">
              <div class="field">
                <span class="field-label">{{ t('localsrv.bind') }}</span>
                <el-input v-model="config.radius.bind" :disabled="isRunning('radius')" placeholder="0.0.0.0" />
              </div>
              <div class="field">
                <span class="field-label">{{ t('localsrv.port') }}</span>
                <el-input-number v-model="config.radius.port" :min="1" :max="65535" :disabled="isRunning('radius')" controls-position="right" />
              </div>
              <div class="field span2">
                <span class="field-label">{{ t('localsrv.radius.secret') }}</span>
                <el-input v-model="config.radius.secret" type="password" show-password :disabled="isRunning('radius')" />
              </div>
              <div class="field span2">
                <span class="field-label">{{ t('localsrv.radius.accounts') }}</span>
                <el-input v-model="config.radius.accounts" type="password" show-password :disabled="isRunning('radius')" :placeholder="t('localsrv.radius.accountsPlaceholder')" />
              </div>
            </template>

            <!-- Timeout auto-stop (all services, shared) -->
            <div class="timeout-field">
              <el-checkbox
                :model-value="config[selected].timeoutSeconds > 0"
                :disabled="isRunning(selected)"
                @update:model-value="(v: boolean) => config[selected].timeoutSeconds = v ? 3600 : 0"
              >{{ t('localsrv.timeout.label') }}</el-checkbox>
              <el-input-number
                v-if="config[selected].timeoutSeconds > 0"
                :model-value="config[selected].timeoutSeconds"
                :min="10"
                :step="60"
                :controls="false"
                class="timeout-input"
                :disabled="isRunning(selected)"
                @update:model-value="(v: number) => config[selected].timeoutSeconds = v || 0"
              />
              <span v-if="config[selected].timeoutSeconds > 0" class="form-hint">{{ t('localsrv.timeout.seconds') }}</span>
            </div>
          </div>

          <div class="ctrl-row">
            <button v-if="!isRunning(selected)" class="btn-start" @click="startServer(selected)">
              <el-icon><Play /></el-icon>
              {{ t('localsrv.start') }} {{ serviceLabel[selected] }}
            </button>
            <button v-else class="btn-stop" @click="stopServer(selected)">
              <el-icon><Square /></el-icon>
              {{ t('localsrv.stop') }} {{ serviceLabel[selected] }}
            </button>
          </div>
        </section>

        <!-- ── Output log / DHCP leases ── -->
        <section class="panel log-panel">
          <div class="log-head">
            <div class="seg-tabs">
              <button type="button" :class="{ on: logTab === 'log' }" @click="logTab = 'log'">
                {{ t('localsrv.output') }}
                <span v-if="logs[selected].length" class="cnt">{{ logs[selected].length }}</span>
              </button>
              <button v-if="selected === 'dhcp'" type="button" :class="{ on: logTab === 'lease' }" @click="logTab = 'lease'">
                {{ t('localsrv.dhcp.leases') }}
                <span v-if="dhcpLeases.length" class="cnt">{{ dhcpLeases.length }}</span>
              </button>
            </div>
            <button
              v-if="selected === 'dhcp' && logTab === 'lease'"
              type="button"
              class="icon-btn"
              :title="t('localsrv.refreshLeases')"
              @click="refreshLeases"
            >
              <el-icon><RefreshCw /></el-icon>
            </button>
          </div>

          <div v-show="logTab === 'log'" class="term" ref="logViewportRef">
            <div
              v-for="(line, i) in logs[selected]"
              :key="i"
              class="log-line"
              :class="{ 'log-err': line.includes('Failed') }"
            >{{ line }}</div>
            <div v-if="logs[selected].length === 0" class="empty-state">
              <span class="empty-icon"><el-icon><SquareTerminal /></el-icon></span>
              {{ t('localsrv.outputEmpty') }}
            </div>
          </div>

          <div v-if="selected === 'dhcp'" v-show="logTab === 'lease'" class="term lease-term">
            <div v-for="l in dhcpLeases" :key="l.mac" class="lease-line">
              <span class="mac">{{ l.mac }}</span>
              <span class="arrow">→</span>
              <span class="ip">{{ l.ip }}</span>
              <span class="ttl">{{ l.expire }}</span>
            </div>
            <div v-if="dhcpLeases.length === 0" class="empty-state">
              <span class="empty-icon"><el-icon><SquareTerminal /></el-icon></span>
              {{ t('localsrv.dhcp.noLeases') }}
            </div>
          </div>
        </section>
      </div>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { Events } from '@wailsio/runtime'
import { FolderOpen, Play, Pause, Square, RefreshCw, SquareTerminal } from '@lucide/vue'
import {
  StartHTTPServer, StartTFTPServer, StartSSHServer, StartFTPServer,
  StartTelnetServer, StartNFSServer, StartS3Server,
  StartSyslogServer, StartDHCPServer, StartRADIUSServer, DHCPLeases,
  StopLocalServer, OpenDirectoryDialog
} from '../../../bindings/github.com/junzhoublog/timdft/app'
import { useI18n } from '../../i18n'
import { msg } from '../../services/message'
import { useLocalStateStore } from '../../stores/localStateStore'

defineOptions({ name: 'LocalServices' })

const props = defineProps<{ visible?: boolean }>()
void props
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
}>()

const { t } = useI18n()

type ServiceKey = 'http' | 'tftp' | 'ssh' | 'ftp' | 'telnet' | 'nfs' | 's3' | 'syslog' | 'dhcp' | 'radius'

const services: { key: ServiceKey }[] = [
  { key: 'tftp' },
  { key: 'ftp' },
  { key: 'syslog' },
  { key: 'http' },
  { key: 'dhcp' },
  { key: 'radius' },
  { key: 'ssh' },
  { key: 'telnet' },
  { key: 'nfs' },
  { key: 's3' }
]

const selected = ref<ServiceKey>('tftp')

type ServiceConfig = {
  rootDir?: string
  port: number
  timeoutSeconds: number
  [key: string]: any
}

// Per-service configuration (defaults mirror MobaXterm).
const config = reactive<Record<ServiceKey, ServiceConfig>>({
  http:   { rootDir: '', port: 80, listDir: true, timeoutSeconds: 0 },
  tftp:   { rootDir: '', port: 69, blockSize: 8192, timeoutSeconds: 0 },
  ssh:    { rootDir: '', port: 22, username: '', password: '', timeoutSeconds: 0 },
  ftp:    { rootDir: '', port: 21, username: '', password: '', anonymous: true, utf8: true, timeoutSeconds: 0 },
  telnet: { port: 23, password: '', timeoutSeconds: 0 },
  nfs:    { port: 2049, timeoutSeconds: 0 },
  s3:     { rootDir: '', port: 9000, accessKey: '', secretKey: '', timeoutSeconds: 0 },
  syslog: { bind: '0.0.0.0', port: 5514, timeoutSeconds: 0 },
  dhcp:   { bind: '0.0.0.0', port: 67, poolStart: '', poolEnd: '', netmask: '255.255.255.0', gateway: '', dns: '223.5.5.5', leaseSeconds: 3600, timeoutSeconds: 0 },
  radius: { bind: '0.0.0.0', port: 1812, secret: '', accounts: '', timeoutSeconds: 0 }
})

// Per-service runtime state.
const serverIds = reactive<Record<ServiceKey, string>>({
  http: '', tftp: '', ssh: '', ftp: '', telnet: '', nfs: '', s3: '', syslog: '', dhcp: '', radius: ''
})
const running = reactive<Record<ServiceKey, boolean>>({
  http: false, tftp: false, ssh: false, ftp: false, telnet: false, nfs: false, s3: false, syslog: false, dhcp: false, radius: false
})
const logs = reactive<Record<ServiceKey, string[]>>({
  http: [], tftp: [], ssh: [], ftp: [], telnet: [], nfs: [], s3: [], syslog: [], dhcp: [], radius: [],
})
// 文件共享类服务在卡片上同时显示根目录（对齐参考服务卡片）
const hasRoot = (k: ServiceKey) => ['http', 'tftp', 'ssh', 'ftp', 's3'].includes(k)

const logViewportRef = ref<HTMLElement | null>(null)
const dhcpLeases = ref<any[]>([])
let leaseTimer: any = null

// ── Visual-only metadata & view state (no backend impact) ──
const serviceMeta: Record<ServiceKey, { abbr: string; color: string; hint?: string }> = {
  tftp:   { abbr: 'TF', color: '#d97706' },
  ftp:    { abbr: 'FP', color: '#7c3aed' },
  syslog: { abbr: 'SL', color: '#0d9488', hint: 'localsrv.syslog.hint' },
  http:   { abbr: 'HT', color: '#0284c7' },
  dhcp:   { abbr: 'DH', color: '#059669', hint: 'localsrv.dhcp.hint' },
  radius: { abbr: 'RA', color: '#db2777', hint: 'localsrv.radius.hint' },
  ssh:    { abbr: 'SH', color: '#0ea5e9', hint: 'localsrv.ssh.hint' },
  telnet: { abbr: 'TN', color: '#ea580c', hint: 'localsrv.telnet.hint' },
  nfs:    { abbr: 'NF', color: '#14b8a6', hint: 'localsrv.nfs.hint' },
  s3:     { abbr: 'S3', color: '#8b5cf6', hint: 'localsrv.s3.hint' }
}
const runningCount = computed(() => services.filter(s => running[s.key]).length)
const selectedMeta = computed(() => serviceMeta[selected.value])
const selectedAddr = computed(() => {
  const c = config[selected.value]
  const bind = typeof c.bind === 'string' && c.bind ? c.bind : '0.0.0.0'
  return `${bind}:${c.port}`
})
const logTab = ref<'log' | 'lease'>('log')

async function refreshLeases() {
  try { dhcpLeases.value = await DHCPLeases() } catch { /* dialog may be closing */ }
}

function isRunning(key: ServiceKey): boolean {
  return running[key]
}

function selectService(key: ServiceKey) {
  selected.value = key
  logTab.value = 'log'
}

async function browseDir(key: ServiceKey) {
  try {
    const dir = await OpenDirectoryDialog(config[key].rootDir || '')
    if (dir) config[key].rootDir = dir
  } catch (e) {
    msg.error(`${t('localsrv.browseFailed')} ${(e as Error)?.message ?? ''}`)
  }
}

const serviceLabel: Record<ServiceKey, string> = {
  http: 'HTTP', tftp: 'TFTP', ssh: 'SSH/SFTP', ftp: 'FTP', telnet: 'Telnet', nfs: 'NFS', s3: 'S3',
  syslog: 'Syslog', dhcp: 'DHCP', radius: 'RADIUS'
}

async function startServer(key: ServiceKey) {
  const rootDir = config[key].rootDir
  // Some services (telnet, nfs) don't need a root directory.
  const needsRootDir = ['http', 'tftp', 'ssh', 'ftp', 's3'].includes(key)
  if (needsRootDir && !rootDir) {
    msg.warning(t('localsrv.missingRootDir'))
    return
  }
  // Credentials are mandatory for the services that expose a local shell.
  if (key === 'ssh' && (!config.ssh.username || !config.ssh.password)) {
    msg.warning(t('localsrv.ssh.missingCreds'))
    return
  }
  if (key === 'telnet' && !config.telnet.password) {
    msg.warning(t('localsrv.telnet.missingPassword'))
    return
  }
  if (key === 'dhcp' && (!config.dhcp.poolStart.trim() || !config.dhcp.poolEnd.trim())) {
    msg.warning(t('localsrv.dhcp.missingPool'))
    return
  }
  if (key === 'dhcp' && config.dhcp.port === 67 && !window.confirm(t('localsrv.dhcp.confirm'))) return
  if (key === 'radius' && (!config.radius.secret || !config.radius.accounts.trim())) {
    msg.warning(t('localsrv.radius.missingConfig'))
    return
  }
  try {
    let id: string
    switch (key) {
      case 'http':
        id = await StartHTTPServer(rootDir, config.http.port, config.http.listDir, config.http.timeoutSeconds)
        break
      case 'tftp':
        id = await StartTFTPServer(rootDir, config.tftp.port, config.tftp.blockSize, config.tftp.timeoutSeconds)
        break
      case 'ssh':
        id = await StartSSHServer(rootDir, config.ssh.port, config.ssh.username, config.ssh.password, config.ssh.timeoutSeconds)
        break
      case 'ftp':
        id = await StartFTPServer(rootDir, config.ftp.port, config.ftp.username, config.ftp.password, config.ftp.anonymous, config.ftp.utf8, config.ftp.timeoutSeconds)
        break
      case 'telnet':
        id = await StartTelnetServer(config.telnet.port, config.telnet.password, config.telnet.timeoutSeconds)
        break
      case 'nfs':
        id = await StartNFSServer(config.nfs.port, config.nfs.timeoutSeconds)
        break
      case 's3':
        id = await StartS3Server(config.s3.rootDir, config.s3.port, config.s3.accessKey, config.s3.secretKey, config.s3.timeoutSeconds)
        break
      case 'syslog':
        id = await StartSyslogServer(config.syslog.port, config.syslog.bind, config.syslog.timeoutSeconds)
        break
      case 'dhcp':
        id = await StartDHCPServer(config.dhcp.port, config.dhcp.bind, config.dhcp.poolStart.trim(), config.dhcp.poolEnd.trim(), config.dhcp.netmask.trim(), config.dhcp.gateway.trim(), config.dhcp.dns.trim(), config.dhcp.leaseSeconds, config.dhcp.timeoutSeconds)
        break
      case 'radius':
        id = await StartRADIUSServer(config.radius.port, config.radius.bind, config.radius.secret, config.radius.accounts, config.radius.timeoutSeconds)
        break
    }
    serverIds[key] = id
    running[key] = true
    appendLog(key, `Started ${serviceLabel[key]} server ... listening on port ${config[key].port}`)
  } catch (e: any) {
    const detail = e?.message || ''
    msg.error(detail || t('localsrv.startFailed'))
    appendLog(key, `Failed to start ${serviceLabel[key]} server: ${detail || 'unknown error'}`)
  }
}

function stopServer(key: ServiceKey) {
  if (serverIds[key]) {
    StopLocalServer(serverIds[key])
  }
  // Update the UI immediately; the state event also reconciles afterwards.
  running[key] = false
  appendLog(key, `Stopped ${serviceLabel[key]} server`)
}

function appendLog(key: ServiceKey, message: string) {
  const now = new Date()
  const stamp = now.toLocaleTimeString('en-GB', { hour12: false }) + '.' + String(now.getMilliseconds()).padStart(3, '0')
  logs[key].push(`[${stamp}] ${message}`)
  // Cap log size to avoid unbounded growth.
  if (logs[key].length > 500) logs[key].shift()
  if (selected.value === key) {
    nextTick(() => {
      if (logViewportRef.value) {
        logViewportRef.value.scrollTop = logViewportRef.value.scrollHeight
      }
    })
  }
}

// Filter events to the server we started.
function ownedService(id: string): ServiceKey | null {
  for (const { key } of services) {
    if (serverIds[key] === id) return key
  }
  return null
}

function handleLog(ev: any) {
  const d = ev?.data
  if (!d) return
  const key = ownedService(d.id)
  if (!key) return
  appendLog(key, d.message)
}

function handleState(ev: any) {
  const d = ev?.data
  if (!d) return
  const key = ownedService(d.id)
  if (!key) return
  running[key] = !!d.running
  if (!d.running) {
    serverIds[key] = ''
  }
}

// Root directories survive restarts (issue #1703): restore them from the
// local state when the dialog opens, and save whenever one changes.
const dirServices = ['http', 'tftp', 'ssh', 'ftp', 's3'] as const
const localState = useLocalStateStore()
let dirsRestored = false

for (const key of dirServices) {
  watch(() => config[key].rootDir, () => {
    if (!dirsRestored) return
    const dirs: Record<string, string> = {}
    for (const k of dirServices) dirs[k] = config[k].rootDir || ''
    void localState.update({ localServiceDirs: dirs })
  })
}

// Keep the log pinned to the bottom when returning to the log tab.
watch(logTab, (v) => {
  if (v === 'log') {
    nextTick(() => {
      if (logViewportRef.value) {
        logViewportRef.value.scrollTop = logViewportRef.value.scrollHeight
      }
    })
  }
})

let unsubs: (() => void)[] = []

onMounted(async () => {
  unsubs = [
    Events.On('localsrv:log', handleLog),
    Events.On('localsrv:state', handleState)
  ]
  await localState.init()
  leaseTimer = setInterval(() => { if (selected.value === 'dhcp') void refreshLeases() }, 2000)
  const saved = localState.state.localServiceDirs || {}
  for (const key of dirServices) {
    if (saved[key] && !config[key].rootDir) config[key].rootDir = saved[key]
  }
  dirsRestored = true
})

onUnmounted(() => {
  if (leaseTimer) { clearInterval(leaseTimer); leaseTimer = null }
  // Stop any servers this component started.
  for (const { key } of services) {
    if (serverIds[key]) StopLocalServer(serverIds[key])
  }
  unsubs.forEach(u => u())
})
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙仪表配色；浅色主题自动适配（与 PingTest 同一套 token 约定） */
.localsrv-dialog {
  --ls-bg1: #0b1220;
  --ls-panel: #111c30;
  --ls-panel-2: #182741;
  --ls-line: rgba(148, 163, 184, .18);
  --ls-line-soft: rgba(148, 163, 184, .10);
  --ls-text: #e6edf7;
  --ls-muted: #8fa3bf;
  --ls-cyan: #2dd4bf;
  --ls-cyan-dim: rgba(45, 212, 191, .12);
  --ls-cyan-strong: #14b8a6;
  --ls-green: #34d399;
  --ls-amber: #fbbf24;
  --ls-orange: #fb923c;
  --ls-rose: #fb7185;
  --ls-font: var(--font-mono, 'JetBrains Mono Variable', monospace);

  background: var(--ls-bg1);
  border: 1px solid var(--ls-line);
  color: var(--ls-text);

  /* Element Plus 内部件跟随海军蓝面板 */
  --el-bg-color: var(--ls-panel);
  --el-bg-color-page: var(--ls-bg1);
  --el-bg-color-overlay: var(--ls-panel);
  --el-fill-color-blank: var(--ls-panel-2);
  --el-fill-color: var(--ls-panel-2);
  --el-fill-color-light: var(--ls-panel-2);
  --el-fill-color-lighter: var(--ls-panel-2);
  --el-text-color-primary: var(--ls-text);
  --el-text-color-regular: var(--ls-text);
  --el-text-color-secondary: var(--ls-muted);
  --el-text-color-placeholder: var(--ls-muted);
  --el-text-color-disabled: color-mix(in srgb, var(--ls-muted) 55%, transparent);
  --el-border-color: var(--ls-line);
  --el-border-color-light: var(--ls-line-soft);
  --el-border-color-lighter: var(--ls-line-soft);
  --el-border-color-hover: var(--ls-cyan);
  --el-color-primary: var(--ls-cyan-strong);
  --el-color-primary-light-3: color-mix(in srgb, var(--ls-cyan-strong) 70%, var(--ls-panel));
  --el-color-primary-light-5: color-mix(in srgb, var(--ls-cyan-strong) 50%, var(--ls-panel));
  --el-color-primary-light-7: color-mix(in srgb, var(--ls-cyan-strong) 30%, var(--ls-panel));
  --el-color-primary-light-8: color-mix(in srgb, var(--ls-cyan-strong) 20%, var(--ls-panel));
  --el-color-primary-light-9: color-mix(in srgb, var(--ls-cyan-strong) 10%, var(--ls-panel));
  --el-color-primary-dark-2: color-mix(in srgb, var(--ls-cyan-strong) 80%, black);
  --el-color-success: var(--ls-green);
  --el-color-warning: var(--ls-amber);
  --el-color-danger: var(--ls-rose);
  --el-color-error: var(--ls-rose);
  --el-color-info: var(--ls-muted);
  --el-mask-color: color-mix(in srgb, var(--ls-bg1) 72%, transparent);
  --el-disabled-bg-color: var(--ls-panel-2);
  --el-disabled-text-color: color-mix(in srgb, var(--ls-muted) 55%, transparent);
  --el-disabled-border-color: var(--ls-line-soft);
}
:root[data-theme="light"] .localsrv-dialog {
  --ls-bg1: #f4f6fa;
  --ls-panel: #ffffff;
  --ls-panel-2: #eef2f7;
  --ls-line: rgba(15, 23, 42, .14);
  --ls-line-soft: rgba(15, 23, 42, .08);
  --ls-text: #0f172a;
  --ls-muted: #5b6b82;
  --ls-cyan: #0d9488;
  --ls-cyan-dim: rgba(13, 148, 136, .10);
  --ls-cyan-strong: #0d9488;
  --ls-green: #059669;
  --ls-amber: #d97706;
  --ls-orange: #ea580c;
  --ls-rose: #e11d48;
}

.localsrv-dialog :deep(.el-dialog__header) {
  padding: 0.75rem 1.125rem;
  margin: 0;
  border-bottom: 1px solid var(--ls-line-soft);
  background: linear-gradient(135deg, color-mix(in srgb, var(--ls-cyan) 7%, var(--ls-panel)), var(--ls-panel) 58%);
  flex-shrink: 0;
}
.localsrv-dialog :deep(.el-dialog__title) {
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--ls-text);
  font-family: var(--font-ui);
  letter-spacing: 0.02em;
}
.localsrv-dialog :deep(.el-dialog__headerbtn) {
  top: 0.5rem;
  right: 0.625rem;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-sm);
}
.localsrv-dialog :deep(.el-dialog__headerbtn .el-dialog__close) {
  color: var(--ls-muted);
  font-size: 1rem;
}
.localsrv-dialog :deep(.el-dialog__headerbtn:hover .el-dialog__close) {
  color: var(--ls-cyan);
}
.localsrv-dialog :deep(.el-dialog__body) {
  flex: 1;
  min-height: 0;
  padding: 0;
  overflow: hidden;
}

/* ── Body scaffold ── */
.localsrv-body {
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
  height: 100%;
  min-height: 0;
  padding: 0.75rem 0.875rem 0.875rem;
  overflow: hidden;
  color: var(--ls-text);
  font-family: var(--font-ui);
}

/* ── Status strip ── */
.ls-toolbar { flex: 0 0 auto; display: flex; align-items: center; gap: 0.625rem; }
.ls-live {
  width: 0.5rem; height: 0.5rem; border-radius: 50%;
  background: var(--ls-line); flex-shrink: 0;
}
.ls-live.on {
  background: var(--ls-green);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--ls-green) 22%, transparent);
  animation: ls-pulse 2s ease infinite;
}
@keyframes ls-pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.55; } }
.ls-stat {
  display: inline-flex; align-items: center; gap: 0.375rem;
  font-size: 0.75rem; font-weight: 700; font-family: var(--ls-font);
  color: var(--ls-green);
  padding: 0.1875rem 0.625rem; border-radius: 999px;
  background: color-mix(in srgb, var(--ls-green) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ls-green) 25%, transparent);
}
.ls-stat.muted {
  color: var(--ls-muted);
  background: var(--ls-panel-2);
  border-color: var(--ls-line-soft);
}
.ls-stat-label { font-size: 0.625rem; letter-spacing: 0.08em; opacity: 0.8; }

/* ── Service cards ── */
.svc-nav {
  flex: 0 0 auto;
  display: flex; flex-wrap: wrap; gap: 0.375rem;
  padding: 0.3125rem;
  border-radius: 0.875rem;
  background: var(--ls-panel);
  border: 1px solid var(--ls-line-soft);
  box-shadow: var(--shadow-sm);
}
.svc-tab {
  flex: 1 1 10.5rem;
  display: flex; align-items: center; gap: 0.5rem;
  padding: 0.5rem 0.625rem;
  border: 1px solid transparent; border-radius: 0.625rem;
  background: transparent; cursor: pointer; min-width: 0;
  transition: background 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
}
.svc-tab:hover { background: var(--ls-panel-2); }
.svc-tab.on {
  background: color-mix(in srgb, var(--svc-accent) 12%, var(--ls-panel));
  border-color: color-mix(in srgb, var(--svc-accent) 40%, transparent);
  box-shadow: 0 2px 12px color-mix(in srgb, var(--svc-accent) 18%, transparent);
}
.avatar {
  flex-shrink: 0;
  width: 2rem; height: 2rem; border-radius: 0.5rem;
  display: grid; place-items: center;
  font-size: 0.6875rem; font-weight: 800; letter-spacing: -0.5px;
  font-family: var(--ls-font);
  color: #fff; background: var(--svc-accent); opacity: 0.85;
}
.svc-tab.on .avatar { opacity: 1; }
.tab-body { min-width: 0; flex: 1; display: flex; flex-direction: column; gap: 0.125rem; }
.tab-name {
  font-size: 0.8125rem; font-weight: 600; color: var(--ls-text);
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.tab-sub {
  display: flex; align-items: center; gap: 0.3125rem;
  font-size: 0.6875rem; color: var(--ls-muted); font-family: var(--ls-font);
}
.tab-state { color: var(--ls-muted); }
.tab-root { display: block; font-size: 0.625rem; color: var(--ls-muted); font-family: var(--ls-font); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.dot { width: 0.375rem; height: 0.375rem; border-radius: 50%; background: var(--ls-line); flex-shrink: 0; }
.dot.live {
  background: var(--ls-green);
  box-shadow: 0 0 6px color-mix(in srgb, var(--ls-green) 55%, transparent);
}
.tab-actions { flex-shrink: 0; display: flex; }
.action-btn {
  display: flex; align-items: center; justify-content: center;
  width: 1.625rem; height: 1.625rem; padding: 0;
  border: 1px solid var(--ls-line); border-radius: 0.5rem;
  background: var(--ls-panel-2); color: var(--ls-muted);
  cursor: pointer; transition: all 0.15s ease;
}
.action-btn.play:hover {
  color: var(--ls-green);
  border-color: color-mix(in srgb, var(--ls-green) 50%, transparent);
  background: color-mix(in srgb, var(--ls-green) 12%, transparent);
}
.action-btn.stop {
  color: var(--ls-green);
  border-color: color-mix(in srgb, var(--ls-green) 35%, transparent);
}
.action-btn.stop:hover {
  color: var(--ls-rose);
  border-color: color-mix(in srgb, var(--ls-rose) 55%, transparent);
  background: color-mix(in srgb, var(--ls-rose) 12%, transparent);
}
.action-btn .el-icon { font-size: 0.8125rem; }

/* ── Two-panel main area ── */
.main-body {
  flex: 1; min-height: 0; min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 23rem) minmax(0, 1fr);
  gap: 0.625rem;
  overflow: hidden;
}
.panel {
  display: flex; flex-direction: column;
  min-height: 0; min-width: 0; overflow: hidden;
  border: 1px solid var(--ls-line-soft); border-radius: 0.75rem;
  background: var(--ls-panel);
  box-shadow: var(--shadow-sm);
}

/* ── Config panel ── */
.cfg-top {
  flex: 0 0 auto;
  padding: 0.875rem 1rem 0.75rem;
  border-bottom: 1px solid var(--ls-line-soft);
  background: linear-gradient(135deg, color-mix(in srgb, var(--svc-accent) 9%, transparent), transparent 62%);
}
.cfg-title-row { display: flex; align-items: flex-start; gap: 0.75rem; margin-bottom: 0.75rem; }
.cfg-badge {
  flex-shrink: 0;
  width: 2.5rem; height: 2.5rem; border-radius: 0.625rem;
  display: grid; place-items: center;
  font-size: 0.8125rem; font-weight: 800; font-family: var(--ls-font);
  color: #fff; background: var(--svc-accent);
  box-shadow: 0 4px 14px color-mix(in srgb, var(--svc-accent) 38%, transparent);
}
.cfg-title-text { min-width: 0; }
.cfg-title-text h2 { margin: 0; font-size: 1rem; font-weight: 700; line-height: 1.3; color: var(--ls-text); }
.cfg-title-text p {
  margin: 0.1875rem 0 0; font-size: 0.6875rem; color: var(--ls-muted);
  line-height: 1.5; overflow-wrap: anywhere;
}
.cfg-status {
  display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem;
  font-size: 0.75rem; color: var(--ls-muted);
  padding: 0.4375rem 0.75rem; border-radius: 0.5rem;
  background: var(--ls-panel-2); border: 1px solid var(--ls-line-soft);
  min-width: 0;
}
.cfg-status.on {
  color: var(--ls-green);
  border-color: color-mix(in srgb, var(--ls-green) 25%, transparent);
}
.status-dot { width: 0.4375rem; height: 0.4375rem; border-radius: 50%; background: var(--ls-line); flex-shrink: 0; }
.cfg-status.on .status-dot {
  background: var(--ls-green);
  box-shadow: 0 0 8px color-mix(in srgb, var(--ls-green) 50%, transparent);
  animation: ls-pulse 2s ease infinite;
}
.status-word { font-family: var(--ls-font); font-weight: 700; letter-spacing: 0.06em; font-size: 0.6875rem; }
.cfg-status code {
  margin-left: auto;
  font-family: var(--ls-font); font-size: 0.6875rem; color: var(--ls-text);
  background: var(--ls-panel); padding: 0.125rem 0.5rem;
  border-radius: 0.25rem; border: 1px solid var(--ls-line-soft);
  min-width: 0; max-width: 100%;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}

.form-cap {
  flex: 0 0 auto;
  padding: 0.625rem 1rem 0;
  font-size: 0.625rem; font-weight: 700; letter-spacing: 0.1em;
  text-transform: uppercase; color: var(--ls-muted);
}
.form-grid {
  flex: 1; min-height: 0; min-width: 0;
  overflow-x: hidden; overflow-y: auto;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0.75rem 0.875rem;
  align-content: start;
  padding: 0.625rem 1rem 0.875rem;
}
.field { display: flex; flex-direction: column; gap: 0.25rem; min-width: 0; }
.field-label {
  font-size: 0.6875rem; font-weight: 600; color: var(--ls-muted);
  letter-spacing: 0.02em;
}
.span2 { grid-column: 1 / -1; min-width: 0; }
.check-field { justify-content: flex-end; padding-bottom: 0.25rem; }
.input-group { display: flex; align-items: center; gap: 0.375rem; min-width: 0; }
.input-group .el-input { flex: 1; min-width: 0; }
.browse-btn {
  flex-shrink: 0;
  display: flex; align-items: center; justify-content: center;
  width: 1.75rem; height: 1.75rem; padding: 0;
  border: 1px solid var(--ls-line); border-radius: 0.5rem;
  background: var(--ls-panel-2); color: var(--ls-muted);
  cursor: pointer; transition: all 0.15s ease;
}
.browse-btn:hover:not(:disabled) {
  color: var(--ls-cyan);
  border-color: color-mix(in srgb, var(--ls-cyan) 50%, transparent);
}
.browse-btn:disabled { opacity: 0.45; cursor: not-allowed; }
.form-hint { font-size: 0.6875rem; color: var(--ls-muted); }

.timeout-field {
  grid-column: 1 / -1;
  display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap;
  padding-top: 0.625rem; margin-top: 0.125rem;
  border-top: 1px dashed var(--ls-line-soft);
}
.timeout-input { width: 7rem; }

.ctrl-row { flex: 0 0 auto; padding: 0 1rem 0.875rem; }
.btn-start, .btn-stop {
  width: 100%;
  display: flex; align-items: center; justify-content: center; gap: 0.5rem;
  padding: 0.625rem 1rem; border-radius: 0.625rem;
  font-size: 0.8125rem; font-weight: 700; font-family: var(--font-ui);
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
}
.btn-start {
  border: 1px solid var(--ls-cyan);
  background: var(--ls-cyan); color: #042f2e;
}
.btn-start:hover { box-shadow: 0 0 14px color-mix(in srgb, var(--ls-cyan) 40%, transparent); }
.btn-stop {
  border: 1px solid color-mix(in srgb, var(--ls-rose) 45%, transparent);
  background: color-mix(in srgb, var(--ls-rose) 9%, transparent);
  color: var(--ls-rose);
}
.btn-stop:hover {
  background: color-mix(in srgb, var(--ls-rose) 16%, transparent);
  border-color: var(--ls-rose);
}
:root[data-theme="light"] .btn-start { color: #ffffff; }

/* ── Log panel ── */
.log-head {
  flex: 0 0 auto;
  display: flex; align-items: center; justify-content: space-between; gap: 0.5rem;
  padding: 0.625rem 0.75rem;
  border-bottom: 1px solid var(--ls-line-soft);
}
.seg-tabs {
  display: flex; gap: 0.25rem; padding: 0.1875rem;
  border-radius: 0.625rem;
  background: var(--ls-panel-2); border: 1px solid var(--ls-line-soft);
}
.seg-tabs button {
  height: 1.625rem; padding: 0 0.75rem;
  border: none; border-radius: 0.4375rem;
  background: transparent; color: var(--ls-muted);
  font-size: 0.75rem; font-weight: 500; font-family: var(--font-ui);
  cursor: pointer;
  display: flex; align-items: center; gap: 0.3125rem;
  transition: background 0.12s ease, color 0.12s ease;
}
.seg-tabs button.on {
  background: var(--ls-panel); color: var(--ls-cyan); font-weight: 700;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.18);
}
.cnt {
  font-size: 0.625rem; padding: 0 0.3125rem; border-radius: 999px;
  background: var(--ls-cyan-dim); color: var(--ls-cyan);
  font-weight: 700; font-family: var(--ls-font);
}
.icon-btn {
  flex-shrink: 0;
  display: flex; align-items: center; justify-content: center;
  width: 1.625rem; height: 1.625rem; padding: 0;
  border: 1px solid var(--ls-line); border-radius: 0.5rem;
  background: var(--ls-panel-2); color: var(--ls-muted);
  cursor: pointer; transition: all 0.15s ease;
}
.icon-btn:hover {
  color: var(--ls-cyan);
  border-color: color-mix(in srgb, var(--ls-cyan) 50%, transparent);
}
.icon-btn .el-icon { font-size: 0.8125rem; }

.term {
  flex: 1; min-height: 0; min-width: 0;
  display: flex; flex-direction: column;
  overflow-x: hidden; overflow-y: auto;
  margin: 0.625rem 0.75rem 0.75rem;
  padding: 0.625rem 0.75rem;
  border-radius: 0.625rem;
  background: var(--ls-bg1); border: 1px solid var(--ls-line-soft);
  font-family: var(--ls-font); font-size: 0.75rem; line-height: 1.6;
  /* Allow selecting/copying log lines despite the global user-select: none. */
  user-select: text;
  -webkit-user-select: text;
  cursor: text;
}
.log-line {
  color: color-mix(in srgb, var(--ls-text) 88%, var(--ls-muted));
  white-space: pre-wrap; word-break: break-all;
  padding: 0.0625rem 0;
}
.log-line.log-err { color: var(--ls-rose); }
.empty-state {
  flex: 1;
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 0.5rem; padding: 2.5rem 1.25rem;
  text-align: center; color: var(--ls-muted);
  font-size: 0.8125rem; font-family: var(--font-ui); line-height: 1.6;
}
.empty-icon { display: flex; font-size: 1.75rem; color: color-mix(in srgb, var(--ls-muted) 45%, transparent); line-height: 1; }

.lease-line {
  display: flex; align-items: center; gap: 0.5rem;
  padding: 0.4375rem 0;
  border-bottom: 1px solid var(--ls-line-soft);
}
.lease-line .mac { color: var(--ls-text); font-weight: 600; min-width: 10.5rem; }
.lease-line .arrow { color: var(--ls-muted); }
.lease-line .ip { color: var(--ls-cyan); font-weight: 600; }
.lease-line .ttl { margin-left: auto; font-size: 0.6875rem; color: var(--ls-muted); white-space: nowrap; }

/* ── Element Plus 控件细节 ── */
.localsrv-body :deep(.el-input__wrapper),
.localsrv-body :deep(.el-select__wrapper) {
  background: var(--ls-panel-2);
  box-shadow: 0 0 0 1px var(--ls-line) inset;
}
.localsrv-body :deep(.el-input__wrapper.is-focus),
.localsrv-body :deep(.el-select__wrapper.is-focused) {
  box-shadow: 0 0 0 1px var(--ls-cyan) inset, 0 0 0 3px var(--ls-cyan-dim);
}
.localsrv-body :deep(.el-input__inner) { color: var(--ls-text); }
.localsrv-body :deep(.el-input.is-disabled .el-input__wrapper) {
  background: color-mix(in srgb, var(--ls-panel-2) 55%, transparent);
  box-shadow: 0 0 0 1px var(--ls-line-soft) inset;
}
.localsrv-body :deep(.field .el-input-number) { width: 100%; }
.localsrv-body :deep(.el-input-number .el-input-number__decrease),
.localsrv-body :deep(.el-input-number .el-input-number__increase) {
  background: var(--ls-panel);
  color: var(--ls-muted);
  border-color: var(--ls-line-soft);
}
.localsrv-body :deep(.el-input-number .el-input-number__decrease:hover),
.localsrv-body :deep(.el-input-number .el-input-number__increase:hover) {
  color: var(--ls-cyan);
}
.localsrv-body :deep(.el-checkbox__label) { color: var(--ls-text); font-size: 0.8125rem; }
.localsrv-body :deep(.el-checkbox__inner) {
  background: var(--ls-panel-2);
  border-color: var(--ls-line);
}
.localsrv-body :deep(.el-checkbox__input.is-checked .el-checkbox__inner) {
  background: var(--ls-cyan-strong);
  border-color: var(--ls-cyan-strong);
}
.localsrv-body :deep(.el-checkbox__input.is-focus .el-checkbox__inner) { border-color: var(--ls-cyan); }
.localsrv-body :deep(.el-checkbox__input.is-disabled .el-checkbox__inner) {
  background: color-mix(in srgb, var(--ls-panel-2) 55%, transparent);
  border-color: var(--ls-line-soft);
}
.localsrv-body :deep(.el-checkbox__input.is-disabled + .el-checkbox__label) { color: var(--ls-muted); }

/* ── 可访问性 ── */
.localsrv-body :is(button, [role="button"]):focus-visible {
  outline: 2px solid var(--ls-cyan);
  outline-offset: 2px;
}
.localsrv-dialog :deep(.el-dialog__headerbtn:focus-visible) {
  outline: 2px solid var(--ls-cyan);
  outline-offset: 2px;
}

/* ── 响应式 ── */
@media (max-width: 960px) {
  .localsrv-body { overflow-y: auto; }
  .svc-tab { flex: 1 1 calc(33% - 0.375rem); }
  .main-body { display: flex; flex-direction: column; overflow: visible; }
  .cfg-panel { flex: none; }
  .form-grid { overflow: visible; }
  .log-panel { flex: none; height: 22rem; }
}
@media (max-width: 640px) {
  .svc-tab { flex: 1 1 calc(50% - 0.375rem); }
  .form-grid { grid-template-columns: minmax(0, 1fr); }
  .lease-line .mac { min-width: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .localsrv-dialog,
  .localsrv-dialog *,
  .localsrv-dialog :deep(*) {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.01ms !important;
  }
}
</style>