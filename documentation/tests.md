# Tests

| Quoi | Commande | Ce que ça prouve |
| --- | --- | --- |
| Règles du serveur | `cd backend && go test $(go list ./... \| grep -v apitest)` | Points, Elo, niveaux, correction des réponses |
| Intégration du serveur | `./scripts/dev-db.sh start && ./scripts/test-backend.sh` | Parcours HTTP et WebSocket complets, une base PostgreSQL neuve par test |
| Android | `cd android && ./gradlew test` | Modèles d'écran, renouvellement du jeton, reprises |
| Android contre l'API réelle | `KIZUNA_TEST_API=http://localhost:8080 ./gradlew :core:network:test` | Partie complète et duel en temps réel entre deux clients |
| Écrans Android | `./gradlew :app:testDebugUnitTest` | Comportement des écrans sans appareil ; images dans `app/build/screens` |
| Administration | `node scripts/test-admin.mjs` (API locale et compte de test) | Toutes les sections, cycle complet d'une question, aucune erreur de console |
| Android sur appareil | `./gradlew :app:connectedDebugAndroidTest` (API locale lancée) | Inscription puis première partie |
| iOS | `xcodebuild test -scheme Kizuna …` sur macOS, ou Codemagic (`codemagic.yaml`) | Mêmes règles que côté Android |
| iOS contre l'API réelle | `./scripts/test-ios.sh` sur macOS, ou Codemagic | Inscription, défi du jour, onglets, duel complet contre `scripts/robot.mjs`, session gardée au redémarrage ; captures dans `ios/shots` |
| Essai à plusieurs | `node scripts/robot.mjs http://127.0.0.1:8080` | Un adversaire automatique pour les duels amicaux |
| Contrat | Inclus dans l'intégration du serveur | OpenAPI décrit exactement les routes existantes |

`LiveApiTest` se déclare ignoré sans `KIZUNA_TEST_API` : lire « ignoré » comme « non vérifié ». Il a déjà trouvé des défauts que les simulations ne voyaient pas.

Pas encore fait : charge, endurance, audit de sécurité externe, lecteurs d'écran testés par des personnes qui les utilisent.
