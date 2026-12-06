# 🪐 Galaxie — Ton univers musical

[![Release](https://img.shields.io/github/v/release/boris22100/galaxie?style=flat-square&color=2dd4bf)](https://github.com/boris22100/galaxie/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/boris22100/galaxie/ci-release.yml?style=flat-square&label=CI%20%26%20Docker)](https://github.com/boris22100/galaxie/actions)
[![GHCR](https://img.shields.io/badge/ghcr.io-boris22100%2Fgalaxie-0b222a?style=flat-square&logo=docker)](https://github.com/boris22100/galaxie/pkgs/container/galaxie)

**Galaxie** est un serveur et lecteur musical auto-hébergé, léger et minimaliste, pensé pour naviguer dans sa bibliothèque audio en 3D : un **Globe** interactif d'albums qui se déploie en **Système Solaire** pour explorer les artistes et les pistes.

---

## ✨ Fonctionnalités

* **Navigation 3D (Three.js)** : Globe interactif à pochettes rondes, infobulles au survol, vue Système Solaire par artiste/playlist, et 3 thèmes intégrés (*BoWiz*, *Sombre*, *Clair*).
* **Lecteur audiophile** : Direct Play (`FLAC`, `MP3`, `Opus`, `Ogg`, `M4A`, `WAV`, `AAC`, `ALAC`) + **transcodage FFmpeg à la volée** (Opus 256k / Mobile 128k et formats `.dsf`, `.wma`, `.ape`, `.aiff`) avec **support du seek** (`?start=`).
* **Égaliseur & Paroles** : égaliseur 5 bandes (Web Audio API) avec préréglages sauvegardés par appareil, **paroles synchronisées** (fichiers `.lrc` locaux + fallback [LRCLIB.net](https://lrclib.net)), préchargement de la piste suivante, shuffle, repeat et file d'attente.
* **PWA & Contrôles natifs** : application web installable (Service Worker + cache pochettes) et intégration **Media Session API** (écran verrouillé, casque, Bluetooth voiture).
* **Indexation intelligente (NAS / Local)** : scan incrémental ultra-rapide et planifié, récupération automatique des **portraits d'artistes** (Deezer) et des **pochettes manquantes** (Deezer + MusicBrainz / Cover Art Archive), édition manuelle durable des albums et pochettes (admin).
* **Multi-utilisateurs & Sécurité** : authentification `PBKDF2-SHA256`, sessions `HttpOnly` à renouvellement glissant + **Bearer Token** (prêt pour les clients natifs), liste et révocation des sessions actives, rate-limiting sur le login, CORS par liste blanche, en-têtes CSP/sécurité, protection anti-SSRF/XSS, et isolation complète des favoris, playlists et historiques d'écoute par utilisateur.

---

## 🚀 Déploiement Docker (recommandé)

L'image est publiée en multi-architecture (`linux/amd64` et `linux/arm64`) sur GitHub Container Registry et tourne en utilisateur non-root (`UID 1000`).

### 1. Préparer le dossier de données

```bash
mkdir -p ./data
sudo chown -R 1000:1000 ./data
```

### 2. Exemple de `docker-compose.yml`

```yaml
services:
  galaxie:
    image: ghcr.io/boris22100/galaxie:latest
    container_name: galaxie
    restart: unless-stopped
    ports:
      - "127.0.0.1:8010:8010"
    environment:
      - GALAXIE_PORT=8010
      - GALAXIE_DATA_DIR=/data
      - GALAXIE_MUSIC_DIR=/music
      - GALAXIE_SCAN_INTERVAL=1h
      - GALAXIE_TRUST_PROXY=1
    volumes:
      - ./data:/data
      - /chemin/vers/ta/musique:/music:ro
```

### 3. Lancer et mettre à jour

```bash
docker compose pull && docker compose up -d && docker image prune -f
```

Au premier lancement, ouvre `http://localhost:8010` (ou ton domaine derrière reverse proxy) pour créer le compte administrateur.

---

## ⚙️ Variables d'environnement

| Variable | Défaut | Description |
| :--- | :--- | :--- |
| `GALAXIE_PORT` | `8010` | Port d'écoute HTTP interne du serveur (modifiable librement) |
| `GALAXIE_DATA_DIR` | `./data` | Dossier de la base SQLite (`galaxie.db`) et du cache pochettes (`covers/`) |
| `GALAXIE_MUSIC_DIR` | `./music` | Dossier racine de la bibliothèque musicale (montable en lecture seule `:ro`) |
| `GALAXIE_SCAN_INTERVAL` | `1h` | Fréquence du scan incrémental automatique (`30m`, `1h`, `6h`, ou `0` pour désactiver) |
| `GALAXIE_TRUST_PROXY` | *(vide)* | Mettre à `1` derrière un reverse proxy (Traefik/Nginx/Pangolin) pour le rate-limit sur l'IP réelle (`X-Forwarded-For`) |
| `GALAXIE_CORS_ORIGINS` | `tauri://localhost,[http://tauri.localhost](http://tauri.localhost),capacitor://localhost` | Liste blanche des origines CORS autorisées (séparées par des virgules) |
| `GALAXIE_AUTH_DISABLED` | *(vide)* | Mettre à `1` pour désactiver l'authentification (réseau local strict uniquement) |

---

## ⌨️ Raccourcis clavier

| Touche | Action |
| :--- | :--- |
| `Espace` | Lecture / Pause (lance une lecture aléatoire si aucune piste n'est chargée) |
| `/` ou `Ctrl + K` | Ouvrir la recherche instantanée |
| `←` / `→` | Reculer / Avancer de 10 secondes |
| `Shift + ←` / `Shift + →` | Piste précédente / suivante |

---

## 🛠️ Stack technique

* **Backend** : Go 1.27 (binaire unique avec frontend embarqué via `embed.FS`), SQLite (mode WAL, `modernc.org/sqlite`), FFmpeg / FFprobe.
* **Frontend** : Vite, TypeScript (`strict`), Three.js (chunk dédié), Web Audio API, PWA.
* **CI/CD** : GitHub Actions (`gofmt`, `go mod verify`, `go vet`, tests Go, `tsc --noEmit`, Gitleaks, Trivy bloquant, build Docker multi-arch GHCR, releases automatiques).

---

## 🗺️ Feuille de route

* **v0.4.0** : Applications Desktop & Mobile natives (**Tauri v2**) avec connexion au serveur distant par Bearer Token et raccourcis globaux.
* **Futur** : Connecteurs de bibliothèques externes (OpenSubsonic / Jellyfin).

## Applications natives (Desktop & Android)

Les clients natifs **Tauri v2** sont disponibles dans les [GitHub Releases](https://github.com/boris22100/galaxie/releases/latest) :

* **Windows** : installateur `.exe` (NSIS) ou `.msi`
* **Linux** : `.AppImage` ou `.deb`
* **Android** : `.apk` signé (`aarch64`)

> **Version minimale du serveur :** `v0.3.8` ou supérieure (requise pour la gestion CORS avec `crossOrigin="anonymous"` sur le flux audio Web Audio API).
