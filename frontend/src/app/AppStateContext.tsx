import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type {
  CommandResult,
  DesktopAppModel,
  DrawerPanel,
  ToastMessage,
  WindowStateLabel,
} from '../types'
import { AppStateContext, type AppStateContextValue } from './appStateContextValue'
import { createDesktopApi } from '../services/createDesktopApi'
import { hasWailsDesktopApi } from '../services/wailsDesktopApi'
import { useI18n } from '../i18n'
import { EventsOn } from '../../wailsjs/runtime/runtime'

function nowIso(): string {
  return new Date().toISOString()
}

function createToast(title: string, message: string, result: CommandResult): ToastMessage {
  return {
    id: `${title}-${Date.now()}-${Math.random().toString(16).slice(2)}`,
    title,
    message,
    tone: result.tone,
  }
}

function shouldDisplayToastTone(tone: CommandResult['tone']): boolean {
  return tone === 'warning' || tone === 'critical'
}

function withCommandLog(
  model: DesktopAppModel,
  title: string,
  message: string,
  result: CommandResult,
): DesktopAppModel {
  return {
    ...model,
    logs: [
      {
        id: `ui-command-${Date.now()}`,
        time: nowIso(),
        level:
          result.tone === 'critical'
            ? 'error'
            : result.tone === 'warning'
              ? 'warning'
              : 'info',
        module: 'ui.command',
        accountId: model.accounts[0]?.discordUserId,
        message: title,
        detail: message,
      },
      ...model.logs,
    ],
  }
}

function applyRunState(
  model: DesktopAppModel,
  runState: DesktopAppModel['runControl']['runState'],
  summaryLabel: string,
  phase: string,
): DesktopAppModel {
  return {
    ...model,
    overview: {
      ...model.overview,
      runState,
      appState:
        runState === 'active'
          ? 'collecting'
          : runState === 'paused'
            ? 'paused'
            : runState === 'completed'
              ? 'completed'
              : runState === 'stopped'
                ? 'idle'
                : model.overview.appState,
      summaryLabel,
      currentPhase: phase,
      currentPhaseLabel: phase,
      updatedAt: nowIso(),
    },
    runControl: {
      ...model.runControl,
      runState,
      statusLabel: summaryLabel,
      currentPhase: phase,
      updatedAt: nowIso(),
      activeTaskCount: runState === 'active' ? 1 : 0,
    },
  }
}

function isCollecting(model?: DesktopAppModel): boolean {
  return model?.overview.runState === 'active'
}

function normalizeDesktopPath(path: string): string {
  const trimmed = path.trim()
  if (!trimmed) {
    return '/'
  }
  if (trimmed.startsWith('/')) {
    return trimmed
  }
  return `/${trimmed}`
}

export function AppStateProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const { t, setLocale } = useI18n()
  const api = useMemo(() => createDesktopApi(), [])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string>()
  const [model, setModel] = useState<DesktopAppModel>()
  const [drawer, setDrawer] = useState<DrawerPanel>()
  const [toasts, setToasts] = useState<ToastMessage[]>([])
  const [windowState, setWindowState] = useState<WindowStateLabel>('visible')
  const [exitConfirmationOpen, setExitConfirmationOpen] = useState(false)
  const loadRequestIdRef = useRef(0)
  const blockingLoadCountRef = useRef(0)
  const modelRef = useRef<DesktopAppModel | undefined>(undefined)
  const liveLoadInFlightRef = useRef(false)
  const liveLoadQueuedRef = useRef(false)

  const load = useCallback(
    async (options?: { silent?: boolean; live?: boolean }) => {
      const silent = Boolean(options?.silent)
      const live = Boolean(options?.live)
      const requestId = ++loadRequestIdRef.current

      if (!silent) {
        blockingLoadCountRef.current += 1
        setLoading(true)
        setError(undefined)
      }

      try {
        const nextModel = live ? await api.reloadModel() : await api.loadModel()
        if (requestId !== loadRequestIdRef.current) {
          return
        }

        setModel((current) =>
          live && current ? { ...nextModel, history: current.history } : nextModel,
        )
        setError(undefined)
      } catch (loadError) {
        if (requestId !== loadRequestIdRef.current) {
          return
        }
        if (!silent || !modelRef.current) {
          setError(loadError instanceof Error ? loadError.message : t('app.loadErrorMessage'))
        }
      } finally {
        if (!silent) {
          blockingLoadCountRef.current = Math.max(0, blockingLoadCountRef.current - 1)
          setLoading(blockingLoadCountRef.current > 0)
        }
      }
    },
    [api, t],
  )

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    modelRef.current = model
  }, [model])

  const reloadLiveModel = useCallback(async () => {
    if (liveLoadInFlightRef.current) {
      liveLoadQueuedRef.current = true
      return
    }

    liveLoadInFlightRef.current = true
    try {
      do {
        liveLoadQueuedRef.current = false
        await load({ silent: true, live: true })
      } while (liveLoadQueuedRef.current)
    } finally {
      liveLoadInFlightRef.current = false
    }
  }, [load])

  useEffect(() => {
    if (model?.settings.ui.language) {
      setLocale(model.settings.ui.language)
    }
  }, [model?.settings.ui.language, setLocale])

  const collecting = isCollecting(model)
  const shouldConfirmExit = Boolean(
    model?.settings.desktopBehavior.exitConfirmWhileCollecting && collecting,
  )

  useEffect(() => {
    if (!shouldConfirmExit) {
      return undefined
    }

    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }

    window.addEventListener('beforeunload', handleBeforeUnload)
    return () => window.removeEventListener('beforeunload', handleBeforeUnload)
  }, [shouldConfirmExit])

  const pushToast = useCallback((toast: ToastMessage) => {
    setToasts((current) => [toast, ...current].slice(0, 4))
  }, [])

  const maybePushToast = useCallback(
    (toast: ToastMessage) => {
      if (!shouldDisplayToastTone(toast.tone)) {
        return
      }
      pushToast(toast)
    },
    [pushToast],
  )

  const dismissToast = useCallback((id: string) => {
    setToasts((current) => current.filter((item) => item.id !== id))
  }, [])

  useEffect(() => {
    if (!hasWailsDesktopApi() || typeof window.runtime?.EventsOn !== 'function') {
      return undefined
    }

    const cancelWindowState = EventsOn('desktop/window-state', (nextState?: string) => {
      if (!nextState) {
        return
      }

      const normalizedState = nextState as WindowStateLabel
      setWindowState(normalizedState)
      if (normalizedState !== 'visible') {
        setDrawer(undefined)
      }
      if (normalizedState === 'visible') {
        setExitConfirmationOpen(false)
        void load()
      }
    })

    const cancelNavigate = EventsOn(
      'desktop/navigate',
      (payload?: { path?: string } | string) => {
        const path =
          typeof payload === 'string'
            ? payload
            : typeof payload?.path === 'string'
              ? payload.path
              : ''
        if (!path) {
          return
        }
        window.location.hash = `#${normalizeDesktopPath(path)}`
      },
    )

    const cancelRefresh = EventsOn('desktop/refresh-model', () => {
      void load()
    })

    const cancelLiveModel = EventsOn('desktop/live-model', () => {
      void reloadLiveModel()
    })

    const cancelToast = EventsOn(
      'desktop/toast',
      (payload?: { title?: string; message?: string; tone?: ToastMessage['tone'] }) => {
        if (!payload?.message) {
          return
        }

        maybePushToast({
          id: `desktop-event-${Date.now()}-${Math.random().toString(16).slice(2)}`,
          title: payload.title || t('common.details'),
          message: payload.message,
          tone: payload.tone || 'info',
        })
      },
    )

    return () => {
      cancelWindowState()
      cancelNavigate()
      cancelRefresh()
      cancelLiveModel()
      cancelToast()
    }
  }, [load, maybePushToast, reloadLiveModel, t])

  const resolveResultMessage = useCallback(
    (result: CommandResult, fallbackMessage: string) => {
      if ((result.tone === 'warning' || result.tone === 'critical') && result.message) {
        return result.message
      }
      return fallbackMessage || result.message
    },
    [],
  )

  const runCommand = useCallback(
    async (
      title: string,
      fallbackMessage: string,
      command: () => Promise<CommandResult>,
      updater?: (current: DesktopAppModel) => DesktopAppModel,
      refreshAfter: false | 'blocking' | 'silent' = false,
    ) => {
      const result = await command()
      const message = resolveResultMessage(result, fallbackMessage)
      maybePushToast(createToast(title, message, result))

      const shouldApplyUpdater =
        updater !== undefined &&
        result.tone !== 'warning' &&
        result.tone !== 'critical'

      setModel((current) => {
        if (!current) {
          return current
        }

        const nextModel = shouldApplyUpdater ? updater(current) : current
        return withCommandLog(nextModel, title, message, result)
      })

      if (refreshAfter !== false && result.tone !== 'critical') {
        await load({ silent: refreshAfter === 'silent' })
      }
    },
    [load, maybePushToast, resolveResultMessage],
  )

  const runWindowCommand = useCallback(
    async (
      title: string,
      fallbackMessage: string,
      command: () => Promise<CommandResult>,
      nextState: WindowStateLabel,
    ) => {
      const result = await command()
      const message = resolveResultMessage(result, fallbackMessage)
      maybePushToast(createToast(title, message, result))
      setModel((current) =>
        current ? withCommandLog(current, title, message, result) : current,
      )
      setWindowState(nextState)
      if (nextState !== 'visible') {
        setDrawer(undefined)
      }
    },
    [maybePushToast, resolveResultMessage],
  )

  const hideWindowToTray = useCallback(async () => {
    await runWindowCommand(
      t('toast.command.hide.title'),
      t('toast.command.hide.message'),
      () => api.hideWindowToTray(),
      'tray',
    )
  }, [api, runWindowCommand, t])

  const restoreWindow = useCallback(async () => {
    await runWindowCommand(
      t('toast.command.restore.title'),
      t('toast.command.restore.message'),
      () => api.showWindow(),
      'visible',
    )
  }, [api, runWindowCommand, t])

  const performExitApplication = useCallback(async () => {
    await runWindowCommand(
      t('toast.command.exit.title'),
      t('toast.command.exit.message'),
      () => api.exitApplication(),
      'closed',
    )
    setExitConfirmationOpen(false)
  }, [api, runWindowCommand, t])

  const requestCloseWindow = useCallback(async () => {
    if (!model) {
      return
    }

    const closeBehavior = model.settings.desktopBehavior.closeBehavior
    if (closeBehavior === 'tray') {
      await hideWindowToTray()
      return
    }
    if (closeBehavior === 'collecting-only-tray' && collecting) {
      await hideWindowToTray()
      return
    }
    if (shouldConfirmExit) {
      setExitConfirmationOpen(true)
      return
    }
    await performExitApplication()
  }, [collecting, hideWindowToTray, model, performExitApplication, shouldConfirmExit])

  const requestExitApplication = useCallback(async () => {
    if (shouldConfirmExit) {
      setExitConfirmationOpen(true)
      return
    }
    await performExitApplication()
  }, [performExitApplication, shouldConfirmExit])

  const value = useMemo<AppStateContextValue>(
    () => ({
      loading,
      error,
      model,
      drawer,
      windowState,
      exitConfirmationOpen,
      toasts,
      openDrawer: (panel) => setDrawer(panel),
      closeDrawer: () => setDrawer(undefined),
      dismissToast,
      refreshModel: async () => {
        await load()
      },
      startCollection: async () => {
        await runCommand(
          t('toast.command.start.title'),
          t('toast.command.start.message'),
          () => api.startCollection(),
          (current) =>
            applyRunState(
              current,
              'active',
              t('runtime.summaryCollecting'),
              t('runtime.phaseGuildResolve'),
            ),
          'blocking',
        )
      },
      pauseCollection: async () => {
        await runCommand(
          t('toast.command.pause.title'),
          t('toast.command.pause.message'),
          () => api.pauseCollection(),
          (current) =>
            applyRunState(
              current,
              'paused',
              t('runtime.summaryPaused'),
              t('runtime.summaryPaused'),
            ),
          'blocking',
        )
      },
      resumeCollection: async () => {
        await runCommand(
          t('toast.command.resume.title'),
          t('toast.command.resume.message'),
          () => api.resumeCollection(),
          (current) =>
            applyRunState(
              current,
              'active',
              t('runtime.summaryCollecting'),
              t('runtime.phaseChannelCollect'),
            ),
          'blocking',
        )
      },
      stopCollection: async () => {
        await runCommand(
          t('toast.command.stop.title'),
          t('toast.command.stop.message'),
          () => api.stopCollection(),
          (current) =>
            applyRunState(
              current,
              'stopped',
              t('runtime.summaryStopped'),
              t('runtime.summaryStopped'),
            ),
          'blocking',
        )
      },
      retryFailedChannels: async () => {
        if (model && !model.settings.collection.retryFailedChannels) {
          maybePushToast({
            id: `retry-disabled-${Date.now()}`,
            title: t('toast.retryDisabledTitle'),
            message: t('toast.retryDisabledMessage'),
            tone: 'warning',
          })
          return
        }

        await runCommand(
          t('toast.command.retry.title'),
          t('toast.command.retry.message'),
          () => api.retryFailedChannels(),
          (current) =>
            applyRunState(
              current,
              'active',
              t('runtime.summaryCollecting'),
              t('runtime.phaseRetryFailed'),
            ),
          'blocking',
        )
      },
      createManagedProfileAndOpen: async () => {
        await runCommand(
          t('toast.command.chrome.title'),
          t('toast.command.chrome.message'),
          () => api.createManagedProfileAndOpen(),
          undefined,
          'silent',
        )
      },
      openManagedChrome: async (deviceId) => {
        await runCommand(
          t('toast.command.chrome.openDevice.title'),
          t('toast.command.chrome.openDevice.message'),
          () => api.openManagedChrome(deviceId),
          undefined,
          'silent',
        )
      },
      refreshManagedChrome: async (deviceId) => {
        await runCommand(
          t('toast.command.chrome.refreshDevice.title'),
          t('toast.command.chrome.refreshDevice.message'),
          () => api.refreshManagedChrome(deviceId),
          undefined,
          'silent',
        )
      },
      startManagedCollection: async (deviceId) => {
        await runCommand(
          t('toast.command.collection.startDevice.title'),
          t('toast.command.collection.startDevice.message'),
          () => api.startManagedCollection(deviceId),
          undefined,
          'silent',
        )
      },
      pauseManagedCollection: async (deviceId) => {
        await runCommand(
          t('toast.command.collection.pauseDevice.title'),
          t('toast.command.collection.pauseDevice.message'),
          () => api.pauseManagedCollection(deviceId),
          undefined,
          'silent',
        )
      },
      retryManagedCollection: async (deviceId) => {
        await runCommand(
          t('toast.command.collection.retryDevice.title'),
          t('toast.command.collection.retryDevice.message'),
          () => api.retryManagedCollection(deviceId),
          undefined,
          'silent',
        )
      },
      stopManagedChrome: async (deviceId) => {
        await runCommand(
          t('toast.command.chrome.stopDevice.title'),
          t('toast.command.chrome.stopDevice.message'),
          () => api.stopManagedChrome(deviceId),
          undefined,
          'silent',
        )
      },
      loadUserPoolStatus: async () => api.loadUserPoolStatus(),
      loadManagedWindowLogs: async (deviceId, limit) =>
        api.loadManagedWindowLogs(deviceId, limit),
      refreshDiagnostics: async () => {
        await runCommand(
          t('toast.command.diagnostics.title'),
          t('toast.command.diagnostics.message'),
          () => api.refreshDiagnostics(),
        )
        await load()
      },
      saveSettings: async (settings) => {
        try {
          await api.saveSettings(settings)
          const nextModel = await api.loadModel()
          setModel(nextModel)
          setLocale(nextModel.settings.ui.language)
          maybePushToast({
            id: `settings-${Date.now()}`,
            title: t('toast.settingsSavedTitle'),
            message: t('toast.settingsSavedMessage'),
            tone: 'positive',
          })
        } catch (saveError) {
          maybePushToast({
            id: `settings-error-${Date.now()}`,
            title: t('toast.settingsSaveFailedTitle'),
            message:
              saveError instanceof Error
                ? saveError.message
                : t('toast.settingsSaveFailedMessage'),
            tone: 'critical',
          })
        }
      },
      hideWindowToTray,
      restoreWindow,
      requestCloseWindow,
      requestExitApplication,
      confirmExitApplication: async () => {
        await performExitApplication()
      },
      cancelExitApplication: () => {
        setExitConfirmationOpen(false)
      },
    }),
    [
      api,
      dismissToast,
      drawer,
      error,
      exitConfirmationOpen,
      hideWindowToTray,
      load,
      loading,
      model,
      performExitApplication,
      maybePushToast,
      requestCloseWindow,
      requestExitApplication,
      restoreWindow,
      runCommand,
      setLocale,
      t,
      toasts,
      windowState,
    ],
  )

  return (
    <AppStateContext.Provider value={value}>{children}</AppStateContext.Provider>
  )
}
