package app.kizuna.domain

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow

/** Refus explicite du serveur. [code] est stable et sert de clé de traduction. */
class ApiException(
    val status: Int,
    val code: String,
    message: String,
    val fields: Map<String, String> = emptyMap(),
) : Exception(message)

/** Le serveur n'a pas pu être joint, ou n'a pas répondu correctement. */
class NetworkException(cause: Throwable? = null) : Exception("network", cause)

interface AuthRepository {
    /** null tant que l'état n'est pas connu, puis vrai ou faux. */
    val signedIn: StateFlow<Boolean?>
    suspend fun register(email: String, password: String, username: String, language: String)
    suspend fun login(email: String, password: String)
    suspend fun forgotPassword(email: String)
    suspend fun resetPassword(email: String, code: String, newPassword: String)
    suspend fun logout()
}

interface ProfileRepository {
    suspend fun me(): Me
    suspend fun update(change: ProfileChange): Me
    suspend fun verifyEmail(code: String)
    suspend fun resendCode()
    suspend fun deleteAccount(password: String)
    suspend fun progress(): Progress
    suspend fun achievements(): List<Achievement>
    suspend fun people(): List<Person>
    suspend fun search(query: String): List<Person>
    suspend fun requestFriend(username: String)
    suspend fun acceptFriend(id: String)
    suspend fun removeFriend(id: String)
    suspend fun block(username: String)
}

/** [stale] : contenu en cache, affiché faute de réseau. */
data class Cached<T>(val value: T, val stale: Boolean)

interface QuizRepository {
    suspend fun home(): Cached<Home>
    suspend fun leaderboard(board: String, period: String, scope: String): Leaderboard
    suspend fun categories(): List<Category>
    suspend fun start(mode: String, category: String? = null): Session
    suspend fun next(session: String): Session
    suspend fun answer(session: String, index: Int, answer: Answer?): AnswerResult
    suspend fun hint(session: String, index: Int, known: Int): Session
    suspend fun abandon(session: String)
    suspend fun reportQuestion(session: String, index: Int, reason: String)
}

sealed interface LiveEvent {
    data object Connected : LiveEvent
    data object Disconnected : LiveEvent
    data class DuelState(val duel: Duel) : LiveEvent
    data class Invitation(val duelId: String) : LiveEvent
    data object SearchEnded : LiveEvent
}

interface DuelRepository {
    /** Se connecte à la première écoute, se reconnecte seul, se ferme quand plus personne n'écoute. */
    val events: Flow<LiveEvent>
    suspend fun queue(): QueueStatus
    suspend fun search(kind: String, category: String? = null)
    suspend fun stopSearch()
    suspend fun invite(friend: String? = null): Duel
    suspend fun join(code: String): Duel
    suspend fun accept(id: String): Duel
    suspend fun decline(id: String)
    suspend fun get(id: String): Duel
    suspend fun answer(id: String, round: Int, choice: String): Duel
    suspend fun forfeit(id: String): Duel
    suspend fun rematch(id: String): Duel
    suspend fun history(): List<DuelHistoryItem>
}
