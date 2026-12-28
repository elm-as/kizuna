# ADR 0002 : jetons opaques plutôt que JWT

**Décision.** Jetons aléatoires, stockés sous forme d'empreinte. Accès 15 minutes, renouvellement 60 jours avec rotation et détection de réutilisation.

**Pourquoi.** Une suspension ou une déconnexion doit prendre effet tout de suite. Un JWT reste valable jusqu'à son expiration, sauf à tenir une liste de révocation, donc à relire la base quand même.

**Conséquence.** Une lecture indexée par requête. Un délai de 30 s tolère un renouvellement dont la réponse s'est perdue en route.
