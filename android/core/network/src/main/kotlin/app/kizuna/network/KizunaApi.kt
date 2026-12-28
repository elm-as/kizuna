package app.kizuna.network

import app.kizuna.domain.Achievement
import app.kizuna.domain.Answer
import app.kizuna.domain.AnswerResult
import app.kizuna.domain.ApiException
import app.kizuna.domain.AuthResult
import app.kizuna.domain.Category
import app.kizuna.domain.Duel
import app.kizuna.domain.DuelHistoryItem
import app.kizuna.domain.Home
import app.kizuna.domain.Items
import app.kizuna.domain.Leaderboard
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.Me
import app.kizuna.domain.NetworkException
import app.kizuna.domain.Person
import app.kizuna.domain.ProfileChange
import app.kizuna.domain.Progress
import app.kizuna.domain.QueueStatus
import app.kizuna.domain.Session
import app.kizuna.domain.Tokens
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.HttpClientEngine
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.websocket.WebSockets
import io.ktor.client.plugins.websocket.webSocket
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.parameter
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpMethod
import io.ktor.http.content.TextContent
import io.ktor.http.isSuccess
import io.ktor.serialization.kotlinx.json.json
import io.ktor.websocket.Frame
import io.ktor.websocket.readText
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/** Rangement des jetons, fourni par la plateforme (chiffré sur l'appareil). */
interface TokenStore {
    suspend fun read(): Tokens?
    suspend fun write(tokens: Tokens?)
}

val KizunaJson = Json { ignoreUnknownKeys = true; explicitNulls = false }

@Serializable
private data class ErrorBody(val code: String, val message: String = "", val fields: Map<String, String> = emptyMap())

@Serializable
private data class ErrorEnvelope(val error: ErrorBody)

/** Corps JSON explicite. Un champ absent (null) n'est pas envoyé ; pour un null voulu, passer JsonNull. */
private fun obj(vararg fields: Pair<String, Any?>): JsonObject = JsonObject(
    buildMap {
        for ((k, v) in fields) when (v) {
            null -> Unit
            is JsonElement -> put(k, v)
            is String -> put(k, JsonPrimitive(v))
            is Number -> put(k, JsonPrimitive(v))
            else -> error("type inattendu pour $k")
        }
    },
)

class KizunaApi(
    private val baseUrl: String,
    private val store: TokenStore,
    engine: HttpClientEngine = OkHttp.create(),
    private val deviceName: String = "",
    /** Reçoit les pannes que le client rattrape seul, pour qu'elles restent visibles au diagnostic. */
    private val onProblem: (Throwable) -> Unit = {},
) {
    private val http = HttpClient(engine) {
        expectSuccess = false
        install(ContentNegotiation) { json(KizunaJson) }
        install(WebSockets) // OkHttp gère lui-même la taille des trames et refuse maxFrameSize
        install(HttpTimeout) {
            connectTimeoutMillis = 8_000
            requestTimeoutMillis = 15_000
            // Le serveur envoie un ping toutes les 20 s : au-delà de ce silence, la liaison est morte.
            socketTimeoutMillis = 45_000
        }
    }
    private val refreshLock = Mutex()

    private suspend fun send(method: HttpMethod, path: String, body: JsonObject?, token: String?, query: Map<String, String>): HttpResponse =
        http.request("$baseUrl/api/v1$path") {
            this.method = method
            token?.let { bearerAuth(it) }
            query.forEach { (k, v) -> parameter(k, v) }
            if (body != null) setBody(TextContent(body.toString(), ContentType.Application.Json))
        }

    /**
     * [repeatable] : l'opération est idempotente côté serveur, on peut donc la renvoyer
     * après une coupure sans risquer de compter une réponse deux fois.
     */
    private suspend fun call(
        method: HttpMethod,
        path: String,
        body: JsonObject? = null,
        repeatable: Boolean = method == HttpMethod.Get,
        auth: Boolean = true,
        query: Map<String, String> = emptyMap(),
    ): HttpResponse {
        var attempt = 0
        while (true) {
            try {
                var tokens = if (auth) store.read() ?: throw signedOut() else null
                var response = send(method, path, body, tokens?.access, query)
                if (auth && response.status.value == 401) {
                    tokens = refresh(stale = tokens!!)
                    response = send(method, path, body, tokens.access, query)
                }
                if (response.status.isSuccess()) return response
                if (response.status.value >= 502 && repeatable && attempt < MAX_RETRIES) {
                    delay(backoff(attempt++))
                    continue
                }
                throw response.toException()
            } catch (e: IOException) {
                // Seulement les coupures et délais dépassés : une erreur de contrat doit rester visible telle quelle.
                if (!repeatable || attempt >= MAX_RETRIES) throw NetworkException(e)
                delay(backoff(attempt++))
            }
        }
    }

    private fun signedOut() = ApiException(401, "unauthorized", "signed out")

    private suspend fun HttpResponse.toException(): Exception = runCatching { KizunaJson.decodeFromString<ErrorEnvelope>(bodyAsText()).error }
        .fold({ ApiException(status.value, it.code, it.message, it.fields) }, { NetworkException(it) })

    /** Un seul renouvellement à la fois : les appels simultanés attendent puis réutilisent le résultat. */
    private suspend fun refresh(stale: Tokens): Tokens = refreshLock.withLock {
        val current = store.read() ?: throw signedOut()
        if (current.access != stale.access) return current
        val response = send(HttpMethod.Post, "/auth/refresh", obj("refresh_token" to current.refresh), null, emptyMap())
        if (response.status.isSuccess()) return response.body<Tokens>().also { store.write(it) }
        val error = response.toException()
        // Seul un refus explicite déconnecte. Une panne du serveur ne fait pas perdre la session.
        if (error is ApiException && response.status.value in 401..403) store.write(null)
        throw error
    }

    private suspend fun post(path: String, body: JsonObject? = null, repeatable: Boolean = false, auth: Boolean = true) =
        call(HttpMethod.Post, path, body, repeatable, auth)

    suspend fun register(email: String, password: String, username: String, language: String, timezone: String): AuthResult =
        post(
            "/auth/register",
            obj("email" to email, "password" to password, "username" to username, "language" to language, "timezone" to timezone, "platform" to "android", "device_name" to deviceName),
            auth = false,
        ).body<AuthResult>().also { store.write(it.tokens) }

    suspend fun login(email: String, password: String): AuthResult =
        post("/auth/login", obj("email" to email, "password" to password, "platform" to "android", "device_name" to deviceName), auth = false)
            .body<AuthResult>().also { store.write(it.tokens) }

    suspend fun forgotPassword(email: String) { post("/auth/password/forgot", obj("email" to email), auth = false) }

    suspend fun resetPassword(email: String, code: String, newPassword: String) {
        post("/auth/password/reset", obj("email" to email, "code" to code, "new_password" to newPassword), auth = false)
    }

    suspend fun logout() {
        try {
            post("/auth/logout")
        } finally {
            store.write(null)
        }
    }

    suspend fun verifyEmail(code: String) { post("/auth/verify-email", obj("code" to code)) }
    suspend fun resendCode() { post("/auth/verify-email/resend") }
    suspend fun me(): Me = call(HttpMethod.Get, "/users/me").body()
    suspend fun updateMe(change: ProfileChange): Me = call(HttpMethod.Patch, "/users/me", KizunaJson.encodeToJsonElement(change).jsonObject, repeatable = true).body()

    suspend fun deleteAccount(password: String) {
        call(HttpMethod.Delete, "/users/me", obj("password" to password))
        store.write(null)
    }

    suspend fun progress(): Progress = call(HttpMethod.Get, "/progress").body()
    suspend fun achievements(): List<Achievement> = call(HttpMethod.Get, "/achievements").body<Items<Achievement>>().items
    suspend fun friends(): List<Person> = call(HttpMethod.Get, "/friends").body<Items<Person>>().items
    suspend fun search(q: String): List<Person> = call(HttpMethod.Get, "/users/search", query = mapOf("q" to q)).body<Items<Person>>().items
    suspend fun requestFriend(username: String) { post("/friends/requests", obj("username" to username), repeatable = true) }
    suspend fun acceptFriend(id: String) { post("/friends/$id/accept") }
    suspend fun removeFriend(id: String) { call(HttpMethod.Delete, "/friends/$id", repeatable = true) }
    suspend fun block(username: String) { post("/blocks", obj("username" to username), repeatable = true) }

    suspend fun home(): Home = call(HttpMethod.Get, "/home").body()
    suspend fun leaderboard(board: String, period: String, scope: String): Leaderboard =
        call(HttpMethod.Get, "/leaderboards", query = mapOf("board" to board, "period" to period, "scope" to scope)).body()

    suspend fun categories(): List<Category> = call(HttpMethod.Get, "/quizzes/categories").body<Items<Category>>().items

    suspend fun startSession(mode: String, category: String?): Session =
        post("/sessions", obj("mode" to mode, "category" to category)).body()

    suspend fun nextQuestion(session: String): Session = post("/sessions/$session/next", repeatable = true).body()

    suspend fun answer(session: String, index: Int, answer: Answer?): AnswerResult = post(
        "/sessions/$session/answers",
        obj("index" to index, "answer" to (answer?.let { KizunaJson.encodeToJsonElement(it) } ?: JsonNull)),
        repeatable = true,
    ).body()

    suspend fun hint(session: String, index: Int, known: Int): Session =
        post("/sessions/$session/hints", obj("index" to index, "known" to known), repeatable = true).body()

    suspend fun abandonSession(session: String) { post("/sessions/$session/abandon", repeatable = true) }

    suspend fun reportQuestion(session: String, index: Int, reason: String) {
        post(
            "/reports",
            obj("target_type" to "question", "session_id" to session, "index" to index, "reason" to reason),
            repeatable = true,
        )
    }

    suspend fun queue(): QueueStatus = call(HttpMethod.Get, "/matchmaking").body()
    suspend fun enqueue(kind: String, category: String?) {
        post("/matchmaking", obj("kind" to kind, "category" to category), repeatable = true)
    }
    suspend fun dequeue() { call(HttpMethod.Delete, "/matchmaking", repeatable = true) }
    suspend fun invite(friend: String?): Duel =
        post("/duels", obj("opponent" to friend)).body()
    suspend fun joinDuel(code: String): Duel = post("/duels/join", obj("code" to code)).body()
    suspend fun acceptDuel(id: String): Duel = post("/duels/$id/accept").body()
    suspend fun declineDuel(id: String) { post("/duels/$id/decline") }
    suspend fun duel(id: String): Duel = call(HttpMethod.Get, "/duels/$id").body()
    suspend fun answerDuel(id: String, round: Int, choice: String): Duel =
        post("/duels/$id/answers", obj("round" to round, "choice" to choice), repeatable = true).body()
    suspend fun forfeit(id: String): Duel = post("/duels/$id/forfeit", repeatable = true).body()
    suspend fun rematch(id: String): Duel = post("/duels/$id/rematch").body()
    suspend fun duelHistory(): List<DuelHistoryItem> = call(HttpMethod.Get, "/duels").body<Items<DuelHistoryItem>>().items

    /**
     * Flux temps réel avec reconnexion. À chaque ouverture, le serveur renvoie l'état du duel en cours.
     * channelFlow et non flow : le bloc webSocket s'exécute dans sa propre coroutine, d'où emit est interdit.
     */
    fun live(): Flow<LiveEvent> = channelFlow {
        var failures = 0
        while (true) {
            try {
                val tokens = store.read() ?: return@channelFlow
                http.webSocket(urlString = baseUrl.replaceFirst("http", "ws") + "/api/v1/realtime", request = { bearerAuth(tokens.access) }) {
                    failures = 0
                    this@channelFlow.send(LiveEvent.Connected)
                    for (frame in incoming) if (frame is Frame.Text) parse(frame.readText())?.let { this@channelFlow.send(it) }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                onProblem(e)
                // Le refus d'une poignée de main ne donne pas son motif : un appel simple renouvelle le jeton s'il a expiré.
                runCatching { queue() }.onFailure { if (it is CancellationException) throw it }
            }
            send(LiveEvent.Disconnected)
            delay(backoff(failures++))
        }
    }

    private fun parse(text: String): LiveEvent? {
        val message = runCatching { KizunaJson.parseToJsonElement(text).jsonObject }.getOrNull() ?: return null
        val data: JsonElement = message["data"] ?: return null
        return runCatching {
            when (message["type"]?.jsonPrimitive?.content) {
                "duel.state" -> LiveEvent.DuelState(KizunaJson.decodeFromJsonElement<Duel>(data))
                "duel.invitation" -> LiveEvent.Invitation(data.jsonObject.getValue("duel_id").jsonPrimitive.content)
                "matchmaking.ended" -> LiveEvent.SearchEnded
                else -> null // type ajouté plus tard côté serveur
            }
        }.getOrNull()
    }

    private companion object {
        const val MAX_RETRIES = 3

        /** 300 ms, 600 ms, 1,2 s… jusqu'à 10 s, avec un aléa pour ne pas reconnecter tout le monde à la même seconde. */
        fun backoff(attempt: Int): Long = minOf(10_000L, 300L shl minOf(attempt, 5)).let { it / 2 + (0..it / 2).random() }
    }
}
