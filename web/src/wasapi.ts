export interface AudioEndpointInfo {
  id: string;
  name: string;
  is_default: boolean;
}

export interface ExclusiveProbeResult {
  exclusive_supported: boolean;
  fallback_to_shared: boolean;
  detail: string;
}

type TauriInvoke = <T>(cmd: string, args?: Record<string, unknown>) => Promise<T>;

function getTauriInvoke(): TauriInvoke | null {
  if (typeof window === 'undefined') return null;
  const w = window as unknown as {
    __TAURI_INTERNALS__?: { invoke?: TauriInvoke };
    __TAURI__?: { core?: { invoke?: TauriInvoke } };
  };
  return w.__TAURI_INTERNALS__?.invoke ?? w.__TAURI__?.core?.invoke ?? null;
}

export const isTauriWindows = (): boolean =>
  typeof navigator !== 'undefined' &&
  /windows/i.test(navigator.userAgent) &&
  getTauriInvoke() !== null;

export async function probeWindowsWasapi(
  sampleRate = 96000,
  deviceId?: string,
): Promise<{ endpoints: AudioEndpointInfo[]; probe: ExclusiveProbeResult } | null> {
  const invoke = getTauriInvoke();
  if (!invoke || !isTauriWindows()) return null;
  const endpoints = await invoke<AudioEndpointInfo[]>('list_windows_audio_endpoints');
  const probe = await invoke<ExclusiveProbeResult>('check_wasapi_exclusive_support', {
    deviceId: deviceId ?? null,
    sampleRate,
    channels: 2,
    bitsPerSample: 24,
  });
  return { endpoints, probe };
}
