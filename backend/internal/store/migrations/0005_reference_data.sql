INSERT INTO categories (id, name, icon, position) VALUES
 ('shonen',     '{"fr":"Shonen","en":"Shonen"}', 'bolt', 1),
 ('seinen',     '{"fr":"Seinen","en":"Seinen"}', 'moon', 2),
 ('webtoon',    '{"fr":"Manhwa et webtoons","en":"Manhwa and webtoons"}', 'scroll', 3),
 ('characters', '{"fr":"Personnages","en":"Characters"}', 'person', 4),
 ('creators',   '{"fr":"Auteurs et éditeurs","en":"Creators and publishers"}', 'pen', 5),
 ('anime',      '{"fr":"Adaptations animées","en":"Anime adaptations"}', 'play', 6);

INSERT INTO quiz_modes (code, name, description, config, position) VALUES
 ('quick',    '{"fr":"Quiz rapide","en":"Quick quiz"}', '{"fr":"5 questions, toutes catégories","en":"5 questions, any category"}',
  '{"questions":5,"question_ms":20000,"xp_factor":1.0}', 1),
 ('classic',  '{"fr":"Classique","en":"Classic"}', '{"fr":"10 questions, difficulté progressive","en":"10 questions, rising difficulty"}',
  '{"questions":10,"question_ms":25000,"xp_factor":1.0,"progressive":true}', 2),
 ('daily',    '{"fr":"Défi du jour","en":"Daily challenge"}', '{"fr":"Les mêmes questions pour tout le monde, une seule tentative","en":"Same questions for everyone, one attempt"}',
  '{"questions":7,"question_ms":25000,"xp_factor":2.0,"challenge":"daily","progressive":true}', 3),
 ('weekly',   '{"fr":"Défi de la semaine","en":"Weekly challenge"}', '{"fr":"15 questions, une seule tentative","en":"15 questions, one attempt"}',
  '{"questions":15,"question_ms":25000,"xp_factor":2.5,"challenge":"weekly","progressive":true}', 4),
 ('survival', '{"fr":"Survie","en":"Survival"}', '{"fr":"Une erreur et c''est fini","en":"One mistake and it is over"}',
  '{"questions":0,"question_ms":15000,"lives":1,"interactions":["choice","boolean"],"xp_factor":1.0,"progressive":true}', 5),
 ('time_attack','{"fr":"Contre la montre","en":"Time attack"}', '{"fr":"Un maximum de bonnes réponses en 90 secondes","en":"As many right answers as you can in 90 seconds"}',
  '{"questions":0,"question_ms":15000,"total_ms":90000,"interactions":["choice","boolean"],"xp_factor":1.0}', 6),
 ('endless',  '{"fr":"Sans fin","en":"Endless"}', '{"fr":"3 vies, aucune limite","en":"3 lives, no limit"}',
  '{"questions":0,"question_ms":30000,"lives":3,"xp_factor":0.6,"progressive":true}', 7),
 ('expert',   '{"fr":"Défi expert","en":"Expert challenge"}', '{"fr":"10 questions de niveau avancé et plus","en":"10 questions, advanced and up"}',
  '{"questions":10,"question_ms":20000,"xp_factor":1.5,"min_difficulty":3}', 8);

INSERT INTO divisions (code, name, min_rating) VALUES
 ('bronze','{"fr":"Bronze","en":"Bronze"}',0), ('silver','{"fr":"Argent","en":"Silver"}',1100),
 ('gold','{"fr":"Or","en":"Gold"}',1250), ('platinum','{"fr":"Platine","en":"Platinum"}',1400),
 ('diamond','{"fr":"Diamant","en":"Diamond"}',1550), ('master','{"fr":"Maître","en":"Master"}',1750),
 ('grandmaster','{"fr":"Grand maître","en":"Grandmaster"}',1950), ('legend','{"fr":"Légende","en":"Legend"}',2200);

INSERT INTO achievements (code, name, description, metric, threshold, xp_reward, rarity, icon, position) VALUES
 ('first_quiz','{"fr":"Premier chapitre","en":"Chapter one"}','{"fr":"Terminer un premier quiz","en":"Finish your first quiz"}','quizzes_completed',1,50,'common','book',1),
 ('quiz_50','{"fr":"Lecteur assidu","en":"Avid reader"}','{"fr":"Terminer 50 quiz","en":"Finish 50 quizzes"}','quizzes_completed',50,300,'rare','book',2),
 ('correct_100','{"fr":"Encyclopédie","en":"Encyclopedia"}','{"fr":"100 bonnes réponses","en":"100 correct answers"}','correct_answers',100,200,'rare','brain',3),
 ('correct_1000','{"fr":"Archiviste","en":"Archivist"}','{"fr":"1000 bonnes réponses","en":"1,000 correct answers"}','correct_answers',1000,1000,'epic','brain',4),
 ('perfect_1','{"fr":"Sans rature","en":"No smudges"}','{"fr":"Un quiz parfait","en":"A perfect quiz"}','perfect_quizzes',1,150,'common','star',5),
 ('expert_1','{"fr":"Terrain hostile","en":"Hostile ground"}','{"fr":"Réussir un défi expert (70 % ou plus)","en":"Clear an expert challenge (70% or more)"}','expert_cleared',1,250,'rare','flame',6),
 ('duel_first_win','{"fr":"Premier sang","en":"First blood"}','{"fr":"Gagner un duel","en":"Win a duel"}','duel_wins',1,100,'common','swords',7),
 ('duel_streak_10','{"fr":"Inarrêtable","en":"Unstoppable"}','{"fr":"10 victoires de suite en duel","en":"10 duel wins in a row"}','duel_best_win_streak',10,1000,'legendary','swords',8),
 ('streak_7','{"fr":"Hebdomadaire","en":"Weekly release"}','{"fr":"7 jours de suite","en":"7 days in a row"}','best_streak_days',7,300,'rare','flame',9),
 ('streak_30','{"fr":"Mensuel","en":"Monthly volume"}','{"fr":"30 jours de suite","en":"30 days in a row"}','best_streak_days',30,1500,'epic','flame',10);

INSERT INTO settings (key, value) VALUES
 ('home.sections', '["daily","resume","quick","duel","ranking","modes"]'),
 ('economy', '{"daily_quiz_xp_cap":4000,"duel_win_xp":120,"duel_draw_xp":80,"duel_loss_xp":50,"duel_daily_xp_games":20,"level_base":100,"level_exponent":1.5}');
