# Architecture

```
 iOS (SwiftUI) ─┐                         ┌─ PostgreSQL : toute la vérité
                ├─ HTTPS /api/v1 ─ API Go ┤
 Android ───────┤   WebSocket descendant  └─ Redis (facultatif) : relais entre instances, limitation
 Admin web ─────┘
```

## Serveur

Un seul binaire, découpé en modules qui possèdent chacun leurs tables et leurs routes :

| Module | Rôle |
| --- | --- |
| `platform` | Routeur avec droits déclarés par route, erreurs, pagination, limitation, bus, e-mail |
| `identity` | Comptes, jetons, rôles, profil, export et suppression |
| `catalog` | Contenu et correction des questions |
| `quiz` | Parties, chronomètre, points, indices, défis |
| `progression` | XP, niveaux, séries, succès, notifications |
| `duel` | File d'attente, manches, Elo, invitations |
| `realtime` | Connexions WebSocket |
| `social`, `ranking`, `admin` | Amis et blocages, classements et accueil, administration |

Le serveur ne fait jamais confiance au client : il ne reçoit que des choix, jamais un score ni une durée. La solution d'une question n'est envoyée qu'une fois la réponse enregistrée. Les identifiants des options sont opaques et changent à chaque partie, donc deux joueurs ne peuvent pas échanger « réponse B ».

## Applications

Même découpage des deux côtés : un noyau (modèles et interfaces des services), le réseau, l'identité visuelle, puis un module par fonctionnalité. Une fonctionnalité ne dépend jamais d'une autre ; seule l'application les relie. Les écrans observent un état unique et envoient des intentions.

Aucun code n'est partagé entre les plateformes. Trois choses garantissent leur cohérence : le contrat OpenAPI, les textes générés depuis `scripts/strings.txt`, et des règles calculées uniquement par le serveur.

## Pannes prévues

| Panne | Comportement |
| --- | --- |
| Coupure pendant une réponse | Renvoi automatique ; le serveur reconnaît la réponse déjà comptée |
| WebSocket coupé | Lecture de l'état toutes les 2 s, reconnexion progressive |
| Instance arrêtée pendant un duel | Une autre reprend à la prochaine échéance, lue en base |
| Interruption de plus de 45 s | Duel annulé, cotes inchangées |
| Redis indisponible | Une instance seule continue ; avec plusieurs, les applications passent à la lecture périodique |
| Pas de réseau à l'ouverture | Dernier accueil connu, signalé comme tel |
