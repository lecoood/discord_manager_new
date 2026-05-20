const SETUP_GUIDE_COMPLETED_KEY = 'discord-manager.setup-guide.completed'

export function isSetupGuideCompleted(): boolean {
  try {
    return window.localStorage.getItem(SETUP_GUIDE_COMPLETED_KEY) === 'true'
  } catch {
    return false
  }
}

export function markSetupGuideCompleted(): void {
  try {
    window.localStorage.setItem(SETUP_GUIDE_COMPLETED_KEY, 'true')
  } catch {
    // Ignore storage failures in the browser prototype.
  }
}

export function clearSetupGuideCompleted(): void {
  try {
    window.localStorage.removeItem(SETUP_GUIDE_COMPLETED_KEY)
  } catch {
    // Ignore storage failures in the browser prototype.
  }
}
