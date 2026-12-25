# <img src="./assets/icon.svg" alt="Galaxie" width="28" height="28" /> Galaxie

**Galaxie** est une plateforme de streaming musical auto-hébergée, légère et souveraine, combinant une interface Web/PWA 3D (Three.js), des clients Desktop natifs (Linux/Windows via Tauri v2) et une application Android.

> 📚 **Guides d'installation pas à pas** : consulter le **[Wiki](https://github.com/boris22100/galaxie/wiki)** — installation classique (Docker + dossier local) et installation S3 (Cellar/Clever Cloud, Scaleway, MinIO, R2…).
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

> 📖 **Guide détaillé pas à pas** : [Wiki — Installation classique](https://github.com/boris22100/galaxie/wiki/Installation-classique).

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
      - "127.0.0.1:8010:8010" # port par défaut de Galaxie (GALAXIE_PORT)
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

Au premier écran, créez votre **compte administrateur** : l'initialisation est verrouillée dès qu'un compte existe. Pour la protéger dès le départ, définissez `GALAXIE_SETUP_SECRET` avant le premier lancement (voir tableau des variables ci-dessous).

---

## 📦 Télécharger les clients natifs (Desktop & Android)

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

> 📖 **Guide détaillé pas à pas** : [Wiki — Installation S3](https://github.com/boris22100/galaxie/wiki/Installation-S3) (Cellar/Clever Cloud, Scaleway, MinIO, Cloudflare R2…).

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

> **Note S3** : au démarrage, Galaxie vérifie l'accessibilité du bucket et logue un diagnostic clair (bucket introuvable, identifiants refusés…). En mode S3, le watcher local est automatiquement désactivé (`GALAXIE_WATCH` inutile). La sauvegarde manuelle `GET /api/v1/admin/backup` téléverse également une copie du snapshot vers `backups/` quand S3 est actif. Depuis la v1.6.0, les fichiers audio peuvent aussi être téléversés depuis l'interface (Paramètres › Maintenance) vers le bucket — ou vers `GALAXIE_MUSIC_DIR` en mode local (`POST /api/v1/admin/upload`, admin uniquement, 512 Mo max par fichier).

### Autres variables d'environnement

| Variable | Défaut | Description |
| :--- | :--- | :--- |
| `GALAXIE_PORT` | `8010` | Port d'écoute HTTP du serveur. |
| `GALAXIE_DATA_DIR` | `./data` | Dossier des données locales (base SQLite, pochettes, caches). |
| `GALAXIE_MUSIC_DIR` | `./music` | Dossier de la bibliothèque musicale (mode local). |
| `GALAXIE_SCAN_INTERVAL` | `1h` | Fréquence du scan incrémental planifié (durée Go ; `0`/`off` = désactivé). |
| `GALAXIE_SETUP_SECRET` | — | Si définie, la création du premier compte admin exige l'en-tête `X-Setup-Secret` avec cette valeur (protection du setup sur un serveur public). |
| `GALAXIE_ONLINE_METADATA` | `1` | Mettre `0` pour désactiver tous les appels aux services publics (Deezer, MusicBrainz, Cover Art Archive, LRCLIB) — serveur 100 % hors ligne. |
| `GALAXIE_TRUST_PROXY` | `0` | Mettre `1` derrière un reverse proxy : `X-Forwarded-For` n'est lu que depuis les CIDR listés dans `GALAXIE_TRUSTED_PROXIES` (rate limit par IP réelle + par utilisateur). |
| `GALAXIE_TRUSTED_PROXIES` | — | Liste CIDR des proxys de confiance (ex. `10.0.0.0/8,172.16.0.0/12`), utilisée si `GALAXIE_TRUST_PROXY=1`. |
| `GALAXIE_MAX_TRANSCODES` | `4` | Plafond global de transcodages ffmpeg simultanés (borné 1–8). |
| `GALAXIE_TRANSCODE_CACHE_MB` | `2048` | Taille du cache LRU de transcodage en Mo. |
| `GALAXIE_CORS_ORIGINS` | — | Origines supplémentaires autorisées en CORS (séparées par des virgules), en complément de la liste blanche intégrée. |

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
