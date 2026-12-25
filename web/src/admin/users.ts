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
    <div class="list-title" style="margin-top:20px">AJOUTER DES FICHIERS À LA BIBLIOTHÈQUE</div>
    <div class="theme-row" style="flex-wrap:wrap;gap:6px;align-items:center">
      <input id="upload-dest" placeholder="Dossier de destination (ex. Artiste/Album/)" style="background:transparent;border:1px solid rgba(255,255,255,.2);border-radius:999px;padding:8px 14px;color:inherit;font-size:12px;max-width:280px">
      <button id="btn-upload" class="pill pill-light">⬆️ AJOUTER DES FICHIERS</button>
      <input id="upload-files" type="file" multiple style="display:none" accept=".mp3,.flac,.ogg,.oga,.opus,.m4a,.wav,.aac,.aiff,.aif,.wma,.ape,.dsf,audio/*">
    </div>
    <div id="upload-progress" class="list-sub"></div>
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

  // Upload de fichiers audio vers la bibliothèque (S3 ou disque local selon
  // la configuration du serveur), un fichier par requête, puis scan.
  const fileInput = document.getElementById('upload-files') as HTMLInputElement | null;
  document.getElementById('btn-upload')?.addEventListener('click', () => fileInput?.click());
  fileInput?.addEventListener('change', async () => {
    const files = Array.from(fileInput.files ?? []);
    if (!files.length) return;
    const dest = (document.getElementById('upload-dest') as HTMLInputElement | null)?.value ?? '';
    const progress = document.getElementById('upload-progress');
    let ok = 0;
    let fail = 0;
    for (let i = 0; i < files.length; i++) {
      if (progress) progress.textContent = `Téléversement ${i + 1}/${files.length} : ${files[i].name}`;
      try {
        await uploadLibraryFile(dest, files[i]);
        ok++;
      } catch {
        fail++;
        showToast(`Échec du téléversement : ${files[i].name}`);
      }
    }
    fileInput.value = '';
    if (progress) progress.textContent = '';
    if (ok > 0) {
      showToast(`⬆️ ${ok} fichier(s) ajouté(s)${fail ? `, ${fail} en échec` : ''} — lancement du scan`);
      await fetch('/api/v1/admin/scan', { method: 'POST' }).catch(() => {});
    }
  });
}

function uploadLibraryFile(dest: string, file: File): Promise<void> {
  return new Promise((resolve, reject) => {
    const fd = new FormData();
    fd.append('path', dest);
    fd.append('file', file);
    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/v1/admin/upload');
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`HTTP ${xhr.status}`));
    xhr.onerror = () => reject(new Error('network error'));
    xhr.send(fd);
  });
}
