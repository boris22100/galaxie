# Changelog

Toutes les évolutions notables de **Galaxie** sont consignées dans ce fichier.

---

## [1.6.4] - 2027-01-02

### Android Auto : file d'album complète → boutons suivant/précédent

- **Cause** : quand une lecture est lancée depuis la navigation Android Auto, Auto n'envoie qu'un **seul titre** à l'app. La file de lecture se réduisait donc à une piste : Auto masquait le bouton « suivant » (et le « précédent » ne servait qu'à relancer le titre).
- **Correction** : le service reconstruit désormais la **file de l'album complet** (titre cliqué en premier, puis le reste de l'album dans l'ordre) exactement comme l'app avec sa fonction `playList()` — les boutons précédent/suivant naviguent dans tout l'album.
- **Serveur** : nouvelle route `GET /api/v1/tracks/{id}` (détail d'une piste, mêmes champs que la liste) pour retrouver l'album d'un titre, + test dédié.
- La charte graphique de l'app reste impossible à appliquer **dans** Auto : l'interface d'Auto est imposée par Google (aucune app tierce ne peut y dessiner la sienne). Galaxie alimente Auto en données : titre, artiste, album, sous-titre Hi-Res, pochettes.

## [1.6.3] - 2026-12-27

### Pochettes d'albums sur tous les écrans (app + Android Auto)

- **Serveur** : les listes de genres, d'années et de playlists renvoient désormais une `cover_hash` représentative (première album du genre / de l'année, premier morceau de la playlist). L'API d'artistes exposait déjà `image_hash`.
- **App Android** : les écrans Artistes, Genres, Années et Playlists affichent maintenant une vignette (image d'artiste ou pochette) au lieu d'une simple ligne de texte. La **recherche** montre désormais aussi les albums trouvés, avec leurs pochettes, au-dessus des titres.
- **Android Auto** : les nœuds Artistes, Genres et Playlists exposent une pochette dans l'arborescence Auto (les Albums et tous les titres l'avaient déjà).
- Rappel : l'interface de lecture affichée **dans** Android Auto est celle imposée par Google — l'app ne peut pas y dessiner son propre lecteur. Galaxie fournit à Auto toutes ses métadonnées (titre, artiste, album, specs Hi-Res en sous-titre, pochette).

## [1.6.2] - 2026-12-27

### Mention Hi-Res partout (critères : 24 bits ou > 48 kHz)

- **Android Auto** : chaque titre expose désormais ses spécifications audio en sous-titre (ex. « HI-RES · FLAC · 24-bit · 96 kHz »), affichées sous le titre dans l'interface Auto.
- **App Android** : badge/mention Hi-Res dans les listes de titres, dans la pilule de lecture compacte et dans le lecteur déplié. Les formats non Hi-Res affichent simplement « FLAC · 16-bit · 44.1 kHz ».
- **Web** : badge HI-RES ajouté dans les listes de titres (album, recherche, file d'attente) en plus de la barre « En lecture » qui l'avait déjà. Le calcul du badge est factorisé (`isHiResTrack`, mêmes critères que la playlist intelligente « Hi-Res Audio » du serveur).
- Aucun changement serveur : l'API renvoyait déjà `sample_rate` et `bit_depth` sur toutes les routes de titres.

## [1.6.1] - 2026-12-27

### Serveur
- **Pochettes accessibles dans Android Auto** : les clients peuvent obtenir un jeton signé HMAC via `GET /api/v1/auth/artwork-token` (authentifié) et l'ajouter aux URLs de pochettes (`/api/v1/covers/{hash}?e=…&k=…`). Android Auto télécharge en effet les pochettes avec son propre client HTTP, sans le cookie de session — elles renvoyaient donc 401. Le jeton est dérivé d'un secret serveur (32 octets, table `app_secrets`, migration v4), valable 7 jours, accepté **uniquement** sur les pochettes (jamais pour le reste de l'API), avec vérification en temps constant.

### Android
- **URL de pochettes signées** : l'app récupère le jeton à la connexion puis le rafraîchit automatiquement avant expiration, et signe chaque URL de pochette. Les pochettes d'albums apparaissent désormais dans Android Auto.

## [1.6.0] - 2026-12-25

### Serveur
- **Upload de fichiers audio depuis l'interface** : nouvelle route admin `POST /api/v1/admin/upload` (multipart, un fichier par requête, 512 Mo max, extension audio obligatoire). En S3, le fichier part vers le bucket (préfixe bibliothèque) ; en local, il est écrit sous `GALAXIE_MUSIC_DIR`. Chemin de destination sanitisé (traversée impossible, extension contrôlée, dossier parent résolu contre les symlinks).
- **ReadTimeout porté à 5 min** pour laisser passer un gros upload sur lien lent (les en-têtes restent plafonnés à 10 s contre le slowloris ; le corps reste plafonné à 512 Mo).

### Web
- **Section « Ajouter des fichiers à la bibliothèque »** dans Paramètres › Maintenance (admin) : sélection multiple de fichiers, dossier de destination optionnel, téléversement séquentiel avec progression, puis lancement automatique du scan.

## [1.5.2] - 2026-12-25

### Serveur
- **Sauvegarde automatique SQLite → S3** : quand un stockage S3 est configuré, Galaxie téléverse désormais un snapshot régulier de la base dans `backups/` du bucket (par défaut toutes les 24 h + une copie au démarrage), avec rétention (`GALAXIE_BACKUP_RETENTION`, défaut 7). Variables : `GALAXIE_BACKUP_S3`, `GALAXIE_BACKUP_INTERVAL`, `GALAXIE_BACKUP_RETENTION`. La sauvegarde manuelle `GET /api/v1/admin/backup` téléverse aussi une copie vers S3 (best effort) en plus du téléchargement local.
- **Diagnostic S3 au démarrage** : vérification de l'accessibilité du bucket à l'init avec un message clair (bucket inexistant, identifiants refusés) au lieu d'une erreur brute au premier scan. Non bloquant (un souci réseau passager n'empêche pas le boot).
- **URL présignées configurables** : `GALAXIE_S3_PRESIGN_SCAN` (défaut `10m`) et `GALAXIE_S3_PRESIGN_TRANSCODE` (défaut `15m`), durées Go plafonnées à 7 jours.

## [1.5.1] - 2026-12-26

### Android
- **Carte de partage (Instagram/Facebook/Plus) — badge Galaxie recentré** : le logo de l'application (rendu en tuile arrondie) et le titre « GALAXIE » forment désormais un ensemble centré horizontalement au-dessus de la carte, au lieu d'un texte collé à gauche.

## [1.5.0] - 2026-12-26

### Desktop (Tauri v2 — Windows & Linux)
- **Instance unique** : un second lancement de Galaxie ramène la fenêtre existante au premier plan au lieu d'ouvrir une deuxième instance.
- **Position/taille de fenêtre mémorisées** entre les sessions (plugin window-state, sauvegarde aussi au passage en tray).
- **Suppression du flash blanc au démarrage** (fond de fenêtre assorti au thème).
- **Raccourcis clavier in-app** : `Espace` lecture/pause, `Ctrl+K` / `Ctrl+F` recherche, `Ctrl+→` / `Ctrl+←` piste suivante/précédente.
- **Réglage « Fermer »** : réduire au tray (défaut) ou quitter vraiment — Paramètres › Bureau.
- **Démarrage automatique avec la session** (toggle dans Paramètres › Bureau).
- **SMTC Windows** (System Media Transport Controls) : Galaxie apparaît dans l'overlay média de Windows avec titre, artiste, album, **pochette** et boutons lecture/pause/précédent/suivant fonctionnels.
- **WASAPI Exclusif — résilience** : le thread audio signale la perte du périphérique (veille, casque débranché, changement de config) et la dernière lecture est relancée automatiquement à la reprise (+ commande de relance manuelle).
- **Tray Linux tolérant** : l'absence d'appindicator (GNOME sans extension) ne bloque plus le démarrage, message informatif en console.
- **Vérification de mise à jour** intégrée (Paramètres › Bureau) : compare la version installée à la dernière release GitHub.
- **Deep link `galaxie://`** : `galaxie://server?url=https://...` pré-remplit et configure l'URL du serveur au premier lancement.

### Android
- Version d'affichage des Paramètres synchronisée (v1.5.0).

---

## [1.4.4] - 2026-12-26

### Android
- **Globe 3D — 4 styles au choix dans Paramètres** (section « GLOBE 3D ») :
  - **Classique** : sphère d'origine, rotation constante, sans décor ;
  - **Spirale galactique** : albums répartis en 3 bras spiraux avec bulbe central, disque incliné et **rotation différentielle** (le centre tourne plus vite que les bords, comme une vraie galaxie) ;
  - **Spatial** (défaut) : sphère + nébuleuse + étoiles scintillantes en parallaxe (1.4.3) ;
  - **Organique** : rotation « respirante » (vitesse sinusoïdale), micro-flottement apesanteur de chaque pochette et halo lumineux sur les pochettes au premier plan.
- **Parallaxe gyroscopique** (interrupteur, désactivé par défaut) : le globe réagit subtilement à l'inclinaison du téléphone (accéléromètre, filtrage passe-bas, aucun impact batterie notable — capteur échantillonné en mode jeu et désenregistré hors écran).
- Corrigé : version affichée dans Paramètres (restée à v1.3.11).

---

## [1.4.3] - 2026-12-26

### Android
- **Globe 3D — ambiance spatiale** :
  - Nébuleuse discrète en fond (halo radial aux couleurs de la palette, contre-glow secondaire) ;
  - Champ de 110 étoiles scintillantes en 3 couches de parallaxe — elles glissent doucement quand on fait tourner le globe, ~22 % teintées de la couleur d'accent ;
  - Pochettes lointaines plus estompées et légèrement réduites → sensation de profondeur cosmique.

---

## [1.4.2] - 2026-12-26

### Android
- **Retrait de la pastille de contrôle du globe** (pause/reprise + curseur de vitesse introduite en 1.4.1). Retour à la rotation douce automatique après 1,5 s d'inactivité. Le geste unifié (drag avec inertie, tap, pinch-zoom) est conservé.

---

## [1.4.1] - 2026-12-26

### Android
- **R8/ProGuard activé** (minification + shrink des ressources en release) avec règles de garde-fous (coroutines, OkHttp, Guava, Media3) — APK/AAB plus légers.
- **Globe 3D repensé** : geste unifié — tap = ouverture d'un album, glisser = le globe suit le doigt avec inertie au relâchement, deux doigts = zoom.
- **Rotation contrôlable** : bouton pause/reprise et curseur de vitesse (0,25x → 3x) sur le globe, réglages persistés entre les sessions.
- **Corrigé : écran « Années » vide** — la réponse du serveur (`{"years": [...], "decades": [...]}`) était parsée comme un tableau JSON brut ; la liste des années s'affiche désormais correctement.

---

## [1.4.0] - 2026-12-25

### Sécurité (Android)
- **Sauvegardes désactivées** (`android:allowBackup="false"`) : le cookie de session n'est plus extractible via sauvegarde cloud, `adb backup` ou transfert d'appareil à appareil (Android 12+).
- **Avertissement HTTP en clair** : l'écran de connexion affiche un avertissement dès que l'URL du serveur commence par `http://` (cookie de session transitant en clair). Le trafic HTTPS reste inchangé.

### CI
- **Épinglage par SHA** des deux dernières actions restées sur tag flottant dans le workflow Android (`gradle/actions/setup-gradle@v4`, `actions/upload-artifact@v4`) — désormais 100 % des actions sont épinglées par SHA.
- Suppression du déclencheur résiduel sur la branche `feat/android-native-1.2.0` (workflow Android limité aux tags et déclenchement manuel).

## [1.3.11] - 2026-12-23

### Ajouté
- **Carte de partage façon Tidal** (Android/Web) : Story générée depuis la pochette d'album, partageable directement.

### Corrigé
- Défilement inversé du globe 3D Android (geste de rotation).

## [1.3.10] - 2026-12-19

### Ajouté
- **Moteur de lecture WASAPI Exclusive (Windows)** : lecture en exclusivité matérielle avec sonde de support, listage des points de terminaison audio et réglages dédiés dans l'interface Windows (lecture/pause/arrêt contrôlés depuis le client).

## [1.3.9] - 2026-12-19

### Ajouté
- **Sonde WASAPI Exclusive + listage des endpoints audio** côté desktop Windows (détection du support par périphérique).

### Corrigé
- Imports/features WASAPI pour la compilation Windows 0.58 et le build Linux.

## [1.3.8] - 2026-12-19

### Corrigé
- **MediaController reconnecté en arrière-plan** : les clics sur les pistes ne deviennent plus inopérants après un passage en arrière-plan de l'application Android.

## [1.3.7] - 2026-12-19

### Ajouté
- **Application Android native (Kotlin, Jetpack Compose, Media3)** :
  - **Android Auto natif** (`MediaLibraryService`) : navigation complète en voiture (Albums, Artistes, Genres, Playlists, Playlists intelligentes, Favoris, Écoutés récemment, Aléatoire) et pochettes authentifiées sur la notification, l'écran de verrouillage et l'écran voiture.
  - **Globe 3D tactile natif** : sphère de Fibonacci interactive avec rotation au doigt, pinch-to-zoom sur toute la surface et bascule vers la vue Grille.
  - **Lecteur audio façon Web** : barre flottante en pilule dépliable en carte complète (pochette tournante, compteur écoulé/restant, barre de progression, favori, aléatoire, répéter, file d'attente).
  - **Paramètres complets** : choix du thème (`BoWiz`, `Clever`, `Sombre`, `Clair`), qualité de streaming, minuteur de veille (Sleep Timer), gestion du cache audio local Media3 (512 Mo) et déclenchement du scan serveur.
  - **Distribution APK autonome** via GitHub Releases.

### Modifié
- Envoi automatique de l'en-tête `Origin` sur les requêtes mutantes (`POST`/`PUT`/`DELETE`) depuis l'application Android pour respecter la protection CSRF du serveur.

### Supprimé
- Retrait complet du **scrobbling** (ListenBrainz / Maloja) côté serveur Go, base de données et interface Web.
- Retrait de l'onglet **Paroles** dans le lecteur Android.

## [1.0.0] - 2026-12-08

Première version stable de **Galaxie** pour l'auto-hébergement musical.

### Points clés de la 1.0.0
- **Serveur & Base de données** : API REST Go (`modernc.org/sqlite`), schéma versionné par `PRAGMA user_version` (avec migration propre depuis les schémas `0.9.x` et suppression des colonnes legacy de `tracks`), indexation incrémentale et *watch folder*.
- **Sécurité & Déploiement** : timeouts HTTP et `ffmpeg`, validation stricte des hash de pochettes, en-têtes de sécurité (`Permissions-Policy`), image Docker durcie (`alpine:3.21`, `read_only`, `cap_drop`) et workflows multi-arch (`amd64` / `arm64`).
- **Clients & Qualité** : interface Web / PWA offline, applications Desktop (Tauri) et Android, tests unitaires Go et suite de non-régression E2E Playwright exécutée en CI.

---

## [0.9.6] - 2026-12-08

### Base de données & Migrations
- **Migrations versionnées (`PRAGMA user_version`)** : remplacement des `ALTER TABLE` silencieux par un moteur de migrations numérotées et transactionnelles (`server/internal/db/db.go`).
- **Nettoyage du schéma legacy** : suppression des colonnes obsolètes `tracks.is_favorite`, `tracks.play_count` et `tracks.last_played_at` (remplacées par `user_favorites` et `user_plays`) via la migration v2, avec préservation des données existantes.
- **Tests d'upgrade SQLite** : ajout de `TestUpgradeFromLegacy095` validant la migration d'une base `0.9.5` vers le schéma v2.

### Ajouté
- **Tests E2E Playwright (`e2e/`)** : suite end-to-end couvrant `/healthz`, assets PWA/offline, authentification + persistance de session, recherche, playlists et partages publics.

---

## [0.9.5] - 2026-12-08

### Sécurité & Durcissement
- **Serveur HTTP** : passage sur `http.Server` avec `ReadHeaderTimeout` (10s) et `IdleTimeout` (120s) pour prévenir les connexions lentes sans interrompre le streaming.
- **Pochettes & FFmpeg** : validation stricte `isValidCoverHash` sur `/api/v1/covers/{hash}` et les partages publics, et ajout d'un timeout de 15s (`exec.CommandContext`) sur le redimensionnement d'image lors de l'upload.
- **En-têtes HTTP** : ajout de `Permissions-Policy: camera=(), microphone=(), geolocation=()`.
- **Docker** : image finale figée sur `alpine:3.21` et exemple Compose durci (`read_only`, `cap_drop: ALL`, `no-new-privileges:true`, `tmpfs: /tmp`).

### Ajouté
- **Tests unitaires** : validation de `isValidCoverHash` et rejet des hashes malformés (`internal/api/v095_test.go`).

---

## [0.9.4] - 2026-12-08

### Ajouté
- **Tests unitaires API** : couverture des routes de navigation du catalogue (`/api/v1/globe`, `/api/v1/albums/{id}`, `/api/v1/artists`, `/api/v1/genres`, `/api/v1/years`, `/api/v1/tracks`, `/api/v1/stats`) dans `internal/api/v094_test.go`.

### Modifié
- **Architecture frontend modulaire** : extraction de `web/src/ui/queue.ts` (`openQueueViewPanel`) et `web/src/ui/search.ts` (`openSearchViewPanel`) hors de `web/src/main.ts`.

---

## [0.9.3] - 2026-12-08

### Ajouté
- **Tests unitaires API** : couverture de `/api/v1/search`, `/api/v1/favorites`, `/api/v1/recent` et `/api/v1/smart-playlists` (`internal/api/v093_test.go`).

### Modifié
- **Architecture frontend modulaire** : extraction de `web/src/audio/player.ts` (`getNextQueueIndex`, `playQueue`, `togglePlayPause`, `enqueueTracks`) hors de `web/src/main.ts`.

---

## [0.9.2] - 2026-12-08

### Ajouté
- **Tests unitaires** : couverture du watcher (`internal/scanner/watcher_test.go`) et du cycle playlists + helpers cache de transcodage (`internal/api/v092_test.go`).

### Modifié
- **Architecture frontend modulaire** : extraction de `audio/sleep.ts` (`SleepController`) et `engine/globe.ts` (`showGlobeScene`, `showOrbitSceneView`) hors de `web/src/main.ts`.
- **Docker Compose exemple** : documentation de `GALAXIE_WATCH`, des variables S3 commentées (`GALAXIE_STORAGE`, `GALAXIE_S3_*`) et du `healthcheck` sur `/healthz`.

---

## [0.9.1] - 2026-12-08

### Sécurité
- Mise à jour de `golang.org/x/crypto` (`v0.58.1-0.20261009181718-2f1f834330b2`) corrigeant `GO-2026-5932`.

### Ajouté
- **Tests unitaires Backend** : couverture de `/healthz`, `/api/v1/admin/backup`, `/api/v1/admin/purge-cache` (`internal/api/ops_test.go`) et du backend S3 (`internal/storage/s3_test.go`).
- **Documentation** : ajout des variables d'environnement S3 (`GALAXIE_STORAGE`, `GALAXIE_S3_*`), `GALAXIE_WATCH` et d'un exemple de `healthcheck` Docker dans `README.md`.

### Modifié
- **Architecture frontend modulaire** : poursuite du découpage de `web/src/main.ts` avec extraction de `ui/theme.ts`, `ui/stats.ts` et `audio/replaygain.ts`.

---

## [0.9.0] - 2026-12-08

### Ajouté
- **Stockage S3 compatible (`internal/storage/s3.go`)** : support natif des buckets S3 (Scaleway, OVH, MinIO, Cloudflare R2, Garage, AWS…) via `GALAXIE_STORAGE=s3` — scan incrémental par URL présignée, streaming `Range` natif et transcodage Opus à la volée.
- **Watch folder à chaud (`internal/scanner/watcher.go`)** : surveillance récursive `fsnotify` de `GALAXIE_MUSIC_DIR` avec debounce de 4 secondes (désactivable via `GALAXIE_WATCH=0`).
- **Healthcheck & Maintenance Admin (`internal/api/ops.go`)** :
  - `GET /healthz` public (statut serveur, version et ping SQLite).
  - `GET /api/v1/admin/backup` : téléchargement à chaud d'un snapshot SQLite cohérent (`VACUUM INTO`).
  - `POST /api/v1/admin/purge-cache` : purge des caches temporaires/transcodage + checkpoint WAL, avec boutons dédiés dans Paramètres.
- **Documentation API (`docs/API.md`)** : référence complète des endpoints REST v1.

### Modifié
- **Architecture frontend modulaire (`web/src/`)** : découpage de `main.ts` en modules dédiés (`types.ts`, `utils/format.ts`, `ui/toast.ts`, `ui/shares.ts`, `ui/sessions.ts`, `ui/scrobble.ts`, `ui/modals.ts`, `admin/users.ts`, `audio/offline.ts`, `audio/equalizer.ts`, `engine/textures.ts`, `native.ts`).

---

## [0.8.7] - 2026-12-08

### Corrigé
- **Mémoire rate-limit (`auth.go`)** : purge périodique (ticker 6 h + garde-fou > 1 000 entrées) des IPs expirées dans `loginRates`.
- **Nettoyage des partages expirés (`shares.go`, `auth.go`)** : suppression immédiate en base à la lecture d'un lien expiré + balayage automatique toutes les 6 h.

### Amélioré
- **Pool SQLite WAL (`db.go`)** : passage de `SetMaxOpenConns(1)` à `SetMaxOpenConns(8)` / `SetMaxIdleConns(4)` pour autoriser les lectures concurrentes (streams, API, SSE) pendant les scans.

---

## [0.8.6] - 2026-12-07

### Ajouté
- **Windows Taskbar Media Controls** : boutons natifs *Précédent / Lecture-Pause / Suivant* sous la miniature de la barre des tâches (`ITaskbarList3::ThumbBarAddButtons`) et affichage du titre en cours dans l'en-tête de fenêtre.
- **Android Background Audio & Lock-Screen Player** : demande runtime `POST_NOTIFICATIONS` (Android 13+), maintien de la WebView active en arrière-plan, `PARTIAL_WAKE_LOCK` dans `MediaPlaybackService` et affichage de la pochette d'album sur l'écran de verrouillage.

---

## [0.8.5] - 2026-12-07

### Ajouté
- **Gestion des partages dans Paramètres** : liste des liens publics actifs, copie de l'URL en un clic et révocation immédiate (`GET /api/v1/shares`, `DELETE /api/v1/shares/{token}`).
- **Android MediaSession native** : service de premier plan (`MediaPlaybackService` / `foregroundServiceType="mediaPlayback"`) avec notification média persistante et contrôles sur l'écran de verrouillage reliés au lecteur WebView.
- **Documentation** : refonte complète du `README.md` et liaison directe avec le `CHANGELOG.md`.

---

## [0.8.4] - 2026-12-07

### Corrigé
- **Icône Android** : exécution de `tauri icon` après `tauri android init` dans le workflow CI afin de générer les mipmaps Android à partir de l'icône unifiée `app-icon.png`.

---

## [0.8.3] - 2026-12-07

### Ajouté
- **Icône unifiée Web & Natives** : génération automatique de `desktop/src-tauri/icons/app-icon.png` (1024×1024) depuis `web/scripts/gen-icons.mjs` pour aligner les icônes Linux, Windows et Android sur l'icône Web.
- **Desktop Tauri enrichi** : System Tray avec menu de contrôle et réduction en barre système, raccourcis média globaux (`Play/Pause`, `Next`, `Prev`) et notifications natives au changement de piste en arrière-plan.
- **Mobile Android** : ajout des permissions système (`FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `WAKE_LOCK`, `POST_NOTIFICATIONS`) pour la lecture audio en arrière-plan.

---

## [0.8.2] - 2026-12-07

### Ajouté
- **Partage externe (`/share/{token}`)** : génération de liens publics pour écouter un album ou une playlist sans compte, avec expiration optionnelle (en heures ou illimitée) et lecteur web autonome conforme à la CSP.
- **API de partage** : endpoints protégés (`GET/POST /api/v1/shares`, `DELETE /api/v1/shares/{token}`) et endpoints publics sécurisés (`/api/v1/public/shares/{token}`).

---

## [0.8.1] - 2026-12-07

### Ajouté
- **Vraie lecture Gapless** : ordonnanceur haute précision armé dans les 1,5 dernières secondes (compensation ~25 ms de latence audio + préchargement anticipé à 18 s) pour enchaîner sans blanc les albums live et conceptuels.
- **Paramètre Gapless** : option dédiée `Activé / Désactivé` dans les Paramètres.

---

## [0.8.0] - 2026-12-07

### Ajouté
- **Cache disque du transcodage** : mise en cache atomique des flux Opus transcodés dans `/data/cache/transcode` (auto-invalidés sur modification du fichier source, purge LRU via `GALAXIE_TRANSCODE_CACHE_MB`, seek rapide `-c copy` sans ré-encodage).
- **Scan asynchrone en SSE** : nouvel endpoint `GET /api/v1/admin/scan/events` (`text/event-stream`) remplaçant le polling 1 s côté client.
- **Drag & drop des playlists** : réordonnancement natif par glisser-déposer des pistes dans les playlists.

---

## [0.7.5] - 2026-12-07

### Ajouté
- **Lecteur réduit / agrandi** : bouton dédié pour basculer entre une pilule compacte (essentiel uniquement, par défaut sur mobile) et une carte agrandie ergonomique en grille sans chevauchement.

### Corrigé
- **Sphères 3D** : centrage des textes sur les textures de secours (`fallbackTexture` et `fallbackDataUrl`) pour éviter la découpe sur les bords circulaires.
- **Panneaux mobiles** : bouton `FERMER ✕` maintenu sur une seule ligne même avec des titres d'albums longs.

---

## [0.7.4] - 2026-12-07

### Ajouté
- **Recherche filtrée** : filtres rapides `Tout`, `Hi-Res`, `FLAC`, `OPUS` et `MP3` dans la vue de recherche.
- **Édition de piste & Nettoyage** : modale d'édition du titre et de l'artiste d'une piste (`PUT /api/v1/admin/tracks/{id}`) et bouton **Nettoyer orphelins** (`POST /api/v1/admin/cleanup-orphans`) pour supprimer les albums et artistes sans pistes.
- **Gestion avancée des playlists** : renommage (`PUT /api/v1/playlists/{id}`), duplication (`POST /api/v1/playlists/{id}/duplicate`) et réordonnancement (`PUT /api/v1/playlists/{id}/reorder`).
- **Lecteur & Raccourcis clavier** : affichage du temps écoulé / restant (`0:00 / -0:00`) et raccourcis clavier (`Espace`, `←`/`→`, `Shift+←`/`Shift+→`, `M`, `L`, `Q`, `/`, `Échap`).
- **Cache & Synchronisation** : affichage de l'état de synchronisation et de l'espace utilisé dans les paramètres de stockage hors-ligne ; Service Worker mis à jour en `galaxie-v0.7.4`.

### Corrigé
- Stabilisation des titres de section (`.settings-section-title`) et de l'état des boutons dans `openSettingsView()` sans re-rendu destructif du panneau à chaque clic.

---

## [0.7.3] - 2026-12-07

### Ajouté
- Playlists dynamiques / intelligentes, statistiques d'écoute enrichies et intégration du scrobbling serveur (ListenBrainz / Maloja).
- Service Worker `galaxie-v0.7.3` et tests unitaires dédiés.

---

## [0.7.2] - 2026-12-07

### Ajouté
- Navigation par genres et années, export de playlists au format `.M3U8`, et édition manuelle des métadonnées d'albums.

---

## [0.7.0 - 0.7.1] - 2026-12-06

### Ajouté
- Socle de navigation 3D (Globe & Système Solaire Three.js), lecture Direct Play + transcodage FFmpeg avec reprise (`?start=`), ReplayGain, crossfade, minuteur de veille, égaliseur 5 bandes, paroles `.lrc` / LRCLIB, mode hors-ligne PWA, multi-utilisateurs et authentification par session + Bearer Token.
