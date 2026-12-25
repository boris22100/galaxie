# <img src="./assets/icon.svg" alt="Galaxie" width="28" height="28" /> Galaxie

**Galaxie** est une plateforme de streaming musical auto-hébergée, légère et souveraine, combinant une interface Web/PWA 3D (Three.js), des clients Desktop natifs (Linux/Windows via Tauri v2) et une application Android.

> 📋 Historique complet des versions : consulter le **[CHANGELOG.md](./CHANGELOG.md)**.
> 🔒 Politique de sécurité et signalement de CVE : **[SECURITY.md](./SECURITY.md)**.
> 📘 Référence complète de l'API REST : **[docs/API.md](./docs/API.md)**.

---

## ✨ Fonctionnalités

- **Bibliothèque & Exploration** : scan incrémental, navigation par artistes, albums, genres, années/décennies, favoris et statistiques d'écoute.
- **Lecture audio haute fidélité** : streaming lossless (FLAC, WAV, ALAC…) ou transcodage adaptatif à la volée avec cache LRU et support ReplayGain.
- **Playlists** : playlists manuelles, playlists intelligentes dynamiques, import/export `.m3u8`.
- **Partage externe (`/share/{token}`)** : génération de liens publics avec expiration optionnelle, lecteur web autonome sans compte, et gestion/révocation depuis les Paramètres.
- **Mode hors-ligne (PWA)** : mise en cache locale d'albums et de playlists directement depuis le navigateur.
- **Clients natifs (Tauri v2)** :
  - **Desktop (Linux / Windows)** : réduction dans le *System Tray*, raccourcis média globaux (`Play/Pause`, `Next`, `Prev`), notifications natives en arrière-plan.
  - **Android (APK signé)** : *MediaSession* native avec Foreground Service, contrôles sur l'écran de verrouillage et adaptation aux barres système.
- **Sécurité** : authentification par session/token, CSP stricte, CORS par liste blanche, aucune télémétrie.

---

## 🏗️ Architecture

| Composant | Stack |
| :--- | :--- |
| **Serveur / API** | Go + SQLite (`modernc.org/sqlite`, zéro CGO) |
| **Interface Web / PWA** | TypeScript, Vite, Three.js, Service Worker |
| **Desktop & Android** | Tauri v2 (Rust + WebView + MediaSession Kotlin) |
| **CI/CD** | GitHub Actions (Docker multi-arch `amd64`/`arm64`, Desktop, Android APK) |

---

## 🚀 Déploiement Docker (recommandé)

### 1. Préparer les dossiers

```bash
mkdir -p /opt/galaxie/data
```

### 2. Exemple de `docker-compose.yml`

```yaml
services:
  galaxie:
    image: ghcr.io/boris22100/galaxie:latest
    container_name: galaxie
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"
    volumes:
      - ./data:/data
      - /chemin/vers/ta/musique:/music:ro
    environment:
      - GALAXIE_DATA_DIR=/data
      - GALAXIE_MUSIC_DIR=/music
```

### 3. Lancer et mettre à jour

```bash
docker compose up -d
# Mise à jour :
docker compose pull && docker compose up -d && docker image prune -f
```

---

## 📱 Clients natifs (Desktop & Android)

Les binaires précompilés (`.deb`, `.AppImage`, `.exe`/`.msi`, et APK Android signé `aarch64`) sont publiés automatiquement sur la page **[Releases](https://github.com/boris22100/galaxie/releases)** à chaque tag.

---

## 🛠️ Développement local

```bash
# Backend (tests + vet)
cd server && go vet ./... && go test ./...

# Frontend (TypeScript + build + génération des icônes Web & Natives)
cd web && npm ci && npx tsc --noEmit && npm run build
```

---

## 📄 Licence

Projet distribué sous licence **MIT** — voir [LICENSE](./LICENSE).

---

## ☁️ Stockage S3 compatible, Watch folder & Healthcheck

### Variables d'environnement principales

| Variable | Défaut | Description |
| :--- | :--- | :--- |
| `GALAXIE_WATCH` | `1` | Active le watch folder temps réel (`fsnotify`, debounce 4s) sur `GALAXIE_MUSIC_DIR`. Mettre `0` pour désactiver. |
| `GALAXIE_STORAGE` | `local` | Mettre `s3` pour utiliser un bucket S3 compatible (Scaleway, OVH, MinIO, Cloudflare R2, Garage, B2, AWS…). |
| `GALAXIE_S3_ENDPOINT` | — | Endpoint S3 (ex. `s3.fr-par.scw.cloud` ou `[https://s3.fr-par.scw.cloud](https://s3.fr-par.scw.cloud)`). |
| `GALAXIE_S3_BUCKET` | — | Nom du bucket contenant la bibliothèque audio. |
| `GALAXIE_S3_ACCESS_KEY` | — | Clé d'accès S3. |
| `GALAXIE_S3_SECRET_KEY` | — | Clé secrète S3. |
| `GALAXIE_S3_REGION` | `""` | Région S3 (ex. `fr-par`, `gra`, `us-east-1`). |
| `GALAXIE_S3_PREFIX` | `""` | Sous-dossier optionnel dans le bucket (ex. `music/`). |
| `GALAXIE_S3_USE_SSL` | `true` | Mettre `false` ou `0` uniquement pour un MinIO/Garage local sans TLS. |
| `GALAXIE_S3_PRESIGN_SCAN` | `10m` | Durée des URL présignées utilisées par le scanner pour lire les métadonnées (durée Go, ex. `10m`, `1h`). |
| `GALAXIE_S3_PRESIGN_TRANSCODE` | `15m` | Durée des URL présignées passées à ffmpeg pour le transcodage (durée Go, plafonnée à 7 jours). |
| `GALAXIE_BACKUP_S3` | `1` (si S3) | Sauvegarde automatique SQLite → S3 (`backups/` du bucket). Mettre `0` pour désactiver. |
| `GALAXIE_BACKUP_INTERVAL` | `24h` | Fréquence de la sauvegarde automatique (durée Go ; `0`/`off` = désactivé). Une sauvegarde part aussi au démarrage. |
| `GALAXIE_BACKUP_RETENTION` | `7` | Nombre de sauvegardes `.db` conservées dans le bucket ; les plus anciennes sont supprimées. |

> **Note S3** : au démarrage, Galaxie vérifie l'accessibilité du bucket et logue un diagnostic clair (bucket introuvable, identifiants refusés…). En mode S3, le watcher local est automatiquement désactivé (`GALAXIE_WATCH` inutile). La sauvegarde manuelle `GET /api/v1/admin/backup` téléverse également une copie du snapshot vers `backups/` quand S3 est actif.

### Exemple de Healthcheck Docker (`/healthz`)

```yaml
healthcheck:
  test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8010/healthz"]
  interval: 30s
  timeout: 5s
  retries: 3
```

## 📱 Application Android native & Android Auto

Galaxie dispose d'une application Android native (Kotlin, Jetpack Compose, Media3) disponible en téléchargement direct (`.apk`) dans les **GitHub Releases** :

- **Globe 3D interactif** (rotation au doigt + pinch-to-zoom) et vue Grille d'albums
- **Android Auto natif** avec navigation complète et pochettes authentifiées
- **Lecteur dépliable façon Web** (pochette tournante, progression, favoris, aléatoire, répéter, file d'attente)
- **Cache audio local Media3 (512 Mo)** pour une écoute fluide en mobilité
- **Paramètres complets** : 4 thèmes (`BoWiz`, `Clever`, `Sombre`, `Clair`), qualité de streaming, minuteur de veille et scan serveur
