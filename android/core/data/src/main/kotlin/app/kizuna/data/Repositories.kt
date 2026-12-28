package app.kizuna.data

import app.kizuna.domain.Answer
import app.kizuna.domain.ApiException
import app.kizuna.domain.AuthRepository
import app.kizuna.domain.Cached
import app.kizuna.domain.DuelRepository
import app.kizuna.domain.Home
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.NetworkException
import app.kizuna.domain.ProfileChange
import app.kizuna.domain.ProfileRepository
import app.kizuna.domain.QuizRepository
import app.kizuna.network.KizunaApi
import app.kizuna.network.KizunaJson
import java.util.TimeZone
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.shareIn

class DefaultAuthRepository(
    private val api: KizunaApi,
    private val vault: TokenVault,
    private val cache: ResponseCache,
) : AuthRepository {
    override val signedIn = vault.signedIn

    override suspend fun register(email: String, password: String, username: String, language: String) {
        cache.clear()
        api.register(email.trim(), password, username.trim(), language, TimeZone.getDefault().id)
    }

    override suspend fun login(email: String, password: String) {
        cache.clear()
        api.login(email.trim(), password)
    }

    override suspend fun forgotPassword(email: String) = api.forgotPassword(email.trim())
    override suspend fun resetPassword(email: String, code: String, newPassword: String) = api.resetPassword(email.trim(), code, newPassword)

    override suspend fun logout() {
        try {
            api.logout()
        } catch (_: NetworkException) {
            // Hors ligne, l'appareil est tout de même déconnecté : les jetons sont déjà effacés.
        } catch (_: ApiException) {
        } finally {
            cache.clear()
        }
    }
}

class DefaultProfileRepository(private val api: KizunaApi, private val cache: ResponseCache) : ProfileRepository {
    override suspend fun me() = api.me()
    override suspend fun update(change: ProfileChange) = api.updateMe(change)
    override suspend fun verifyEmail(code: String) = api.verifyEmail(code)
    override suspend fun resendCode() = api.resendCode()
    override suspend fun deleteAccount(password: String) { api.deleteAccount(password); cache.clear() }
    override suspend fun progress() = api.progress()
    override suspend fun achievements() = api.achievements()
    override suspend fun people() = api.friends()
    override suspend fun search(query: String) = api.search(query)
    override suspend fun requestFriend(username: String) = api.requestFriend(username)
    override suspend fun acceptFriend(id: String) = api.acceptFriend(id)
    override suspend fun removeFriend(id: String) = api.removeFriend(id)
    override suspend fun block(username: String) = api.block(username)
}

class DefaultQuizRepository(private val api: KizunaApi, private val cache: ResponseCache) : QuizRepository {
    override suspend fun home(): Cached<Home> = try {
        val fresh = api.home()
        cache.write("home", KizunaJson.encodeToString(fresh))
        Cached(fresh, stale = false)
    } catch (e: NetworkException) {
        val saved = cache.read("home")?.let { runCatching { KizunaJson.decodeFromString<Home>(it) }.getOrNull() } ?: throw e
        Cached(saved, stale = true)
    }

    override suspend fun leaderboard(board: String, period: String, scope: String) = api.leaderboard(board, period, scope)
    override suspend fun categories() = api.categories()
    override suspend fun start(mode: String, category: String?) = api.startSession(mode, category)
    override suspend fun next(session: String) = api.nextQuestion(session)
    override suspend fun answer(session: String, index: Int, answer: Answer?) = api.answer(session, index, answer)
    override suspend fun hint(session: String, index: Int, known: Int) = api.hint(session, index, known)
    override suspend fun abandon(session: String) = api.abandonSession(session)
    override suspend fun reportQuestion(session: String, index: Int, reason: String) = api.reportQuestion(session, index, reason)
}

class DefaultDuelRepository(private val api: KizunaApi, scope: CoroutineScope) : DuelRepository {
    // Une seule connexion pour toute l'application, gardée 5 s après le dernier écran pour survivre à une rotation.
    override val events: SharedFlow<LiveEvent> = api.live().shareIn(scope, SharingStarted.WhileSubscribed(5_000))

    override suspend fun queue() = api.queue()
    override suspend fun search(kind: String, category: String?) = api.enqueue(kind, category)
    override suspend fun stopSearch() = api.dequeue()
    override suspend fun invite(friend: String?) = api.invite(friend)
    override suspend fun join(code: String) = api.joinDuel(code.trim())
    override suspend fun accept(id: String) = api.acceptDuel(id)
    override suspend fun decline(id: String) = api.declineDuel(id)
    override suspend fun get(id: String) = api.duel(id)
    override suspend fun answer(id: String, round: Int, choice: String) = api.answerDuel(id, round, choice)
    override suspend fun forfeit(id: String) = api.forfeit(id)
    override suspend fun rematch(id: String) = api.rematch(id)
    override suspend fun history() = api.duelHistory()
}
