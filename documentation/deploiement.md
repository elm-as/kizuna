# Déploiement

Cette procédure est écrite mais n'a pas encore été exécutée : Docker n'était pas disponible sur la machine de développement. La jouer d'abord sur un serveur de préproduction.

## Première mise en ligne

1. Un serveur Linux avec Docker (2 Go de mémoire suffisent pour commencer) et un nom de domaine qui pointe vers lui.
2. `cp infrastructure/.env.example infrastructure/.env`, puis remplir le domaine, le mot de passe de la base et le SMTP.
3. `docker compose -f infrastructure/docker-compose.yml up -d --build`. Les migrations s'appliquent au démarrage.
4. `docker compose -f infrastructure/docker-compose.yml exec api /api seed` pour le contenu initial.
5. Vérifier `https://<domaine>/readyz`, créer un compte, puis `exec api /api grant <email> super_admin`.
6. Construire les applications avec l'adresse : `./gradlew bundleRelease -Pkizuna.apiUrl=https://<domaine>` et le réglage `KIZUNA_API_URL` d'Xcode. Sans adresse, une version finale ne peut volontairement joindre aucun serveur.

## Réglages de l'API

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `DATABASE_URL` | obligatoire | PostgreSQL |
| `REDIS_URL` | vide | Obligatoire dès la deuxième instance |
| `KIZUNA_ENV` | `development` | `production` exige un SMTP |
| `KIZUNA_ADDR` | `:8080` | Adresse d'écoute |
| `KIZUNA_AUTO_MIGRATE` | `true` | `false` pour lancer `api migrate` à part |
| `KIZUNA_TRUST_PROXY` | `false` | `true` **seulement** derrière un proxy qui réécrit `X-Forwarded-For` |
| `KIZUNA_ADMIN_DIR` | vide | Dossier de l'administration ; vide la désactive |
| `SMTP_ADDR`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` | vide | Envoi des e-mails |

## Exploitation

- **Sauvegarde** : `infrastructure/backup.sh` chaque jour, copié hors du serveur. Une sauvegarde jamais restaurée n'en est pas une : tester la restauration chaque mois.
- **Surveillance** : `/healthz` (processus vivant), `/readyz` (base joignable), journaux JSON avec durée et `request_id`. Alerter sur `readyz` en échec, sur les lignes `ERROR` et sur l'espace disque.
- **Retour arrière** : redéployer l'image précédente. Les migrations n'ont pas de marche arrière ; elles doivent donc rester compatibles avec la version précédente (ajouter, déployer, et seulement plus tard retirer).
- **Mise à jour pendant des duels** : les clients se reconnectent, les duels reprennent depuis la base.
