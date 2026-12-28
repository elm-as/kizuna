# Sécurité et données personnelles

## Mesures en place

- Mots de passe en Argon2id. Jetons aléatoires opaques, stockés sous forme d'empreinte, révocables immédiatement. Un jeton de renouvellement réutilisé ferme toute la session.
- Sur l'appareil : trousseau iOS lié à l'appareil, clé matérielle Android (Keystore) et sauvegarde désactivée.
- Droits vérifiés par le serveur, déclarés route par route. Un auteur ne peut pas valider sa propre question. Les actions d'administration sont journalisées avec leur auteur.
- Limitation par adresse et par compte sur la connexion, les codes, les invitations et la recherche. La réponse à « mot de passe oublié » ne révèle pas si le compte existe.
- Un blocage ferme toutes les voies : recherche, demande d'ami, invitation en duel, appariement.
- Administration : politique de contenu stricte, texte inséré sans HTML, jeton gardé en mémoire seulement.
- Aucun secret dans les applications. HTTPS exigé en version finale.

## Anti-triche

Le serveur mesure lui-même les durées et corrige lui-même. Des réponses trop rapides ou des duels répétés entre deux comptes créent un **signal** dans `security_signals`. Un signal n'entraîne aucune sanction : une personne décide. La cote ne bouge plus après trois duels classés entre les mêmes joueurs en 24 h.

Limite connue : rien n'empêche une personne de chercher la réponse sur un autre appareil. Le temps court par question réduit l'intérêt, sans l'annuler.

## Données personnelles

| Donnée | Pourquoi | Durée |
| --- | --- | --- |
| E-mail, mot de passe haché | Connexion | Jusqu'à la suppression du compte |
| Pseudo, avatar, bio, pays, langue, fuseau | Profil, classements, séries | Idem |
| Réponses, scores, duels | Progression, classements | Idem ; les duels restent chez l'adversaire, sans nom |
| Appareil et plateforme d'une session | Liste des sessions ouvertes | Jusqu'à la fin de la session |

Chacun peut exporter ses données (`GET /users/me/export`) et supprimer son compte depuis l'application. Aucun traceur, aucune publicité, aucun partage.

À faire avant l'ouverture au public, par une personne compétente en droit : politique de confidentialité, conditions d'utilisation, déclaration auprès de l'ARTCI (loi ivoirienne n° 2013-450), registre RGPD si l'application vise l'Union européenne, règles sur l'âge minimal. Ce document ne remplace pas un avis juridique.

## Droits d'auteur

Aucune planche, couverture ou logo n'est inclus. Les questions sont rédigées pour Kizuna et portent sur des faits ; les dessins et les avatars sont originaux, tracés par notre propre code (`scripts/dessins/`) ; la police Dela Gothic One est sous licence OFL (voir `licenses/`). Le format de question avec image existe, mais toute image devra avoir une autorisation et un crédit.
