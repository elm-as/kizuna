package app.kizuna.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

// Modèles du contrat OpenAPI. Les valeurs calculées (points, XP, cotes) viennent toujours du serveur.

@Serializable
data class Tokens(
    @SerialName("access_token") val access: String,
    @SerialName("refresh_token") val refresh: String,
)

@Serializable
data class AuthResult(val tokens: Tokens, val profile: Me)

@Serializable
data class Me(
    val id: String,
    val username: String,
    val email: String,
    @SerialName("email_verified") val emailVerified: Boolean,
    val bio: String,
    val avatar: String,
    val country: String? = null,
    val language: String,
    val timezone: String,
    val visibility: String,
)

@Serializable
data class ProfileChange(
    val bio: String? = null,
    val avatar: String? = null,
    val language: String? = null,
    val visibility: String? = null,
)

@Serializable
data class Streak(val current: Int, val longest: Int, @SerialName("played_today") val playedToday: Boolean)

@Serializable
data class Progress(
    val level: Int,
    val xp: Long,
    @SerialName("xp_into_level") val into: Long,
    @SerialName("xp_for_next") val needed: Long,
    val streak: Streak,
)

@Serializable
data class Items<T>(val items: List<T>, @SerialName("next_cursor") val nextCursor: String? = null)

@Serializable
data class HomeSection(val type: String, val data: JsonElement)

@Serializable
data class Home(
    val progress: Progress,
    @SerialName("unread_notifications") val unread: Int,
    val sections: List<HomeSection>,
)

@Serializable
data class DuelSummaryCard(val rating: Int, val games: Int, val wins: Int, val division: String)

@Serializable
data class QuizMode(
    val code: String,
    val name: String,
    val description: String,
    val questions: Int,
    val lives: Int,
    @SerialName("total_ms") val totalMs: Int,
    val challenge: String,
    val played: Boolean,
)

@Serializable
data class Category(val id: String, val name: String, val icon: String, val questions: Int)

@Serializable
data class Option(val id: String, val label: String)

@Serializable
data class Media(val type: String, val url: String, val alt: String, val credit: String)

@Serializable
data class Answer(
    val choice: String? = null,
    val order: List<String>? = null,
    val pairs: Map<String, String>? = null,
    val text: String? = null,
)

@Serializable
data class Question(
    val index: Int,
    val interaction: String,
    val prompt: String,
    val difficulty: Int,
    val category: String,
    val media: List<Media>,
    val options: List<Option>,
    val left: List<Option>,
    val right: List<Option>,
    val hints: List<String>,
    @SerialName("hints_total") val hintsTotal: Int,
    @SerialName("time_limit_ms") val timeLimitMs: Long,
    @SerialName("remaining_ms") val remainingMs: Long,
    @SerialName("max_points") val maxPoints: Int,
)

@Serializable
data class Unlocked(val code: String, val name: String, val icon: String, val rarity: String, val xp: Int)

@Serializable
data class Level(
    val level: Int,
    val xp: Long,
    @SerialName("xp_into_level") val into: Long,
    @SerialName("xp_for_next") val needed: Long,
)

@Serializable
data class Outcome(
    @SerialName("xp_gained") val xpGained: Int,
    @SerialName("level_before") val levelBefore: Int,
    val level: Level,
    val streak: Int,
    @SerialName("streak_extended") val streakExtended: Boolean,
    val achievements: List<Unlocked>,
)

@Serializable
data class SessionResult(
    val score: Int,
    val correct: Int,
    val answered: Int,
    val accuracy: Double,
    @SerialName("best_combo") val bestCombo: Int,
    val perfect: Boolean,
    @SerialName("xp_capped") val xpCapped: Boolean,
    val progression: Outcome,
)

@Serializable
data class Session(
    val id: String,
    val mode: String,
    val category: String? = null,
    val status: String,
    @SerialName("total_questions") val total: Int,
    val answered: Int,
    val correct: Int,
    val score: Int,
    val combo: Int,
    val lives: Int? = null,
    @SerialName("remaining_ms") val remainingMs: Long? = null,
    val question: Question? = null,
    val result: SessionResult? = null,
) {
    val active get() = status == "active"
}

@Serializable
data class AnswerResult(
    val index: Int,
    val correct: Boolean,
    @SerialName("timed_out") val timedOut: Boolean,
    val points: Int,
    val solution: Answer,
    val explanation: String,
    val session: Session,
)

@Serializable
data class LeaderboardRow(
    val rank: Int,
    val username: String,
    val avatar: String,
    val country: String? = null,
    val level: Int,
    val score: Long,
    @SerialName("is_me") val isMe: Boolean,
)

@Serializable
data class Leaderboard(val items: List<LeaderboardRow>, val me: LeaderboardRow? = null)

@Serializable
data class Achievement(
    val code: String,
    val name: String,
    val description: String,
    val icon: String,
    val rarity: String,
    val xp: Int,
    val progress: Long,
    val threshold: Long,
    @SerialName("unlocked_at") val unlockedAt: String? = null,
)

@Serializable
data class Person(
    val id: String,
    val username: String,
    val avatar: String,
    val level: Int,
    val rating: Int,
    val relation: String,
)

@Serializable
data class QueueStatus(
    val status: String,
    @SerialName("duel_id") val duelId: String? = null,
    @SerialName("waited_ms") val waitedMs: Long,
)

@Serializable
data class DuelPlayer(
    val username: String,
    val avatar: String,
    val rating: Int,
    val division: String,
    val score: Int,
    val correct: Int,
    val answered: Boolean,
)

@Serializable
data class DuelRound(
    val round: Int,
    val prompt: String,
    val options: List<Option>,
    @SerialName("time_limit_ms") val timeLimitMs: Long,
    @SerialName("remaining_ms") val remainingMs: Long,
    @SerialName("my_choice") val myChoice: String? = null,
    val solution: String? = null,
    val explanation: String,
    @SerialName("opponent_choice") val opponentChoice: String? = null,
    @SerialName("my_points") val myPoints: Int,
    @SerialName("opponent_points") val opponentPoints: Int,
)

@Serializable
data class DuelResult(
    val outcome: String,
    val reason: String,
    @SerialName("rating_before") val ratingBefore: Int? = null,
    @SerialName("rating_delta") val ratingDelta: Int? = null,
    val xp: Int,
)

@Serializable
data class Duel(
    val id: String,
    val seq: Long,
    val kind: String,
    val state: String,
    val round: Int,
    @SerialName("total_rounds") val totalRounds: Int,
    @SerialName("remaining_ms") val remainingMs: Long,
    @SerialName("invite_code") val inviteCode: String? = null,
    val me: DuelPlayer? = null,
    val opponent: DuelPlayer? = null,
    val current: DuelRound? = null,
    val result: DuelResult? = null,
) {
    val over get() = state in setOf("FINISHED", "CANCELLED", "EXPIRED", "ABANDONED", "DISPUTED")
}

/** Un message temps réel peut arriver en double, en retard ou dans le désordre : seul un instantané plus récent remplace l'actuel. */
fun Duel?.mergedWith(next: Duel): Duel = if (this == null || id != next.id || next.seq >= seq) next else this

@Serializable
data class DuelHistoryItem(
    val id: String,
    val kind: String,
    val opponent: String,
    @SerialName("opponent_avatar") val avatar: String,
    val outcome: String,
    val score: Int,
    @SerialName("opponent_score") val opponentScore: Int,
    @SerialName("rating_delta") val ratingDelta: Int? = null,
)
