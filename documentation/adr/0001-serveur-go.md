# ADR 0001 : un seul serveur en Go

**Décision.** Un monolithe modulaire en Go, sans ORM ni cadre web : `net/http`, `pgx`, SQL écrit à la main.

**Pourquoi.** Le temps réel demande des milliers de connexions ouvertes à faible coût, et un binaire unique s'héberge sur un petit serveur. Les modules partagent des transactions (une partie terminée crédite l'XP, la série et les succès d'un coup), ce que des microservices rendraient fragile.

**Écartés.** Node/NestJS (plus de mémoire par connexion, chaîne de dépendances plus longue), Kotlin/Ktor (partage tentant avec Android, mais JVM plus lourde), microservices (aucun besoin à cette taille).

**Conséquence.** Un module devenu trop chargé pourra être extrait : il possède déjà ses tables.
