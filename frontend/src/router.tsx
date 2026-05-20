import { createHashRouter } from 'react-router-dom'
import AppShell from './components/AppShell'
import ChannelTasksPage from './pages/ChannelTasksPage'
import DashboardEntryPage from './pages/DashboardEntryPage'
import DiscordAccountsPage from './pages/DiscordAccountsPage'
import EnvironmentDiagnosticsPage from './pages/EnvironmentDiagnosticsPage'
import GuildViewPage from './pages/GuildViewPage'
import LogCenterPage from './pages/LogCenterPage'
import MemberResultsPage from './pages/MemberResultsPage'
import SettingsPage from './pages/SettingsPage'
import SetupGuidePage from './pages/SetupGuidePage'
import TaskControlPage from './pages/TaskControlPage'
import { appRoutes } from './app/navigation'

export const router = createHashRouter([
  {
    path: appRoutes.setup,
    element: <SetupGuidePage />,
  },
  {
    path: appRoutes.dashboard,
    element: <AppShell />,
    children: [
      {
        index: true,
        element: <DashboardEntryPage />,
      },
      {
        path: appRoutes.accounts.slice(1),
        element: <DiscordAccountsPage />,
      },
      {
        path: appRoutes.guilds.slice(1),
        element: <GuildViewPage />,
      },
      {
        path: appRoutes.channels.slice(1),
        element: <ChannelTasksPage />,
      },
      {
        path: appRoutes.members.slice(1),
        element: <MemberResultsPage />,
      },
      {
        path: appRoutes.taskControl.slice(1),
        element: <TaskControlPage />,
      },
      {
        path: appRoutes.logs.slice(1),
        element: <LogCenterPage />,
      },
      {
        path: appRoutes.diagnostics.slice(1),
        element: <EnvironmentDiagnosticsPage />,
      },
      {
        path: appRoutes.settings.slice(1),
        element: <SettingsPage />,
      },
    ],
  },
])
