# Kizuna

Quiz de mangas, manhwas et webtoons : parties solo, duels en temps réel, progression et classements. Deux applications natives indépendantes (SwiftUI et Jetpack Compose) partagent un serveur qui décide seul des scores, de l'XP et des cotes.

![Accueil, question, bonne réponse, face à face et victoire sur Android](documentation/ecrans-android.png)

## État

| Partie | État | Vérification |
| --- | --- | --- |
| Serveur (Go, PostgreSQL, Redis) | Phases 1 à 3, amis et modération | Tests d'intégration contre une vraie base |
| Android (Kotlin, Compose) | Même périmètre | Voir [le journal](documentation/journal.md) |
| iOS (Swift, SwiftUI) | Même périmètre, compilé et testé sur simulateur | Exige macOS : `codemagic.yaml` s'en charge. Parcours complet vu sur simulateur avec l'ancienne apparence ; la nouvelle est écrite, captures à relire |
| Administration (web) | Questions, signalements, comptes, réglages, audit | Voir le journal |

Ce qui n'existe pas encore est listé dans [la feuille de route](documentation/feuille-de-route.md).

## Démarrer

Prérequis : Go 1.27, PostgreSQL 16 ou plus et Redis dans le PATH (ou `PGBIN`), JDK 21 et SDK Android 36.

```bash
./scripts/dev-db.sh start       # PostgreSQL (55432) et Redis (56379) isolés dans .local/
cd backend && DATABASE_URL=postgres://kizuna@127.0.0.1:55432/kizuna go run ./cmd/api seed && cd ..
./scripts/dev-api.sh            # API sur http://localhost:8080, administration sur /admin/
```

Sans serveur SMTP, les e-mails (codes de vérification) s'affichent dans le journal de l'API.

```bash
cd android && ./gradlew installDebug      # l'émulateur joint la machine hôte par 10.0.2.2
cd ios && xcodegen generate && open Kizuna.xcodeproj      # sur macOS
```

Premier administrateur : créer un compte dans l'application, puis `go run ./cmd/api grant <email> super_admin`.

## Dossiers

- `backend/` : API, moteur de duel, migrations SQL, contenu initial, contrat `api/openapi.yaml`
- `android/`, `ios/` : applications natives
- `admin/` : interface d'administration, sans dépendance
- `infrastructure/` : Docker Compose, HTTPS, sauvegardes
- `scripts/` : base locale, tests, génération des textes FR et EN
- `documentation/` : [architecture](documentation/architecture.md), [décisions](documentation/adr), [temps réel](documentation/realtime.md), [base de données](documentation/base-de-donnees.md), [sécurité et données personnelles](documentation/securite.md), [tests](documentation/tests.md), [déploiement](documentation/deploiement.md), [contribuer](documentation/contribuer.md)
