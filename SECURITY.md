# Politique de sécurité

## Versions maintenues

Seule la dernière version mineure publiée reçoit des correctifs de sécurité.

| Version | Supportée |
| :--- | :--- |
| `1.5.x` | ✅ Oui |
| `1.4.x` | ✅ Oui (correctifs au mieux — mise à jour recommandée) |
| `< 1.4` | ❌ Non |

## Mesures de sécurité en place

- **Surface réduite** : binaire Go statique (`modernc.org/sqlite`, sans CGO) sur image Alpine minimale.
- **Isolation web** : Content Security Policy (CSP) stricte, CORS par liste blanche, authentification par session/token et liens publics `/share/{token}` révocables avec expiration optionnelle.
- **Audit des vulnérabilités (CVE)** : scan automatisé via **Trivy** dans GitHub Actions (`CRITICAL` / `HIGH`), `govulncheck` recommandé à chaque montée de toolchain Go.
- **Secrets** : au démarrage, le serveur refuse les valeurs d'exemple (`changeme`, `minioadmin`, `password`…) sur toute variable `GALAXIE_*SECRET/PASSWORD/TOKEN/KEY`. L'initialisation du premier admin peut être protégée par `GALAXIE_SETUP_SECRET` (en-tête `X-Setup-Secret` requis).
- **Reverse proxy** : `X-Forwarded-For` n'est lu que si `GALAXIE_TRUST_PROXY=1`, et uniquement depuis les proxys listés dans `GALAXIE_TRUSTED_PROXIES` (CIDR) ; la limite de connexions est comptée par IP réelle et par nom d'utilisateur.
- **Requêtes sortantes** : le scrobbling (ListenBrainz/Maloja) exige https et passe par un client HTTP qui refuse les adresses internes (loopback, privé, link-local, CGNAT) et ne suit pas les redirections.
- **Chemin de fichiers** : les routes de lecture et de paroles valident que le chemin demandé reste dans la bibliothèque (résolution des liens symboliques, refus de traversée `..`).
- **Transcodage** : plafond global de transcodages simultanés (`GALAXIE_MAX_TRANSCODES`, défaut 4) et plafond par utilisateur — un client ne peut pas saturer le CPU du serveur.
- **Sauvegardes** : snapshot SQLite cohérent (`VACUUM INTO`), téléversé vers S3 avec rétention si le stockage S3 est actif ; le chemin temporaire est nettoyé après usage.

## Données envoyées à des tiers

Le serveur **n'envoie aucune donnée de vos bibliothèques** à des tiers et n'a aucune télémétrie, mais il **peut contacter des services publics** pour enrichir les métadonnées :

- **Deezer** et **MusicBrainz** : images d'artistes et métadonnées (titres/années).
- **Cover Art Archive** : pochettes d'albums.
- **LRCLIB** : paroles synchronisées (`.lrc`).
- **ListenBrainz / Maloja** : uniquement si le scrobbling est activé par un utilisateur (titres écoutés, envoyés au serveur que vous configurez).

Pour un serveur 100 % hors ligne, définissez `GALAXIE_ONLINE_METADATA=0` : les appels Deezer, MusicBrainz, Cover Art Archive et LRCLIB sont désactivés (les pochettes/paroles locales continuent de fonctionner).

## Signaler une vulnérabilité

Si tu découvres une faille de sécurité, **n'ouvre pas d'issue publique**.

1. Utilise l'onglet **Security → Advisories → Report a vulnerability** sur GitHub (signalement privé).
2. Décris le contexte, les étapes de reproduction et l'impact estimé.
3. Un accusé de réception sera envoyé sous 72 h, suivi d'un correctif dès que possible.
