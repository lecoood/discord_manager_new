export interface RuntimeFixtureBundle {
  runSummary: string
  collectionProgress: string
  collectionTargetResolution: string
  collectionChannelAttempts: string
  collectionPaging: string
  browserInstance: string
  currentUser: string
  sessionDiagnostics: string
  gatewayDiagnostics: string
  backendDiagnostics: string
  uploadQueueStatus: string
  guilds: string
  memberResults: string
  managedProfiles: string
}

const runtimeFiles = {
  runSummary: 'run-summary.json',
  collectionProgress: 'collection-progress.json',
  collectionTargetResolution: 'collection-target-resolution.ndjson',
  collectionChannelAttempts: 'collection-channel-attempts.ndjson',
  collectionPaging: 'collection-paging.ndjson',
  browserInstance: 'browser-instance.json',
  currentUser: 'current-user.json',
  sessionDiagnostics: 'session-diagnostics.json',
  gatewayDiagnostics: 'gateway/diagnostics.json',
  backendDiagnostics: 'backend-diagnostics.json',
  uploadQueueStatus: 'upload-queue-status.json',
  guilds: 'guilds.json',
  memberResults: 'member-results.json',
  managedProfiles: 'managed-profiles.json',
} satisfies Record<keyof RuntimeFixtureBundle, string>

function buildRuntimeUrl(path: string): string {
  const base = import.meta.env.BASE_URL.endsWith('/')
    ? import.meta.env.BASE_URL
    : `${import.meta.env.BASE_URL}/`

  return `${base}mock-runtime/${path}`
}

async function readRuntimeFile(path: string): Promise<string> {
  const response = await fetch(buildRuntimeUrl(path))
  if (!response.ok) {
    throw new Error(`Failed to read runtime fixture file: ${path}`)
  }

  return response.text()
}

export async function loadRuntimeFixtureBundle(): Promise<RuntimeFixtureBundle> {
  const entries = await Promise.all(
    Object.entries(runtimeFiles).map(async ([key, path]) => {
      const content = await readRuntimeFile(path)
      return [key, content] as const
    }),
  )

  return Object.fromEntries(entries) as unknown as RuntimeFixtureBundle
}
