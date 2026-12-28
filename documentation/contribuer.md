# Contribuer

- Une règle de jeu vit sur le serveur, jamais dans une application.
- Une route nouvelle déclare son niveau d'accès, entre dans `api/openapi.yaml` et a un test d'intégration.
- Un texte d'interface s'ajoute dans `scripts/strings.txt` (français et anglais), puis `python scripts/strings.py`.
- Une fonctionnalité est finie quand elle existe sur iOS **et** Android, avec ses états de chargement, d'erreur et vide, utilisable au lecteur d'écran et avec de gros caractères.
- La couleur ne porte jamais seule une information.
- Une dépendance de plus se justifie par écrit. Une décision durable devient un ADR.
- Une question se rédige dans les deux langues, avec une explication et une source, et passe par la relecture d'une autre personne.

Avant une demande de fusion : `gofmt -l backend`, `go vet ./...`, `./scripts/test-backend.sh`, `./gradlew test lintDebug`.
