import type { MessageKey } from '../i18n/catalog'

export const appRoutes = {
  setup: '/setup',
  dashboard: '/',
  accounts: '/accounts',
  guilds: '/guilds',
  channels: '/channels',
  members: '/members',
  taskControl: '/task-control',
  logs: '/logs',
  diagnostics: '/diagnostics',
  settings: '/settings',
} as const

export interface PrimaryNavigationItem {
  path: string
  labelKey: MessageKey
  descriptionKey: MessageKey
}

export const primaryNavigationItems: PrimaryNavigationItem[] = [
  {
    path: appRoutes.dashboard,
    labelKey: 'nav.dashboard.label',
    descriptionKey: 'nav.dashboard.description',
  },
  {
    path: appRoutes.accounts,
    labelKey: 'nav.accounts.label',
    descriptionKey: 'nav.accounts.description',
  },
  {
    path: appRoutes.guilds,
    labelKey: 'nav.guilds.label',
    descriptionKey: 'nav.guilds.description',
  },
  {
    path: appRoutes.channels,
    labelKey: 'nav.channels.label',
    descriptionKey: 'nav.channels.description',
  },
  {
    path: appRoutes.members,
    labelKey: 'nav.members.label',
    descriptionKey: 'nav.members.description',
  },
  {
    path: appRoutes.taskControl,
    labelKey: 'nav.taskControl.label',
    descriptionKey: 'nav.taskControl.description',
  },
  {
    path: appRoutes.logs,
    labelKey: 'nav.logs.label',
    descriptionKey: 'nav.logs.description',
  },
  {
    path: appRoutes.diagnostics,
    labelKey: 'nav.diagnostics.label',
    descriptionKey: 'nav.diagnostics.description',
  },
  {
    path: appRoutes.settings,
    labelKey: 'nav.settings.label',
    descriptionKey: 'nav.settings.description',
  },
]
