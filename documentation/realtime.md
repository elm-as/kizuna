# Temps réel

`GET /api/v1/realtime` avec l'en-tête `Authorization: Bearer <jeton>`. Le canal ne fait que descendre : toutes les commandes passent par HTTP, qui apporte déjà l'idempotence, les codes d'erreur et les limites.

Chaque message a la forme `{"type": "...", "data": {...}}`.

| Type | Contenu | Effet attendu |
| --- | --- | --- |
| `hello` | `heartbeat_ms` | Liaison ouverte |
| `duel.state` | Schéma `Duel` complet, vu par ce joueur | Remplacer l'état si `seq` est supérieur ou égal |
| `duel.invitation` | `duel_id` | Proposer d'accepter ou de refuser |
| `matchmaking.ended` | `reason` | Quitter l'écran de recherche |

Règles pour un client :

- Ignorer un type inconnu : le serveur peut en ajouter.
- Un message peut arriver en double, en retard ou manquer. Chaque `duel.state` est un instantané complet numéroté ; il n'y a rien à rejouer.
- À l'ouverture, le serveur renvoie l'état du duel en cours.
- Le serveur envoie un ping toutes les 20 s. Après une coupure, attendre 300 ms puis doubler jusqu'à 10 s, avec un aléa. Pendant ce temps, lire `GET /duels/{id}` toutes les 2 s.
- Trois connexions au plus par compte : la plus ancienne est fermée.
- Une session révoquée perd sa connexion en une minute au plus.

## Cycle d'un duel

`WAITING` (invitation) → `READY` (3 s) → `IN_PROGRESS` ⇄ `ROUND_COMPLETED` (7 manches de 12 s, correction de 3,5 s) → `FINISHED`, ou `ABANDONED`, `CANCELLED`, `EXPIRED`.

L'horloge est celle du serveur. La première seconde ne coûte aucun point, pour absorber la latence, et une réponse arrivée jusqu'à 400 ms après la fin reste acceptée.
