<script setup lang="ts">
import {
  NAlert, NButton, NCard, NEmpty, NFlex, NList, NListItem, NSpin, NTag, useDialog, useMessage,
} from 'naive-ui'
import { onMounted, onUnmounted, ref } from 'vue'
import type { MiHomeAccountStatus, MiHomeDevice } from '@/api/panel/mijia'
import {
  accountLogout, accountQRStart, accountQRStatus, accountRefresh, accountStatus, getDevices,
} from '@/api/panel/mijia'

const ms = useMessage()
const dialog = useDialog()

const status = ref<MiHomeAccountStatus | null>(null)
const statusLoading = ref(false)
const devices = ref<MiHomeDevice[]>([])
const devicesLoading = ref(false)

const qrImage = ref('')
const qrText = ref('')
const qrLoading = ref(false)
const sessionId = ref('')

let qrTimer: ReturnType<typeof setInterval> | undefined

function errMsg(error: any): string {
  return error?.msg || error?.message || '操作失败'
}

async function loadStatus() {
  statusLoading.value = true
  try {
    const { data } = await accountStatus()
    status.value = data
  }
  catch (error: any) {
    ms.error(errMsg(error))
  }
  finally {
    statusLoading.value = false
  }
}

async function loadDevices() {
  if (!status.value?.loggedIn) {
    devices.value = []
    return
  }
  devicesLoading.value = true
  try {
    const { data } = await getDevices()
    devices.value = data.list || []
  }
  catch (error: any) {
    ms.error(errMsg(error))
  }
  finally {
    devicesLoading.value = false
  }
}

function stopPolling() {
  if (qrTimer) {
    clearInterval(qrTimer)
    qrTimer = undefined
  }
}

function startPolling() {
  stopPolling()
  qrTimer = setInterval(async () => {
    if (!sessionId.value)
      return
    try {
      const { data } = await accountQRStatus(sessionId.value)
      if (data.status === 'pending') {
        qrText.value = '等待扫码确认...'
        return
      }
      if (data.status === 'success') {
        qrText.value = '登录成功'
        qrImage.value = ''
        sessionId.value = ''
        stopPolling()
        ms.success('米家账号登录成功')
        await loadStatus()
        await loadDevices()
        return
      }
      qrText.value = data.message || '登录失败'
      qrImage.value = ''
      sessionId.value = ''
      stopPolling()
    }
    catch (error: any) {
      qrText.value = errMsg(error)
      stopPolling()
    }
  }, 2000)
}

async function startQR() {
  qrLoading.value = true
  qrText.value = '正在获取二维码...'
  try {
    const { data } = await accountQRStart()
    sessionId.value = data.sessionId
    qrImage.value = data.qrImage
    qrText.value = '请使用米家 App 扫描二维码'
    startPolling()
  }
  catch (error: any) {
    qrText.value = errMsg(error)
    ms.error(errMsg(error))
  }
  finally {
    qrLoading.value = false
  }
}

async function handleRefresh() {
  statusLoading.value = true
  try {
    const { data } = await accountRefresh()
    status.value = data
    ms.success('续期成功')
    await loadDevices()
  }
  catch (error: any) {
    ms.error(errMsg(error))
  }
  finally {
    statusLoading.value = false
  }
}

function handleLogout() {
  dialog.warning({
    title: '退出米家账号',
    content: '退出后将清除当前会话凭证，但保留免扫码凭证，之后可一键续期。',
    positiveText: '退出',
    negativeText: '取消',
    onPositiveClick: () => {
      accountLogout().then(({ data }) => {
        status.value = data
        devices.value = []
        ms.success('已退出登录')
      }).catch((error: any) => {
        ms.error(errMsg(error))
      })
    },
  })
}

function formatTime(time: number): string {
  if (!time)
    return '--'
  return new Date(time).toLocaleString()
}

onMounted(async () => {
  await loadStatus()
  await loadDevices()
})

onUnmounted(stopPolling)
</script>

<template>
  <div class="h-full overflow-auto p-2">
    <NCard size="small" style="border-radius: 10px;">
      <template #header>
        <NFlex align="center" justify="space-between">
          <span>米家账号</span>
          <NTag v-if="status" :type="status.loggedIn ? 'success' : 'default'" size="small">
            {{ status.loggedIn ? '已登录' : '未登录' }}
          </NTag>
        </NFlex>
      </template>

      <NSpin :show="statusLoading">
        <div v-if="status?.loggedIn">
          <div class="text-sm mb-1">
            账号 ID：{{ status.userId || '--' }}
          </div>
          <div class="text-sm mb-1 text-gray-500">
            会话有效期至：{{ formatTime(status.expireTime) }}
          </div>
          <div class="text-xs mb-3 text-gray-400">
            添加方式：在主页编辑卡片 → 高级功能 → 卡片类型选择「米家设备」。
          </div>
          <NFlex>
            <NButton size="small" @click="handleRefresh">
              一键续期
            </NButton>
            <NButton size="small" type="error" @click="handleLogout">
              退出登录
            </NButton>
          </NFlex>
        </div>

        <div v-else>
          <NAlert type="info" :bordered="false" class="mb-3">
            使用米家 App 扫码登录后，即可在面板中添加并控制米家设备。
          </NAlert>
          <NFlex align="center">
            <NButton type="primary" :loading="qrLoading" @click="startQR">
              扫码登录
            </NButton>
            <NButton v-if="status?.canQuickLogin" :loading="statusLoading" @click="handleRefresh">
              一键续期
            </NButton>
          </NFlex>
          <div v-if="qrImage || qrText" class="mt-4 flex flex-col items-center">
            <img
              v-if="qrImage" :src="qrImage" alt="米家登录二维码"
              style="width: 240px;height: 240px;" class="rounded-lg bg-white p-2"
            >
            <div class="text-sm text-gray-500 mt-2">
              {{ qrText }}
            </div>
          </div>
        </div>
      </NSpin>
    </NCard>

    <NCard v-if="status?.loggedIn" size="small" style="border-radius: 10px;" class="mt-3">
      <template #header>
        <NFlex align="center" justify="space-between">
          <span>米家设备</span>
          <NButton size="small" :loading="devicesLoading" @click="loadDevices">
            刷新
          </NButton>
        </NFlex>
      </template>

      <NSpin :show="devicesLoading">
        <NEmpty v-if="!devices.length" description="暂无设备" />
        <NList v-else bordered>
          <NListItem v-for="d in devices" :key="d.did">
            <div class="flex items-center gap-3">
              <div class="w-9 h-9 rounded-lg overflow-hidden bg-slate-100 dark:bg-zinc-800 flex items-center justify-center">
                <img v-if="d.icon" :src="d.icon" alt="" class="w-full h-full object-contain">
                <span v-else class="text-sm">米</span>
              </div>
              <div class="flex-1 min-w-0">
                <div class="font-medium truncate">
                  {{ d.name }}
                </div>
                <div class="text-xs text-gray-500 truncate">
                  {{ d.homeName }} · {{ d.roomName }}
                </div>
              </div>
              <NTag size="small" :type="d.isOnline ? 'success' : 'default'">
                {{ d.isOnline ? '在线' : '离线' }}
              </NTag>
            </div>
          </NListItem>
        </NList>
      </NSpin>
    </NCard>
  </div>
</template>
