import { test, expect } from '@playwright/test';

const ADMIN_USER = 'e2e_admin';
const ADMIN_PASS = 'GalaxieE2E#2026!';

test.describe('Galaxie E2E', () => {
  test('1. Healthcheck & PWA offline assets', async ({ request }) => {
    const health = await request.get('/healthz');
    expect(health.ok()).toBeTruthy();
    const body = await health.json();
    expect(body.status).toBe('ok');
    expect(body.db).toBe('ok');

    const manifest = await request.get('/manifest.json');
    expect(manifest.ok()).toBeTruthy();

    const sw = await request.get('/sw.js');
    expect(sw.ok()).toBeTruthy();
  });

  test('2. Auth setup/login, session persistence & UI panels', async ({ page, request }) => {
    const statusRes = await request.get('/api/v1/auth/status');
    expect(statusRes.ok()).toBeTruthy();
    const status = await statusRes.json();

    if (status.needs_setup) {
      const setup = await request.post('/api/v1/auth/setup', {
        data: { username: ADMIN_USER, password: ADMIN_PASS },
      });
      expect(setup.ok()).toBeTruthy();
    }

    await page.goto('/');

    // Attendre explicitement l'overlay de connexion, puis se connecter
    await expect(page.locator('#auth-overlay')).toBeVisible({ timeout: 10_000 });
    await page.locator('#auth-user').fill(ADMIN_USER);
    await page.locator('#auth-pass').fill(ADMIN_PASS);
    await page.locator('#auth-submit').click();

    // Attendre que l'overlay disparaisse (session authentifiée)
    await expect(page.locator('#auth-overlay')).toBeHidden({ timeout: 10_000 });

    // Ouvrir la recherche via le bouton dédié
    await page.locator('#btn-search-open').click();
    await expect(page.locator('#search-input')).toBeVisible({ timeout: 5_000 });

    // Créer une playlist via la session authentifiée du navigateur
    const plCreate = await page.evaluate(async () => {
      const r = await fetch('/api/v1/playlists', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: 'E2E Roadtrip' }),
      });
      return { ok: r.ok, status: r.status, data: await r.json().catch(() => null) };
    });
    expect(plCreate.ok, `POST /api/v1/playlists failed (${plCreate.status})`).toBeTruthy();
    expect(plCreate.data.name).toBe('E2E Roadtrip');

    // Recharger la page : la session cookie HttpOnly doit persister
    await page.reload();
    await expect(page.locator('#btn-search-open')).toBeVisible({ timeout: 10_000 });
    await expect(page.locator('#auth-overlay')).toBeHidden({ timeout: 5_000 });
  });

  test('3. Public share invalid token returns 404', async ({ request }) => {
    const res = await request.get('/s/invalid-share-token-e2e');
    expect(res.status()).toBe(404);
  });
});
