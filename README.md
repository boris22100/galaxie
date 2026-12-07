# 🪐 Galaxie — Ton univers musical

[![Release](https://img.shields.io/github/v/release/boris22100/galaxie?style=flat-square&color=2dd4bf)](https://github.com/boris22100/galaxie/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/boris22100/galaxie/ci-release.yml?style=flat-square&label=CI%20%26%20Docker)](https://github.com/boris22100/galaxie/actions)
[![GHCR](https://img.shields.io/badge/ghcr.io-boris22100%2Fgalaxie-0b222a?style=flat-square&logo=docker)](https://github.com/boris22100/galaxie/pkgs/container/galaxie)

**Galaxie** est un serveur et lecteur musical auto-hébergé, léger et minimaliste, pensé pour naviguer dans sa bibliothèque audio en 3D : un **Globe** interactif d'albums qui se déploie en **Système Solaire** pour explorer les artistes, les genres, les années et les playlists.

---

## ✨ Fonctionnalités

- **Navigation 3D (Three.js)** : Globe interactif à pochettes rondes, infobulles au survol, vue Système Solaire par artiste ou playlist, et 3 thèmes intégrés (*BoWiz*, *Sombre*, *Clair*).
- **Lecteur audiophile** : Direct Play (`FLAC`, `MP3`, `Opus`, `Ogg`, `M4A`, `WAV`, `AAC`, `ALAC`) + **transcodage FFmpeg à la volée** (Opus 256k / Mobile 128k et formats `.dsf`, `.wma`, `.ape`, `.aiff`) avec **support du seek** (`?start=`), chronomètre temps écoulé / restant, ReplayGain (piste / album + préampli) et fondu enchaîné (crossfade).
- **Raccourcis clavier & Navigation rapide** : `Espace` (lecture/pause), `←` / `→` (±10 s), `Shift+←` / `Shift+→` (piste précédente/suivante), `M` (muet), `L` (paroles), `Q` (file d'attente), `/` (recherche), `Échap` (fermer modales/panneaux).
- **Recherche filtrée & Édition** : recherche instantanée par artiste, album ou titre avec filtres `Tout`, `Hi-Res`, `FLAC`, `OPUS` et `MP3` ; édition du titre et de l'artiste des pistes (`✎`) et nettoyage des artistes/albums orphelins.
- **Playlists, Statistiques & Scrobbling** : playlists manuelles (création, renommage, duplication, réordonnancement `↑`, export `.M3U8`) et playlists dynamiques, statistiques d'écoute, minuteur de veille et scrobbling serveur (ListenBrainz / Maloja).
- **Égaliseur & Paroles** : égaliseur 5 bandes (Web Audio API) avec préréglages sauvegardés par appareil, **paroles synchronisées** (fichiers `.lrc` locaux + fallback [LRCLIB.net](https://lrclib.net)), préchargement de la piste suivante, shuffle, repeat et file d'attente.
- **PWA, Hors-ligne & Contrôles natifs** : application web installable (Service Worker `v0.7.4` + cache audio/pochettes hors-ligne, estimation de stockage et file de synchronisation), client desktop Tauri et intégration **Media Session API**.
- **Indexation intelligente (NAS / Local)** : scan incrémental ultra-rapide et planifié, récupération automatique des **portraits d'artistes** (Deezer) et des **pochettes manquantes** (Deezer + MusicBrainz / Cover Art Archive), édition manuelle durable des albums et pochettes (admin).
- **Multi-utilisateurs & Sécurité** : authentification `PBKDF2-SHA256`, sessions `HttpOnly` à renouvellement glissant + **Bearer Token**, liste et révocation des sessions actives, rate-limiting sur le login, CORS par liste blanche, en-têtes CSP/sécurité, protection anti-SSRF/XSS, et isolation des favoris, playlists et historiques par utilisateur.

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

## 🛠️ Développement local

- **Backend (Go)** : `cd server && go test ./...`
- **Frontend (TypeScript / Vite)** : `cd web && npm ci && npx tsc --noEmit && npm run build`
- **Documentation des changements** : voir [CHANGELOG.md](CHANGELOG.md).
