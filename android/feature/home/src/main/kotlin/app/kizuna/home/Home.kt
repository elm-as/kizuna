package app.kizuna.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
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
import app.kizuna.ui.ArtPanel
import app.kizuna.ui.Avatar
import app.kizuna.ui.Caption
import app.kizuna.ui.ErrorState
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Load
import app.kizuna.ui.Loading
import app.kizuna.ui.Meter
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.Panel
import app.kizuna.ui.PaperButton
import app.kizuna.ui.SectionTitle
import app.kizuna.ui.Slant
import app.kizuna.ui.attempt
import app.kizuna.ui.rise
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
                Board(s.value.value.sections, onMode, onResume, onDuels, onRanking)
            }
        }
    }
}

/** Le serveur choisit les blocs et leur ordre ; les cases voisines s'emboîtent comme sur une planche. */
@Composable
private fun Board(sections: List<HomeSection>, onMode: (QuizMode) -> Unit, onResume: (String) -> Unit, onDuels: () -> Unit, onRanking: () -> Unit) {
    val quick = sections.find { it.type == "quick" }?.read<QuizMode>()
    val duel = sections.find { it.type == "duel" }?.read<DuelSummaryCard>()
    val first = sections.firstOrNull { it.type == "quick" || it.type == "duel" }?.type
    val wide = LocalConfiguration.current.screenWidthDp >= 760
    var above: String? = null // type du bloc précédent : une case ne se penche que si celle du dessus se penche
    for (section in sections) {
        val lean = !wide && (above == "daily" || above == "resume")
        above = section.type
        when (section.type) {
            "daily" -> section.read<QuizMode>()?.let {
                if (wide && quick != null && duel != null) Row(Modifier.fillMaxWidth().height(400.dp), Arrangement.spacedBy(12.dp)) {
                    Daily(it, Modifier.weight(1.3f).fillMaxHeight(), Slant()) { onMode(it) }
                    DuelTile(duel, Modifier.weight(1f).fillMaxHeight(), Slant(), onDuels)
                    QuickTile(quick, Modifier.weight(1f).fillMaxHeight(), Slant()) { onMode(quick) }
                } else Daily(it, Modifier.fillMaxWidth(), Slant(bottomRight = Lean)) { onMode(it) }
            }
            "resume" -> section.read<Session>()?.let { Resume(it, lean) { onResume(it.id) } }
            first -> if (!wide || sections.none { it.type == "daily" }) Neighbours(quick, duel, lean, onMode, onDuels)
            "ranking" -> section.read<Leaderboard>()?.let { Leaders(it, onRanking) }
            "modes" -> section.read<Items<QuizMode>>()?.let { Modes(it.items, onMode) }
        }
    }
}

private val Lean = 26.dp

@Composable
private fun ProgressHeader(p: Progress) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(20.dp), Alignment.Bottom) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.level_n, p.level), style = MaterialTheme.typography.headlineLarge)
            Meter(p.into.toFloat() / p.needed.coerceAtLeast(1))
            Text(stringResource(R.string.xp_progress, p.into, p.needed), color = Kizuna.colors.muted, style = MaterialTheme.typography.labelMedium)
        }
        Column(Modifier.semantics(mergeDescendants = true) {}, horizontalAlignment = Alignment.End) {
            Text("${p.streak.current}", color = if (p.streak.playedToday) Kizuna.colors.ink else Kizuna.colors.muted, style = MaterialTheme.typography.displayMedium)
            Text(stringResource(R.string.days_streak), style = MaterialTheme.typography.labelMedium)
        }
    }
    if (p.streak.current > 0 && !p.streak.playedToday) Text(stringResource(R.string.streak_todo), color = Kizuna.colors.spot, style = MaterialTheme.typography.labelLarge)
}

@Composable
private fun Daily(mode: QuizMode, modifier: Modifier, shape: Slant, onPlay: () -> Unit) {
    ArtPanel(R.drawable.defi, modifier.heightIn(min = 340.dp), shape, BiasAlignment(0.6f, -0.4f)) {
        Column(Modifier.align(Alignment.TopStart).fillMaxWidth(0.52f).padding(start = 12.dp, top = 12.dp, bottom = 100.dp), Arrangement.spacedBy(8.dp)) {
            Caption(mode.name, style = MaterialTheme.typography.headlineLarge)
            Caption(if (mode.played) stringResource(R.string.daily_done) else mode.description)
        }
        if (!mode.played) PaperButton(stringResource(R.string.play), onPlay, Modifier.align(Alignment.BottomStart).padding(start = 12.dp, bottom = 16.dp).widthIn(min = 150.dp))
    }
}

/** Duel et partie rapide, côte à côte ; l'une sous l'autre si les caractères sont très grands. */
@Composable
private fun Neighbours(quick: QuizMode?, duel: DuelSummaryCard?, lean: Boolean, onMode: (QuizMode) -> Unit, onDuels: () -> Unit) {
    val drop = if (lean) Lean else 0.dp
    if (quick == null || duel == null || LocalDensity.current.fontScale > 1.4f) {
        if (duel != null) DuelTile(duel, Modifier.fillMaxWidth().rise(drop), Slant(topLeft = drop), onDuels)
        if (quick != null) QuickTile(quick, if (duel == null) Modifier.fillMaxWidth().rise(drop) else Modifier.fillMaxWidth(), if (duel == null) Slant(topLeft = drop) else Slant()) { onMode(quick) }
        return
    }
    // Le haut suit la pente du bas de la case précédente : la gouttière garde partout la même largeur.
    Row(Modifier.fillMaxWidth().rise(drop).height(IntrinsicSize.Max), Arrangement.spacedBy(10.dp)) {
        DuelTile(duel, Modifier.weight(1f).fillMaxHeight(), Slant(topLeft = drop, topRight = drop / 2), onDuels)
        QuickTile(quick, Modifier.weight(1f).fillMaxHeight(), Slant(topLeft = drop / 2)) { onMode(quick) }
    }
}

@Composable
private fun DuelTile(duel: DuelSummaryCard, modifier: Modifier, shape: Slant, onClick: () -> Unit) =
    Tile(R.drawable.duel, stringResource(R.string.find_duel), "${duel.division}, ${duel.rating}", modifier, shape, BiasAlignment(0f, -0.2f), onClick)

@Composable
private fun QuickTile(quick: QuizMode, modifier: Modifier, shape: Slant, onClick: () -> Unit) =
    Tile(R.drawable.rapide, quick.name, quick.description, modifier, shape, BiasAlignment(0.6f, 0f), onClick)

@Composable
private fun Tile(art: Int, title: String, detail: String, modifier: Modifier, shape: Slant, crop: Alignment, onClick: () -> Unit) {
    ArtPanel(art, modifier.heightIn(min = 226.dp).semantics(mergeDescendants = true) {}, shape, crop, onClick = onClick) {
        Column(Modifier.align(Alignment.BottomStart).padding(10.dp).padding(top = 90.dp)) {
            Caption(title, style = MaterialTheme.typography.headlineSmall)
            Caption(detail, Modifier.offset(x = 8.dp, y = (-3).dp), style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
private fun Resume(s: Session, lean: Boolean, onClick: () -> Unit) {
    val drop = if (lean) Lean else 0.dp
    Panel(Modifier.fillMaxWidth().rise(drop), shape = Slant(topLeft = drop, bottomRight = if (LocalConfiguration.current.screenWidthDp >= 760) 0.dp else Lean), onClick = onClick, padding = PaddingValues(start = 16.dp, top = 14.dp + drop, end = 16.dp, bottom = 18.dp)) {
        Text(stringResource(R.string.resume), style = MaterialTheme.typography.titleLarge)
        Text(stringResource(R.string.resume_detail, s.correct, s.score))
    }
}

@Composable
private fun ModePanel(mode: QuizMode, tone: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Panel(modifier, if (mode.played) Kizuna.colors.quiet else null, tone = tone && !mode.played, onClick = onClick) {
        Text(mode.name, style = MaterialTheme.typography.titleLarge)
        Text(if (mode.played) stringResource(R.string.played) else mode.description, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun Leaders(b: Leaderboard, onClick: () -> Unit) {
    Panel(Modifier.fillMaxWidth(), onClick = onClick) {
        Text(stringResource(R.string.week_top), style = MaterialTheme.typography.titleLarge)
        b.items.forEach { r ->
            val picked = Kizuna.colors.picked
            Row(Modifier.fillMaxWidth().padding(top = 8.dp).background(if (r.isMe) picked.paper else Color.Transparent).padding(horizontal = 6.dp, vertical = 4.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { CompositionLocalProvider(LocalContentColor provides if (r.isMe) picked.ink else LocalContentColor.current) {
                Text("${r.rank}", Modifier.widthIn(min = 20.dp), style = MaterialTheme.typography.titleMedium)
                Avatar(r.avatar, 36.dp, lit = r.rank == 1)
                Text(r.username, Modifier.weight(1f), fontWeight = if (r.isMe) androidx.compose.ui.text.font.FontWeight.Bold else null)
                Text("${r.score}", style = MaterialTheme.typography.titleMedium)
            } }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Modes(modes: List<QuizMode>, onMode: (QuizMode) -> Unit) {
    SectionTitle(stringResource(R.string.all_modes), Modifier.padding(top = 8.dp))
    // Deux colonnes dès que la place le permet, une seule sur un petit écran ou avec de gros caractères.
    FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Arrangement.spacedBy(12.dp), maxItemsInEachRow = 3) {
        modes.filter { it.code != "quick" && it.challenge != "daily" }.forEachIndexed { i, m ->
            ModePanel(m, i % 3 == 0, Modifier.weight(1f).widthIn(min = 260.dp)) { if (!m.played) onMode(m) }
        }
    }
}
