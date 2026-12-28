# ADR 0004 : choix Android

**Décision.** Compose, Material 3 adapté à notre identité, ViewModel et StateFlow, Ktor, DataStore, assemblage à la main. Android 8 (API 26) au minimum. Versions figées dans `gradle/libs.versions.toml`.

**Room n'est pas utilisé.** La seule donnée hors ligne est la dernière réponse de l'accueil et des listes : un fichier suffit. Room entrera avec les collections, qui auront des données à requêter et à synchroniser.

**Hilt n'est pas utilisé.** Une dizaine d'objets s'assemblent en vingt lignes lisibles.

**WorkManager et FCM** attendent un projet Firebase, que seul le propriétaire peut créer.
