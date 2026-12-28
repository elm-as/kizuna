package app.kizuna.profile

import androidx.lifecycle.ViewModel
import app.kizuna.domain.Achievement
import app.kizuna.domain.AuthRepository
import app.kizuna.domain.Me
import app.kizuna.domain.Person
import app.kizuna.domain.ProfileChange
import app.kizuna.domain.ProfileRepository
import app.kizuna.domain.Progress
import app.kizuna.ui.Load
import app.kizuna.ui.attempt
import app.kizuna.ui.value
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class ProfileData(val me: Me, val progress: Progress, val achievements: List<Achievement>, val people: List<Person>)

data class ProfileState(
    val data: Load<ProfileData> = Load.Loading,
    val results: List<Person>? = null,
    val busy: Boolean = false,
    val error: Throwable? = null,
)

class ProfileViewModel(private val repo: ProfileRepository, private val auth: AuthRepository) : ViewModel() {
    private val _state = MutableStateFlow(ProfileState())
    val state = _state.asStateFlow()
    private var search: Job? = null
    private var query = ""

    fun refresh() {
        attempt({ e -> _state.update { if (it.data.value == null) it.copy(data = Load.Failed(e)) else it.copy(error = e) } }) { load() }
    }

    private suspend fun load() {
        val data = ProfileData(repo.me(), repo.progress(), repo.achievements(), repo.people())
        _state.update { it.copy(data = Load.Ready(data)) }
    }

    private fun act(block: suspend () -> Unit) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null) }
        attempt({ e -> _state.update { it.copy(busy = false, error = e) } }) { block(); _state.update { it.copy(busy = false) } }
    }

    fun update(change: ProfileChange) = act {
        val me = repo.update(change)
        _state.update { s -> s.data.value?.let { s.copy(data = Load.Ready(it.copy(me = me))) } ?: s }
    }

    fun verify(code: String) = act { repo.verifyEmail(code); load() }
    fun resend() = act { repo.resendCode() }
    fun logout() = act { auth.logout() }
    fun delete(password: String) = act { repo.deleteAccount(password) }

    fun search(text: String) {
        query = text.trim()
        search?.cancel()
        if (query.length < 2) return _state.update { it.copy(results = null) }
        search = attempt({ e -> _state.update { it.copy(error = e) } }) {
            delay(300) // attend la fin de la frappe
            val found = repo.search(query)
            _state.update { it.copy(results = found, error = null) }
        }
    }

    private fun social(block: suspend () -> Unit) = act { block(); load(); if (query.length >= 2) search(query) }
    fun request(p: Person) = social { repo.requestFriend(p.username) }
    fun accept(p: Person) = social { repo.acceptFriend(p.id) }
    fun remove(p: Person) = social { repo.removeFriend(p.id) }
    fun block(p: Person) = social { repo.block(p.username) }
}
