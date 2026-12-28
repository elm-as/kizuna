package app.kizuna.network

import app.kizuna.domain.Answer
import app.kizuna.domain.ApiException
import app.kizuna.domain.Duel
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.NetworkException
import app.kizuna.domain.Tokens
import app.kizuna.domain.mergedWith
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import java.io.IOException
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.mapNotNull
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class MemoryStore(@Volatile var tokens: Tokens? = null) : TokenStore {
    override suspend fun read() = tokens
    override suspend fun write(tokens: Tokens?) { this.tokens = tokens }
}

private val json = headersOf("Content-Type", "application/json")
private const val QUEUE = """{"status":"idle","duel_id":null,"waited_ms":0}"""

class KizunaApiTest {
    @Test
    fun `les appels simultanes ne renouvellent le jeton qu'une fois`() = runTest {
        val refreshes = AtomicInteger()
        val store = MemoryStore(Tokens("old", "r1"))
        val engine = MockEngine { req ->
            when {
                req.url.encodedPath.endsWith("/auth/refresh") -> {
                    refreshes.incrementAndGet()
                    respond("""{"access_token":"new","refresh_token":"r2","expires_in":900}""", headers = json)
                }
                req.headers["Authorization"] == "Bearer new" -> respond(QUEUE, headers = json)
                else -> respond("""{"error":{"code":"unauthorized","message":""}}""", HttpStatusCode.Unauthorized, json)
            }
        }
        val api = KizunaApi("http://x", store, engine)
        coroutineScope { (1..10).map { async { api.queue() } }.awaitAll() }
        assertEquals(1, refreshes.get())
        assertEquals("r2", store.tokens?.refresh)
    }

    @Test
    fun `une panne pendant le renouvellement garde la session, un refus la ferme`() = runTest {
        var refusal = HttpStatusCode.ServiceUnavailable
        val store = MemoryStore(Tokens("old", "r1"))
        val api = KizunaApi("http://x", store, MockEngine { req ->
            if (req.url.encodedPath.endsWith("/auth/refresh")) respond("""{"error":{"code":"invalid_refresh_token"}}""".takeIf { refusal.value == 401 } ?: "", refusal, json)
            else respond("""{"error":{"code":"unauthorized"}}""", HttpStatusCode.Unauthorized, json)
        })
        assertTrue(runCatching { api.queue() }.exceptionOrNull() is NetworkException)
        assertEquals("r1", store.tokens?.refresh)
        refusal = HttpStatusCode.Unauthorized
        assertEquals("invalid_refresh_token", (runCatching { api.queue() }.exceptionOrNull() as ApiException).code)
        assertNull(store.tokens)
    }

    @Test
    fun `une reponse est renvoyee apres coupure, une creation ne l'est pas`() = runTest {
        val calls = AtomicInteger()
        val api = KizunaApi("http://x", MemoryStore(Tokens("a", "r")), MockEngine { calls.incrementAndGet(); throw IOException("coupure") })
        assertTrue(runCatching { api.answer("s", 0, Answer(choice = "o1")) }.exceptionOrNull() is NetworkException)
        assertEquals(4, calls.getAndSet(0))
        assertTrue(runCatching { api.invite(null) }.exceptionOrNull() is NetworkException)
        assertEquals(1, calls.get())
    }

    @Test
    fun `un instantane en retard est ignore`() {
        fun duel(id: String, seq: Long) = Duel(id, seq, "casual", "READY", 0, 7, 0)
        assertEquals(5L, duel("a", 5).mergedWith(duel("a", 3)).seq)
        assertEquals(6L, duel("a", 5).mergedWith(duel("a", 6)).seq)
        assertEquals("b", duel("a", 5).mergedWith(duel("b", 1)).id)
    }
}

/** Le client Android contre le serveur réel : prouve que les deux côtés lisent le même contrat. */
class LiveApiTest {
    private val url = System.getenv("KIZUNA_TEST_API").orEmpty()
    private val suffix = (100_000..999_999).random()

    private suspend fun player(name: String) = KizunaApi(url, MemoryStore(), onProblem = { it.printStackTrace() }).also {
        it.register("$name$suffix@example.test", "un secret assez long", "$name$suffix", "fr", "Africa/Abidjan")
    }

    @Test
    fun `parcours solo complet`() = runBlocking {
        assumeTrue("KIZUNA_TEST_API absent", url.isNotEmpty())
        withTimeout(40_000) {
            val api = player("Solo")
            assertEquals("Solo$suffix", api.me().username)
            var session = api.startSession("classic", null)
            while (session.active) {
                val q = session.question!!
                val answer = when (q.interaction) {
                    "choice", "boolean" -> Answer(choice = q.options.first().id)
                    "ordering" -> Answer(order = q.options.map { it.id })
                    "matching" -> Answer(pairs = q.left.zip(q.right).associate { (l, r) -> l.id to r.id })
                    else -> Answer(text = "Berserk")
                }
                val verdict = api.answer(session.id, q.index, answer)
                assertTrue(verdict.explanation.isNotEmpty())
                session = if (verdict.session.active) api.nextQuestion(session.id) else verdict.session
            }
            assertEquals(10, session.result!!.answered)
            assertEquals(session.result!!.progression.level.xp, api.progress().xp)
            assertTrue(api.home().sections.any { it.type == "modes" })
            assertEquals(10, api.achievements().size)
            assertEquals(6, api.categories().size)
            assertTrue(api.leaderboard("xp", "week", "global").items.isNotEmpty())
            val error = runCatching { api.login("Solo$suffix@example.test", "mauvais secret") }.exceptionOrNull()
            assertEquals("invalid_credentials", (error as ApiException).code)
        }
    }

    @Test
    fun `duel en temps reel entre deux clients`() = runBlocking {
        assumeTrue("KIZUNA_TEST_API absent", url.isNotEmpty())
        withTimeout(90_000) {
            val a = player("Hote")
            val b = player("Invite")
            suspend fun play(api: KizunaApi): Duel {
                val answered = mutableSetOf<Int>()
                return api.live().mapNotNull { (it as? LiveEvent.DuelState)?.duel }.first { d ->
                    if (d.state == "IN_PROGRESS" && answered.add(d.round)) api.answerDuel(d.id, d.round, d.current!!.options.first().id)
                    d.over
                }
            }
            val invite = a.invite(null)
            coroutineScope {
                val ends = listOf(a, b).map { async { play(it) } }
                b.joinDuel(invite.inviteCode!!)
                val (ra, rb) = ends.awaitAll()
                assertEquals("FINISHED", ra.state)
                assertEquals(ra.me!!.score, rb.opponent!!.score)
                assertEquals(ra.opponent!!.score, rb.me!!.score)
            }
            assertEquals(1, a.duelHistory().size)
        }
    }
}
