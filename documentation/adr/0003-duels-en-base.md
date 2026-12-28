# ADR 0003 : l'état des duels vit dans PostgreSQL

**Décision.** Chaque transition est une ligne en base avec sa prochaine échéance. Toutes les instances cherchent les duels échus cinq fois par seconde. Le WebSocket ne fait que diffuser des instantanés numérotés ; les commandes passent par HTTP. Redis n'est qu'un relais facultatif.

**Pourquoi.** Un duel gardé en mémoire disparaît avec son instance. Ici, un redémarrage ou un déploiement ne perd rien. Des instantanés complets évitent toute logique de rattrapage dans deux applications écrites séparément.

**Limite.** Quelques écritures par manche. Au-delà de plusieurs milliers de duels simultanés (à mesurer), il faudra répartir les échéances.

**Non fait.** L'appariement ne tient pas compte de la région ni de la latence : cela n'a de sens qu'avec plusieurs centres d'hébergement.
