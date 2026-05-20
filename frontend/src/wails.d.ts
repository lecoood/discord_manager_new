import type { AppSettings } from './types'
import type { RuntimeFixtureBundle } from './services/runtimeFixtureLoader'
import type { HistoryOverview } from './types'

type WailsTone = 'neutral' | 'positive' | 'warning' | 'critical' | 'info'

interface WailsCommandResult {
  message: string
  tone: WailsTone
}

interface WailsAppBinding {
  LoadRuntimeFixtureBundle(): Promise<RuntimeFixtureBundle>
  LoadHistoryOverview(): Promise<HistoryOverview>
  LoadSettings(): Promise<AppSettings>
  SaveSettings(settings: AppSettings): Promise<AppSettings>
  StartCollection(): Promise<WailsCommandResult>
  PauseCollection(): Promise<WailsCommandResult>
  ResumeCollection(): Promise<WailsCommandResult>
  StopCollection(): Promise<WailsCommandResult>
  RetryFailedChannels(): Promise<WailsCommandResult>
  CreateManagedProfileAndOpen(): Promise<WailsCommandResult>
  OpenManagedChrome(deviceId: string): Promise<WailsCommandResult>
  StartManagedCollection(deviceId: string): Promise<WailsCommandResult>
  PauseManagedCollection(deviceId: string): Promise<WailsCommandResult>
  RetryManagedCollection(deviceId: string): Promise<WailsCommandResult>
  StopManagedChrome(deviceId: string): Promise<WailsCommandResult>
  RefreshDiagnostics(): Promise<WailsCommandResult>
  HideWindowToTray(): Promise<WailsCommandResult>
  ShowWindow(): Promise<WailsCommandResult>
  ExitApplication(): Promise<WailsCommandResult>
}

interface WailsRuntimeBinding {
  EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => () => void
}

declare global {
  interface Window {
    runtime?: WailsRuntimeBinding
    go?: {
      main?: {
        App?: WailsAppBinding
      }
    }
  }
}

export {}
