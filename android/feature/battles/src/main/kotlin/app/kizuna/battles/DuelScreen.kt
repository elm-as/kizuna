package app.kizuna.battles

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.Duel
import app.kizuna.domain.DuelHistoryItem
import app.kizuna.domain.DuelPlayer
import app.kizuna.domain.DuelRepository
import app.kizuna.ui.Avatar
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.Panel
import app.kizuna.ui.PrimaryButton
import app.kizuna.ui.ScreenTitle
import app.kizuna.ui.SecondaryButton
import app.kizuna.ui.SectionTitle
import app.kizuna.ui.TimerBar
import app.kizuna.ui.errorText
import app.kizuna.ui.rememberCountdown
import app.kizuna.ui.screenModel

/** [challenge] : pseudo d'un ami à défier dès l'ouverture. [invitation] : duel reçu depuis une notification. */
@Composable
fun DuelScreen(repo: DuelRepository, padding: PaddingValues, challenge: String? = null, invitation: String? = null) {
    val vm = screenModel { DuelViewModel(repo, challenge, invitation) }
    val state by vm.state.collectAsStateWithLifecycle()
    val duel = state.duel
    Page(padding = padding) {
        if (!state.connected && (state.searching || duel?.over == false)) Notice(stringResource(R.string.reconnecting))
        state.error?.let { Notice(errorText(it), stock = Kizuna.colors.pink) }
        when {
            duel == null && state.searching -> Searching(vm::stopSearch)
            duel == null -> Lobby(state, vm)
            duel.state == "WAITING" -> WaitingFriend(duel, vm::cancelInvite)
            duel.over -> Result(duel, state.busy, vm::rematch, vm::leave)
            else -> Match(duel, state.pendingChoice?.second, vm)
        }
    }
}

@Composable
private fun Lobby(state: DuelState, vm: DuelViewModel) {
    val c = Kizuna.colors
    var code by rememberSaveable { mutableStateOf("") }
    ScreenTitle(stringResource(R.string.tab_duels))
    state.notice?.let { Notice(stringResource(it)) }
    if (state.invitation != null) {
        Panel(Modifier.fillMaxWidth(), c.yellow, tone = true) {
            Text(stringResource(R.string.invited), style = MaterialTheme.typography.headlineMedium)
            Row(Modifier.padding(top = 12.dp), Arrangement.spacedBy(12.dp)) {
                PrimaryButton(stringResource(R.string.accept), vm::acceptInvitation, Modifier.weight(1f), busy = state.busy)
                SecondaryButton(stringResource(R.string.decline), vm::declineInvitation, Modifier.weight(1f))
            }
        }
    }
    Panel(Modifier.fillMaxWidth(), c.pink, tone = true, onClick = { vm.search("ranked") }, padding = PaddingValues(20.dp)) {
        Text(stringResource(R.string.ranked), style = MaterialTheme.typography.headlineLarge)
        Text(stringResource(R.string.ranked_help), style = MaterialTheme.typography.bodyLarge)
    }
    Panel(Modifier.fillMaxWidth(), c.sky, onClick = { vm.search("casual") }) {
        Text(stringResource(R.string.casual), style = MaterialTheme.typography.headlineMedium)
        Text(stringResource(R.string.casual_help))
    }
    SectionTitle(stringResource(R.string.with_friend), Modifier.padding(top = 8.dp))
    SecondaryButton(stringResource(R.string.create_code), { vm.invite() }, Modifier.fillMaxWidth(), enabled = !state.busy)
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
        OutlinedTextField(
            code, { code = it.uppercase().filter(Char::isLetterOrDigit).take(6) }, Modifier.weight(1f), label = { Text(stringResource(R.string.duel_code)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(KeyboardCapitalization.Characters, autoCorrectEnabled = false),
        )
        SecondaryButton(stringResource(R.string.join), { vm.join(code) }, enabled = code.length == 6 && !state.busy)
    }
    SectionTitle(stringResource(R.string.history), Modifier.padding(top = 8.dp))
    if (state.history?.isEmpty() == true) Text(stringResource(R.string.no_history), color = c.muted)
    state.history?.forEach { HistoryRow(it) }
}

@Composable
private fun outcomeLabel(o: String) = stringResource(when (o) { "win" -> R.string.win; "loss" -> R.string.loss; "draw" -> R.string.draw; else -> R.string.duel_cancelled })

@Composable
private fun HistoryRow(h: DuelHistoryItem) {
    Row(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}, Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
        Avatar(h.avatar, 40.dp)
        Column(Modifier.weight(1f)) {
            Text(h.opponent.ifEmpty { stringResource(R.string.deleted_player) }, style = MaterialTheme.typography.titleMedium)
            Text(outcomeLabel(h.outcome), color = if (h.outcome == "win") Kizuna.colors.right else Kizuna.colors.muted)
        }
        Column(horizontalAlignment = Alignment.End) {
            Text("${h.score} / ${h.opponentScore}", style = MaterialTheme.typography.titleMedium)
            h.ratingDelta?.let { Text(signed(it), color = Kizuna.colors.muted) }
        }
    }
}

private fun signed(n: Int) = if (n > 0) "+$n" else "$n"

@Composable
private fun Searching(onStop: () -> Unit) {
    Panel(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }, Kizuna.colors.sky, tone = true, padding = PaddingValues(24.dp)) {
        Text(stringResource(R.string.searching), style = MaterialTheme.typography.headlineLarge)
        Text(stringResource(R.string.searching_help), Modifier.padding(vertical = 12.dp))
        LinearProgressIndicator(Modifier.fillMaxWidth(), color = Kizuna.colors.spot, trackColor = Kizuna.colors.panel)
    }
    SecondaryButton(stringResource(R.string.cancel), onStop, Modifier.fillMaxWidth())
}

@Composable
private fun WaitingFriend(d: Duel, onCancel: () -> Unit) {
    val context = LocalContext.current
    val text = stringResource(R.string.share_text, d.inviteCode.orEmpty())
    Panel(Modifier.fillMaxWidth(), Kizuna.colors.mint, tone = true, padding = PaddingValues(24.dp)) {
        Text(stringResource(R.string.duel_code), style = MaterialTheme.typography.titleMedium)
        Text(d.inviteCode.orEmpty(), style = MaterialTheme.typography.displayMedium)
        Text(stringResource(R.string.waiting_friend), Modifier.padding(top = 8.dp))
    }
    PrimaryButton(stringResource(R.string.share_code), {
        context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null))
    }, Modifier.fillMaxWidth())
    SecondaryButton(stringResource(R.string.cancel), onCancel, Modifier.fillMaxWidth())
}

@Composable
private fun Match(d: Duel, pending: String?, vm: DuelViewModel) {
    val c = Kizuna.colors
    var leaving by rememberSaveable { mutableStateOf(false) }
    BackHandler { leaving = true }
    if (leaving) {
        AlertDialog({ leaving = false }, { TextButton({ leaving = false; vm.forfeit() }) { Text(stringResource(R.string.forfeit)) } },
            dismissButton = { TextButton({ leaving = false }) { Text(stringResource(R.string.stay)) } }, title = { Text(stringResource(R.string.quit_title)) }, text = { Text(stringResource(R.string.forfeit_body)) })
    }
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) {
        PlayerCard(stringResource(R.string.you), d.me, d.state == "IN_PROGRESS", Modifier.weight(1f))
        PlayerCard(d.opponent?.username?.ifEmpty { null } ?: stringResource(R.string.opponent), d.opponent, d.state == "IN_PROGRESS", Modifier.weight(1f))
    }
    val r = d.current
    if (d.state == "READY" || r == null) {
        val left = rememberCountdown("ready" + d.id, d.remainingMs)
        Panel(Modifier.fillMaxWidth().heightIn(min = 180.dp), c.yellow, tone = true, padding = PaddingValues(24.dp)) {
            Text(stringResource(R.string.get_ready), style = MaterialTheme.typography.headlineLarge)
            Text("${(left + 999) / 1000}", style = MaterialTheme.typography.displayLarge)
        }
        return
    }
    Text(stringResource(R.string.round_of, d.round, d.totalRounds), style = MaterialTheme.typography.titleMedium)
    val open = d.state == "IN_PROGRESS"
    if (open) TimerBar(rememberCountdown("${d.id}/${d.round}", r.remainingMs), r.timeLimitMs)
    Text(r.prompt, style = MaterialTheme.typography.titleLarge)
    val mine = r.myChoice ?: pending
    val haptics = LocalHapticFeedback.current
    LaunchedEffect(d.round, open) { if (!open) haptics.performHapticFeedback(if (r.myPoints > 0) HapticFeedbackType.Confirm else HapticFeedbackType.Reject) }
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        r.options.forEach { o ->
            // Le texte porte l'information, la couleur ne fait que l'appuyer.
            val marks = listOfNotNull(
                stringResource(R.string.correct).takeIf { !open && o.id == r.solution }, stringResource(R.string.you).takeIf { o.id == mine },
                (d.opponent?.username ?: stringResource(R.string.opponent)).takeIf { !open && o.id == r.opponentChoice },
            )
            Panel(
                Modifier.fillMaxWidth().heightIn(min = 60.dp).semantics(mergeDescendants = true) {},
                when { !open && o.id == r.solution -> c.mint; !open && o.id == mine -> c.pink; o.id == mine -> c.sky; else -> null },
                onClick = if (open && mine == null) ({ vm.answer(o.id) }) else null,
            ) {
                Text(o.label, style = MaterialTheme.typography.titleMedium)
                if (marks.isNotEmpty()) Text(marks.joinToString("  ·  "), style = MaterialTheme.typography.labelMedium)
            }
        }
    }
    if (!open) Text(r.explanation, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
    TextButton({ leaving = true }) { Text(stringResource(R.string.forfeit)) }
}

@Composable
private fun PlayerCard(name: String, p: DuelPlayer?, open: Boolean, modifier: Modifier) {
    if (p == null) return Box(modifier) {}
    Panel(modifier.semantics(mergeDescendants = true) {}, padding = PaddingValues(12.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(p.avatar, 40.dp)
            Column {
                Text(name, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, style = MaterialTheme.typography.titleMedium)
                Text("${p.score}", style = MaterialTheme.typography.headlineMedium)
            }
        }
        Text(if (!open) "${p.division}, ${p.rating}" else stringResource(if (p.answered) R.string.has_answered else R.string.is_thinking), Modifier.padding(top = 6.dp), style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
private fun Result(d: Duel, busy: Boolean, onRematch: () -> Unit, onLeave: () -> Unit) {
    val c = Kizuna.colors
    val r = d.result
    val played = d.state == "FINISHED" || d.state == "ABANDONED"
    Panel(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }, when (r?.outcome) { "win" -> c.yellow; "loss" -> c.pink; else -> c.sky }, tone = true, padding = PaddingValues(24.dp)) {
        Text(outcomeLabel(r?.outcome.orEmpty()), style = MaterialTheme.typography.displayMedium)
        val reason = when (r?.reason) {
            "opponent_left", "forfeit" -> if (r.outcome == "win") R.string.reason_left else R.string.reason_you_left
            "both_inactive" -> R.string.reason_idle
            "server_interruption" -> R.string.reason_outage
            "invitation_expired" -> R.string.reason_expired
            "declined", "replaced", "cancelled_by_creator" -> R.string.reason_declined
            else -> null
        }
        reason?.let { Text(stringResource(it), Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodyLarge) }
    }
    if (played) {
        Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) {
            listOf(stringResource(R.string.you) to d.me, (d.opponent?.username?.ifEmpty { null } ?: stringResource(R.string.opponent)) to d.opponent).forEach { (name, p) ->
                Panel(Modifier.weight(1f).semantics(mergeDescendants = true) {}) {
                    Text(name, style = MaterialTheme.typography.titleMedium)
                    Text("${p?.score ?: 0}", style = MaterialTheme.typography.displayMedium)
                    Text("${stringResource(R.string.right_answers)} : ${p?.correct ?: 0}/${d.totalRounds}", style = MaterialTheme.typography.labelMedium)
                }
            }
        }
        val delta = r?.ratingDelta
        val before = r?.ratingBefore
        if (delta != null && before != null) Text(stringResource(R.string.rating_change, before + delta, signed(delta)), style = MaterialTheme.typography.titleLarge)
        if ((r?.xp ?: 0) > 0) Text(stringResource(R.string.xp_gained, r!!.xp), color = c.spot, style = MaterialTheme.typography.headlineMedium)
        PrimaryButton(stringResource(R.string.rematch), onRematch, Modifier.fillMaxWidth(), busy = busy)
    }
    SecondaryButton(stringResource(R.string.close), onLeave, Modifier.fillMaxWidth())
}
