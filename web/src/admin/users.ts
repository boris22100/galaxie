import { showToast } from '../ui/toast';
import type { AuthUser } from '../types';
import { escapeHtml } from '../utils/format';

export async function renderAdminUsers(
  currentUser: AuthUser | null,
  openConfirmModal: (msg: string, onConfirm: () => Promise<void> | void) => void,
  openCreateUserModal: () => void,
  onRefreshSessions: () => void,
) {
  const box = document.getElementById('admin-users-section');
  if (!box || currentUser?.role !== 'admin') return;

  const users: AuthUser[] = await fetch('/api/v1/auth/users').then(r => r.json()).catch(() => []);
  box.innerHTML = `
    <div class="list-title" style="margin-top:20px">MAINTENANCE (ADMIN)</div>
    <div class="theme-row">
      <button id="btn-admin-backup" class="pill pill-light">💾 SAUVEGARDER GALAXIE.DB</button>
      <button id="btn-admin-purge" class="pill pill-light">🧹 PURGER LE CACHE</button>
    </div>
    <div class="list-title" style="margin-top:20px">UTILISATEURS</div>
    <div class="theme-row">
      <button id="btn-add-user" class="pill pill-light">＋ AJOUTER UN UTILISATEUR</button>
    </div>
    <div id="users-list" style="display:flex;flex-direction:column;gap:6px"></div>
  `;

  const list = document.getElementById('users-list')!;
  users.forEach(u => {
    const row = document.createElement('div');
    row.className = 'list-row';
    const delBtn = u.id !== currentUser?.id ? `<button class="icon-btn" data-del-uid="${u.id}" title="Supprimer">✕</button>` : '';
    row.innerHTML = `<div class="list-title">${escapeHtml(u.username)} <span class="list-sub">(${u.role})</span></div>${delBtn}`;
    row.querySelector('[data-del-uid]')?.addEventListener('click', async () => {
      openConfirmModal(`Supprimer l'utilisateur "${u.username}" ?`, async () => {
        await fetch(`/api/v1/auth/users/${u.id}`, { method: 'DELETE' });
        onRefreshSessions();
  renderAdminUsers(currentUser, openConfirmModal, openCreateUserModal, onRefreshSessions);
      });
    });
    list.appendChild(row);
  });

  document.getElementById('btn-admin-backup')?.addEventListener('click', () => {
    window.location.href = '/api/v1/admin/backup';
    showToast('💾 Téléchargement de galaxie.db lancé');
  });

  document.getElementById('btn-admin-purge')?.addEventListener('click', async () => {
    const res = await fetch('/api/v1/admin/purge-cache', { method: 'POST' });
    if (!res.ok) {
      showToast('Erreur lors de la purge du cache');
      return;
    }
    const data = await res.json().catch(() => ({ removed_items: 0, freed_bytes: 0 }));
    const mb = ((data.freed_bytes || 0) / (1024 * 1024)).toFixed(1);
    showToast(`🧹 Cache purgé (${data.removed_items || 0} élément(s), ${mb} Mo libérés)`);
  });

  document.getElementById('btn-add-user')?.addEventListener('click', () => {
    openCreateUserModal();
  });
}
