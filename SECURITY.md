# Politique de sécurité

## Versions maintenues

Seule la dernière version mineure publiée reçoit des correctifs de sécurité.

| Version | Supportée |
| :--- | :--- |
| `0.8.x` | ✅ Oui |
| `< 0.8.0` | ❌ Non |

## Mesures de sécurité en place

- **Surface réduite** : binaire Go statique (`modernc.org/sqlite`, sans CGO) sur image Alpine minimale.
- **Isolation web** : Content Security Policy (CSP) stricte, CORS par liste blanche, authentification par session/token et liens publics `/share/{token}` révocables avec expiration optionnelle.
- **Audit des vulnérabilités (CVE)** : scan automatisé via **Trivy** dans GitHub Actions (`CRITICAL` / `HIGH`).
- **Zéro télémétrie** : aucune donnée envoyée à des tiers.

## Signaler une vulnérabilité

Si tu découvres une faille de sécurité, **n'ouvre pas d'issue publique**.

1. Utilise l'onglet **Security → Advisories → Report a vulnerability** sur GitHub (signalement privé).
2. Décris le contexte, les étapes de reproduction et l'impact estimé.
3. Un accusé de réception sera envoyé sous 72 h, suivi d'un correctif dès que possible.
