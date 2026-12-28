# Base de données

Les fichiers `backend/internal/store/migrations/*.sql` font foi. Ils s'appliquent dans l'ordre, chacun dans une transaction, sous un verrou qui empêche deux instances de migrer en même temps. Une migration livrée ne se modifie plus : on en ajoute une.

| Domaine | Tables |
| --- | --- |
| Comptes | `users`, `profiles`, `sessions`, `access_tokens`, `refresh_tokens`, `email_tokens`, `user_roles` |
| Contenu | `works`, `categories`, `questions`, `question_translations`, `question_reviews`, `quiz_modes` |
| Parties | `quiz_sessions`, `quiz_session_questions`, `challenges` |
| Progression | `player_progress`, `xp_events`, `user_counters`, `achievements`, `user_achievements`, `leaderboard_entries` |
| Duels | `duels`, `duel_participants`, `duel_rounds`, `duel_answers`, `matchmaking_tickets`, `player_ratings`, `divisions` |
| Relations | `friendships`, `blocks`, `reports`, `notifications` |
| Exploitation | `settings`, `audit_logs`, `security_signals` |

Points à connaître :

- `xp_events` est un journal unique par (joueur, source, identifiant de source) : une même partie ne peut pas être créditée deux fois.
- `friendships` range la paire dans un ordre fixe (`user_low`, `user_high`) : une relation, une ligne.
- `duels.next_at` est la prochaine échéance. Chaque instance prend les duels échus avec `FOR UPDATE SKIP LOCKED`.
- Les jetons et codes ne sont stockés que sous forme d'empreinte.
- Les points d'un duel et d'une partie sont figés à la fin : changer un réglage ne réécrit pas l'histoire.
