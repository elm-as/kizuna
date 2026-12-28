package app.kizuna.rankings

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.Leaderboard
import app.kizuna.domain.LeaderboardRow
import app.kizuna.domain.QuizRepository
import app.kizuna.ui.Avatar
import app.kizuna.ui.ErrorState
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Load
import app.kizuna.ui.Loading
import app.kizuna.ui.Page
import app.kizuna.ui.ScreenTitle
import app.kizuna.ui.attempt
import app.kizuna.ui.screenModel
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class RankingState(val board: String = "xp", val period: String = "week", val scope: String = "global", val rows: Load<Leaderboard> = Load.Loading)

class RankingViewModel(private val repo: QuizRepository) : ViewModel() {
    private val _state = MutableStateFlow(RankingState())
    val state = _state.asStateFlow()
    private var job: Job? = null

    fun select(board: String = _state.value.board, period: String = _state.value.period, scope: String = _state.value.scope) {
        // La cote des duels n'a pas de version hebdomadaire.
        val p = if (board == "duel") "all" else period
        val changed = _state.value.let { it.board != board || it.period != p || it.scope != scope }
        _state.update { it.copy(board = board, period = p, scope = scope, rows = if (changed) Load.Loading else it.rows) }
        job?.cancel() // une réponse lente d'un ancien filtre ne doit pas écraser la nouvelle
        job = attempt({ e -> _state.update { it.copy(rows = Load.Failed(e)) } }) {
            val rows = repo.leaderboard(board, p, scope)
            _state.update { it.copy(rows = Load.Ready(rows)) }
        }
    }
}

@Composable
fun RankingScreen(repo: QuizRepository, padding: PaddingValues) {
    val vm = screenModel { RankingViewModel(repo) }
    val s by vm.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(Unit) { vm.select(); onPauseOrDispose {} }
    Page(padding = padding) {
        ScreenTitle(stringResource(R.string.tab_ranking))
        Column {
            Filters(s.board, listOf("xp" to R.string.board_xp, "duel" to R.string.board_duel, "quiz" to R.string.board_quiz)) { vm.select(board = it) }
            if (s.board != "duel") Filters(s.period, listOf("week" to R.string.period_week, "month" to R.string.period_month, "all" to R.string.period_all)) { vm.select(period = it) }
            Filters(s.scope, listOf("global" to R.string.scope_global, "country" to R.string.scope_country, "friends" to R.string.scope_friends)) { vm.select(scope = it) }
        }
        when (val r = s.rows) {
            Load.Loading -> Loading(Modifier.heightIn(max = 240.dp))
            is Load.Failed -> ErrorState(r.error, { vm.select() }, Modifier.heightIn(max = 320.dp))
            is Load.Ready -> {
                if (r.value.items.isEmpty()) Text(stringResource(R.string.ranking_empty), color = Kizuna.colors.muted)
                Column { r.value.items.forEach { Entry(it) } }
                val me = r.value.me
                if (me != null && r.value.items.none { it.isMe }) Entry(me)
            }
        }
    }
}

@Composable
private fun Filters(selected: String, options: List<Pair<String, Int>>, onSelect: (String) -> Unit) {
    Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
        options.forEach { (v, l) -> FilterChip(v == selected, { onSelect(v) }, { Text(stringResource(l)) }) }
    }
}

@Composable
private fun Entry(r: LeaderboardRow) {
    val c = Kizuna.colors
    val ink = if (r.isMe) c.picked.ink else c.ink
    Row(
        Modifier.fillMaxWidth().background(if (r.isMe) c.picked.paper else Color.Transparent).padding(horizontal = 8.dp, vertical = 10.dp).semantics(mergeDescendants = true) {},
        Arrangement.spacedBy(12.dp), Alignment.CenterVertically,
    ) {
        Text("${r.rank}", Modifier.widthIn(min = 36.dp), color = ink, style = if (r.rank <= 3) MaterialTheme.typography.headlineMedium else MaterialTheme.typography.titleMedium)
        Avatar(r.avatar, if (r.rank <= 3) 56.dp else 44.dp, lit = r.rank == 1)
        Column(Modifier.weight(1f)) {
            Text(r.username, color = ink, style = MaterialTheme.typography.titleMedium)
            Text(listOfNotNull(stringResource(R.string.level_n, r.level), r.country).joinToString(", "), color = if (r.isMe) ink else c.muted, style = MaterialTheme.typography.labelMedium)
        }
        Text("${r.score}", color = ink, style = MaterialTheme.typography.titleLarge)
    }
}
