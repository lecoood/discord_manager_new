import { createContext } from 'react'
import type {
  AppSettings,
  DesktopAppModel,
  DrawerPanel,
  ManagedWindowLogEntry,
  ToastMessage,
  UserPoolStatus,
  WindowStateLabel,
} from '../types'

export interface AppStateContextValue {
  loading: boolean
  error?: string
  model?: DesktopAppModel
  drawer?: DrawerPanel
  windowState: WindowStateLabel
  exitConfirmationOpen: boolean
  toasts: ToastMessage[]
  openDrawer: (panel: DrawerPanel) => void
  closeDrawer: () => void
  dismissToast: (id: string) => void
  refreshModel: () => Promise<void>
  startCollection: () => Promise<void>
  pauseCollection: () => Promise<void>
  resumeCollection: () => Promise<void>
  stopCollection: () => Promise<void>
  retryFailedChannels: () => Promise<void>
  createManagedProfileAndOpen: () => Promise<void>
  openManagedChrome: (deviceId: string) => Promise<void>
  refreshManagedChrome: (deviceId: string) => Promise<void>
  startManagedCollection: (deviceId: string) => Promise<void>
  pauseManagedCollection: (deviceId: string) => Promise<void>
  retryManagedCollection: (deviceId: string) => Promise<void>
  stopManagedChrome: (deviceId: string) => Promise<void>
  loadUserPoolStatus: () => Promise<UserPoolStatus>
  loadManagedWindowLogs: (deviceId: string, limit: number) => Promise<ManagedWindowLogEntry[]>
  refreshDiagnostics: () => Promise<void>
  saveSettings: (settings: AppSettings) => Promise<void>
  hideWindowToTray: () => Promise<void>
  restoreWindow: () => Promise<void>
  requestCloseWindow: () => Promise<void>
  requestExitApplication: () => Promise<void>
  confirmExitApplication: () => Promise<void>
  cancelExitApplication: () => void
}

export const AppStateContext = createContext<AppStateContextValue | null>(null)
