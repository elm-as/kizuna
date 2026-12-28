package app.kizuna.quiz

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.Answer
import app.kizuna.domain.Option
import app.kizuna.domain.Question
import app.kizuna.domain.QuizRepository
import app.kizuna.domain.Session
import app.kizuna.ui.ErrorState
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Loading
import app.kizuna.ui.Meter
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.Panel
import app.kizuna.ui.PrimaryButton
import app.kizuna.ui.ScreenTitle
import app.kizuna.ui.SecondaryButton
import app.kizuna.ui.Stat
import app.kizuna.ui.Stock
import app.kizuna.ui.TimerBar
import app.kizuna.ui.errorText
import app.kizuna.ui.rememberCountdown
import app.kizuna.ui.screenModel

@Composable
fun QuizScreen(repo: QuizRepository, entry: QuizEntry, padding: PaddingValues, onExit: () -> Unit) {
    val vm = screenModel { QuizViewModel(repo, entry) }
    val state by vm.state.collectAsStateWithLifecycle()
    var leaving by rememberSaveable { mutableStateOf(false) }
    val playing = state.stage is QuizStage.Asking || (state.stage is QuizStage.Verdict && state.session?.active == true)
    BackHandler(playing) { leaving = true }
    if (leaving) {
        AlertDialog(
            { leaving = false },
            { TextButton({ leaving = false; vm.quit(); onExit() }) { Text(stringResource(R.string.quit)) } },
            dismissButton = { TextButton({ leaving = false }) { Text(stringResource(R.string.stay)) } },
            title = { Text(stringResource(R.string.quit_title)) }, text = { Text(stringResource(R.string.quit_body)) },
        )
    }
    when (val s = state.stage) {
        QuizStage.Loading -> Loading()
        is QuizStage.Failed -> ErrorState(s.error, vm::open)
        is QuizStage.Setup -> Setup(s, padding, vm::start)
        is QuizStage.Asking -> Page(padding = padding) {
            Header(state.session!!, s.question)
            val limit = state.session!!.remainingMs?.coerceAtMost(s.question.remainingMs) ?: s.question.remainingMs
            val left = rememberCountdown(s.question.index, limit, vm::timeUp)
            TimerBar(left, s.question.timeLimitMs)
            state.error?.let { Notice(errorText(it), stock = Kizuna.colors.pink) }
            QuestionBody(s, vm)
        }
        is QuizStage.Verdict -> Page(padding = padding) {
            Header(state.session!!, s.question)
            state.error?.let { Notice(errorText(it), stock = Kizuna.colors.pink) }
            VerdictBody(s, state.reported, vm)
        }
        is QuizStage.Finished -> Results(s.session, padding, vm::replay, onExit)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Setup(s: QuizStage.Setup, padding: PaddingValues, onStart: (String?) -> Unit) = Page(padding = padding, maxWidth = 800.dp) {
    val c = Kizuna.colors
    ScreenTitle(stringResource(R.string.choose_category))
    FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Arrangement.spacedBy(12.dp), maxItemsInEachRow = 2) {
        Panel(Modifier.weight(1f).heightIn(min = 88.dp), c.yellow, tone = true, onClick = { onStart(null) }) { Text(stringResource(R.string.any_category), style = MaterialTheme.typography.titleLarge) }
        s.categories.forEachIndexed { i, cat ->
            Panel(Modifier.weight(1f).heightIn(min = 88.dp), listOf(c.pink, c.sky, c.mint)[i % 3], onClick = { onStart(cat.id) }) { Text(cat.name, style = MaterialTheme.typography.titleLarge) }
        }
    }
}

@Composable
private fun Header(s: Session, q: Question) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp), Alignment.CenterVertically) {
        Text(
            if (s.total > 0) stringResource(R.string.question_of, q.index + 1, s.total) else stringResource(R.string.question_n, q.index + 1),
            Modifier.weight(1f), style = MaterialTheme.typography.titleMedium,
        )
        s.lives?.let { Text(stringResource(R.string.lives, it), style = MaterialTheme.typography.labelLarge) }
        if (s.combo > 1) Text(stringResource(R.string.combo, s.combo), color = Kizuna.colors.spot, style = MaterialTheme.typography.labelLarge)
        Text("${s.score}", style = MaterialTheme.typography.headlineMedium)
    }
}

@Composable
private fun QuestionBody(s: QuizStage.Asking, vm: QuizViewModel) {
    val q = s.question
    Text(q.prompt, Modifier.padding(vertical = 8.dp), style = MaterialTheme.typography.titleLarge)
    q.hints.forEachIndexed { i, h ->
        Column(Modifier.semantics(mergeDescendants = true) {}) {
            Text(stringResource(R.string.hint_n, i + 1), color = Kizuna.colors.muted, style = MaterialTheme.typography.labelMedium)
            Text(h, style = MaterialTheme.typography.bodyLarge)
        }
    }
    when (q.interaction) {
        "ordering" -> Ordering(q, s.draft, vm)
        "matching" -> Matching(q, s.draft, vm)
        "text" -> OutlinedTextField(
            s.draft.text.orEmpty(), { t -> vm.draft { Answer(text = t.take(200)) } }, Modifier.fillMaxWidth(), label = { Text(stringResource(R.string.your_answer)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done, autoCorrectEnabled = false), keyboardActions = KeyboardActions { if (s.draft.isComplete(q)) vm.submit() },
        )
        else -> Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            q.options.forEach { o -> OptionPanel(o.label, if (s.draft.choice == o.id) Kizuna.colors.sky else null) { vm.choose(o.id) } }
        }
    }
    if (q.interaction in setOf("ordering", "matching", "text")) {
        PrimaryButton(stringResource(R.string.validate), vm::submit, Modifier.fillMaxWidth(), enabled = s.draft.isComplete(q), busy = s.sending)
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        if (q.hints.size < q.hintsTotal) TextButton(vm::hint) { Text(stringResource(R.string.hint)) }
        TextButton(vm::skip) { Text(stringResource(R.string.skip)) }
    }
}

@Composable
private fun OptionPanel(label: String, stock: Stock?, mark: String? = null, onClick: (() -> Unit)?) {
    Panel(
        Modifier.fillMaxWidth().heightIn(min = 60.dp).semantics(mergeDescendants = true) { mark?.let { stateDescription = it } }, stock,
        onClick = onClick, padding = PaddingValues(horizontal = 16.dp, vertical = 16.dp),
    ) { Text(label, style = MaterialTheme.typography.titleMedium) }
}

@Composable
private fun Ordering(q: Question, draft: Answer, vm: QuizViewModel) = Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
    Text(stringResource(R.string.order_help), color = Kizuna.colors.muted)
    q.options.forEach { o ->
        val at = draft.order.orEmpty().indexOf(o.id)
        OptionPanel(if (at >= 0) "${at + 1}. ${o.label}" else o.label, if (at >= 0) Kizuna.colors.sky else null, if (at >= 0) stringResource(R.string.position_n, at + 1) else null) { vm.draft { it.toggleOrder(o.id) } }
    }
    TextButton({ vm.draft { Answer() } }, enabled = !draft.order.isNullOrEmpty()) { Text(stringResource(R.string.restart)) }
}

@Composable
private fun Matching(q: Question, draft: Answer, vm: QuizViewModel) {
    val c = Kizuna.colors
    var picked by remember(q.index) { mutableStateOf<String?>(null) }
    val tints = listOf(c.yellow, c.sky, c.pink, c.mint, c.yellow)
    val pairs = draft.pairs.orEmpty()
    fun label(list: List<Option>, id: String?) = list.find { it.id == id }?.label
    Text(stringResource(R.string.match_help), color = c.muted)
    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(10.dp)) {
            q.left.forEachIndexed { i, o ->
                // Le numéro double la couleur : l'association reste lisible sans distinguer les teintes.
                OptionPanel(if (o.id in pairs) "${i + 1}. ${o.label}" else o.label, if (picked == o.id) Stock(c.ink, c.paper) else tints[i].takeIf { o.id in pairs }, label(q.right, pairs[o.id])?.let { stringResource(R.string.paired_with, it) }) { picked = o.id }
            }
        }
        Column(Modifier.weight(1f), Arrangement.spacedBy(10.dp)) {
            q.right.forEach { o ->
                val owner = q.left.indexOfFirst { pairs[it.id] == o.id }
                OptionPanel(if (owner >= 0) "${owner + 1}. ${o.label}" else o.label, tints.getOrNull(owner), q.left.getOrNull(owner)?.let { stringResource(R.string.paired_with, it.label) }) {
                    picked?.let { l -> vm.draft { it.pair(l, o.id) }; picked = q.left.firstOrNull { it.id != l && it.id !in pairs }?.id }
                }
            }
        }
    }
}

private fun Question.describe(a: Answer): String = when (interaction) {
    "ordering" -> a.order.orEmpty().joinToString(" → ") { id -> options.first { it.id == id }.label }
    "matching" -> left.joinToString("\n") { l -> "${l.label} : ${right.first { it.id == a.pairs?.get(l.id) }.label}" }
    "text" -> a.text.orEmpty()
    else -> options.first { it.id == a.choice }.label
}

@Composable
private fun VerdictBody(s: QuizStage.Verdict, reported: Boolean, vm: QuizViewModel) {
    val c = Kizuna.colors
    val r = s.result
    val haptics = LocalHapticFeedback.current
    LaunchedEffect(s.question.index) { haptics.performHapticFeedback(if (r.correct) HapticFeedbackType.Confirm else HapticFeedbackType.Reject) }
    var asking by remember { mutableStateOf(false) }
    Panel(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }, if (r.correct) c.mint else c.pink, tone = true, padding = PaddingValues(20.dp)) {
        Text(stringResource(if (r.correct) R.string.correct else if (r.timedOut) R.string.time_up else R.string.wrong), style = MaterialTheme.typography.headlineLarge)
        if (r.correct) Text(stringResource(R.string.points_won, r.points), style = MaterialTheme.typography.titleLarge)
    }
    Text(s.question.prompt, style = MaterialTheme.typography.titleMedium)
    if (s.question.interaction == "choice" || s.question.interaction == "boolean") {
        s.question.options.forEach { o ->
            val mark = when (o.id) {
                r.solution.choice -> stringResource(R.string.correct)
                s.given?.choice -> stringResource(R.string.your_answer)
                else -> null
            }
            OptionPanel(if (mark == null) o.label else "${o.label}  ·  $mark", if (o.id == r.solution.choice) c.mint else if (o.id == s.given?.choice) c.pink else null, onClick = null)
        }
    } else {
        Text(stringResource(R.string.the_answer, s.question.describe(r.solution)), style = MaterialTheme.typography.titleMedium)
    }
    Text(r.explanation, style = MaterialTheme.typography.bodyLarge)
    PrimaryButton(stringResource(if (r.session.active) R.string.next else R.string.see_result), vm::next, Modifier.fillMaxWidth())
    if (reported) Text(stringResource(R.string.reported), color = c.muted) else TextButton({ asking = true }) { Text(stringResource(R.string.report)) }
    if (asking) {
        AlertDialog({ asking = false }, { TextButton({ asking = false }) { Text(stringResource(R.string.cancel)) } }, title = { Text(stringResource(R.string.report)) }, text = {
            Column {
                listOf("wrong_answer" to R.string.report_wrong, "ambiguous" to R.string.report_ambiguous, "typo" to R.string.report_typo).forEach { (code, label) ->
                    TextButton({ asking = false; vm.report(code) }) { Text(stringResource(label)) }
                }
            }
        })
    }
}

@Composable
private fun Results(s: Session, padding: PaddingValues, onReplay: () -> Unit, onExit: () -> Unit) = Page(padding = padding) {
    val c = Kizuna.colors
    val r = s.result
    Panel(Modifier.fillMaxWidth(), if (r?.perfect == true) c.yellow else c.sky, tone = true, padding = PaddingValues(24.dp)) {
        Text(stringResource(if (r?.perfect == true) R.string.perfect else R.string.finished), style = MaterialTheme.typography.headlineLarge)
        Text("${s.score}", style = MaterialTheme.typography.displayLarge)
    }
    if (r != null) {
        Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp)) {
            Stat(stringResource(R.string.right_answers), "${r.correct}/${r.answered}", Modifier.weight(1f))
            Stat(stringResource(R.string.accuracy), "${(r.accuracy * 100).toInt()} %", Modifier.weight(1f))
            Stat(stringResource(R.string.best_combo), "${r.bestCombo}", Modifier.weight(1f))
        }
        val p = r.progression
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(stringResource(R.string.xp_gained, p.xpGained), color = c.spot, style = MaterialTheme.typography.headlineMedium)
            Meter(p.level.into.toFloat() / p.level.needed.coerceAtLeast(1))
            Text(
                if (p.level.level > p.levelBefore) stringResource(R.string.level_up, p.level.level) else stringResource(R.string.xp_progress, p.level.into, p.level.needed),
                style = MaterialTheme.typography.labelLarge,
            )
            if (r.xpCapped) Text(stringResource(R.string.xp_capped), color = c.muted)
        }
        p.achievements.forEach { a ->
            Panel(Modifier.fillMaxWidth(), c.yellow) {
                Text(stringResource(R.string.unlocked), style = MaterialTheme.typography.labelMedium)
                Text(a.name, style = MaterialTheme.typography.titleLarge)
                Text(stringResource(R.string.xp_gained, a.xp))
            }
        }
    }
    if (s.mode != "daily" && s.mode != "weekly") PrimaryButton(stringResource(R.string.again), onReplay, Modifier.fillMaxWidth())
    SecondaryButton(stringResource(R.string.go_home), onExit, Modifier.fillMaxWidth())
}
