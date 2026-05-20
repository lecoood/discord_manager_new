import { useEffect, useRef, useState } from 'react'
import { Outlet, useLocation } from 'react-router-dom'
import { useAppState } from '../app/useAppState'
import { useI18n } from '../i18n'
import ConfirmationDialog from './ConfirmationDialog'
import DetailDrawer from './DetailDrawer'
import PlaceholderState from './PlaceholderState'
import SideNav from './SideNav'
import ToastViewport from './ToastViewport'

export type ShellLayoutMode = 'wide' | 'compact-desktop' | 'narrow'

function resolveShellLayoutMode(width: number): ShellLayoutMode {
  if (width >= 1600) {
    return 'wide'
  }
  if (width >= 1120) {
    return 'compact-desktop'
  }
  return 'narrow'
}

function initialShellLayoutMode(): ShellLayoutMode {
  if (typeof window === 'undefined') {
    return 'wide'
  }
  return resolveShellLayoutMode(window.innerWidth)
}

function WindowStateView() {
  const { t } = useI18n()
  const {
    windowState,
    restoreWindow,
    requestExitApplication,
    requestCloseWindow,
  } = useAppState()

  if (windowState === 'tray') {
    return (
      <div className="window-state-shell">
        <PlaceholderState
          title={t('app.windowTrayHiddenTitle')}
          message={t('app.windowTrayHiddenMessage')}
          tone="info"
          action={
            <div className="placeholder-state__action-group">
              <button className="primary-button" onClick={() => void restoreWindow()}>
                {t('app.restoreWindow')}
              </button>
              <button className="danger-button" onClick={() => void requestExitApplication()}>
                {t('common.exit')}
              </button>
            </div>
          }
        />
      </div>
    )
  }

  if (windowState === 'closed') {
    return (
      <div className="window-state-shell">
        <PlaceholderState
          title={t('app.windowClosedTitle')}
          message={t('app.windowClosedMessage')}
          tone="warning"
          action={
            <div className="placeholder-state__action-group">
              <button className="primary-button" onClick={() => void restoreWindow()}>
                {t('app.reopenPrototype')}
              </button>
              <button className="ghost-button" onClick={() => void requestCloseWindow()}>
                {t('app.applyCloseRuleAgain')}
              </button>
            </div>
          }
        />
      </div>
    )
  }

  return null
}

export default function AppShell() {
  const { t } = useI18n()
  const location = useLocation()
  const [layoutMode, setLayoutMode] = useState<ShellLayoutMode>(initialShellLayoutMode)
  const {
    loading,
    error,
    drawer,
    windowState,
    exitConfirmationOpen,
    toasts,
    closeDrawer,
    dismissToast,
    refreshModel,
    confirmExitApplication,
    cancelExitApplication,
  } = useAppState()
  const previousPathRef = useRef(location.pathname)

  useEffect(() => {
    if (previousPathRef.current !== location.pathname) {
      closeDrawer()
      previousPathRef.current = location.pathname
    }
  }, [closeDrawer, location.pathname])

  useEffect(() => {
    const handleResize = () => {
      setLayoutMode(resolveShellLayoutMode(window.innerWidth))
    }

    handleResize()
    window.addEventListener('resize', handleResize)
    return () => window.removeEventListener('resize', handleResize)
  }, [])

  const windowStateView = windowState !== 'visible' ? <WindowStateView /> : null
  const sideNavMode =
    layoutMode === 'wide'
      ? 'full'
      : layoutMode === 'compact-desktop'
        ? 'compact'
        : 'top'

  return (
    <>
      {windowStateView ? (
        windowStateView
      ) : (
        <div className={`app-shell app-shell--${layoutMode}`}>
          <SideNav mode={sideNavMode} />
          <div className="app-shell__main">
            <main className="workspace">
              {loading ? (
                <PlaceholderState
                  title={t('app.loadingTitle')}
                  message={t('app.loadingMessage')}
                  tone="info"
                />
              ) : error ? (
                <PlaceholderState
                  title={t('app.runtimeUnavailableTitle')}
                  message={error}
                  tone="critical"
                  action={
                    <button className="primary-button" onClick={() => void refreshModel()}>
                      {t('common.reload')}
                    </button>
                  }
                />
              ) : (
                <Outlet />
              )}
            </main>
          </div>

          <DetailDrawer panel={drawer} onClose={closeDrawer} />
        </div>
      )}

      <ConfirmationDialog
        open={exitConfirmationOpen}
        title={t('dialog.exitWhileCollectingTitle')}
        message={t('dialog.exitWhileCollectingMessage')}
        confirmLabel={t('dialog.exitWhileCollectingConfirm')}
        cancelLabel={t('dialog.exitWhileCollectingCancel')}
        onConfirm={() => void confirmExitApplication()}
        onCancel={cancelExitApplication}
      />
      <ToastViewport items={toasts} onDismiss={dismissToast} />
    </>
  )
}
