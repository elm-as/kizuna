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

- iOS compile et ses 14 tests passent sur le simulateur de Codemagic, après une correction (`@Observable` refuse plusieurs variables par déclaration). Contre le vrai serveur, l'inscription, l'accueil et l'ouverture du défi du jour ont été vus sur le simulateur. Le reste du parcours n'a pas encore été vu : la fenêtre « Enregistrer le mot de passe » d'iOS couvrait l'application et bloquait le test (corrigé, à relancer).
- Android a tourné sur un premier téléphone, à travers un tunnel temporaire : inscription, deux quiz rapides et un duel amical gagné, sans erreur du serveur. Les autres modes et modèles de téléphone restent à essayer. `JourneyTest` est compilé, jamais lancé.
- `Dockerfile`, `docker-compose.yml`, `backup.sh` et la CI n'ont jamais été exécutés : pas de Docker sur la machine, et GitHub Actions est refusé tant que le compte est verrouillé pour facturation.
- Aucun test de charge.

### Le même soir : nouvelle identité, d'abord sur Android

**Livré.** Tous les écrans Android refaits en planche de manga (ADR 0006), avec 18 dessins, deux onomatopées et cinq icônes tracés par `scripts/dessins.py`. iOS garde l'ancienne apparence en attendant le même travail.

**Relecture des captures.** Corrigés avant livraison : un cartouche posé sur l'œil du renard, un titre qui touchait les bords, une bulle anguleuse, un dessin trop agrandi sur tablette. `scripts/planche.sh` assemble les captures pour les relire d'un coup.

## 29 décembre 2026 : iOS

**Parcours complet.** Sur le simulateur de Codemagic, contre le vrai serveur : inscription, défi du jour jusqu'au résultat, onglets, session retrouvée au redémarrage, mode sombre, grand texte. Les captures ont été relues, sans défaut. Elles montrent l'ancienne apparence.

**Écrit, à vérifier au prochain passage.** La planche de manga en SwiftUI, avec les mêmes dessins et une icône faite pour iOS. La barre d'onglets reste celle du système, avec nos icônes. Le parcours joue en plus un duel amical contre le robot, et un test vérifie que chaque dessin se charge.

**Passage suivant (build 8).** La nouvelle apparence compile du premier coup, les 16 tests du paquet passent. Inscription et accueil sont relus en capture. Le parcours s'est arrêté à l'accueil : la fenêtre « Save Password? » d'iOS s'est ouverte plus tôt et couvrait le bouton « Jouer ». Le test l'attend désormais avant de jouer, et le duel passe en dernier. Corrigés au vu des captures, à revoir au prochain passage : le contour en escalier des titres criés, et le dessin de l'inscription qui s'arrêtait net sous l'heure. Quiz, duel, classement, profil, sombre et grand texte restent à relire avec la nouvelle apparence.

**Parcours complet avec la nouvelle apparence (build 9).** Tout passe, y compris un premier duel en temps réel sur iOS, gagné contre le robot. Toutes les captures sont relues, et les deux défauts du build 8 sont corrigés à l'image. Trouvés à la relecture, corrigés sans être encore compilés : les réponses d'un duel pâlissaient une fois données, au point de rendre la sienne illisible, et un pseudo long se coupait en deux sur le profil.
