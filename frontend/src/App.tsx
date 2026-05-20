import { RouterProvider } from 'react-router-dom'
import { AppStateProvider } from './app/AppStateContext'
import { I18nProvider } from './i18n'
import { router } from './router'

function App() {
  return (
    <I18nProvider>
      <AppStateProvider>
        <RouterProvider router={router} />
      </AppStateProvider>
    </I18nProvider>
  )
}

export default App
