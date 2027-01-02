# Documentation API — Galaxie (`v1`)

Toutes les routes `/api/v1/*` nécessitent une authentification (cookie de session `HttpOnly` ou en-tête `Authorization: Bearer <token>`), sauf les routes explicitement marquées **Public**.  
Les routes `/api/v1/admin/*` et `/api/v1/auth/users*` nécessitent le rôle `admin`.

---

## Santé & Monitoring

| Méthode | Endpoint | Accès | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/healthz` | **Public** | État du serveur, version et ping SQLite (`200 OK` ou `503`). |

---

## Authentification & Sessions

| Méthode | Endpoint | Accès | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/auth/status` | **Public** | Indique si l'instance est initialisée et retourne l'utilisateur courant. |
| `GET` | `/api/v1/auth/artwork-token` | Utilisateur | Retourne un jeton signé HMAC (dérivé d'un secret serveur, valable 7 jours) à ajouter aux URLs de pochettes (`/api/v1/covers/{hash}?e=…&k=…`). Utile aux clients dont le lecteur système (ex. Android Auto) télécharge lui-même les images sans partager le cookie de session. Valable uniquement pour les pochettes, jamais pour les autres routes. |
| `POST` | `/api/v1/auth/setup` | **Public** | Crée le premier compte administrateur (si aucun utilisateur n'existe). |
| `POST` | `/api/v1/auth/login` | **Public** | Authentification (`username`, `password`) avec rate-limit par IP. |
| `POST` | `/api/v1/auth/logout` | **Public** | Révoque la session courante et supprime le cookie. |
| `GET` | `/api/v1/auth/sessions` | Utilisateur | Liste les sessions actives de l'utilisateur. |
| `DELETE` | `/api/v1/auth/sessions` | Utilisateur | Révoque toutes les autres sessions de l'utilisateur. |
| `DELETE` | `/api/v1/auth/sessions/{hash}` | Utilisateur | Révoque une session précise. |
| `GET` | `/api/v1/auth/users` | **Admin** | Liste tous les utilisateurs. |
| `POST` | `/api/v1/auth/users` | **Admin** | Crée un utilisateur (`username`, `password`, `role`). |
| `DELETE` | `/api/v1/auth/users/{id}` | **Admin** | Supprime un utilisateur. |

---

## Bibliothèque & Streaming

| Méthode | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/globe` | Liste des albums pour la scène 3D. |
| `GET` | `/api/v1/covers/{hash}` | Image de pochette (JPEG, mise en cache). |
| `GET` | `/api/v1/albums/{id}` | Détails et pistes d'un album. |
| `GET` | `/api/v1/tracks` | Liste complète des pistes. |
| `GET` | `/api/v1/tracks/random` | Sélection aléatoire de pistes. |
| `GET` | `/api/v1/tracks/{id}` | Détail d'une piste (mêmes champs que la liste). |
| `GET` | `/api/v1/tracks/{id}/lyrics` | Paroles synchronisées (LRC) ou texte brut. |
| `POST` | `/api/v1/tracks/{id}/favorite` | Bascule le statut favori d'une piste. |
| `POST` | `/api/v1/tracks/{id}/play` | Enregistre une écoute (stats + scrobbling). |
| `GET` | `/api/v1/stream/{id}` | Flux audio (supporte `Range`, transcodage optionnel `?quality=&start=`). |
| `GET` | `/api/v1/artists` | Liste des artistes. |
| `GET` | `/api/v1/artists/{id}/albums` | Albums d'un artiste. |
| `GET` | `/api/v1/genres` | Liste des genres. |
| `GET` | `/api/v1/genres/{name}/albums` | Albums d'un genre. |
| `GET` | `/api/v1/years` | Liste des années. |
| `GET` | `/api/v1/years/{year}/albums` | Albums d'une année. |
| `GET` | `/api/v1/favorites` | Pistes favorites de l'utilisateur. |
| `GET` | `/api/v1/recent` | Pistes récemment écoutées. |
| `GET` | `/api/v1/search?q=` | Recherche plein texte (artistes, albums, pistes). |
| `GET` | `/api/v1/stats` | Statistiques d'écoute personnelles. |

---

## Playlists & Playlists intelligentes

| Méthode | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/playlists` | Liste des playlists de l'utilisateur. |
| `POST` | `/api/v1/playlists` | Crée une playlist. |
| `GET` | `/api/v1/playlists/{id}` | Pistes d'une playlist. |
| `PUT` | `/api/v1/playlists/{id}` | Renomme une playlist. |
| `DELETE` | `/api/v1/playlists/{id}` | Supprime une playlist. |
| `POST` | `/api/v1/playlists/{id}/duplicate` | Duplique une playlist. |
| `PUT` | `/api/v1/playlists/{id}/reorder` | Réordonne les pistes d'une playlist. |
| `POST` | `/api/v1/playlists/{id}/tracks` | Ajoute une piste à une playlist. |
| `DELETE` | `/api/v1/playlists/{id}/tracks/{trackId}` | Retire une piste d'une playlist. |
| `GET` | `/api/v1/playlists/{id}/export` | Exporte une playlist au format M3U8. |
| `POST` | `/api/v1/playlists/import` | Importe une playlist M3U/M3U8. |
| `GET` | `/api/v1/smart-playlists` | Liste des playlists intelligentes. |
| `GET` | `/api/v1/smart-playlists/{key}` | Pistes d'une playlist intelligente. |

---

## Scrobbling (ListenBrainz / Maloja)

| Méthode | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/scrobble/settings` | Configuration de scrobbling de l'utilisateur. |
| `PUT` | `/api/v1/scrobble/settings` | Met à jour le fournisseur, l'endpoint, le token et l'activation. |

---

## Partages externes

| Méthode | Endpoint | Accès | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/shares` | Utilisateur | Liste les liens de partage actifs de l'utilisateur. |
| `POST` | `/api/v1/shares` | Utilisateur | Crée un lien public (`kind`: `album`\|`playlist`, `target_id`, `expires_in_hours`). |
| `DELETE` | `/api/v1/shares/{token}` | Utilisateur | Révoque un lien de partage. |
| `GET` | `/share/{token}` | **Public** | Page lecteur web autonome du partage. |
| `GET` | `/share/player.js` | **Public** | Script du lecteur public. |
| `GET` | `/api/v1/public/shares/{token}` | **Public** | Métadonnées et pistes du partage. |
| `GET` | `/api/v1/public/shares/{token}/stream/{trackId}` | **Public** | Stream audio d'une piste partagée. |
| `GET` | `/api/v1/public/shares/{token}/cover/{hash}` | **Public** | Pochette associée au partage. |

---

## Administration

| Méthode | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/admin/scan` | Déclenche un scan de la bibliothèque. |
| `GET` | `/api/v1/admin/scan/status` | État courant du scan. |
| `GET` | `/api/v1/admin/scan/events` | Flux SSE temps réel de progression du scan. |
| `PUT` | `/api/v1/admin/albums/{id}` | Édite les métadonnées d'un album. |
| `POST` | `/api/v1/admin/albums/{id}/cover` | Remplace la pochette d'un album. |
| `PUT` | `/api/v1/admin/tracks/{id}` | Édite les métadonnées d'une piste. |
| `POST` | `/api/v1/admin/cleanup-orphans` | Supprime les albums/artistes/pochettes orphelins. |
| `GET` | `/api/v1/admin/backup` | Télécharge un snapshot SQLite cohérent (`VACUUM INTO`) de `galaxie.db`. En S3, en dépose aussi une copie dans `backups/`. |
| `POST` | `/api/v1/admin/upload` | Téléverse un fichier audio vers la bibliothèque (S3 ou disque local). Multipart : champ `file` (un fichier par requête, 512 Mo max) + champ `path` optionnel (dossier ou chemin relatif, ex. `Artiste/Album/`). Extension audio obligatoire ; admin uniquement. |
| `POST` | `/api/v1/admin/purge-cache` | Purge les caches temporaires/transcodage et tronque le WAL SQLite. |
