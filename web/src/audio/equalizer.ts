export interface EqualizerDeps {
  getDecks: () => HTMLAudioElement[];
  openPanel: (title: string) => void;
  panelBody: HTMLElement;
}

let eqDeps: EqualizerDeps | null = null;
export function initEqualizer(deps: EqualizerDeps) {
  eqDeps = deps;
}

// --- v0.3.2 : Égaliseur 5 bandes (Web Audio API) ---
export const EQ_FREQS = [60, 230, 910, 3600, 14000];
export const EQ_LABELS = ['60 Hz', '230 Hz', '910 Hz', '3.6 kHz', '14 kHz'];
export const EQ_PRESETS: Record<string, number[]> = {
  'Plat': [0, 0, 0, 0, 0],
  'Chaleureux': [5, 3, 0, 1.5, 2],
  'Rock': [4, 2, -1, 3, 4],
  'Vocal': [-2, 1, 4, 3, 1]
};

export let audioCtx: AudioContext | null = null;
let eqFilters: BiquadFilterNode[] = [];
export let eqGains: number[] = JSON.parse(localStorage.getItem('galaxie-eq') || '[0,0,0,0,0]');

export function ensureAudioGraph() {
  if (audioCtx) {
    if (audioCtx.state === 'suspended') audioCtx.resume().catch(() => {});
    return;
  }
  const Ctx = window.AudioContext || (window as any).webkitAudioContext;
  if (!Ctx) return;
  audioCtx = new Ctx();
  const srcA = audioCtx.createMediaElementSource(eqDeps!.getDecks()[0]);
  const srcB = audioCtx.createMediaElementSource(eqDeps!.getDecks()[1]);
  eqFilters = EQ_FREQS.map((freq, i) => {
    const f = audioCtx!.createBiquadFilter();
    f.type = i === 0 ? 'lowshelf' : i === EQ_FREQS.length - 1 ? 'highshelf' : 'peaking';
    f.frequency.value = freq;
    f.Q.value = 1.1;
    f.gain.value = eqGains[i] || 0;
    return f;
  });
  srcA.connect(eqFilters[0]);
  srcB.connect(eqFilters[0]);
  let prev: AudioNode = eqFilters[0];
  for (let i = 1; i < eqFilters.length; i++) {
    prev.connect(eqFilters[i]);
    prev = eqFilters[i];
  }
  prev.connect(audioCtx.destination);
}

export function hasActiveEq(): boolean {
  return eqGains.some(g => Math.abs(g) > 0.01);
}

export function applyEqGains(gains: number[]) {
  eqGains = [...gains];
  localStorage.setItem('galaxie-eq', JSON.stringify(eqGains));
  eqFilters.forEach((f, i) => { f.gain.value = eqGains[i] || 0; });
}

export function openEqualizerView() {
  ensureAudioGraph();
  eqDeps?.openPanel('Égaliseur');
  const presetsHtml = Object.keys(EQ_PRESETS)
    .map(name => `<button class="pill pill-light" data-eq-preset="${name}">${name}</button>`)
    .join('');

  const bandsHtml = EQ_LABELS.map((lbl, i) => `
    <div class="eq-band">
      <div class="eq-val" id="eq-val-${i}">${eqGains[i] > 0 ? '+' : ''}${eqGains[i]} dB</div>
      <input class="eq-slider" type="range" min="-12" max="12" step="0.5" value="${eqGains[i]}" data-eq-band="${i}" />
      <div class="eq-freq">${lbl}</div>
    </div>
  `).join('');

  eqDeps!.panelBody.innerHTML = `
    <div class="list-title">PRÉRÉGLAGES</div>
    <div class="theme-row">${presetsHtml}</div>
    <div class="list-title">BANDES DE FRÉQUENCES</div>
    <div class="eq-grid">${bandsHtml}</div>
  `;

  eqDeps!.panelBody.querySelectorAll('[data-eq-preset]').forEach(btn => {
    btn.addEventListener('click', () => {
      const preset = EQ_PRESETS[(btn as HTMLElement).dataset.eqPreset!];
      if (preset) {
        applyEqGains(preset);
        openEqualizerView();
      }
    });
  });

  eqDeps!.panelBody.querySelectorAll('[data-eq-band]').forEach(slider => {
    slider.addEventListener('input', () => {
      const idx = Number((slider as HTMLElement).dataset.eqBand);
      const val = Number((slider as HTMLInputElement).value);
      eqGains[idx] = val;
      applyEqGains(eqGains);
      const lbl = document.getElementById(`eq-val-${idx}`);
      if (lbl) lbl.textContent = `${val > 0 ? '+' : ''}${val} dB`;
    });
  });
}
