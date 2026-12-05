import { post } from '@/utils/request'

export interface MiHomeDevice {
  did: string
  name: string
  model: string
  specType: string
  isOnline: boolean
  homeId: string
  homeName: string
  roomName: string
  icon: string
}

export interface MiHomeSpecOption {
  value: number
  label: string
}

export interface MiHomeSpecProperty {
  siid: number
  piid: number
  name: string
  desc: string
  serviceName: string
  serviceDesc: string
  format: string
  unit: string
  readable: boolean
  writable: boolean
  min: number
  max: number
  step: number
  hasRange: boolean
  options: MiHomeSpecOption[]
  kind: 'toggle' | 'slider' | 'choice' | 'value'
}

export interface MiHomeSpecAction {
  siid: number
  aiid: number
  name: string
  desc: string
  serviceDesc: string
  inputCount: number
}

export interface MiHomeSpec {
  services: string[]
  properties: MiHomeSpecProperty[]
  actions: MiHomeSpecAction[]
  valid: boolean
}

export interface MiHomeDeviceDetail {
  spec: MiHomeSpec
  values: Record<string, any>
  warning?: string
  icon?: string
}

export interface MiHomeAccountStatus {
  loggedIn: boolean
  canQuickLogin: boolean
  userId: string
  expireTime: number
}

export interface MiHomeQRStart {
  sessionId: string
  qrImage: string
  expiresIn: number
}

export interface MiHomeQRStatus {
  status: 'pending' | 'success' | 'failed'
  message: string
  loggedIn: boolean
}

export interface MiHomePropKey {
  did: string
  siid: number
  piid: number
}

export function accountStatus<T = MiHomeAccountStatus>() {
  return post<T>({
    url: '/panel/mijia/account/status',
    data: {},
  })
}

export function accountQRStart<T = MiHomeQRStart>() {
  return post<T>({
    url: '/panel/mijia/account/qrStart',
    data: {},
  })
}

export function accountQRStatus<T = MiHomeQRStatus>(sessionId: string) {
  return post<T>({
    url: '/panel/mijia/account/qrStatus',
    data: { sessionId },
  })
}

export function accountLogout<T = MiHomeAccountStatus>() {
  return post<T>({
    url: '/panel/mijia/account/logout',
    data: {},
  })
}

export function accountRefresh<T = MiHomeAccountStatus>() {
  return post<T>({
    url: '/panel/mijia/account/refresh',
    data: {},
  })
}

export function getDevices<T = Common.ListResponse<MiHomeDevice[]>>() {
  return post<T>({
    url: '/panel/mijia/devices',
    data: {},
  })
}

export function getDeviceSpec<T = MiHomeSpec>(req: { did: string; specType?: string }) {
  return post<T>({
    url: '/panel/mijia/device/spec',
    data: req,
  })
}

export function getDeviceDetail<T = MiHomeDeviceDetail>(req: { did: string; specType?: string; model?: string }) {
  return post<T>({
    url: '/panel/mijia/device/detail',
    data: req,
  })
}

export interface MiHomeDailyEnergy {
  kwh: number
  hasData: boolean
}

export function getDeviceEnergy<T = MiHomeDailyEnergy>(req: { did: string; specType?: string }) {
  return post<T>({
    url: '/panel/mijia/device/energy',
    data: req,
  })
}

export function getProps<T = { values: Record<string, any> }>(items: MiHomePropKey[]) {
  return post<T>({
    url: '/panel/mijia/device/getProps',
    data: { items },
  })
}

export function setProp<T = void>(req: { did: string; siid: number; piid: number; value: any }) {
  return post<T>({
    url: '/panel/mijia/device/setProp',
    data: req,
  })
}

export function runAction<T = void>(req: { did: string; siid: number; aiid: number; in?: any }) {
  return post<T>({
    url: '/panel/mijia/device/action',
    data: req,
  })
}
