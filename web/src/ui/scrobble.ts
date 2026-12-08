import { escapeHtml } from '../utils/format';
import { showToast } from './toast';

export async function renderScrobbleSettings() {
  const box = document.getElementById('scrobble-settings-section');
  if (!box) return;
  const cfg = await fetch('/api/v1/scrobble/settings').then(r => r.json()).catch(() => ({
    provider: 'listenbrainz', endpoint: 'https://api.listenbrainz.org', has_token: false, enabled: false,
  }));

  box.innerHTML = `
    <div class="list-title" style="margin-top:20px">SCROBBLING SERVEUR (LISTENBRAINZ / MALOJA)</div>
    <div class="theme-row">
      <button class="pill ${cfg.provider === 'listenbrainz' ? 'pill-dark' : 'pill-light'}" data-scrob-prov="listenbrainz">ListenBrainz</button>
      <button class="pill ${cfg.provider === 'maloja' ? 'pill-dark' : 'pill-light'}" data-scrob-prov="maloja">Maloja (Auto-hébergé)</button>
      <button class="pill ${cfg.enabled ? 'pill-dark' : 'pill-light'}" id="btn-scrob-toggle">${cfg.enabled ? '✓ Activé' : 'Désactivé'}</button>
    </div>
    <input id="scrob-endpoint" class="search-input" type="url" placeholder="https://api.listenbrainz.org" value="${escapeHtml(cfg.endpoint || '')}" />
    <input id="scrob-token" class="search-input" type="password" placeholder="${cfg.has_token ? 'Token enregistré (laisser vide pour conserver)' : 'Token API ListenBrainz / Maloja'}" />
    <div class="theme-row">
      <button id="btn-scrob-save" class="pill pill-dark">ENREGISTRER SCROBBLING</button>
    </div>
  `;

  let selectedProvider = cfg.provider || 'listenbrainz';
  let enabled = !!cfg.enabled;
  const epInput = document.getElementById('scrob-endpoint') as HTMLInputElement;
  const tokInput = document.getElementById('scrob-token') as HTMLInputElement;
  const toggleBtn = document.getElementById('btn-scrob-toggle')!;

  box.querySelectorAll('[data-scrob-prov]').forEach(btn => {
    btn.addEventListener('click', () => {
      selectedProvider = (btn as HTMLElement).dataset.scrobProv || 'listenbrainz';
      if (selectedProvider === 'listenbrainz' && !epInput.value.trim()) {
        epInput.value = 'https://api.listenbrainz.org';
      }
      box.querySelectorAll('[data-scrob-prov]').forEach(b => {
        const active = (b as HTMLElement).dataset.scrobProv === selectedProvider;
        b.classList.toggle('pill-dark', active);
        b.classList.toggle('pill-light', !active);
      });
    });
  });

  toggleBtn.addEventListener('click', () => {
    enabled = !enabled;
    toggleBtn.textContent = enabled ? '✓ Activé' : 'Désactivé';
    toggleBtn.classList.toggle('pill-dark', enabled);
    toggleBtn.classList.toggle('pill-light', !enabled);
  });

  document.getElementById('btn-scrob-save')?.addEventListener('click', async () => {
    const res = await fetch('/api/v1/scrobble/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        provider: selectedProvider,
        endpoint: epInput.value.trim(),
        token: tokInput.value.trim(),
        enabled,
      }),
    });
    if (res.ok) {
      showToast('Configuration Scrobbling enregistrée');
      renderScrobbleSettings();
    } else {
      showToast('Erreur sauvegarde Scrobbling');
    }
  });
}
