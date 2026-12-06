# Galaxie

Serveur et lecteur musical auto-hébergé en un seul conteneur Docker (Go + SQLite + Three.js).

## Fonctionnalités

* **Navigation 3D** : globe d'albums interactif (souris & tactile) et vues en système solaire (genres, artistes, playlists).
* **Lecteur complet** : pochette CD rotative, barre de progression, favoris, playlists, historique d'écoute et statistiques.
* **Formats & Pochettes** : lecture directe HTTP Range, extraction automatique des tags et pochettes via `ffprobe`/`ffmpeg`.
* **Thèmes** : BoWiz, Sombre et Clair.
* **Multi-architecture** : images Docker `linux/amd64` et `linux/arm64`.

## Déploiement Docker

    cp docker-compose.example.yml docker-compose.yml
    docker compose up -d

L'interface est accessible sur `[http://127.0.0.1:8010](http://127.0.0.1:8010)`.
