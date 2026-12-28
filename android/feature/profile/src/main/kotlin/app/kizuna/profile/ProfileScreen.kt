package app.kizuna.profile

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.Achievement
import app.kizuna.domain.AuthRepository
import app.kizuna.domain.Me
import app.kizuna.domain.Person
import app.kizuna.domain.ProfileChange
import app.kizuna.domain.ProfileRepository
import app.kizuna.ui.Avatar
import app.kizuna.ui.Avatars
import app.kizuna.ui.ErrorState
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Load
import app.kizuna.ui.Loading
import app.kizuna.ui.Meter
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.Panel
import app.kizuna.ui.PrimaryButton
import app.kizuna.ui.ScreenTitle
import app.kizuna.ui.SecondaryButton
import app.kizuna.ui.SectionTitle
import app.kizuna.ui.Stat
import app.kizuna.ui.errorText
import app.kizuna.ui.screenModel

@Composable
fun ProfileScreen(
    repo: ProfileRepository,
    auth: AuthRepository,
    padding: PaddingValues,
    theme: String,
    onTheme: (String) -> Unit,
    onChallenge: (String) -> Unit,
) {
    val vm = screenModel { ProfileViewModel(repo, auth) }
    val state by vm.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(Unit) { vm.refresh(); onPauseOrDispose {} }
    when (val d = state.data) {
        Load.Loading -> Loading()
        is Load.Failed -> ErrorState(d.error, vm::refresh)
        is Load.Ready -> Page(padding = padding) {
            val (me, progress, achievements, people) = d.value
            Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
                Avatar(me.avatar, 88.dp)
                Column {
                    ScreenTitle(me.username)
                    if (me.bio.isNotEmpty()) Text(me.bio)
                }
            }
            state.error?.let { Notice(errorText(it), stock = Kizuna.colors.pink) }
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp)) {
                Stat(stringResource(R.string.level), "${progress.level}", Modifier.weight(1f))
                Stat("XP", "${progress.xp}", Modifier.weight(1f))
                Stat(stringResource(R.string.days_streak), "${progress.streak.current}", Modifier.weight(1f))
            }
            if (!me.emailVerified) VerifyEmail(me, vm)
            Friends(people, state.results, vm, onChallenge)
            SectionTitle(stringResource(R.string.achievements), Modifier.padding(top = 8.dp))
            achievements.forEach { AchievementRow(it) }
            SettingsSection(me, theme, onTheme, vm)
        }
    }
}

@Composable
private fun VerifyEmail(me: Me, vm: ProfileViewModel) {
    var code by rememberSaveable { mutableStateOf("") }
    Panel(Modifier.fillMaxWidth(), Kizuna.colors.yellow) {
        Text(stringResource(R.string.verify_title), style = MaterialTheme.typography.titleLarge)
        Text(stringResource(R.string.verify_body, me.email), Modifier.padding(vertical = 8.dp))
        OutlinedTextField(code, { code = it.take(9) }, Modifier.fillMaxWidth(), label = { Text(stringResource(R.string.code)) }, singleLine = true)
        Row(Modifier.padding(top = 12.dp), Arrangement.spacedBy(12.dp)) {
            PrimaryButton(stringResource(R.string.verify), { vm.verify(code) }, Modifier.weight(1f), enabled = code.length >= 8)
            SecondaryButton(stringResource(R.string.resend), vm::resend, Modifier.weight(1f))
        }
    }
}

@Composable
private fun Friends(people: List<Person>, results: List<Person>?, vm: ProfileViewModel, onChallenge: (String) -> Unit) {
    var text by rememberSaveable { mutableStateOf("") }
    SectionTitle(stringResource(R.string.friends), Modifier.padding(top = 8.dp))
    OutlinedTextField(text, { text = it; vm.search(it) }, Modifier.fillMaxWidth(), label = { Text(stringResource(R.string.find_player)) }, singleLine = true)
    val shown = results ?: people
    if (shown.isEmpty()) Text(stringResource(if (results == null) R.string.no_friends else R.string.no_player), color = Kizuna.colors.muted)
    shown.forEach { PersonRow(it, vm, onChallenge) }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PersonRow(p: Person, vm: ProfileViewModel, onChallenge: (String) -> Unit) {
    var blocking by rememberSaveable(p.id) { mutableStateOf(false) }
    if (blocking) {
        AlertDialog(
            { blocking = false },
            { TextButton({ blocking = false; vm.block(p) }) { Text(stringResource(R.string.block), color = Kizuna.colors.wrong) } },
            dismissButton = { TextButton({ blocking = false }) { Text(stringResource(R.string.cancel)) } },
            title = { Text(stringResource(R.string.block_title, p.username)) }, text = { Text(stringResource(R.string.block_body)) },
        )
    }
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
        Avatar(p.avatar, 44.dp)
        Column(Modifier.weight(1f)) {
            Text(p.username, style = MaterialTheme.typography.titleMedium)
            Text(
                when (p.relation) {
                    "request_sent" -> stringResource(R.string.request_sent)
                    "request_received" -> stringResource(R.string.request_received)
                    else -> stringResource(R.string.level_n, p.level)
                },
                color = Kizuna.colors.muted, style = MaterialTheme.typography.labelMedium,
            )
            FlowRow {
                when (p.relation) {
                    "friend" -> {
                        TextButton({ onChallenge(p.username) }) { Text(stringResource(R.string.challenge)) }
                        TextButton({ vm.remove(p) }) { Text(stringResource(R.string.remove)) }
                    }
                    "request_received" -> {
                        TextButton({ vm.accept(p) }) { Text(stringResource(R.string.accept)) }
                        TextButton({ vm.remove(p) }) { Text(stringResource(R.string.decline)) }
                    }
                    "request_sent" -> TextButton({ vm.remove(p) }) { Text(stringResource(R.string.cancel)) }
                    else -> TextButton({ vm.request(p) }) { Text(stringResource(R.string.add)) }
                }
                TextButton({ blocking = true }) { Text(stringResource(R.string.block)) }
            }
        }
    }
}

@Composable
private fun AchievementRow(a: Achievement) {
    val done = a.unlockedAt != null
    Panel(Modifier.fillMaxWidth().alpha(if (done) 1f else 0.85f), if (done) Kizuna.colors.yellow else null, padding = PaddingValues(14.dp)) {
        Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
            Text(a.name, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
            Text("${a.xp} XP", style = MaterialTheme.typography.labelLarge)
        }
        Text(a.description, style = MaterialTheme.typography.bodyMedium)
        if (!done) {
            Meter(a.progress.toFloat() / a.threshold.coerceAtLeast(1), Modifier.padding(top = 8.dp), Kizuna.colors.ink)
            Text("${a.progress} / ${a.threshold}", style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
private fun Choice(title: Int, selected: String, options: List<Pair<String, Int>>, onSelect: (String) -> Unit) = Column {
    Text(stringResource(title), style = MaterialTheme.typography.titleMedium)
    Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
        options.forEach { (v, l) -> FilterChip(v == selected, { onSelect(v) }, { Text(stringResource(l)) }) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SettingsSection(me: Me, theme: String, onTheme: (String) -> Unit, vm: ProfileViewModel) {
    var deleting by rememberSaveable { mutableStateOf(false) }
    SectionTitle(stringResource(R.string.settings), Modifier.padding(top = 8.dp))
    Text(stringResource(R.string.avatar), style = MaterialTheme.typography.titleMedium)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Avatars.forEach { key ->
            val label = stringResource(R.string.avatar_n, key)
            Avatar(key, 56.dp, Modifier.alpha(if (key == me.avatar) 1f else 0.45f).selectable(key == me.avatar, role = Role.RadioButton) { vm.update(ProfileChange(avatar = key)) }.semantics { contentDescription = label })
        }
    }
    Choice(R.string.theme, theme, listOf("SYSTEM" to R.string.theme_system, "LIGHT" to R.string.theme_light, "DARK" to R.string.theme_dark), onTheme)
    // Le nom d'une langue s'écrit dans cette langue.
    Column {
        Text(stringResource(R.string.language), style = MaterialTheme.typography.titleMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("fr" to "Français", "en" to "English").forEach { (v, l) -> FilterChip(v == me.language, { vm.update(ProfileChange(language = v)) }, { Text(l) }) }
        }
    }
    Choice(R.string.visibility, me.visibility, listOf("public" to R.string.vis_public, "friends" to R.string.vis_friends, "private" to R.string.vis_private)) { vm.update(ProfileChange(visibility = it)) }
    SecondaryButton(stringResource(R.string.logout), vm::logout, Modifier.fillMaxWidth())
    TextButton({ deleting = true }) { Text(stringResource(R.string.delete_account), color = Kizuna.colors.wrong) }
    if (deleting) {
        var password by rememberSaveable { mutableStateOf("") }
        AlertDialog(
            { deleting = false },
            { TextButton({ deleting = false; vm.delete(password) }, enabled = password.isNotEmpty()) { Text(stringResource(R.string.delete_confirm), color = Kizuna.colors.wrong) } },
            dismissButton = { TextButton({ deleting = false }) { Text(stringResource(R.string.cancel)) } },
            title = { Text(stringResource(R.string.delete_account)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(stringResource(R.string.delete_body))
                    OutlinedTextField(password, { password = it }, label = { Text(stringResource(R.string.password)) }, singleLine = true, visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                }
            },
        )
    }
}
