package app.kizuna

import app.kizuna.domain.Achievement
import app.kizuna.domain.Answer
import app.kizuna.domain.AnswerResult
import app.kizuna.domain.AuthRepository
import app.kizuna.domain.Cached
import app.kizuna.domain.Category
import app.kizuna.domain.Duel
import app.kizuna.domain.DuelHistoryItem
import app.kizuna.domain.DuelPlayer
import app.kizuna.domain.DuelRepository
import app.kizuna.domain.DuelResult
import app.kizuna.domain.DuelRound
import app.kizuna.domain.Home
import app.kizuna.domain.HomeSection
import app.kizuna.domain.Leaderboard
import app.kizuna.domain.LeaderboardRow
import app.kizuna.domain.Level
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.Me
import app.kizuna.domain.Option
import app.kizuna.domain.Outcome
import app.kizuna.domain.Person
import app.kizuna.domain.ProfileChange
import app.kizuna.domain.ProfileRepository
import app.kizuna.domain.Progress
import app.kizuna.domain.Question
import app.kizuna.domain.QueueStatus
import app.kizuna.domain.QuizRepository
import app.kizuna.domain.Session
import app.kizuna.domain.SessionResult
import app.kizuna.domain.Streak
import app.kizuna.domain.Unlocked
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flow
import kotlinx.serialization.json.Json

private fun section(type: String, data: String) = HomeSection(type, Json.parseToJsonElement(data))
private fun mode(code: String, name: String, text: String, challenge: String = "", played: Boolean = false) =
    """{"code":"$code","name":"$name","description":"$text","questions":10,"lives":0,"total_ms":0,"challenge":"$challenge","played":$played}"""

val sampleHome = Home(
    Progress(7, 2310, 310, 700, Streak(12, 20, false)), 0,
    listOf(
        section("daily", mode("daily", "Défi du jour", "Les mêmes questions pour tout le monde, une seule tentative.", "daily")),
        section("resume", """{"id":"s","mode":"classic","status":"active","total_questions":10,"answered":4,"correct":3,"score":402,"combo":2}"""),
        section("quick", mode("quick", "Quiz rapide", "5 questions, toutes catégories")),
        section("duel", """{"rating":1184,"games":31,"wins":18,"division":"Argent"}"""),
        section("ranking", """{"items":[{"rank":1,"username":"Awa_reads","avatar":"kitsune","level":14,"score":2140,"is_me":false},{"rank":2,"username":"Moussa225","avatar":"oni","level":9,"score":1820,"is_me":true}],"me":null}"""),
        section("modes", """{"items":[${mode("classic", "Classique", "Dix questions, difficulté progressive.")},${mode("survival", "Survie", "Trois vies, jusqu'où irez-vous ?")},${mode("time_attack", "Contre la montre", "Un maximum de réponses en deux minutes.")},${mode("weekly", "Défi de la semaine", "Vingt questions difficiles.", "weekly", true)}]}"""),
        section("futur", "{}"),
    ),
)

val choice = Question(
    2, "choice", "Quel samouraï historique a inspiré le héros de Vagabond ?", 2, "seinen", emptyList(),
    listOf(Option("o1", "Miyamoto Musashi"), Option("o2", "Sasaki Kojirô"), Option("o3", "Yagyû Munenori"), Option("o4", "Hattori Hanzô")), emptyList(), emptyList(), emptyList(), 3, 20_000, 14_000, 150,
)
val matching = choice.copy(
    interaction = "matching", prompt = "Associez chaque œuvre à son auteur.", options = emptyList(),
    left = listOf(Option("l1", "Berserk"), Option("l2", "One Piece"), Option("l3", "Monster")), right = listOf(Option("r1", "Eiichirō Oda"), Option("r2", "Naoki Urasawa"), Option("r3", "Kentarō Miura")),
)
fun session(q: Question?) = Session("s", "classic", null, if (q == null) "completed" else "active", 10, q?.index ?: 10, 2, 264, 2, question = q)

class FakeQuiz(private val q: Question = choice, private val home: suspend () -> Cached<Home> = { Cached(sampleHome, false) }) : QuizRepository {
    override suspend fun home() = home.invoke()
    override suspend fun leaderboard(board: String, period: String, scope: String) =
        if (scope == "friends") Leaderboard(emptyList())
        else Leaderboard(listOf("Awa_reads" to "kitsune", "Moussa225" to "oni", "KofiInk" to "tengu", "Yuki_du_Nord" to "neko", "panel_hunter" to "ryu").mapIndexed { i, (n, a) -> LeaderboardRow(i + 1, n, a, "CI", 14 - i, 2140L - 213 * i, i == 1) }, null)
    override suspend fun categories() = listOf(Category("shonen", "Shonen", "", 9), Category("seinen", "Seinen", "", 7), Category("webtoon", "Webtoon et manhwa", "", 5))
    override suspend fun start(mode: String, category: String?) = session(q)
    override suspend fun next(session: String): Session = session(null).copy(
        result = SessionResult(1042, 9, 10, 0.9, 7, false, false, Outcome(118, 7, Level(8, 2428, 28, 800), 13, true, listOf(Unlocked("x", "Fine lame", "", "rare", 50)))),
    )
    override suspend fun answer(session: String, index: Int, answer: Answer?) = AnswerResult(
        index, answer?.choice == "o1", false, if (answer?.choice == "o1") 138 else 0, Answer(choice = "o1"),
        "Vagabond adapte librement le roman d'Eiji Yoshikawa sur la vie de Miyamoto Musashi.", session(q).copy(status = "active"),
    )
    override suspend fun hint(session: String, index: Int, known: Int) = session(q.copy(hints = listOf("Il est l'auteur du Traité des cinq roues.")))
    override suspend fun abandon(session: String) = Unit
    override suspend fun reportQuestion(session: String, index: Int, reason: String) = Unit
}

private val me = DuelPlayer("Moussa225", "oni", 1184, "Argent", 264, 2, false)
private val foe = DuelPlayer("Awa_reads", "kitsune", 1201, "Argent", 291, 2, true)
fun duel(state: String, round: DuelRound? = null, result: DuelResult? = null) = Duel("d", 5, "ranked", state, 3, 7, 9_000, null, me, foe, round, result)
val duelRound = DuelRound(3, "Quel alchimiste d'acier a perdu un bras et une jambe ?", listOf(Option("o1", "Edward Elric"), Option("o2", "Roy Mustang"), Option("o3", "Alphonse Elric"), Option("o4", "Scar")), 12_000, 9_000, explanation = "Edward a sacrifié son bras pour sceller l'âme de son frère.", myPoints = 0, opponentPoints = 0)

class FakeDuels(private val current: Duel?) : DuelRepository {
    val answers = mutableListOf<String>()
    override val events: Flow<LiveEvent> = flow { emit(LiveEvent.Connected); awaitCancellation() }
    override suspend fun queue() = QueueStatus(if (current == null) "idle" else "matched", current?.id, 0)
    override suspend fun search(kind: String, category: String?) = Unit
    override suspend fun stopSearch() = Unit
    override suspend fun invite(friend: String?) = duel("WAITING").copy(inviteCode = "K7M2QX")
    override suspend fun join(code: String) = current!!
    override suspend fun accept(id: String) = current!!
    override suspend fun decline(id: String) = Unit
    override suspend fun get(id: String) = current!!
    override suspend fun answer(id: String, round: Int, choice: String): Duel { answers += choice; return current!!.copy(seq = 6, current = duelRound.copy(myChoice = choice)) }
    override suspend fun forfeit(id: String) = current!!
    override suspend fun rematch(id: String) = current!!
    override suspend fun history() = listOf(DuelHistoryItem("1", "ranked", "Awa_reads", "kitsune", "win", 812, 640, 18), DuelHistoryItem("2", "friend", "", "ronin", "loss", 402, 655))
}

class FakeAccount : ProfileRepository, AuthRepository {
    override val signedIn = MutableStateFlow<Boolean?>(true)
    private var profile = Me("u", "Moussa225", "moussa@example.test", false, "Lecteur du dimanche.", "oni", "CI", "fr", "Africa/Abidjan", "public")
    val changes = mutableListOf<ProfileChange>()
    val blocked = mutableListOf<String>()
    override suspend fun me() = profile
    override suspend fun update(change: ProfileChange): Me { changes += change; profile = profile.copy(avatar = change.avatar ?: profile.avatar, language = change.language ?: profile.language); return profile }
    override suspend fun verifyEmail(code: String) = Unit
    override suspend fun resendCode() = Unit
    override suspend fun deleteAccount(password: String) = Unit
    override suspend fun progress() = sampleHome.progress
    override suspend fun achievements() = listOf(Achievement("a", "Première page", "Terminer une partie.", "", "common", 20, 1, 1, "2026-01-01T00:00:00Z"), Achievement("b", "Centurion", "Donner 100 bonnes réponses.", "", "rare", 80, 64, 100))
    override suspend fun people() = listOf(Person("1", "Awa_reads", "kitsune", 14, 1201, "friend"), Person("2", "KofiInk", "tengu", 8, 1100, "request_received"))
    override suspend fun search(query: String) = emptyList<Person>()
    override suspend fun requestFriend(username: String) = Unit
    override suspend fun acceptFriend(id: String) = Unit
    override suspend fun removeFriend(id: String) = Unit
    override suspend fun block(username: String) { blocked += username }
    override suspend fun register(email: String, password: String, username: String, language: String) = Unit
    override suspend fun login(email: String, password: String) = Unit
    override suspend fun forgotPassword(email: String) = Unit
    override suspend fun resetPassword(email: String, code: String, newPassword: String) = Unit
    override suspend fun logout() = Unit
}
