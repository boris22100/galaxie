import type { AuthUser } from '../types';
import { describeUserAgent, escapeHtml, formatLastSeen } from '../utils/format';

export async function renderUserSessions(currentUser: AuthUser | null) {
  const box = document.getElementById('user-sessions-section');
  if (!box || !currentUser) return;
  const sessions: { id: string; created_at: string; expires_at: string; user_agent?: string; last_seen_at?: string; current: boolean }[] =
    await fetch('/api/v1/auth/sessions').then(r => r.json()).catch(() => []);

  const hasOtherSessions = sessions.some(s => !s.current);
  box.innerHTML = `
    <div class="list-title row-between" style="margin-top:20px">
      <span>SESSIONS ACTIVES (${sessions.length})</span>
      ${hasOtherSessions ? '<button id="btn-revoke-others" class="pill pill-light" style="font-size:0.75rem;padding:4px 10px">Déconnecter les autres</button>' : ''}
    </div>
    <div id="sessions-list" style="display:flex;flex-direction:column;gap:6px"></div>
  `;

  document.getElementById('btn-revoke-others')?.addEventListener('click', async () => {
    await fetch('/api/v1/auth/sessions', { method: 'DELETE' });
    renderUserSessions(currentUser);
  });

  const list = document.getElementById('sessions-list')!;
  sessions.forEach(sess => {
    const row = document.createElement('div');
    row.className = 'list-row';
    const created = sess.created_at ? new Date(sess.created_at).toLocaleDateString('fr-FR') : '';
    const deviceLabel = describeUserAgent(sess.user_agent);
    const activityLabel = formatLastSeen(sess.last_seen_at, sess.current);
    const badge = sess.current ? ' <span class="hires-badge">ACTUELLE</span>' : '';
    const btn = sess.current ? '' : `<button class="icon-btn" data-rev="${sess.id}" title="Révoquer">✕</button>`;
    const rawUa = sess.user_agent ? ` · <span title="${escapeHtml(sess.user_agent)}">${escapeHtml(sess.user_agent.slice(0, 48))}${sess.user_agent.length > 48 ? '…' : ''}</span>` : '';
    row.innerHTML = `
      <div class="list-title">
        ${escapeHtml(deviceLabel)}${badge}
        <div class="list-sub">${escapeHtml(activityLabel)} · Créée le ${escapeHtml(created)}${rawUa}</div>
      </div>
      ${btn}
    `;
    row.querySelector('[data-rev]')?.addEventListener('click', async () => {
      await fetch(`/api/v1/auth/sessions/${sess.id}`, { method: 'DELETE' });
      renderUserSessions(currentUser);
    });
    list.appendChild(row);
  });
}
