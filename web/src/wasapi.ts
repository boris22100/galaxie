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

const LS_ENABLED = 'galaxie_wasapi_exclusive';
const LS_DEVICE = 'galaxie_wasapi_device';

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

export function isWasapiExclusiveEnabled(): boolean {
  return isTauriWindows() && localStorage.getItem(LS_ENABLED) === '1';
}

export function getSelectedWasapiDevice(): string {
  return localStorage.getItem(LS_DEVICE) || '';
}

export async function probeWindowsWasapi(
  sampleRate = 96000,
  deviceId?: string,
): Promise<{ endpoints: AudioEndpointInfo[]; probe: ExclusiveProbeResult } | null> {
  const invoke = getTauriInvoke();
  if (!invoke || !isTauriWindows()) return null;
  const endpoints = await invoke<AudioEndpointInfo[]>('list_windows_audio_endpoints');
  const probe = await invoke<ExclusiveProbeResult>('check_wasapi_exclusive_support', {
    deviceId: deviceId || null,
    sampleRate,
    channels: 2,
    bitsPerSample: 16,
  });
  return { endpoints, probe };
}

export function initWindowsWasapiBridge(): void {
  if (!isTauriWindows()) return;
  const invoke = getTauriInvoke();
  if (!invoke) return;

  // 1. Pont lecteur HTMLAudio -> WASAPI Exclusif (avec repli transparent)
  const origPlay = HTMLMediaElement.prototype.play;
  const origPause = HTMLMediaElement.prototype.pause;
  let rustActive = false;

  HTMLMediaElement.prototype.play = function (this: HTMLMediaElement): Promise<void> {
    const src = this.currentSrc || this.src || '';
    if (isWasapiExclusiveEnabled() && src.includes('/api/v1/stream/')) {
      const fullUrl = new URL(src, window.location.origin).toString();
      const deviceId = getSelectedWasapiDevice() || null;
      return invoke<string>('wasapi_play', {
        url: fullUrl,
        cookie: document.cookie || null,
        deviceId,
      })
        .then(() => {
          rustActive = true;
          this.muted = true;
          return origPlay.call(this);
        })
        .catch(() => {
          rustActive = false;
          this.muted = false;
          return origPlay.call(this);
        });
    }
    if (rustActive) {
      rustActive = false;
      void invoke('wasapi_stop');
    }
    this.muted = false;
    return origPlay.call(this);
  };

  HTMLMediaElement.prototype.pause = function (this: HTMLMediaElement): void {
    if (rustActive) {
      void invoke('wasapi_set_paused', { paused: true });
    }
    origPause.call(this);
  };

  // 2. Injection automatique du bloc Paramètres Windows WASAPI
  const mountSettingsBox = async () => {
    if (document.getElementById('settings-wasapi-section')) return;
    const titles = Array.from(document.querySelectorAll('.settings-section-title'));
    const gaplessTitle = titles.find((el) => el.textContent?.includes('GAPLESS'));
    if (!gaplessTitle || !gaplessTitle.parentElement) return;

    const wrap = document.createElement('div');
    wrap.id = 'settings-wasapi-section';
    wrap.innerHTML = `
      <div class="settings-section-title">AUDIO WINDOWS (WASAPI EXCLUSIF)</div>
      <div style="display:flex;flex-direction:column;gap:8px;margin-bottom:14px;">
        <label style="display:flex;align-items:center;gap:8px;cursor:pointer;">
          <input type="checkbox" id="wasapi-exclusive-toggle" ${isWasapiExclusiveEnabled() ? 'checked' : ''} />
          <span>Activer le mode Bit-Perfect (WASAPI Exclusif)</span>
        </label>
        <select id="wasapi-device-select" style="padding:8px;border-radius:8px;"></select>
        <div id="wasapi-probe-status" style="font-size:0.85em;opacity:0.85;">Détection des périphériques Windows…</div>
      </div>
    `;
    gaplessTitle.parentElement.insertBefore(wrap, gaplessTitle);

    const toggle = wrap.querySelector('#wasapi-exclusive-toggle') as HTMLInputElement;
    const select = wrap.querySelector('#wasapi-device-select') as HTMLSelectElement;
    const status = wrap.querySelector('#wasapi-probe-status') as HTMLElement;

    const refresh = async (devId?: string) => {
      try {
        const res = await probeWindowsWasapi(44100, devId);
        if (!res) return;
        if (select.options.length === 0) {
          const defOpt = document.createElement('option');
          defOpt.value = '';
          defOpt.textContent = 'Périphérique Windows par défaut';
          select.appendChild(defOpt);
          for (const ep of res.endpoints) {
            const opt = document.createElement('option');
            opt.value = ep.id;
            opt.textContent = ep.is_default ? `${ep.name} (Défaut)` : ep.name;
            select.appendChild(opt);
          }
          select.value = getSelectedWasapiDevice();
        }
        status.textContent = res.probe.detail;
      } catch (e) {
        status.textContent = `Erreur WASAPI : ${String(e)}`;
      }
    };

    toggle.addEventListener('change', () => {
      localStorage.setItem(LS_ENABLED, toggle.checked ? '1' : '0');
      if (!toggle.checked) void invoke('wasapi_stop');
      void refresh(select.value);
    });
    select.addEventListener('change', () => {
      localStorage.setItem(LS_DEVICE, select.value);
      void refresh(select.value);
    });

    await refresh(getSelectedWasapiDevice());
  };

  const observer = new MutationObserver(() => {
    void mountSettingsBox();
  });
  observer.observe(document.body, { childList: true, subtree: true });
}
