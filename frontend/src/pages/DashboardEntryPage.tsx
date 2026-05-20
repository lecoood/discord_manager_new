import { Navigate } from 'react-router-dom'
import { appRoutes } from '../app/navigation'
import { useAppState } from '../app/useAppState'
import DashboardPage from './DashboardPage'
import { isSetupGuideCompleted } from '../services/setupGuideState'
import type { DesktopAppModel } from '../types'

function shouldRouteToDiagnostics(model: DesktopAppModel): boolean {
  if (model.diagnostics.guideState !== 'attention') {
    return false
  }

  if (model.overview.observationMode) {
    return false
  }

  return model.overview.runState === 'idle' || model.overview.runState === 'stopped'
}

export default function DashboardEntryPage() {
  const { loading, error, model } = useAppState()

  if (loading || error || !model) {
    return null
  }

  if (!isSetupGuideCompleted()) {
    return <Navigate to={appRoutes.setup} replace />
  }

  if (shouldRouteToDiagnostics(model)) {
    return <Navigate to={appRoutes.diagnostics} replace />
  }

  return <DashboardPage />
}
