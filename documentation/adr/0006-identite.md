# ADR 0006 : identité visuelle

**Décision.** L'application est une planche de manga : encre noire, papier blanc, gris de trame, cases penchées, cadres tracés à la main. La couleur est une récompense : elle n'apparaît que sur une bonne réponse, une victoire, un succès débloqué ou le premier d'un classement. Titres en Dela Gothic One, texte dans la police du système. La nuit, la page devient noire et les dessins gardent leur papier.

**Pourquoi.** Le premier testeur appréciait le jeu, mais n'y voyait pas un univers manga. La version précédente (encre indigo sur papiers teintés) était trop sage. Une première maquette faite de polygones a été refusée : le trait doit sembler tracé à la main.

**Dessins.** Personnages originaux : un renard (le joueur), un démon (l'adversaire) et six autres masques. `scripts/dessins/` les trace au pinceau, et `python scripts/dessins.py` les exporte. Trois idées donnent l'aspect organique : les cheveux suivent un champ de vent, les visages sont tournés de trois quarts, et un dernier passage fait baver l'encre (flou léger, bruit du papier, seuil). Le tirage est fixe : relancer le script redonne les mêmes images.

**Contraintes.**

- Aucun logo, couverture ou personnage d'une œuvre existante.
- Un dessin ne porte jamais seul une information : le texte dit toujours tout, et le lecteur d'écran ignore les images.
- Les textes restent du vrai texte, posé dans des cartouches opaques, donc traduisibles et agrandissables.
- Les animations d'impact sont coupées si le téléphone réduit les animations.
- Chaque plateforme garde ses propres gestes, sa navigation et ses contrôles.
