import type { DesktopApi } from './desktopApi'
import { createMockDesktopApi } from './mockDesktopApi'
import { createWailsDesktopApi, hasWailsDesktopApi } from './wailsDesktopApi'

export function createDesktopApi(): DesktopApi {
  if (hasWailsDesktopApi()) {
    return createWailsDesktopApi()
  }

  return createMockDesktopApi()
}
