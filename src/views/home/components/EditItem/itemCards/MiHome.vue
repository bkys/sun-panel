<script setup lang="ts">
import {
  NAlert, NFormItem, NGrid, NGridItem, NInput, NSelect,
} from 'naive-ui'
import type { FormRules } from 'naive-ui'
import { computed, onMounted, ref, watch } from 'vue'
import IconEditor from '../IconEditor.vue'
import { t } from '@/locales'
import type { MiHomeDevice } from '@/api/panel/mijia'
import { getDeviceSpec, getDevices } from '@/api/panel/mijia'

const props = defineProps<{
  itemInfo: Panel.Info
  rules: FormRules
}>()

const emit = defineEmits<{
  (e: 'update:itemInfo', info?: Panel.Info): void
  (e: 'update:rules', info?: FormRules): void
}>()

const model = ref(props.itemInfo)
const devices = ref<MiHomeDevice[]>([])
const loadingDevices = ref(false)
const loadingPower = ref(false)
const accountOk = ref(true)
const powerOptions = ref<{ label: string; value: string }[]>([
  { label: '不绑定电源开关', value: '0:0' },
  { label: '通用开关（2/1）', value: '2:1' },
])

const defaultExpand: Panel.ItemCardExpandParam.MiHome = {
  mijiaDid: '',
  mijiaName: '',
  mijiaRoom: '',
  mijiaModel: '',
  mijiaSpecType: '',
  powerSiid: 0,
  powerPiid: 0,
}

const rulesExtends: FormRules = {
  expandParam: {
    mijiaDid: {
      required: true,
      trigger: ['blur', 'change'],
      type: 'string',
      message: t('form.required'),
    },
  },
}

const deviceOptions = computed(() => devices.value.map(d => ({
  label: `${d.homeName ? `${d.homeName} / ` : ''}${d.roomName} / ${d.name}${d.isOnline ? '' : '（离线）'}`,
  value: d.did,
})))

const powerValue = computed({
  get: () => {
    const ep = model.value.expandParam || {}
    return ep.powerSiid && ep.powerPiid ? `${ep.powerSiid}:${ep.powerPiid}` : '0:0'
  },
  set: (v: string) => {
    const [siid, piid] = v.split(':').map(Number)
    model.value.expandParam = { ...(model.value.expandParam || {}), powerSiid: siid || 0, powerPiid: piid || 0 }
  },
})

watch(model, (val) => {
  emit('update:itemInfo', val)
}, { deep: true })

watch(
  () => props.rules,
  () => {
    const newRules = { ...props.rules, ...rulesExtends }
    if (JSON.stringify(newRules) !== JSON.stringify(props.rules))
      emit('update:rules', newRules)
  },
  { immediate: true },
)

onMounted(() => {
  if (!model.value.expandParam)
    model.value.expandParam = { ...defaultExpand }
  else
    model.value.expandParam = { ...defaultExpand, ...model.value.expandParam }

  loadDevices()
})

async function loadDevices() {
  loadingDevices.value = true
  try {
    const { data } = await getDevices()
    devices.value = data.list || []
    accountOk.value = true

    const ep = model.value.expandParam
    if (ep?.mijiaDid && !devices.value.some(d => d.did === ep.mijiaDid)) {
      const icon = model.value.icon && model.value.icon.itemType === 2 ? (model.value.icon.src || '') : ''
      devices.value.unshift({
        did: ep.mijiaDid,
        name: ep.mijiaName || ep.mijiaDid,
        model: ep.mijiaModel || '',
        specType: ep.mijiaSpecType || '',
        isOnline: true,
        homeId: '',
        homeName: '',
        roomName: ep.mijiaRoom || '',
        icon,
      })
    }
  }
  catch {
    accountOk.value = false
  }
  finally {
    loadingDevices.value = false
  }
}

function handleDeviceChange(did: string) {
  const d = devices.value.find(x => x.did === did)
  if (!d)
    return

  model.value.expandParam = {
    ...defaultExpand,
    mijiaDid: d.did,
    mijiaName: d.name,
    mijiaRoom: d.roomName,
    mijiaModel: d.model,
    mijiaSpecType: d.specType,
  }
  model.value.title = d.name
  model.value.description = d.roomName || d.homeName
  model.value.icon = d.icon
    ? { itemType: 2, src: d.icon }
    : { itemType: 3, text: 'mdi:home-automation' }

  loadPowerOptions(d)
}

async function loadPowerOptions(d: MiHomeDevice) {
  powerOptions.value = [
    { label: '不绑定电源开关', value: '0:0' },
    { label: '通用开关（2/1）', value: '2:1' },
  ]
  loadingPower.value = true
  try {
    const { data } = await getDeviceSpec({ did: d.did, specType: d.specType })
    const boolProps = (data.properties || []).filter(p => p.writable && p.format === 'bool')
    boolProps.forEach((p) => {
      powerOptions.value.push({
        label: `${p.serviceDesc} - ${p.desc}`,
        value: `${p.siid}:${p.piid}`,
      })
    })

    const preferred = boolProps.find(p => p.name === 'on') || boolProps[0]
    if (preferred) {
      model.value.expandParam = {
        ...(model.value.expandParam || defaultExpand),
        powerSiid: preferred.siid,
        powerPiid: preferred.piid,
      }
    }
  }
  catch {
    // 规格获取失败时保留通用开关选项
  }
  finally {
    loadingPower.value = false
  }
}
</script>

<template>
  <div>
    <NAlert v-if="!accountOk" type="warning" :bordered="false" class="mb-2">
      米家账号未登录或已失效，请到「系统应用 → 米家」中扫码登录。
    </NAlert>

    <NGrid cols="2" :x-gap="10" item-responsive>
      <NGridItem span="2 500:1">
        <NFormItem path="expandParam.mijiaDid">
          <template #label>
            <span class="font-bold">米家设备</span>
          </template>
          <NSelect
            :value="model.expandParam?.mijiaDid"
            :options="deviceOptions"
            :loading="loadingDevices"
            filterable
            clearable
            placeholder="请选择米家设备"
            @update:value="handleDeviceChange"
          />
        </NFormItem>
      </NGridItem>
      <NGridItem span="2 500:1">
        <NFormItem>
          <template #label>
            <span class="font-bold">电源属性</span>
          </template>
          <NSelect v-model:value="powerValue" :options="powerOptions" :loading="loadingPower" />
        </NFormItem>
      </NGridItem>
    </NGrid>

    <NGrid cols="2" :x-gap="10" item-responsive>
      <NGridItem span="2 500:1">
        <NFormItem path="title">
          <template #label>
            <span class="font-bold">{{ t('common.title') }}</span>
          </template>
          <NInput v-model:value="model.title" type="text" show-count :maxlength="20" clearable />
        </NFormItem>
      </NGridItem>
      <NGridItem span="2 500:1">
        <NFormItem path="description">
          <template #label>
            <span class="font-bold">{{ t('common.description') }}</span>
          </template>
          <NInput v-model:value="model.description" type="text" show-count :maxlength="100" clearable />
        </NFormItem>
      </NGridItem>
    </NGrid>

    <NFormItem path="icon">
      <template #label>
        <span class="font-bold">图标</span>
      </template>
      <IconEditor v-model:item-icon="model.icon" />
    </NFormItem>
  </div>
</template>
