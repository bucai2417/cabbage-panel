<script setup>
import { ref, computed, watch } from 'vue'
import { api, action, toast, usePolling, date, copy } from '../api'
import { confirmDelete, detailList } from '../dialogs'
import Icon from '../components/Icon.vue'
import FormDialog from '../components/FormDialog.vue'
import LogPanel from '../components/LogPanel.vue'
import ContextMenu from '../components/ContextMenu.vue'
const props = defineProps({ kind: String })
const items = ref([]), search = ref(''), category = ref(0), envFilter = ref('all'), modal = ref(null), saving = ref(false), run = ref(null), sortKey = ref(''), sortDir = ref('asc')
const selected = ref([]), page = ref(1), size = ref(20), pending = ref(false), labelFilter = ref(''), ctxMenu = ref(null), subPreview = ref(null), previewing = ref(false)
const labels = { envs: '环境变量', subscriptions: '订阅', dependencies: '依赖' }
const dependencyTypes = { 0: 'npm', 1: 'pip', 2: '系统包' }
function createdTime(item) { return new Date(item.createdAt || item.updatedAt || 0).getTime() || item.id }
function sortResources(list) {
  // 环境变量按启用状态分组：启用在先、停用沉底；组内再按置顶、position 排序。
  // 启停切换不改变 position，因此重新启用后会回到原位置。
  if (props.kind === 'envs') return [...list].sort((left, right) => Number(!!left.status) - Number(!!right.status) || Number(!!right.isPinned) - Number(!!left.isPinned) || Number(left.position || 0) - Number(right.position || 0) || createdTime(left) - createdTime(right) || left.id - right.id)
  return [...list].sort((left, right) => Number(!!right.isPinned) - Number(!!left.isPinned) || createdTime(right) - createdTime(left) || right.id - left.id)
}
function formatText(value) {
  if (value === undefined || value === null || value === '') return '—'
  if (typeof value === 'object') {
    const text = JSON.stringify(value)
    return text === '{}' ? '—' : text
  }
  return String(value)
}
function formatValue(value) {
  return formatText(value)
}
async function load() { const list = await api('/' + props.kind); items.value = sortResources(list); selected.value = selected.value.filter(id => items.value.some(item => item.id === id)) }
usePolling(load, 4000)
// 点击表头切换排序：同一列再次点击切换升降序。
function sortBy(key) {
  if (sortKey.value === key) { sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc' }
  else { sortKey.value = key; sortDir.value = 'asc' }
  page.value = 1
}
function sortValue(item, key) {
  if (key === 'updatedAt') return new Date(item.updatedAt || item.createdAt || 0).getTime() || 0
  if (key === 'status') return Number(item.status || 0)
  if (key === 'isPinned') return Number(item.isPinned || 0)
  return String(item[key] ?? '')
}
const filtered = computed(() => items.value.filter(item => {
  if (search.value && !JSON.stringify(item).toLowerCase().includes(search.value.toLowerCase())) return false
  if (props.kind !== 'dependencies' || item.type === category.value) {
    if (props.kind === 'envs') {
      if (labelFilter.value && !(item.labels || []).includes(labelFilter.value)) return false
      if (envFilter.value === 'enabled' && item.status) return false
      if (envFilter.value === 'disabled' && !item.status) return false
      if (envFilter.value === 'pinned' && !item.isPinned) return false
    }
    return true
  }
  return false
}))
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / size.value)))
const sorted = computed(() => {
  if (!sortKey.value) return filtered.value
  const key = sortKey.value, dir = sortDir.value === 'asc' ? 1 : -1
  return [...filtered.value].sort((left, right) => {
    const a = sortValue(left, key), b = sortValue(right, key)
    if (a === b) return 0
    return (a > b ? 1 : -1) * dir
  })
})
const visible = computed(() => sorted.value.slice((page.value - 1) * size.value, page.value * size.value))
watch([search, category, size, envFilter, labelFilter], () => { page.value = 1 })
const allLabels = computed(() => [...new Set(items.value.flatMap(item => item.labels || []))].sort())
watch(pages, value => { if (page.value > value) page.value = value })
async function bulkLabel() {
  const label = window.prompt('给选中的 ' + selected.value.length + ' 条变量添加标签（留空取消）：')
  if (!label?.trim()) return
  await action(async () => { await api('/envs/labels', 'POST', { IDs: selected.value, Labels: [label.trim()] }); await load() }, '标签已添加')
}
async function bulkUnlabel() {
  const label = window.prompt('从选中的 ' + selected.value.length + ' 条变量移除标签：')
  if (!label?.trim()) return
  await action(async () => { await api('/envs/labels', 'DELETE', { IDs: selected.value, Labels: [label.trim()] }); await load() }, '标签已移除')
}
function envMenuItems(item) {
  return [
    { label: '复制变量值', icon: 'Copy', action: () => copy(formatValue(item.value)) },
    { label: '复制为 .env', icon: 'ClipboardCheck', action: async () => { const keep = selected.value; selected.value = [item.id]; await copySelectedEnvs(); selected.value = keep } },
    { label: '编辑变量', icon: 'Pencil', action: () => edit(item) },
    { label: item.isPinned ? '取消置顶' : '置顶', icon: 'Pin', action: () => operate(item.isPinned ? 'unpin' : 'pin', item) },
    { label: item.status ? '启用' : '停用', icon: 'Power', action: () => operate(item.status ? 'enable' : 'disable', item) },
    { label: '删除变量', icon: 'Trash2', danger: true, action: () => operate('delete', item) },
  ]
}
function onEnvContextMenu(item, event) { event.preventDefault(); ctxMenu.value = { x: event.clientX, y: event.clientY, items: envMenuItems(item) } }
async function previewSubscription(item) {
  if (previewing.value) return
  previewing.value = true
  try { subPreview.value = { item, data: await api('/subscriptions/' + item.id + '/preview', 'POST', {}) } }
  catch (error) { toast('预览失败：' + error.message, 'error') }
  finally { previewing.value = false }
}
function toggleAll(event) { selected.value = event.target.checked ? [...new Set([...selected.value, ...visible.value.map(item => item.id)])] : selected.value.filter(id => !visible.value.some(item => item.id === id)) }
// 多选导出/复制环境变量：按当前列表顺序，备注写成注释行
function selectedEnvs() { return items.value.filter(item => selected.value.includes(item.id)) }
function envLine(item) {
  const value = String(item.value ?? '')
  const needsQuote = /[\s#"'\\$`]/.test(value) || value === ''
  const rendered = needsQuote ? '"' + value.replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\$/g, '\\$').replace(/`/g, '\\`').replace(/\r/g, '\\r').replace(/\n/g, '\\n') + '"' : value
  const comment = item.remarks ? '# ' + String(item.remarks).replace(/\n/g, ' ') + '\n' : ''
  return comment + item.name + '=' + rendered
}
function envText() { return selectedEnvs().map(envLine).join('\n') + '\n' }
async function copySelectedEnvs() { if (selectedEnvs().length) await copy(envText()) }
function downloadText(filename, text, type) {
  const url = URL.createObjectURL(new Blob([text], { type }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
// 批量导入环境变量：格式与导出一致（.env 或 JSON），自动识别
const importOpen = ref(false), importText = ref(''), importMode = ref('skip'), importing = ref(false)
function parseEnvImport(text) {
  const trimmed = text.trim()
  if (!trimmed) return { list: [], errors: [] }
  if (trimmed.startsWith('[') || trimmed.startsWith('{')) {
    try {
      const data = JSON.parse(trimmed)
      const rows = Array.isArray(data) ? data : Object.entries(data).map(([name, value]) => ({ name, value }))
      const list = [], errors = []
      rows.forEach((row, index) => {
        const name = String(row?.name ?? '')
        if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) { errors.push('第 ' + (index + 1) + ' 项名称无效：' + (name || '(空)')); return }
        list.push({ name, value: String(row.value ?? ''), remarks: String(row.remarks ?? row.remark ?? ''), status: row.status ? 1 : 0, isPinned: !!row.isPinned })
      })
      return { list, errors }
    } catch { return { list: [], errors: ['JSON 解析失败，请检查格式'] } }
  }
  const list = [], errors = []
  let remarks = []
  text.split(/\r?\n/).forEach((raw, index) => {
    const line = raw.trim()
    if (!line) { remarks = []; return }
    if (line.startsWith('#')) { remarks.push(line.replace(/^#\s?/, '')); return }
    const match = line.match(/^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$/)
    if (!match) { errors.push('第 ' + (index + 1) + ' 行无法识别：' + line.slice(0, 40)); remarks = []; return }
    let value = match[2].trim()
    if (value.length >= 2 && value.startsWith('"') && value.endsWith('"')) {
      // 单次扫描还原转义，避免字面量 \n 被二次替换成真换行
      value = value.slice(1, -1).replace(/\\([nr"\\$`])/g, (_, c) => c === 'n' ? '\n' : c === 'r' ? '\r' : c)
    } else if (value.length >= 2 && value.startsWith("'") && value.endsWith("'")) {
      value = value.slice(1, -1)
    }
    // .env 不带启用/置顶信息：留空，覆盖时保留原状态，新增时默认启用
    list.push({ name: match[1], value, remarks: remarks.join(' '), status: null, isPinned: null })
    remarks = []
  })
  return { list, errors }
}
const importParsed = computed(() => parseEnvImport(importText.value))
async function onImportFile(event) {
  const file = event.target.files?.[0]
  if (file) importText.value = await file.text()
  event.target.value = ''
}
async function submitImport() {
  const { list, errors } = importParsed.value
  if (!list.length || importing.value) return
  if (errors.length && !window.confirm('有 ' + errors.length + ' 行无法识别将被跳过，继续导入其余 ' + list.length + ' 条？')) return
  importing.value = true
  try {
    const byName = new Map(items.value.map(item => [item.name, item]))
    const creates = [], updates = [], seen = new Set()
    let skipped = 0
    for (const row of list) {
      // 同一文件内重名：跳过模式只留第一条，覆盖模式以后一条为准
      if (importMode.value !== 'add' && seen.has(row.name)) {
        if (importMode.value === 'skip') { skipped++; continue }
        const queued = [...creates, ...updates].reverse().find(item => item.name === row.name)
        if (queued) {
          queued.value = row.value
          queued.remarks = row.remarks
          if (row.status != null) queued.status = row.status
          if (row.isPinned != null) queued.isPinned = row.isPinned
        }
        continue
      }
      seen.add(row.name)
      const existing = byName.get(row.name)
      if (!existing || importMode.value === 'add') creates.push({ ...row, status: row.status ?? 0, isPinned: !!row.isPinned })
      else if (importMode.value === 'overwrite') updates.push({ ...existing, value: row.value, remarks: row.remarks, status: row.status ?? existing.status, isPinned: row.isPinned ?? existing.isPinned })
      else skipped++
    }
    if (creates.length) await api('/envs', 'POST', creates)
    for (const row of updates) await api('/envs', 'PUT', row)
    importOpen.value = false
    importText.value = ''
    toast('导入完成：新增 ' + creates.length + ' 条' + (updates.length ? '，覆盖 ' + updates.length + ' 条' : '') + (skipped ? '，跳过同名 ' + skipped + ' 条' : ''))
    await load()
  } catch (error) { toast(error.message, 'error') } finally { importing.value = false }
}
function exportSelectedEnvs(format) {
  const list = selectedEnvs()
  if (!list.length) return
  const stamp = new Date().toISOString().slice(0, 10)
  if (format === 'json') {
    const data = list.map(item => ({ name: item.name, value: item.value, remarks: item.remarks || '', status: item.status, isPinned: !!item.isPinned }))
    downloadText('cabbage-envs-' + stamp + '.json', JSON.stringify(data, null, 2) + '\n', 'application/json')
  } else {
    downloadText('cabbage-envs-' + stamp + '.env', envText(), 'text/plain')
  }
  toast('已导出 ' + list.length + ' 条环境变量')
}
async function bulk(operation) {
  if (!selected.value.length || pending.value) return
  if (operation === 'delete') {
    const names = items.value.filter(item => selected.value.includes(item.id)).map(item => item.name)
    const isDependency = props.kind === 'dependencies'
    if (!await confirmDelete({
      title: '删除选中的 ' + selected.value.length + ' 项' + (isDependency ? '并卸载这些依赖？' : '？'),
      message: isDependency ? '依赖将从环境中卸载，引用它们的脚本可能无法继续运行。' : '所选' + labels[props.kind] + '将被永久删除。',
      details: detailList(names, 4),
      note: isDependency ? '已安装的文件会被移除。此操作不可撤销。' : '此操作不可撤销。',
      confirmText: isDependency ? '卸载' : '删除',
    })) return
  }
  pending.value = true
  await action(async () => { await api('/' + props.kind + (operation === 'delete' ? '' : '/' + operation), operation === 'delete' ? 'DELETE' : 'PUT', selected.value); selected.value = []; await load() }, '批量操作已提交')
  pending.value = false
}
const fields = computed(() => props.kind === 'envs' ? [
  { key: 'name', label: '变量名称', required: true, placeholder: 'MY_TOKEN' },
  { key: 'value', label: '变量值', type: 'textarea', required: true, rows: 4, hint: '仅启用的变量会注入脚本进程；同名启用变量按列表顺序用 & 拼接。' },
  { key: 'remarks', label: '备注', placeholder: '这个变量用于…' },
] : props.kind === 'dependencies' ? [
  { key: 'name', label: '包名称', required: true, placeholder: category.value === 1 ? 'requests==2.32.5' : category.value === 0 ? 'axios@1.12.2' : 'curl', hint: '每次添加一个包。提交后将异步安装，可查看安装日志。' },
  { key: 'type', label: '依赖类型', type: 'select', options: [{ value: 0, label: 'Node.js (npm)' }, { value: 1, label: 'Python (pip / 独立虚拟环境)' }, { value: 2, label: 'Linux 系统包 (apt / apk)' }] },
  { key: 'remark', label: '备注' },
] : [
  { key: 'name', label: '订阅名称', required: true },
  { key: 'type', label: '订阅类型', type: 'select', options: [{ value: 'git-repo', label: 'Git 仓库' }, { value: 'file', label: '单个脚本文件' }] },
  { key: 'url', label: '订阅 URL', required: true, placeholder: 'https://github.com/owner/repo.git', hint: '单个脚本文件支持 GitHub blob 链接，会自动转为 raw 链接；Git 仓库类型请填仓库地址。' },
  { key: 'alias', label: '目录别名', required: true, placeholder: 'my-scripts', hint: '字母、数字、连字符或下划线，脚本同步到 scripts/别名/。' },
  { key: 'branch', label: 'Git 分支', placeholder: '留空使用默认分支' },
  { key: 'schedule', type: 'cron', label: '同步 Cron', placeholder: '0 */6 * * *', hint: '留空表示仅手动同步。' },
  { key: 'whitelist', label: '文件白名单（正则）', placeholder: '留空同步全部支持的脚本' },
  { key: 'blacklist', label: '文件黑名单（正则）' },
  { key: 'autoAddCron', label: '根据脚本头部 cron 注释自动创建任务', type: 'checkbox', hint: '扫描前 50 行，支持 # cron "0 8 * * *"、// cron: ... 和块注释；只为本次新增的脚本建任务，已有脚本不会重复创建；任务名优先取 new Env 里的名称。' },
  { key: 'autoDelCron', label: '同步删除源仓库中已移除的脚本与关联任务', type: 'checkbox' },
])
function edit(item) { modal.value = item ? { ...item } : props.kind === 'envs' ? { name: '', value: '', remarks: '' } : props.kind === 'dependencies' ? { name: '', type: category.value, remark: '' } : { name: '', type: 'git-repo', url: '', alias: '', branch: '', schedule: '0 */6 * * *', whitelist: '', blacklist: '', autoAddCron: true, autoDelCron: false, schedule_type: 'crontab' } }
async function save(body) { saving.value = true; try { await api('/' + props.kind, body.id ? 'PUT' : 'POST', !body.id && props.kind !== 'subscriptions' ? [body] : body); modal.value = null; toast(props.kind === 'dependencies' ? '已加入安装队列' : '已保存'); await load() } catch (error) { toast(error.message, 'error') } finally { saving.value = false } }
async function operate(operation, item) {
  if (operation === 'delete') {
    const isDependency = props.kind === 'dependencies'
    if (!await confirmDelete({
      title: (isDependency ? '卸载依赖「' : '删除' + labels[props.kind] + '「') + item.name + '」？',
      message: isDependency ? '依赖将从环境中卸载，引用它的脚本可能无法继续运行。' : '这条' + labels[props.kind] + '将被永久删除。',
      details: isDependency ? [item.name] : [],
      note: isDependency ? '已安装的文件会被移除。此操作不可撤销。' : '此操作不可撤销。',
      confirmText: isDependency ? '卸载' : '删除',
    })) return
  }
  await action(async () => { await api('/' + props.kind + (operation === 'delete' ? '' : '/' + operation), operation === 'delete' ? 'DELETE' : 'PUT', [item.id]); await load() }, ['run', 'reinstall'].includes(operation) ? '已加入后台队列' : '操作完成')
}
async function showLog(item) { await action(async () => { const logs = await api('/logs/runs?kind=' + props.kind + '&taskId=' + item.id); if (!logs.length) return toast('尚无执行记录'); run.value = logs[0] }) }
// 环境变量按启用状态分组后，上移/下移只在同状态组内换位。
async function move(item, offset) {
  const order = [...items.value].sort((a, b) => Number(a.position || 0) - Number(b.position || 0) || createdTime(a) - createdTime(b) || a.id - b.id)
  const group = order.filter(value => !!value.status === !!item.status)
  const index = group.findIndex(value => value.id === item.id)
  const target = group[index + offset]
  if (!target) return
  const remaining = order.filter(value => value.id !== item.id)
  let toIndex = remaining.findIndex(value => value.id === target.id)
  if (toIndex < 0) return
  if (offset > 0) toIndex += 1
  await action(async () => { await api('/envs/' + item.id + '/move', 'PUT', { toIndex }); await load() })
}

// 环境变量：长按行后拖动排序
const dragActive = ref(false), dragId = ref(0), dragList = ref([])
let pressTimer = null, pressX = 0, pressY = 0
function clearPress() { if (pressTimer) { clearTimeout(pressTimer); pressTimer = null } }
function onEnvPointerDown(item, event) {
  if (props.kind !== 'envs' || dragActive.value) return
  if (event.pointerType === 'mouse' && event.button !== 0) return
  if (event.target.closest('button, input, a, select, textarea, label')) return
  pressX = event.clientX; pressY = event.clientY
  clearPress()
  pressTimer = setTimeout(() => beginDrag(item), 360)
}
function onEnvPointerMove(event) {
  if (dragActive.value || !pressTimer) return
  if (Math.abs(event.clientX - pressX) > 8 || Math.abs(event.clientY - pressY) > 8) clearPress()
}
function beginDrag(item) {
  clearPress()
  dragActive.value = true
  dragId.value = item.id
  dragList.value = visible.value.map(value => ({ ...value }))
  document.body.classList.add('env-dragging')
  document.addEventListener('pointermove', onDragMove)
  document.addEventListener('pointerup', onDragEnd, { once: true })
  document.addEventListener('pointercancel', onDragEnd, { once: true })
}
function onDragMove(event) {
  const row = document.elementFromPoint(event.clientX, event.clientY)?.closest('tr[data-env-id]')
  if (!row) return
  const targetId = Number(row.dataset.envId)
  if (!targetId || targetId === dragId.value) return
  const list = dragList.value.slice()
  const from = list.findIndex(value => value.id === dragId.value)
  const to = list.findIndex(value => value.id === targetId)
  if (from < 0 || to < 0 || from === to) return
  const [moved] = list.splice(from, 1)
  list.splice(to, 0, moved)
  dragList.value = list
}
async function onDragEnd() {
  document.removeEventListener('pointermove', onDragMove)
  document.body.classList.remove('env-dragging')
  const id = dragId.value
  const list = dragList.value
  dragActive.value = false
  dragId.value = 0
  dragList.value = []
  if (!id) return
  const index = list.findIndex(value => value.id === id)
  if (index < 0) return
  // 只在同启用状态组内寻找后继锚点；跨组拖拽会按分组规则自动归位。
  const status = Boolean(list[index].status)
  const next = list.slice(index + 1).find(value => Boolean(value.status) === status)
  // 以服务端 position 顺序为准：把该行插到其后继项之前
  const order = [...items.value].sort((a, b) => Number(a.position || 0) - Number(b.position || 0) || createdTime(a) - createdTime(b) || a.id - b.id)
  const remaining = order.filter(value => value.id !== id)
  let toIndex = remaining.length
  if (next) {
    const pos = remaining.findIndex(value => value.id === next.id)
    if (pos >= 0) toIndex = pos
  }
  await action(async () => { await api('/envs/' + id + '/move', 'PUT', { toIndex }); await load() })
}
</script>
<template>
  <div class="section-toolbar"><div v-if="kind === 'dependencies'" class="tabs"><button v-for="(label, index) in ['Node.js', 'Python', '系统依赖']" :key="label" :class="{ active: category === index }" @click="category = index">{{ label }}<span>{{ items.filter(item => item.type === index).length }}</span></button></div><span v-else class="section-note">共 {{ items.length }} 条{{ labels[kind] }}<template v-if="kind === 'envs'"> · 长按行可拖动排序</template></span><span class="toolbar-actions"><button v-if="kind === 'envs'" class="button" @click="importOpen = true"><Icon name="Upload" />批量导入</button><button class="button primary" @click="edit()"><Icon name="Plus" />添加{{ labels[kind] }}</button></span></div>
  <div v-if="kind === 'dependencies'" class="info-banner"><Icon name="Info" /><span>{{ category === 0 ? 'Node 依赖安装到独立目录，默认禁止 npm 生命周期脚本。原生扩展请在可信环境中预装。' : category === 1 ? 'Python 依赖使用面板专属虚拟环境，不修改宿主 Python 环境。' : '系统包安装需要 Linux 宿主具备 apt-get 或 apk 和相应安装权限。' }}</span></div>
  <div v-if="selected.length" class="bulk-bar"><span>已选择 {{ selected.length }} 项</span><template v-if="kind !== 'dependencies'"><button :disabled="pending" @click="bulk('enable')">启用</button><button :disabled="pending" @click="bulk('disable')">停用</button></template><template v-if="kind === 'envs'"><button @click="copySelectedEnvs">复制为 .env</button><button @click="exportSelectedEnvs('env')">导出 .env</button><button @click="exportSelectedEnvs('json')">导出 JSON</button><button @click="bulkLabel">加标签</button><button @click="bulkUnlabel">去标签</button></template><template v-if="kind !== 'envs'"><button :disabled="pending" @click="bulk(kind === 'subscriptions' ? 'run' : 'reinstall')">{{ kind === 'subscriptions' ? '同步' : '重新安装' }}</button><button :disabled="pending" @click="bulk(kind === 'subscriptions' ? 'stop' : 'cancel')">停止</button></template><button class="danger-text" :disabled="pending" @click="bulk('delete')">{{ kind === 'dependencies' ? '卸载' : '删除' }}</button><button @click="selected = []">取消选择</button></div>
  <section class="card"><div class="card-heading"><div class="search-input borderless"><Icon name="Search" /><input v-model="search" :placeholder="'搜索' + labels[kind] + '…'" :aria-label="'搜索' + labels[kind]" /></div><select v-if="kind === 'envs' && allLabels.length" v-model="labelFilter" class="env-filter" aria-label="按标签筛选"><option value="">全部标签</option><option v-for="label in allLabels" :key="label" :value="label">{{ label }}</option></select><select v-if="kind === 'envs'" v-model="envFilter" class="env-filter" aria-label="筛选环境变量"><option value="all">全部变量</option><option value="enabled">已启用</option><option value="disabled">已停用</option><option value="pinned">已置顶</option></select><button class="icon-button" aria-label="刷新列表" @click="action(load)"><Icon name="RefreshCw" /></button></div>
    <template v-if="kind === 'envs'"><div class="table-scroll"><table class="env-table"><colgroup><col class="col-check"><col class="col-name"><col class="col-value"><col class="col-updated"><col class="col-enable"><col class="col-actions"></colgroup><thead><tr><th class="checkbox-column"><input type="checkbox" aria-label="选择本页记录" :checked="visible.length > 0 && visible.every(item => selected.includes(item.id))" :indeterminate="visible.some(item => selected.includes(item.id)) && !visible.every(item => selected.includes(item.id))" @change="toggleAll" /></th><th class="sortable" :class="sortKey === 'name' ? 'sorted ' + sortDir : ''" @click="sortBy('name')">名称<span class="sort-arrow" /></th><th class="sortable" :class="sortKey === 'value' ? 'sorted ' + sortDir : ''" @click="sortBy('value')">变量值<span class="sort-arrow" /></th><th class="sortable" :class="sortKey === 'updatedAt' ? 'sorted ' + sortDir : ''" @click="sortBy('updatedAt')">最后修改<span class="sort-arrow" /></th><th class="sortable" :class="sortKey === 'status' ? 'sorted ' + sortDir : ''" @click="sortBy('status')">启用<span class="sort-arrow" /></th><th class="align-right">操作</th></tr></thead><tbody><tr v-for="item in (dragActive ? dragList : visible)" :key="item.id" :data-env-id="item.id" :class="{ 'selected-row': selected.includes(item.id), 'row-disabled': !!item.status, pinned: item.isPinned, 'dragging-row': dragActive && dragId === item.id }" @pointerdown="onEnvPointerDown(item, $event)" @pointermove="onEnvPointerMove" @contextmenu="onEnvContextMenu(item, $event)"><td><input v-model="selected" type="checkbox" :value="item.id" :aria-label="'选择记录 ' + item.name" /></td><td><div class="resource-name"><span class="resource-icon"><Icon name="KeyRound" /></span><div class="resource-copy"><div class="resource-title-line"><strong :title="item.name">{{ item.name }}</strong><span v-if="item.isPinned" class="pin-badge"><Icon name="Pin" :size="11" />置顶</span><span class="record-id">#{{ item.id }}</span><span v-if="item.remarks" class="env-remark" :title="item.remarks">（{{ item.remarks }}）</span></div><div v-if="item.labels?.length" class="labels env-labels"><i v-for="label in item.labels" :key="label" @click.stop="labelFilter = label">{{ label }}</i></div></div></div></td><td><div class="env-value"><code :title="formatValue(item.value)">{{ formatValue(item.value) }}</code><button class="icon-button" aria-label="复制变量值" @click="copy(formatValue(item.value))"><Icon name="Copy" :size="15" /></button></div></td><td class="muted nowrap">{{ date(item.updatedAt || item.createdAt) }}</td><td><button class="toggle" role="switch" :aria-checked="!item.status" :aria-label="'启用' + item.name" :class="{ on: !item.status }" @click="operate(item.status ? 'enable' : 'disable', item)"><span /></button></td><td><div class="actions justify-end"><button class="icon-button" :class="{ 'pin-active': item.isPinned }" :aria-label="(item.isPinned ? '取消置顶' : '置顶') + item.name" :title="item.isPinned ? '取消置顶' : '置顶'" @click="operate(item.isPinned ? 'unpin' : 'pin', item)"><Icon name="Pin" :size="16" /></button><button class="icon-button" aria-label="上移变量" title="上移" @click="move(item, -1)"><Icon name="ArrowUp" :size="16" /></button><button class="icon-button" aria-label="下移变量" title="下移" @click="move(item, 1)"><Icon name="ArrowDown" :size="16" /></button><button class="icon-button" aria-label="编辑记录" title="编辑" @click="edit(item)"><Icon name="Pencil" :size="17" /></button><button class="icon-button danger" aria-label="删除记录" title="删除" @click="operate('delete', item)"><Icon name="Trash2" :size="17" /></button></div></td></tr></tbody></table></div></template>
    <template v-else-if="kind === 'subscriptions'"><div class="table-scroll"><table class="resource-table sub-table"><colgroup><col class="col-check"><col class="col-name"><col><col class="col-updated"><col class="col-enable"><col class="col-actions"></colgroup><thead><tr><th class="checkbox-column"><input type="checkbox" aria-label="选择本页记录" :checked="visible.length > 0 && visible.every(item => selected.includes(item.id))" :indeterminate="visible.some(item => selected.includes(item.id)) && !visible.every(item => selected.includes(item.id))" @change="toggleAll" /></th><th>名称</th><th>同步计划 / 来源</th><th>最近同步</th><th>启用</th><th class="align-right">操作</th></tr></thead><tbody><tr v-for="item in visible" :key="item.id" :class="{ 'selected-row': selected.includes(item.id) }"><td><input v-model="selected" type="checkbox" :value="item.id" :aria-label="'选择记录 ' + item.name" /></td><td><div class="resource-name"><span class="resource-icon"><Icon name="GitBranch" /></span><div class="resource-copy"><div class="resource-title-line"><strong :title="item.name">{{ item.name }}</strong><span class="record-id">#{{ item.id }}</span></div><small class="secondary-line ellipsis" :title="item.alias">{{ item.alias }}</small></div></div></td><td><code>{{ item.schedule || '手动同步' }}</code><span class="secondary-line ellipsis resource-url">{{ item.url }}</span></td><td class="muted nowrap">{{ date(item.lastSync) }}</td><td><button class="toggle" role="switch" :aria-checked="!item.isDisabled" :aria-label="'启用' + item.name" :class="{ on: !item.isDisabled }" @click="operate(item.isDisabled ? 'enable' : 'disable', item)"><span /></button></td><td><div class="actions justify-end"><button class="icon-button" aria-label="同步预览" title="同步差异预览" :disabled="previewing" @click="previewSubscription(item)"><Icon name="Eye" :size="17" /></button><button class="icon-button" :aria-label="'同步订阅'" title="同步" @click="operate('run', item)"><Icon name="RefreshCw" :size="17" /></button><button class="icon-button" aria-label="停止操作" title="停止" @click="operate('stop', item)"><Icon name="Square" :size="16" /></button><button class="icon-button" aria-label="查看执行日志" title="日志" @click="showLog(item)"><Icon name="FileText" :size="17" /></button><button class="icon-button" aria-label="编辑记录" title="编辑" @click="edit(item)"><Icon name="Pencil" :size="17" /></button><button class="icon-button danger" aria-label="删除记录" title="删除" @click="operate('delete', item)"><Icon name="Trash2" :size="17" /></button></div></td></tr></tbody></table></div></template>
    <template v-else><div class="table-scroll"><table class="resource-table dep-table"><colgroup><col class="col-check"><col class="col-name"><col class="col-status"><col class="col-actions"></colgroup><thead><tr><th class="checkbox-column"><input type="checkbox" aria-label="选择本页记录" :checked="visible.length > 0 && visible.every(item => selected.includes(item.id))" :indeterminate="visible.some(item => selected.includes(item.id)) && !visible.every(item => selected.includes(item.id))" @change="toggleAll" /></th><th>名称</th><th>状态</th><th class="align-right">操作</th></tr></thead><tbody><tr v-for="item in visible" :key="item.id" :class="{ 'selected-row': selected.includes(item.id) }"><td><input v-model="selected" type="checkbox" :value="item.id" :aria-label="'选择记录 ' + item.name" /></td><td><div class="resource-name"><span class="resource-icon"><Icon name="Package" /></span><div class="resource-copy"><div class="resource-title-line"><strong :title="item.name">{{ item.name }}</strong><span class="record-id">#{{ item.id }}</span><span v-if="item.remark" class="env-remark" :title="item.remark">（{{ item.remark }}）</span></div><small class="secondary-line">{{ dependencyTypes[item.type] || '依赖' }}</small></div></div></td><td><span class="badge" :class="item.status === 0 ? 'success' : item.status === 1 ? 'running' : 'failed'">{{ item.status === 0 ? '已安装' : item.status === 1 ? '等待 / 安装中' : '未就绪' }}</span></td><td><div class="actions justify-end"><button class="icon-button" aria-label="重新安装" title="重新安装" @click="operate('reinstall', item)"><Icon name="RefreshCw" :size="17" /></button><button class="icon-button" aria-label="停止操作" title="停止" @click="operate('cancel', item)"><Icon name="Square" :size="16" /></button><button class="icon-button" aria-label="查看执行日志" title="日志" @click="showLog(item)"><Icon name="FileText" :size="17" /></button><button class="icon-button" aria-label="编辑记录" title="编辑" @click="edit(item)"><Icon name="Pencil" :size="17" /></button><button class="icon-button danger" aria-label="删除记录" title="删除" @click="operate('delete', item)"><Icon name="Trash2" :size="17" /></button></div></td></tr></tbody></table></div></template>
    <div v-if="!filtered.length" class="empty-state"><div class="empty-icon"><Icon :name="kind === 'envs' ? 'KeyRound' : kind === 'subscriptions' ? 'GitBranch' : 'Package'" :size="31" /></div><h3>尚无{{ labels[kind] }}</h3><p>{{ kind === 'envs' ? '把脚本所需的配置集中在这里，安全而有序。' : kind === 'subscriptions' ? '订阅一个仓库，让脚本更新自动发生。' : '添加依赖，后台会为您完成安装。' }}</p><button class="button" @click="edit()"><Icon name="Plus" :size="17" />添加{{ labels[kind] }}</button></div><footer class="pagination"><span>共 {{ filtered.length }} 条 · 第 {{ page }} / {{ pages }} 页</span><div><select v-model="size" aria-label="每页记录数量"><option :value="20">20 条 / 页</option><option :value="50">50 条 / 页</option><option :value="100">100 条 / 页</option></select><button class="icon-button" aria-label="上一页记录" :disabled="page === 1" @click="page--"><Icon name="ChevronLeft" :size="16" /></button><button class="icon-button" aria-label="下一页记录" :disabled="page === pages" @click="page++"><Icon name="ChevronRight" :size="16" /></button></div></footer></section>
  <Teleport to="body"><div v-if="importOpen" class="overlay" @mousedown.self="!importing && (importOpen = false)"><section class="modal wide" role="dialog" aria-modal="true" aria-label="批量导入环境变量">
    <header><div><span class="eyebrow">CABBAGE PANEL</span><h2>批量导入环境变量</h2></div><button class="icon-button" aria-label="关闭" :disabled="importing" @click="importOpen = false"><Icon name="X" /></button></header>
    <div class="form-body">
      <div class="info-banner"><Icon name="Info" /><span>格式与导出一致，自动识别 <b>.env</b> 或 <b>JSON</b>，可直接粘贴「复制为 .env」或导出的文件内容，也可选择文件导入。<br>.env 每行一条 <code>名称=值</code>，变量上方以 <code>#</code> 开头的行会作为备注；值含空格或特殊字符时可用双引号包裹。JSON 为导出的数组格式。<br>变量名只能包含字母、数字和下划线，且不能以数字开头。</span></div>
      <label class="field"><span>导入内容</span><textarea v-model="importText" rows="10" class="code" placeholder="# 这是备注&#10;MY_TOKEN=abc123&#10;OTHER_KEY=&quot;带 空格 的值&quot;" aria-label="导入内容" /></label>
      <div class="import-row">
        <label class="button import-file"><Icon name="Upload" :size="15" />选择 .env / .json 文件<input type="file" accept=".env,.json,.txt" hidden @change="onImportFile" /></label>
        <label class="field import-mode"><span>同名变量处理</span><select v-model="importMode" aria-label="同名变量处理"><option value="skip">跳过同名</option><option value="overwrite">覆盖同名</option><option value="add">全部新增（同名并存）</option></select></label>
      </div>
      <p v-if="importText.trim()" class="import-preview">识别到 <b>{{ importParsed.list.length }}</b> 条变量<template v-if="importParsed.errors.length">，<span class="danger-text">{{ importParsed.errors.length }} 行无法识别</span>：{{ importParsed.errors.slice(0, 3).join('；') }}{{ importParsed.errors.length > 3 ? '…' : '' }}</template></p>
    </div>
    <footer><button type="button" class="button" :disabled="importing" @click="importOpen = false">取消</button><button class="button primary" :disabled="importing || !importParsed.list.length" @click="submitImport"><Icon :name="importing ? 'LoaderCircle' : 'Check'" :class="{ spin: importing }" />{{ importing ? '正在导入' : '导入 ' + importParsed.list.length + ' 条' }}</button></footer>
  </section></div></Teleport>
  <ContextMenu v-if="ctxMenu" :x="ctxMenu.x" :y="ctxMenu.y" :items="ctxMenu.items" @close="ctxMenu = null" />
  <Teleport to="body"><div v-if="subPreview" class="overlay" @mousedown.self="subPreview = null"><section class="modal wide" role="dialog" aria-modal="true" aria-label="订阅同步差异预览">
    <header><div><span class="eyebrow">CABBAGE PANEL</span><h2>同步差异预览 · {{ subPreview.item.name }}</h2></div><button class="icon-button" aria-label="关闭" @click="subPreview = null"><Icon name="X" /></button></header>
    <div class="form-body">
      <p class="muted">以下为拉取远端与本地对比的结果，尚未写入。确认无误后再执行同步。</p>
      <div v-for="group in [['added','新增脚本'],['updated','更新脚本'],['removed','将删除脚本'],['newTasks','将新建任务'],['unchanged','无变化']]" :key="group[0]" class="preview-group">
        <strong>{{ group[1] }}（{{ subPreview.data[group[0]]?.length || 0 }}）</strong>
        <ul v-if="subPreview.data[group[0]]?.length"><li v-for="name in subPreview.data[group[0]].slice(0, 30)" :key="name"><code>{{ name }}</code></li><li v-if="subPreview.data[group[0]].length > 30" class="muted">…等 {{ subPreview.data[group[0]].length }} 项</li></ul>
      </div>
    </div>
    <footer><button type="button" class="button" @click="subPreview = null">取消</button><button class="button primary" @click="operate('run', subPreview.item); subPreview = null"><Icon name="RefreshCw" :size="15" />确认同步</button></footer>
  </section></div></Teleport>
  <FormDialog v-if="modal" :title="(modal.id ? '编辑' : '添加') + labels[kind]" :fields="fields" :initial="modal" :busy="saving" @close="modal = null" @submit="save" />
  <Teleport to="body"><LogPanel v-if="run" :key="run.id" :run-id="run.id" :task-id="run.taskId" :kind="kind" :title="run.name" @close="run = null" /></Teleport>
</template>
