package app.kizuna.home

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.Cached
import app.kizuna.domain.DuelSummaryCard
import app.kizuna.domain.Home
import app.kizuna.domain.HomeSection
import app.kizuna.domain.Items
import app.kizuna.domain.Leaderboard
import app.kizuna.domain.Progress
import app.kizuna.domain.QuizMode
import app.kizuna.domain.QuizRepository
import app.kizuna.domain.Session
import app.kizuna.ui.Avatar
import app.kizuna.ui.ErrorState
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Load
import app.kizuna.ui.Loading
import app.kizuna.ui.Meter
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.Panel
import app.kizuna.ui.PrimaryButton
import app.kizuna.ui.SectionTitle
import app.kizuna.ui.Stock
import app.kizuna.ui.attempt
import app.kizuna.ui.screenModel
import app.kizuna.ui.value
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.decodeFromJsonElement

class HomeViewModel(private val repo: QuizRepository) : ViewModel() {
    private val _state = MutableStateFlow<Load<Cached<Home>>>(Load.Loading)
    val state = _state.asStateFlow()
    private val _refreshing = MutableStateFlow(false)
    val refreshing = _refreshing.asStateFlow()

    fun refresh(byUser: Boolean = false) {
        _refreshing.value = byUser
        attempt({ if (_state.value.value == null) _state.value = Load.Failed(it); _refreshing.value = false }) {
            _state.value = Load.Ready(repo.home())
            _refreshing.value = false
        }
    }
}

private val json = Json { ignoreUnknownKeys = true }

/** Décode le contenu d'un bloc. Un bloc illisible est sauté : une évolution du serveur ne doit pas vider l'accueil. */
private inline fun <reified T> HomeSection.read(): T? = runCatching { json.decodeFromJsonElement<T>(data) }.getOrNull()

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(repo: QuizRepository, padding: PaddingValues, onMode: (QuizMode) -> Unit, onResume: (String) -> Unit, onDuels: () -> Unit, onRanking: () -> Unit) {
    val vm = screenModel { HomeViewModel(repo) }
    val state by vm.state.collectAsStateWithLifecycle()
    val refreshing by vm.refreshing.collectAsStateWithLifecycle()
    LifecycleResumeEffect(Unit) { vm.refresh(); onPauseOrDispose {} }

    when (val s = state) {
        Load.Loading -> Loading()
        is Load.Failed -> ErrorState(s.error, { vm.refresh() })
        is Load.Ready -> PullToRefreshBox(refreshing, { vm.refresh(byUser = true) }) {
            Page(padding = padding, maxWidth = 960.dp) {
                if (s.value.stale) Notice(stringResource(R.string.offline))
                ProgressHeader(s.value.value.progress)
                for (section in s.value.value.sections) {
                    when (section.type) {
                        "daily" -> section.read<QuizMode>()?.let { Daily(it) { onMode(it) } }
                        "resume" -> section.read<Session>()?.let { Resume(it) { onResume(it.id) } }
                        "quick" -> section.read<QuizMode>()?.let { ModePanel(it, Kizuna.colors.mint, Modifier.fillMaxWidth()) { onMode(it) } }
                        "duel" -> section.read<DuelSummaryCard>()?.let { DuelPanel(it, onDuels) }
                        "ranking" -> section.read<Leaderboard>()?.let { Leaders(it, onRanking) }
                        "modes" -> section.read<Items<QuizMode>>()?.let { Modes(it.items, onMode) }
                    }
                }
            }
        }
    }
}

@Composable
private fun ProgressHeader(p: Progress) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(20.dp), Alignment.Bottom) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.level_n, p.level), style = MaterialTheme.typography.headlineLarge)
            Meter(p.into.toFloat() / p.needed.coerceAtLeast(1))
            Text(stringResource(R.string.xp_progress, p.into, p.needed), color = Kizuna.colors.muted, style = MaterialTheme.typography.labelMedium)
        }
        Column(Modifier.semantics(mergeDescendants = true) {}, horizontalAlignment = Alignment.End) {
            Text("${p.streak.current}", color = if (p.streak.playedToday) Kizuna.colors.spot else Kizuna.colors.muted, style = MaterialTheme.typography.displayMedium)
            Text(stringResource(R.string.days_streak), style = MaterialTheme.typography.labelMedium)
        }
    }
    if (p.streak.current > 0 && !p.streak.playedToday) Text(stringResource(R.string.streak_todo), color = Kizuna.colors.spot, style = MaterialTheme.typography.labelLarge)
}

@Composable
private fun Daily(mode: QuizMode, onPlay: () -> Unit) {
    Panel(Modifier.fillMaxWidth(), Kizuna.colors.yellow, tone = true, padding = PaddingValues(20.dp)) {
        Text(mode.name, style = MaterialTheme.typography.displayMedium)
        Text(stringResource(R.string.daily_done).takeIf { mode.played } ?: mode.description, Modifier.padding(top = 6.dp, bottom = 16.dp), style = MaterialTheme.typography.bodyLarge)
        if (!mode.played) PrimaryButton(stringResource(R.string.play), onPlay, Modifier.widthIn(min = 160.dp))
    }
}

@Composable
private fun Resume(s: Session, onClick: () -> Unit) {
    Panel(Modifier.fillMaxWidth(), onClick = onClick) {
        Text(stringResource(R.string.resume), style = MaterialTheme.typography.titleLarge)
        Text(stringResource(R.string.resume_detail, s.correct, s.score))
    }
}

@Composable
private fun ModePanel(mode: QuizMode, stock: Stock, modifier: Modifier, onClick: () -> Unit) {
    Panel(modifier, stock, onClick = onClick) {
        Text(mode.name, style = MaterialTheme.typography.titleLarge)
        Text(if (mode.played) stringResource(R.string.played) else mode.description, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun DuelPanel(d: DuelSummaryCard, onClick: () -> Unit) {
    Panel(Modifier.fillMaxWidth(), Kizuna.colors.pink, tone = true, onClick = onClick) {
        Text(stringResource(R.string.find_duel), style = MaterialTheme.typography.headlineMedium)
        Text(stringResource(R.string.duel_pitch), Modifier.padding(vertical = 4.dp))
        Text("${d.division}, ${d.rating}", style = MaterialTheme.typography.labelLarge)
    }
}

@Composable
private fun Leaders(b: Leaderboard, onClick: () -> Unit) {
    Panel(Modifier.fillMaxWidth(), onClick = onClick) {
        Text(stringResource(R.string.week_top), style = MaterialTheme.typography.titleLarge)
        b.items.forEach { r ->
            Row(Modifier.fillMaxWidth().padding(top = 10.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                Text("${r.rank}", Modifier.widthIn(min = 20.dp), style = MaterialTheme.typography.titleMedium)
                Avatar(r.avatar, 32.dp)
                Text(r.username, Modifier.weight(1f), fontWeight = if (r.isMe) androidx.compose.ui.text.font.FontWeight.Bold else null)
                Text("${r.score}", style = MaterialTheme.typography.titleMedium)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Modes(modes: List<QuizMode>, onMode: (QuizMode) -> Unit) {
    val c = Kizuna.colors
    SectionTitle(stringResource(R.string.all_modes), Modifier.padding(top = 8.dp))
    // Deux colonnes dès que la place le permet, une seule sur un petit écran ou avec de gros caractères.
    FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Arrangement.spacedBy(12.dp), maxItemsInEachRow = 3) {
        modes.filter { it.code != "quick" && it.challenge != "daily" }.forEachIndexed { i, m ->
            ModePanel(m, listOf(c.sky, c.mint, c.pink, c.yellow)[i % 4], Modifier.weight(1f).widthIn(min = 260.dp)) { if (!m.played) onMode(m) }
        }
    }
}
