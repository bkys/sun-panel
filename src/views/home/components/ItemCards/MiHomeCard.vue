<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  NButton, NConfigProvider, NDropdown, NEmpty, NFlex, NModal, NSelect, NSlider, NSpin, NSwitch,
  darkTheme, useMessage,
} from 'naive-ui'
import { ItemCard, ItemIcon } from '@/components/common'
import type { PanelPanelConfigStyleEnum } from '@/enums'
import { t } from '@/locales'
import { useAuthStore } from '@/store'
import { VisitMode } from '@/enums/auth'
import type {
  MiHomePropKey, MiHomeSpecAction, MiHomeSpecProperty,
} from '@/api/panel/mijia'
import {
  getDeviceDetail, getDeviceEnergy, getProps, runAction, setProp,
} from '@/api/panel/mijia'

interface Prop {
  itemInfo: Panel.ItemInfo
  backgroundColor?: string
  iconTextColor?: string
  iconTextInfoHideDescription: boolean
  iconTextIconHideTitle: boolean
  cardStyle: PanelPanelConfigStyleEnum
  sortStatus: boolean
}

interface MetricTag {
  key: string
  text: string
}

interface SwitchChannel {
  key: string
  siid: number
  piid: number
  label: string
  short: string
}

interface SpecGroup {
  key: string
  title: string
  items: MiHomeSpecProperty[]
}

interface CardDetail {
  spec: {
    properties: MiHomeSpecProperty[]
    actions: MiHomeSpecAction[]
  }
  values: Record<string, any>
}

const props = defineProps<Prop>()
const emit = defineEmits<{
  (e: 'delete'): void
  (e: 'edit'): void
}>()

const authStore = useAuthStore()
const ms = useMessage()

const dropdownMenuX = ref(0)
const dropdownMenuY = ref(0)
const dropdownShow = ref(false)

const detailShow = ref(false)
const detailLoading = ref(false)
const detailWarning = ref('')
const detail = ref<CardDetail | null>(null)
const controlValues = ref<Record<string, any>>({})
const metrics = ref<MetricTag[]>([])
const metricProps = ref<MiHomeSpecProperty[]>([])
const dailyEnergyKwh = ref<number | null>(null)
const switchChannels = ref<SwitchChannel[]>([])
const switchStates = ref<Record<string, boolean>>({})
const switchLoading = ref<Record<string, boolean>>({})
const serverStates = ref<Record<string, boolean>>({})
// 已下发但云端尚未确认的开关指令：确认前保持乐观状态和转圈，避免轮询把按钮闪回旧状态
const pendingCommands = new Map<string, { expected: boolean; timer: number }>()

const did = computed(() => String(props.itemInfo?.expandParam?.mijiaDid || ''))
const specType = computed(() => String(props.itemInfo?.expandParam?.mijiaSpecType || ''))
const model = computed(() => String(props.itemInfo?.expandParam?.mijiaModel || ''))
const powerSiid = computed(() => Number(props.itemInfo?.expandParam?.powerSiid) || 0)
const powerPiid = computed(() => Number(props.itemInfo?.expandParam?.powerPiid) || 0)
const room = computed(() => String(props.itemInfo?.expandParam?.mijiaRoom || props.itemInfo?.description || ''))

const deviceType = computed(() => {
  const parts = specType.value.split(':')
  return parts.length > 3 ? parts[3] : ''
})
const isSocketType = computed(() => ['outlet', 'socket', 'plug'].includes(deviceType.value))
const isACType = computed(() => deviceType.value === 'air-conditioner')
const isSwitchType = computed(() => deviceType.value === 'switch')

const remoteArtwork = ref('')

const storedArtwork = computed(() => {
  const icon = props.itemInfo?.icon
  return icon?.itemType === 2 ? (icon.src || '') : ''
})

// 旧卡片没拿到真实图标时会使用 mdi:home-automation 作为兜底，这种情况允许用产品图标覆盖
const autoGenericIcon = computed(() => {
  const icon = props.itemInfo?.icon
  return !icon || (icon.itemType === 3 && icon.text === 'mdi:home-automation')
})

const artwork = computed(() => {
  if (storedArtwork.value)
    return storedArtwork.value
  if (autoGenericIcon.value && remoteArtwork.value)
    return remoteArtwork.value
  return ''
})

const autoTextColor = computed(() => {
  const bg = (props.backgroundColor || '#2a2a2a6b').replace(/^#/, '')
  if (bg.length < 6)
    return '#ffffff'
  const r = Number.parseInt(bg.substring(0, 2), 16)
  const g = Number.parseInt(bg.substring(2, 4), 16)
  const b = Number.parseInt(bg.substring(4, 6), 16)
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b))
    return '#ffffff'
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  return luminance > 0.6 ? '#111111' : '#ffffff'
})

const resolvedTextColor = computed(() => {
  if (props.iconTextColor && props.iconTextColor !== '#ffffff')
    return props.iconTextColor
  return autoTextColor.value
})

const primaryMetric = computed(() => metrics.value[0]?.text || '')
const primaryChannel = computed(() => (switchChannels.value.length === 1 ? switchChannels.value[0] : null))
const canControl = computed(() => !props.sortStatus && authStore.visitMode === VisitMode.VISIT_MODE_LOGIN)
const showSingleSwitch = computed(() => canControl.value && switchChannels.value.length === 1)
const showChannelBar = computed(() => canControl.value && switchChannels.value.length > 1)

// 详情按 MIoT 服务分组，排列方式与 MiHomeHub 一致
const groups = computed<SpecGroup[]>(() => {
  const list = detail.value?.spec?.properties || []
  const map = new Map<string, SpecGroup>()
  for (const p of list) {
    if (!p.readable && !p.writable)
      continue
    const key = String(p.siid)
    let group = map.get(key)
    if (!group) {
      group = {
        key,
        title: p.serviceDesc || p.serviceName || `服务 ${p.siid}`,
        items: [],
      }
      map.set(key, group)
    }
    group.items.push(p)
  }
  return Array.from(map.values())
})

function propKey(p: MiHomeSpecProperty) {
  return `${p.siid}:${p.piid}`
}

function propValue(p: MiHomeSpecProperty) {
  return controlValues.value[propKey(p)]
}

function boolValue(p: MiHomeSpecProperty): boolean {
  const v = propValue(p)
  return v === true || v === 1 || v === '1'
}

function numberValue(p: MiHomeSpecProperty): number {
  const v = propValue(p)
  const n = typeof v === 'number' ? v : Number(v)
  if (Number.isFinite(n))
    return n
  return p.min || 0
}

function optionList(p: MiHomeSpecProperty) {
  return (p.options || []).map(o => ({ label: o.label, value: o.value }))
}

function displayValue(p: MiHomeSpecProperty): string {
  const v = propValue(p)
  if (v === null || v === undefined)
    return '--'
  if (p.kind === 'toggle')
    return boolValue(p) ? '开' : '关'
  const opt = (p.options || []).find(o => o.value === Number(v))
  if (opt)
    return opt.label
  return `${v}${p.unit || ''}`
}

function errMsg(error: any): string {
  return error?.msg || error?.message || '操作失败'
}

function toNumber(v: any): number | null {
  const n = typeof v === 'number' ? v : Number(v)
  return Number.isFinite(n) ? n : null
}

function trimNumber(n: number, digits = 1): string {
  let text = n.toFixed(digits)
  text = text.replace(/\.0+$/, '')
  text = text.replace(/(\.\d*?)0+$/, '$1')
  return text
}

function isAmbient(p: MiHomeSpecProperty) {
  const service = String(p.serviceName || '').toLowerCase()
  return service.includes('environment') || service.includes('sensor') || /环境|温湿度/.test(p.serviceDesc || '')
}

function normalizeTemperature(n: number, unit: string) {
  if (unit === 'K')
    return n - 273.15
  return n > 60 ? n / 10 : n
}

function normalizeHumidity(n: number) {
  return n > 100 ? n / 10 : n
}

function normalizePower(n: number, unit?: string) {
  const u = String(unit || '').toLowerCase()
  if (u === 'kw' || u.includes('kilowatt'))
    return n * 1000
  return n
}

function formatPower(n: number) {
  return n >= 1000 ? `${Math.round(n)}W` : `${trimNumber(n, 1)}W`
}

function formatConsumption(n: number) {
  return n >= 100 ? `${Math.round(n)}度` : `${trimNumber(n, 2)}度`
}

// 按设备类型挑选卡片外显读数：插座看功率、空调看温湿度与功率、其余看温湿度
function buildMetrics() {
  const current = detail.value
  if (!current) {
    metrics.value = []
    metricProps.value = []
    return
  }

  const readable = (current.spec.properties || []).filter(p => p.readable)
  const find = (names: string[], predicate?: (p: MiHomeSpecProperty) => boolean) =>
    readable.find(p => names.includes(String(p.name).toLowerCase()) && (!predicate || predicate(p)))
  const read = (p?: MiHomeSpecProperty) => (p ? toNumber(controlValues.value[propKey(p)]) : null)

  const out: MetricTag[] = []
  const picked: MiHomeSpecProperty[] = []

  const pushTemperature = () => {
    const p = find(['temperature'], isAmbient)
    const n = read(p)
    if (p && n !== null) {
      out.push({ key: 'temperature', text: `${trimNumber(normalizeTemperature(n, p.unit))}℃` })
      picked.push(p)
    }
  }

  const pushHumidity = () => {
    const p = find(['relative-humidity', 'humidity'], isAmbient)
    const n = read(p)
    if (p && n !== null) {
      out.push({ key: 'humidity', text: `${trimNumber(normalizeHumidity(n), 0)}%` })
      picked.push(p)
    }
  }

  const pushPower = () => {
    const power = find(
      ['electric-power', 'power', 'surge-power', 'active-power'],
      p => /power|electric/.test(String(p.serviceName || '').toLowerCase()) || /watt|kw/i.test(p.unit || ''),
    )
    const watts = read(power)
    if (power && watts !== null) {
      out.push({ key: 'power', text: formatPower(normalizePower(watts, power.unit)) })
      picked.push(power)
      return
    }
    const consumption = find(['power-consumption', 'energy-consumption', 'power-consume'])
    const used = read(consumption)
    if (consumption && used !== null) {
      out.push({ key: 'consumption', text: formatConsumption(used) })
      picked.push(consumption)
    }
  }

  if (isSocketType.value) {
    pushPower()
    if (dailyEnergyKwh.value !== null) {
      const kwh = dailyEnergyKwh.value
      out.push({ key: 'daily-energy', text: `今日 ${trimNumber(kwh, kwh >= 10 ? 1 : 2)}度` })
    }
  }
  else if (isACType.value) {
    pushTemperature()
    pushHumidity()
  }
  else if (isSwitchType.value) {
    // 多键开关卡片只显示每一路开关，不显示读数
  }
  else {
    pushTemperature()
    pushHumidity()

    const pm25 = find(['pm2.5', 'pm2.5-density'])
    const pm25Value = read(pm25)
    if (pm25 && pm25Value !== null) {
      out.push({ key: 'pm2.5', text: `${trimNumber(pm25Value, 0)}µg/m³` })
      picked.push(pm25)
    }

    const co2 = find(['co2', 'co2-density'])
    const co2Value = read(co2)
    if (co2 && co2Value !== null) {
      out.push({ key: 'co2', text: `${trimNumber(co2Value, 0)}ppm` })
      picked.push(co2)
    }
  }

  metrics.value = out.slice(0, 3)
  metricProps.value = picked.slice(0, 3)
}

function asBool(v: any): boolean {
  return v === true || v === 1 || v === '1'
}

function setChannelLoading(key: string, loading: boolean) {
  const next = { ...switchLoading.value }
  if (loading)
    next[key] = true
  else
    delete next[key]
  switchLoading.value = next
}

function clearPending(key: string, resolved?: boolean) {
  const item = pendingCommands.get(key)
  if (item) {
    clearTimeout(item.timer)
    pendingCommands.delete(key)
  }
  setChannelLoading(key, false)
  if (typeof resolved === 'boolean')
    switchStates.value = { ...switchStates.value, [key]: resolved }
}

function syncSwitchStates() {
  const next: Record<string, boolean> = {}
  for (const channel of switchChannels.value) {
    // 有未确认指令时保留乐观状态，轮询结果先不覆盖
    if (pendingCommands.has(channel.key)) {
      next[channel.key] = !!switchStates.value[channel.key]
      continue
    }
    next[channel.key] = asBool(controlValues.value[channel.key])
  }
  switchStates.value = next
}

function syncServerStates() {
  const next = { ...serverStates.value }
  for (const channel of switchChannels.value)
    next[channel.key] = asBool(controlValues.value[channel.key])
  serverStates.value = next
}

// 多键开关：规格里 switch 服务下的所有 on 属性各占一路
function buildChannels() {
  const all = detail.value?.spec?.properties || []
  const onProps = all.filter(p => p.name === 'on' && p.readable && p.writable)
  const switchOns = onProps.filter(p => p.serviceName === 'switch')

  let chosen: MiHomeSpecProperty[] = []
  if (switchOns.length > 1) {
    chosen = [...switchOns]
  }
  else {
    const isControlType = [
      'switch', 'outlet', 'socket', 'plug', 'light', 'air-conditioner', 'fan', 'curtain', 'air-purifier', 'humidifier', 'heater',
    ].includes(deviceType.value)
    const primary = onProps.find(
      p => ['switch', 'light', 'air-conditioner', 'outlet', 'fan', 'curtain'].includes(p.serviceName),
    ) || (isControlType ? onProps[0] : undefined)
    if (primary) {
      chosen = [primary]
    }
    else if (isControlType) {
      // 只有可控设备才回落到编辑时绑定的电源属性；音箱等设备里的 bool 属性是静音之类的功能，不能当开关
      const stored = all.find(
        p => p.siid === powerSiid.value && p.piid === powerPiid.value && p.readable && p.writable,
      )
      if (stored)
        chosen = [stored]
    }
  }

  chosen.sort((a, b) => a.siid - b.siid)
  switchChannels.value = chosen.map((p, index) => ({
    key: propKey(p),
    siid: p.siid,
    piid: p.piid,
    label: `${p.serviceDesc || p.serviceName} · ${p.desc}`,
    short: chosen.length > 1 ? String(index + 1) : '',
  }))
  syncSwitchStates()
}

async function toggleChannel(channel: SwitchChannel, value: boolean) {
  if (switchLoading.value[channel.key])
    return
  const previous = !!switchStates.value[channel.key]
  switchStates.value = { ...switchStates.value, [channel.key]: value }
  controlValues.value[channel.key] = value
  setChannelLoading(channel.key, true)

  // 下发后一直转圈，等云端回读到目标状态再收圈；超时未成功才退回原状态
  const timer = window.setTimeout(() => {
    const fallback = serverStates.value[channel.key]
    clearPending(channel.key, typeof fallback === 'boolean' ? fallback : previous)
    pollOnce()
  }, 5000)
  pendingCommands.set(channel.key, { expected: value, timer })

  try {
    await setProp({ did: did.value, siid: channel.siid, piid: channel.piid, value })
    ms.success('指令已发送')
    scheduleConfirm()
  }
  catch (error: any) {
    clearPending(channel.key, previous)
    controlValues.value[channel.key] = previous
    ms.error(errMsg(error))
  }
}

function handlePrimaryToggle(value: boolean) {
  if (primaryChannel.value)
    toggleChannel(primaryChannel.value, value)
}

async function loadDetail() {
  if (!did.value)
    return
  detailLoading.value = true
  detailWarning.value = ''
  try {
    const { data } = await getDeviceDetail({ did: did.value, specType: specType.value, model: model.value })
    detail.value = data
    controlValues.value = { ...(data.values || {}) }
    detailWarning.value = data.warning || ''
    if (data.icon)
      remoteArtwork.value = data.icon
    buildChannels()
    syncServerStates()
    buildMetrics()
  }
  catch (error: any) {
    detail.value = null
    metrics.value = []
    metricProps.value = []
    switchChannels.value = []
    switchStates.value = {}
    detailWarning.value = errMsg(error)
  }
  finally {
    detailLoading.value = false
  }
}

// 卡片轮询：开关状态和外显读数合并成一次 getProps，2.5 秒刷新一次
const pollKeys = computed<MiHomePropKey[]>(() => {
  const keys: MiHomePropKey[] = []
  const seen = new Set<string>()
  const add = (siid: number, piid: number) => {
    const key = `${siid}:${piid}`
    if (seen.has(key))
      return
    seen.add(key)
    keys.push({ did: did.value, siid, piid })
  }
  for (const channel of switchChannels.value)
    add(channel.siid, channel.piid)
  for (const p of metricProps.value)
    add(p.siid, p.piid)
  return keys
})

async function pollOnce() {
  if (!did.value || authStore.visitMode !== VisitMode.VISIT_MODE_LOGIN)
    return
  if (detailShow.value)
    return
  const keys = pollKeys.value
  if (!keys.length)
    return
  try {
    const { data } = await getProps(keys)
    let changed = false
    for (const key of keys) {
      const full = `${key.did}:${key.siid}:${key.piid}`
      if (!(full in data.values))
        continue
      const id = `${key.siid}:${key.piid}`
      const raw = data.values[full]
      controlValues.value[id] = raw
      changed = true

      const current = asBool(raw)
      serverStates.value = { ...serverStates.value, [id]: current }
      const pending = pendingCommands.get(id)
      if (pending) {
        // 还没回读到目标值时继续转圈，等下一次轮询
        if (current === pending.expected)
          clearPending(id, current)
      }
    }
    if (changed) {
      syncSwitchStates()
      buildMetrics()
    }
  }
  catch {
    // 轮询失败保持上一次状态
  }
}

let pollTimer: number | undefined
let energyTimer: number | undefined
let retryTimer: number | undefined
const confirmTimers: number[] = []

function clearConfirmTimers() {
  while (confirmTimers.length) {
    const timer = confirmTimers.pop()
    if (timer)
      clearTimeout(timer)
  }
}

// 指令下发后快速回读，状态同步更跟手
function scheduleConfirm() {
  confirmTimers.push(window.setTimeout(pollOnce, 350))
  confirmTimers.push(window.setTimeout(pollOnce, 1200))
  confirmTimers.push(window.setTimeout(pollOnce, 2400))
}

// 插座：米家云端电量统计取今日用电量，变化很慢，5 分钟刷新一次即可
async function loadDailyEnergy() {
  if (!did.value || !isSocketType.value)
    return
  try {
    const { data } = await getDeviceEnergy({ did: did.value, specType: specType.value })
    dailyEnergyKwh.value = data.hasData ? data.kwh : null
    buildMetrics()
  }
  catch {
    // 统计不可用时只隐藏日用电量
  }
}

function startPolling() {
  stopPolling()
  if (!did.value || authStore.visitMode !== VisitMode.VISIT_MODE_LOGIN)
    return
  pollTimer = window.setInterval(pollOnce, 2500)
  if (isSocketType.value)
    energyTimer = window.setInterval(loadDailyEnergy, 5 * 60 * 1000)
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = undefined
  }
  if (energyTimer) {
    clearInterval(energyTimer)
    energyTimer = undefined
  }
  if (retryTimer) {
    clearTimeout(retryTimer)
    retryTimer = undefined
  }
  pendingCommands.forEach(item => clearTimeout(item.timer))
  pendingCommands.clear()
  clearConfirmTimers()
}

function setup() {
  stopPolling()
  metrics.value = []
  metricProps.value = []
  dailyEnergyKwh.value = null
  switchChannels.value = []
  switchStates.value = {}
  switchLoading.value = {}
  remoteArtwork.value = ''

  if (!did.value || authStore.visitMode !== VisitMode.VISIT_MODE_LOGIN)
    return

  loadDetail().then(() => {
    startPolling()
    loadDailyEnergy()
    // 首次拉取规格偶发超时（多张卡片同时请求云端）时补一次，避免卡片空白
    if (!detail.value && did.value) {
      retryTimer = window.setTimeout(() => {
        if (!did.value || detailShow.value)
          return
        loadDetail().then(startPolling)
      }, 3000)
    }
  })
}

async function sendProp(p: MiHomeSpecProperty, value: any) {
  try {
    await setProp({ did: did.value, siid: p.siid, piid: p.piid, value })
    ms.success('指令已发送')
    syncSwitchStates()
    buildMetrics()
    scheduleConfirm()
  }
  catch (error: any) {
    ms.error(errMsg(error))
    await loadDetail()
  }
}

function handlePropChange(p: MiHomeSpecProperty, value: any) {
  controlValues.value[propKey(p)] = value
  syncSwitchStates()
  sendProp(p, value)
}

const sliderTimers: Record<string, ReturnType<typeof setTimeout>> = {}
function handleSliderChange(p: MiHomeSpecProperty, value: number) {
  const key = propKey(p)
  controlValues.value[key] = value
  if (sliderTimers[key])
    clearTimeout(sliderTimers[key])
  sliderTimers[key] = setTimeout(() => {
    delete sliderTimers[key]
    sendProp(p, value)
  }, 400)
}

async function handleAction(act: MiHomeSpecAction) {
  if (act.inputCount > 0) {
    ms.warning('暂不支持带参数的动作')
    return
  }
  try {
    await runAction({ did: did.value, siid: act.siid, aiid: act.aiid })
    ms.success('动作已执行')
  }
  catch (error: any) {
    ms.error(errMsg(error))
  }
}

async function handleItemClick() {
  if (props.sortStatus) {
    emit('edit')
    return
  }
  if (authStore.visitMode === VisitMode.VISIT_MODE_PUBLIC) {
    ms.warning(t('common.publicModeRestricted'))
    return
  }
  if (!did.value) {
    ms.warning('请先编辑卡片并选择米家设备')
    return
  }
  detailShow.value = true
  await loadDetail()
}

function handleContextMenu(event: MouseEvent) {
  event.preventDefault()
  if (props.sortStatus)
    return
  dropdownShow.value = false
  nextTick(() => {
    dropdownShow.value = true
    dropdownMenuX.value = event.clientX
    dropdownMenuY.value = event.clientY
  })
}

function handleRightMenuSelect(key: string | number) {
  dropdownShow.value = false
  if (key === 'edit')
    emit('edit')
  else if (key === 'delete')
    emit('delete')
}

function dropdownOptions() {
  const options: { label: string; key: string }[] = []
  if (authStore.visitMode === VisitMode.VISIT_MODE_LOGIN) {
    options.push({ label: t('common.edit'), key: 'edit' })
    options.push({ label: t('common.delete'), key: 'delete' })
  }
  return options
}

function onClickoutside() {
  dropdownShow.value = false
}

watch([did, specType, powerSiid, powerPiid], setup)

onMounted(setup)

onUnmounted(() => {
  stopPolling()
  Object.values(sliderTimers).forEach(timer => timer && clearTimeout(timer))
})
</script>

<template>
  <div class="app-icon w-full mi-home-card" @click="handleItemClick" @contextmenu="handleContextMenu">
    <ItemCard
      :card-type-style="cardStyle"
      :background-color="backgroundColor"
      :icon-text="itemInfo?.title"
      :icon-text-color="iconTextColor"
      :icon-text-icon-hide-title="iconTextIconHideTitle"
    >
      <template #info>
        <div class="mi-info" :style="{ color: resolvedTextColor }">
          <div class="mi-info-top">
            <div class="mi-info-icon">
              <img v-if="artwork" :src="artwork" class="mi-artwork" alt="">
              <ItemIcon v-else :item-icon="itemInfo.icon" :size="46" />
            </div>

            <div class="mi-info-main">
              <div
                class="mi-info-name"
                :class="{ 'has-switch': showSingleSwitch, 'has-channels': showChannelBar }"
              >
                {{ itemInfo?.title }}
              </div>
              <div v-if="(!iconTextInfoHideDescription && room) || metrics.length" class="mi-info-sub">
                <span v-if="!iconTextInfoHideDescription && room" class="mi-info-room">{{ room }}</span>
                <div v-if="metrics.length" class="mi-info-metrics">
                  <span v-for="metric in metrics" :key="metric.key" class="mi-metric">{{ metric.text }}</span>
                </div>
              </div>
            </div>
          </div>

          <div v-if="showSingleSwitch" class="mi-info-power" @click.stop>
            <NSwitch
              :value="primaryChannel ? !!switchStates[primaryChannel.key] : false"
              :loading="primaryChannel ? !!switchLoading[primaryChannel.key] : false"
              size="small" @update:value="handlePrimaryToggle"
            />
          </div>

          <div v-else-if="showChannelBar" class="mi-info-switches">
            <div
              v-for="channel in switchChannels" :key="channel.key" class="mi-mini-channel"
              :title="channel.label" @click.stop
            >
              <span class="mi-mini-index">{{ channel.short }}</span>
              <NSwitch
                :value="!!switchStates[channel.key]" :loading="!!switchLoading[channel.key]" size="small"
                @update:value="(v: boolean) => toggleChannel(channel, v)"
              />
            </div>
          </div>
        </div>
      </template>

      <template #small>
        <div class="mi-small" :style="{ color: resolvedTextColor }">
          <img v-if="artwork" :src="artwork" class="mi-small-artwork" alt="">
          <ItemIcon v-else :item-icon="itemInfo.icon" :size="54" />

          <div v-if="primaryMetric" class="mi-small-metric">
            {{ primaryMetric }}
          </div>

          <div v-if="showSingleSwitch" class="mi-small-power" @click.stop>
            <NSwitch
              :value="primaryChannel ? !!switchStates[primaryChannel.key] : false"
              :loading="primaryChannel ? !!switchLoading[primaryChannel.key] : false"
              size="small" @update:value="handlePrimaryToggle"
            />
          </div>
        </div>
      </template>
    </ItemCard>

    <NDropdown
      placement="bottom-start" trigger="manual" :x="dropdownMenuX" :y="dropdownMenuY"
      :options="dropdownOptions()" :show="dropdownShow" :on-clickoutside="onClickoutside" @select="handleRightMenuSelect"
    />

    <NConfigProvider :theme="darkTheme">
      <NModal
        v-model:show="detailShow" preset="card" size="small" :bordered="false"
        :style="{ width: '640px', maxWidth: '92vw', borderRadius: '1rem', backgroundColor: '#161619' }"
      >
        <template #header>
          <div class="pr-6">
            <div class="mi-detail-title">
              {{ itemInfo?.title }}
            </div>
            <div v-if="room" class="mi-detail-room">
              {{ room }}
            </div>
            <div v-if="detailWarning" class="text-xs text-amber-500 mt-1">
              {{ detailWarning }}
            </div>
          </div>
        </template>

        <div class="mi-detail-body">
          <NSpin :show="detailLoading">
            <NEmpty v-if="!detailLoading && !detail" description="未获取到设备信息" />
            <div v-else-if="detail">
              <div v-for="group in groups" :key="group.key" class="mi-detail-group">
                <div class="mi-detail-group-title">
                  {{ group.title }}
                </div>
                <div v-for="p in group.items" :key="`${p.siid}-${p.piid}`" class="mi-detail-row">
                  <div class="mi-detail-label">
                    <div class="mi-detail-label-main">
                      {{ p.desc }}
                    </div>
                    <div v-if="p.unit" class="mi-detail-label-sub">
                      {{ p.unit }}
                    </div>
                  </div>

                  <div class="mi-detail-value">
                    <NSwitch
                      v-if="p.kind === 'toggle' && p.writable" :value="boolValue(p)"
                      @update:value="(v: boolean) => handlePropChange(p, v)"
                    />
                    <NSelect
                      v-else-if="p.kind === 'choice' && p.writable" size="small" style="width: 170px;"
                      :value="numberValue(p)" :options="optionList(p)"
                      @update:value="(v: any) => handlePropChange(p, v)"
                    />
                    <div v-else-if="p.kind === 'slider' && p.writable" class="flex items-center gap-2" style="width: 240px;">
                      <NSlider
                        :value="numberValue(p)" :min="p.min" :max="p.max" :step="p.step || 1"
                        @update:value="(v: number) => handleSliderChange(p, v)"
                      />
                      <span class="text-xs w-12 text-right">{{ numberValue(p) }}{{ p.unit }}</span>
                    </div>
                    <span v-else class="text-sm">{{ displayValue(p) }}</span>
                  </div>
                </div>
              </div>

              <div v-if="detail.spec.actions.length" class="mt-4">
                <div class="mi-detail-group-title">
                  动作
                </div>
                <NFlex>
                  <NButton
                    v-for="act in detail.spec.actions" :key="`${act.siid}-${act.aiid}`" size="small"
                    :disabled="act.inputCount > 0" :title="act.inputCount > 0 ? '暂不支持带参数的动作' : act.desc"
                    @click="handleAction(act)"
                  >
                    {{ act.desc }}
                  </NButton>
                </NFlex>
              </div>
            </div>
          </NSpin>
        </div>
      </NModal>
    </NConfigProvider>
  </div>
</template>

<style scoped>
.mi-home-card {
  position: relative;
}

.mi-info {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  min-height: 70px;
  padding: 9px 12px;
  box-sizing: border-box;
}

.mi-info-top {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
}

.mi-info-icon {
  flex: 0 0 46px;
  width: 46px;
  height: 46px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.mi-artwork {
  width: 100%;
  height: 100%;
  object-fit: contain;
  filter: drop-shadow(0 2px 5px rgba(0, 0, 0, 0.25));
}

.mi-info-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.mi-info-name {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.2;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mi-info-name.has-switch {
  padding-right: 46px;
}

.mi-info-name.has-channels {
  padding-right: 94px;
}

.mi-info-sub {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 3px;
  overflow: hidden;
}

.mi-info-room {
  flex: 0 0 auto;
  font-size: 11px;
  line-height: 1.5;
  opacity: 0.68;
  white-space: nowrap;
}

.mi-info-metrics {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 1 auto;
  margin-left: auto;
  overflow: hidden;
}

.mi-metric {
  flex: 0 0 auto;
  font-size: 10px;
  line-height: 1.5;
  padding: 0 5px;
  border-radius: 6px;
  background: rgba(128, 128, 128, 0.2);
  white-space: nowrap;
}

.mi-info-power {
  position: absolute;
  top: 9px;
  right: 12px;
}

.mi-info-switches {
  position: absolute;
  top: 9px;
  right: 12px;
  display: grid;
  grid-template-columns: repeat(2, auto);
  gap: 3px 4px;
  align-items: center;
}

.mi-mini-channel {
  display: flex;
  align-items: center;
  gap: 2px;
}

.mi-mini-index {
  font-size: 9px;
  line-height: 1;
  opacity: 0.6;
}

.mi-small {
  position: relative;
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.mi-small-artwork {
  width: 54px;
  height: 54px;
  object-fit: contain;
  filter: drop-shadow(0 2px 5px rgba(0, 0, 0, 0.25));
}

.mi-small-metric {
  position: absolute;
  left: 50%;
  bottom: 2px;
  transform: translateX(-50%);
  padding: 0 5px;
  border-radius: 6px;
  background: rgba(0, 0, 0, 0.45);
  color: #fff;
  font-size: 10px;
  line-height: 1.5;
  white-space: nowrap;
}

.mi-small-power {
  position: absolute;
  top: 1px;
  right: 1px;
  transform: scale(0.82);
  transform-origin: top right;
}

.mi-detail-title {
  font-size: 15px;
  font-weight: 600;
  line-height: 1.25;
}

.mi-detail-room {
  margin-top: 2px;
  font-size: 11px;
  line-height: 1.3;
  opacity: 0.55;
}

.mi-detail-body {
  max-height: 64vh;
  overflow: auto;
  padding-right: 2px;
}

.mi-detail-group {
  margin-top: 2px;
}

.mi-detail-group-title {
  padding: 9px 0 2px;
  font-size: 11px;
  letter-spacing: 0.04em;
  opacity: 0.5;
}

.mi-detail-group:first-child .mi-detail-group-title {
  padding-top: 0;
}

.mi-detail-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 7px 0;
  border-bottom: 1px solid rgba(128, 128, 128, 0.14);
}

.mi-detail-row:last-child {
  border-bottom: none;
}

.mi-detail-label {
  min-width: 0;
}

.mi-detail-label-main {
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.25;
}

.mi-detail-label-sub {
  margin-top: 1px;
  font-size: 10.5px;
  line-height: 1.3;
  opacity: 0.5;
}

.mi-detail-value {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  font-size: 13px;
}
</style>
