import { useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { appRoutes } from '../app/navigation'
import { useAppState } from '../app/useAppState'
import InlineAlert from '../components/InlineAlert'
import PlaceholderState from '../components/PlaceholderState'
import { useI18n } from '../i18n'
import { validateSettings } from '../services/desktopApi'
import { clearSetupGuideCompleted } from '../services/setupGuideState'
import type { AppLocale, AppSettings } from '../types'

function SettingsSection({
  eyebrow,
  title,
  description,
  children,
}: {
  eyebrow: string
  title: string
  description: string
  children: ReactNode
}) {
  return (
    <section className="settings-section surface-card">
      <div className="settings-section__header">
        <div>
          <span className="eyebrow">{eyebrow}</span>
          <h2>{title}</h2>
          <p>{description}</p>
        </div>
      </div>
      <div className="settings-grid">{children}</div>
    </section>
  )
}

export default function SettingsPage() {
  const { t, locale, setLocale } = useI18n()
  const { model, saveSettings } = useAppState()
  const navigate = useNavigate()
  const [draft, setDraft] = useState<AppSettings | null>(model?.settings ?? null)
  const [errors, setErrors] = useState<string[]>([])

  if (!model || !draft) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const updateDraft = (next: AppSettings) => {
    setLocale(next.ui.language)
    setDraft(next)
    setErrors(validateSettings(next, locale))
  }

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('settings.headerEyebrow')}</span>
          <h1>{t('settings.headerTitle')}</h1>
          <p>{t('settings.headerDescription')}</p>
        </div>
        <div className="page-header__actions">
          <button
            className="ghost-button"
            onClick={() => {
              clearSetupGuideCompleted()
              void navigate(appRoutes.setup)
            }}
          >
            {t('settings.reopenSetupGuide')}
          </button>
          <button
            className="ghost-button"
            onClick={() => {
              updateDraft(model.settings)
            }}
          >
            {t('settings.resetCurrentValues')}
          </button>
          <button
            className="primary-button"
            onClick={() => {
              const nextErrors = validateSettings(draft, locale)
              setErrors(nextErrors)
              if (nextErrors.length === 0) {
                void saveSettings(draft)
              }
            }}
          >
            {t('settings.saveSettings')}
          </button>
        </div>
      </section>

      {errors.length > 0 ? (
        <InlineAlert
          tone="warning"
          title={t('settings.validationFailed')}
          message={errors.join('; ')}
        />
      ) : (
        <InlineAlert
          tone="info"
          title={t('settings.persistenceModelTitle')}
          message={t('settings.persistenceModelMessage')}
        />
      )}

      <SettingsSection
        eyebrow={t('settings.interfaceEyebrow')}
        title={t('settings.interfaceTitle')}
        description={t('settings.interfaceDescription')}
      >
        <label className="field-block">
          <span>{t('settings.languageLabel')}</span>
          <select
            value={draft.ui.language}
            onChange={(event) =>
              updateDraft({
                ...draft,
                ui: {
                  ...draft.ui,
                  language: event.target.value as AppLocale,
                },
              })
            }
          >
            <option value="zh-CN">{t('common.languageZhCN')}</option>
            <option value="en-US">{t('common.languageEnUS')}</option>
          </select>
        </label>
      </SettingsSection>

      <SettingsSection
        eyebrow={t('settings.proxyEyebrow')}
        title={t('settings.proxyTitle')}
        description={t('settings.proxyDescription')}
      >
        <label className="field-block">
          <span>{t('settings.localProxyPort')}</span>
          <input
            type="number"
            value={draft.proxy.localProxyPort}
            onChange={(event) =>
              updateDraft({
                ...draft,
                proxy: {
                  ...draft.proxy,
                  localProxyPort: Number(event.target.value),
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.upstreamProxy')}</span>
          <input
            value={draft.proxy.upstreamProxy}
            onChange={(event) =>
              updateDraft({
                ...draft,
                proxy: {
                  ...draft.proxy,
                  upstreamProxy: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.connectTimeoutSeconds')}</span>
          <input
            type="number"
            value={draft.proxy.connectTimeoutSeconds}
            onChange={(event) =>
              updateDraft({
                ...draft,
                proxy: {
                  ...draft.proxy,
                  connectTimeoutSeconds: Number(event.target.value),
                },
              })
            }
          />
        </label>
      </SettingsSection>

      <SettingsSection
        eyebrow={t('settings.chromeEyebrow')}
        title={t('settings.chromeTitle')}
        description={t('settings.chromeDescription')}
      >
        <label className="field-block">
          <span>{t('settings.chromePath')}</span>
          <input
            value={draft.chrome.chromePath}
            onChange={(event) =>
              updateDraft({
                ...draft,
                chrome: {
                  ...draft.chrome,
                  chromePath: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.profileRoot')}</span>
          <input
            value={draft.chrome.profileRoot}
            onChange={(event) =>
              updateDraft({
                ...draft,
                chrome: {
                  ...draft.chrome,
                  profileRoot: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block field-block--wide">
          <span>{t('settings.extraArgs')}</span>
          <input
            value={draft.chrome.extraArgs}
            onChange={(event) =>
              updateDraft({
                ...draft,
                chrome: {
                  ...draft.chrome,
                  extraArgs: event.target.value,
                },
              })
            }
          />
        </label>
      </SettingsSection>

      <SettingsSection
        eyebrow={t('settings.backendEyebrow')}
        title={t('settings.backendTitle')}
        description={t('settings.backendDescription')}
      >
        <label className="field-block">
          <span>{t('settings.backendBaseUrl')}</span>
          <input
            value={draft.backend.baseUrl}
            onChange={(event) =>
              updateDraft({
                ...draft,
                backend: {
                  ...draft.backend,
                  baseUrl: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.loginPath')}</span>
          <input
            value={draft.backend.loginPath}
            onChange={(event) =>
              updateDraft({
                ...draft,
                backend: {
                  ...draft.backend,
                  loginPath: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.membersPath')}</span>
          <input
            value={draft.backend.membersPath}
            onChange={(event) =>
              updateDraft({
                ...draft,
                backend: {
                  ...draft.backend,
                  membersPath: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-check">
          <input
            type="checkbox"
            checked={draft.collection.observationMode}
            onChange={(event) =>
              updateDraft({
                ...draft,
                collection: {
                  ...draft.collection,
                  observationMode: event.target.checked,
                },
              })
            }
          />
          <span>{t('settings.observationMode')}</span>
        </label>
        <label className="field-check">
          <input
            type="checkbox"
            checked={draft.collection.onlyLargestChannelPerGuild}
            onChange={(event) =>
              updateDraft({
                ...draft,
                collection: {
                  ...draft.collection,
                  onlyLargestChannelPerGuild: event.target.checked,
                },
              })
            }
          />
          <span>{t('settings.onlyLargestChannel')}</span>
        </label>
        <label className="field-block">
          <span>{t('settings.maxChannelRetries')}</span>
          <input
            type="number"
            value={draft.collection.maxChannelRetries}
            onChange={(event) =>
              updateDraft({
                ...draft,
                collection: {
                  ...draft.collection,
                  maxChannelRetries: Number(event.target.value),
                },
              })
            }
          />
        </label>
      </SettingsSection>

      <SettingsSection
        eyebrow={t('settings.certificateEyebrow')}
        title={t('settings.certificateTitle')}
        description={t('settings.certificateDescription')}
      >
        <label className="field-check">
          <input
            type="checkbox"
            checked={draft.certificate.autoInstall}
            onChange={(event) =>
              updateDraft({
                ...draft,
                certificate: {
                  ...draft.certificate,
                  autoInstall: event.target.checked,
                },
              })
            }
          />
          <span>{t('settings.installCertAuto')}</span>
        </label>
        <label className="field-block">
          <span>{t('settings.installScope')}</span>
          <input
            value={draft.certificate.installScope}
            onChange={(event) =>
              updateDraft({
                ...draft,
                certificate: {
                  ...draft.certificate,
                  installScope: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.closeBehavior')}</span>
          <select
            value={draft.desktopBehavior.closeBehavior}
            onChange={(event) =>
              updateDraft({
                ...draft,
                desktopBehavior: {
                  ...draft.desktopBehavior,
                  closeBehavior: event.target.value,
                },
              })
            }
          >
            <option value="tray">{t('settings.closeBehaviorTray')}</option>
            <option value="exit">{t('settings.closeBehaviorExit')}</option>
            <option value="collecting-only-tray">{t('settings.closeBehaviorCollectingOnlyTray')}</option>
          </select>
        </label>
        <label className="field-check">
          <input
            type="checkbox"
            checked={draft.desktopBehavior.exitConfirmWhileCollecting}
            onChange={(event) =>
              updateDraft({
                ...draft,
                desktopBehavior: {
                  ...draft.desktopBehavior,
                  exitConfirmWhileCollecting: event.target.checked,
                },
              })
            }
          />
          <span>{t('settings.exitConfirm')}</span>
        </label>
      </SettingsSection>

      <SettingsSection
        eyebrow={t('settings.loggingEyebrow')}
        title={t('settings.loggingTitle')}
        description={t('settings.loggingDescription')}
      >
        <label className="field-block field-block--wide">
          <span>{t('settings.storageRoot')}</span>
          <input
            value={draft.logging.storageRoot}
            onChange={(event) =>
              updateDraft({
                ...draft,
                logging: {
                  ...draft.logging,
                  storageRoot: event.target.value,
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.retentionDays')}</span>
          <input
            type="number"
            value={draft.logging.retentionDays}
            onChange={(event) =>
              updateDraft({
                ...draft,
                logging: {
                  ...draft.logging,
                  retentionDays: Number(event.target.value),
                },
              })
            }
          />
        </label>
        <label className="field-block">
          <span>{t('settings.logLevel')}</span>
          <select
            value={draft.logging.logLevel}
            onChange={(event) =>
              updateDraft({
                ...draft,
                logging: {
                  ...draft.logging,
                  logLevel: event.target.value,
                },
              })
            }
          >
            <option value="debug">{t('settings.logLevelDebug')}</option>
            <option value="info">{t('settings.logLevelInfo')}</option>
            <option value="warn">{t('settings.logLevelWarn')}</option>
            <option value="error">{t('settings.logLevelError')}</option>
          </select>
        </label>
      </SettingsSection>
    </div>
  )
}
