import { escapeHtml } from '../utils/format';
import { showToast } from './toast';

export async function createAndCopyShare(kind: 'album' | 'playlist', targetId: number) {
  const raw = window.prompt('Expiration en heures (ex: 24, 168 pour 7 jours, 0 = sans expiration) :', '168');
  if (raw === null) return;
  const hours = Math.max(0, parseInt(raw.trim() || '0', 10) || 0);
  const res = await fetch('/api/v1/shares', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, target_id: targetId, expires_in_hours: hours }),
  });
  if (!res.ok) {
    showToast('Impossible de créer le lien de partage');
    return;
  }
  const data = await res.json();
  const fullUrl = `${window.location.origin}${data.url}`;
  try {
    await navigator.clipboard.writeText(fullUrl);
    showToast('🔗 Lien de partage copié dans le presse-papiers');
  } catch {
    window.prompt('Lien de partage public :', fullUrl);
  }
}

export async function loadSettingsShares() {
  const box = document.getElementById('settings-shares-list');
  if (!box) return;
  box.innerHTML = '<div class="list-sub">Chargement des liens…</div>';
  try {
    const res = await fetch('/api/v1/shares');
    if (!res.ok) throw new Error('HTTP ' + res.status);
    const shares: { token: string; kind: string; target_id: number; title: string; expires_at?: string; created_at: string }[] = await res.json();
    if (!shares.length) {
      box.innerHTML = '<div class="list-sub">Aucun lien de partage actif.</div>';
      return;
    }
    box.innerHTML = shares.map((sh) => {
      const exp = sh.expires_at ? `Expire le ${new Date(sh.expires_at).toLocaleString('fr-FR')}` : 'Sans expiration';
      const kindLabel = sh.kind === 'album' ? 'Album' : 'Playlist';
      return `
        <div class="list-row" style="justify-content:space-between;align-items:center;gap:8px;">
          <div style="min-width:0;flex:1;">
            <div class="list-title" style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${escapeHtml(sh.title)}</div>
            <div class="list-sub">${kindLabel} · ${exp}</div>
          </div>
          <div style="display:flex;gap:6px;flex-shrink:0;">
            <button class="pill pill-light btn-copy-share" data-token="${sh.token}">📋 Copier</button>
            <button class="pill pill-dark btn-revoke-share" data-token="${sh.token}">🗑️ Révoquer</button>
          </div>
        </div>
      `;
    }).join('');

    box.querySelectorAll<HTMLButtonElement>('.btn-copy-share').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const url = `${window.location.origin}/share/${btn.dataset.token}`;
        try {
          await navigator.clipboard.writeText(url);
          showToast('🔗 Lien copié dans le presse-papiers');
        } catch {
          window.prompt('Lien de partage public :', url);
        }
      });
    });

    box.querySelectorAll<HTMLButtonElement>('.btn-revoke-share').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const token = btn.dataset.token;
        if (!token) return;
        const del = await fetch(`/api/v1/shares/${encodeURIComponent(token)}`, { method: 'DELETE' });
        if (del.ok) {
          showToast('🗑️ Lien de partage révoqué');
          loadSettingsShares();
        } else {
          showToast('Erreur lors de la révocation');
        }
      });
    });
  } catch {
    box.innerHTML = '<div class="list-sub">Impossible de charger les liens de partage.</div>';
  }
}
