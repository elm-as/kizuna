package app.kizuna.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.kizuna.core.ui.R
import app.kizuna.domain.ApiException
import app.kizuna.domain.AuthRepository
import app.kizuna.ui.ArtPanel
import app.kizuna.ui.Caption
import app.kizuna.ui.Kizuna
import app.kizuna.ui.Notice
import app.kizuna.ui.Page
import app.kizuna.ui.PrimaryButton
import app.kizuna.ui.Shout
import app.kizuna.ui.Slant
import app.kizuna.ui.attempt
import app.kizuna.ui.bleed
import app.kizuna.ui.errorText
import app.kizuna.ui.screenModel
import app.kizuna.ui.slam
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

enum class AuthStep { LOGIN, REGISTER, FORGOT, RESET }

data class AuthState(val step: AuthStep = AuthStep.REGISTER, val busy: Boolean = false, val error: Throwable? = null, val notice: Int? = null)

class AuthViewModel(private val repo: AuthRepository) : ViewModel() {
    private val _state = MutableStateFlow(AuthState())
    val state = _state.asStateFlow()

    fun go(step: AuthStep) = _state.update { AuthState(step) }

    fun submit(email: String, password: String, username: String, code: String, language: String) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null, notice = null) }
        attempt({ e -> _state.update { it.copy(busy = false, error = e) } }) {
            when (_state.value.step) {
                AuthStep.LOGIN -> repo.login(email, password)
                AuthStep.REGISTER -> repo.register(email, password, username, language)
                AuthStep.FORGOT -> {
                    repo.forgotPassword(email)
                    _state.value = AuthState(AuthStep.RESET, notice = R.string.code_sent)
                }
                AuthStep.RESET -> {
                    repo.resetPassword(email, code, password)
                    _state.value = AuthState(AuthStep.LOGIN, notice = R.string.password_changed)
                }
            }
            _state.update { it.copy(busy = false) }
        }
    }
}

@Composable
fun AuthScreen(repo: AuthRepository) {
    val vm = screenModel { AuthViewModel(repo) }
    val state by vm.state.collectAsStateWithLifecycle()
    var email by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var username by rememberSaveable { mutableStateOf("") }
    var code by rememberSaveable { mutableStateOf("") }
    val language = if (LocalConfiguration.current.locales[0].language == "fr") "fr" else "en"
    val c = Kizuna.colors
    val invalid = (state.error as? ApiException)?.fields.orEmpty()

    Page(Modifier.background(c.paper).imePadding(), WindowInsets.safeDrawing.asPaddingValues(), maxWidth = 460.dp) {
        ArtPanel(R.drawable.couverture, Modifier.bleed().fillMaxWidth().heightIn(min = 400.dp), Slant(bottomRight = 30.dp), BiasAlignment(0f, -0.15f), frame = false) {
            Column(Modifier.align(Alignment.BottomStart).padding(start = 16.dp, top = 268.dp, end = 60.dp, bottom = 22.dp)) {
                Shout("Kizuna", Modifier.slam(from = 1.6f), MaterialTheme.typography.displayLarge)
                Caption(stringResource(R.string.tagline), Modifier.padding(start = 6.dp), MaterialTheme.typography.bodyLarge)
            }
        }
        state.notice?.let { Notice(stringResource(it)) }
        state.error?.let { Notice(errorText(it)) }

        Field(email, { email = it }, R.string.email, ContentType.EmailAddress, KeyboardType.Email, error = "email" in invalid)
        if (state.step == AuthStep.RESET) Field(code, { code = it }, R.string.code, ContentType.SmsOtpCode, KeyboardType.Text)
        if (state.step == AuthStep.REGISTER) Field(username, { username = it }, R.string.username, ContentType.NewUsername, KeyboardType.Text, help = R.string.username_help, error = "username" in invalid)
        if (state.step != AuthStep.FORGOT) {
            val fresh = state.step != AuthStep.LOGIN
            Field(
                password, { password = it }, if (state.step == AuthStep.RESET) R.string.new_password else R.string.password,
                if (fresh) ContentType.NewPassword else ContentType.Password, KeyboardType.Password,
                help = R.string.password_help.takeIf { fresh }, error = "password" in invalid || "new_password" in invalid,
            )
        }
        val ready = email.isNotBlank() && when (state.step) {
            AuthStep.LOGIN -> password.isNotEmpty()
            AuthStep.REGISTER -> password.length >= 10 && username.length >= 3
            AuthStep.FORGOT -> true
            AuthStep.RESET -> password.length >= 10 && code.isNotBlank()
        }
        PrimaryButton(
            stringResource(
                when (state.step) {
                    AuthStep.LOGIN -> R.string.sign_in
                    AuthStep.REGISTER -> R.string.create_account
                    AuthStep.FORGOT -> R.string.send_code
                    AuthStep.RESET -> R.string.set_password
                },
            ),
            { vm.submit(email, password, username, code, language) }, Modifier.fillMaxWidth(), enabled = ready, busy = state.busy,
        )
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            if (state.step != AuthStep.LOGIN) TextButton({ vm.go(AuthStep.LOGIN) }) { Text(stringResource(R.string.have_account)) }
            if (state.step == AuthStep.LOGIN) {
                TextButton({ vm.go(AuthStep.REGISTER) }) { Text(stringResource(R.string.no_account)) }
                TextButton({ vm.go(AuthStep.FORGOT) }) { Text(stringResource(R.string.forgot)) }
            }
        }
    }
}

@Composable
private fun Field(value: String, onChange: (String) -> Unit, label: Int, type: ContentType, keyboard: KeyboardType, help: Int? = null, error: Boolean = false) {
    OutlinedTextField(
        value, onChange, Modifier.fillMaxWidth().semantics { contentType = type },
        label = { Text(stringResource(label)) }, supportingText = help?.let { { Text(stringResource(it)) } }, isError = error, singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = keyboard, imeAction = ImeAction.Next, autoCorrectEnabled = false),
        visualTransformation = if (keyboard == KeyboardType.Password) PasswordVisualTransformation() else VisualTransformation.None,
    )
}
