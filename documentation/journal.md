# Journal de développement

## 28 décembre 2026 : fondations, quiz, duels, applications

**Livré.** Serveur complet des phases 1 à 3 avec amis, blocages et modération. Application Android au même périmètre. Application iOS écrite au même périmètre. Administration web. Conteneurs, CI, sauvegarde et documentation.

**Défauts trouvés par les tests, et corrigés.**

| Défaut | Trouvé par |
| --- | --- |
| Android n'envoyait aucun corps de requête valide, et l'affichait comme une panne réseau | Partie complète contre le vrai serveur |
| La liaison temps réel d'Android se fermait à peine ouverte (réglage refusé par OkHttp, erreur avalée) | Duel complet entre deux clients |
| Toute erreur inattendue s'affichait « vérifiez votre connexion » | Relecture après les deux premiers |
| « Bloquer » agissait sans confirmation, et aucun bouton de forfait n'était visible en duel (Android) | Relecture des écrans rendus |
| Le mot de passe était toujours refusé quand le pseudo était vide | Test d'intégration de la réinitialisation |

Leçon retenue : le client signale désormais les pannes qu'il rattrape seul (`onProblem`), pour qu'une erreur ne puisse plus se cacher derrière une reconnexion.

**Résultats du jour.** Serveur : 29 tests d'intégration et les tests unitaires. Android : 33 tests, dont une partie et un duel complets contre le vrai serveur, lint, version de production construite. Administration : parcours complet dans un navigateur.

**À savoir.** Lancer la suite du serveur en même temps que Gradle sur une petite machine la fait dépasser son délai : les exécuter l'une après l'autre.

**Non vérifié.**

- iOS compile et ses 14 tests passent sur le simulateur de Codemagic, après une correction (`@Observable` refuse plusieurs variables par déclaration). Aucun écran iOS n'a été regardé, aucune partie n'a été jouée contre le vrai serveur.
- Android a tourné sur un premier téléphone, à travers un tunnel temporaire : inscription, deux quiz rapides et un duel amical gagné, sans erreur du serveur. Les autres modes et modèles de téléphone restent à essayer. `JourneyTest` est compilé, jamais lancé.
- `Dockerfile`, `docker-compose.yml`, `backup.sh` et la CI n'ont jamais été exécutés : pas de Docker sur la machine, et GitHub Actions est refusé tant que le compte est verrouillé pour facturation.
- Aucun test de charge.
