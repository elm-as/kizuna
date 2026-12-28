package app.kizuna.battles

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.kizuna.core.ui.R
import app.kizuna.domain.ApiException
import app.kizuna.domain.Duel
import app.kizuna.domain.DuelHistoryItem
import app.kizuna.domain.DuelRepository
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.mergedWith
import app.kizuna.ui.attempt
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DuelState(
    val searching: Boolean = false,
    val duel: Duel? = null,
    val invitation: String? = null,
    val history: List<DuelHistoryItem>? = null,
    val connected: Boolean = true,
    /** Choix envoyé, pas encore confirmé par un instantané. */
    val pendingChoice: Pair<Int, String>? = null,
    val busy: Boolean = false,
    val error: Throwable? = null,
    val notice: Int? = null,
)

class DuelViewModel(private val repo: DuelRepository, challenge: String?, private val invitation: String?) : ViewModel() {
    private val _state = MutableStateFlow(DuelState(invitation = invitation))
    val state = _state.asStateFlow()

    init {
        viewModelScope.launch { repo.events.collect(::onEvent) }
        viewModelScope.launch {
            // Repli : tant que le temps réel est coupé, on relit l'état toutes les deux secondes.
            _state.map { !it.connected && (it.searching || it.duel?.over == false) }.distinctUntilChanged().collectLatest { polling ->
                while (polling) { sync(); delay(2_000) }
            }
        }
        attempt({}) { sync() }
        loadHistory()
        if (challenge != null) invite(challenge)
    }

    private fun onEvent(e: LiveEvent) {
        when (e) {
            LiveEvent.Connected -> { _state.update { it.copy(connected = true) }; attempt({}) { sync() } }
            LiveEvent.Disconnected -> _state.update { it.copy(connected = false) }
            LiveEvent.SearchEnded -> _state.update { it.copy(searching = false, notice = R.string.no_opponent) }
            is LiveEvent.Invitation -> _state.update { if (it.duel == null) it.copy(invitation = e.duelId) else it }
            is LiveEvent.DuelState -> apply(e.duel)
        }
    }

    private fun apply(next: Duel) {
        val before = _state.value.duel
        // Un instantané tardif d'un ancien duel ne doit pas remplacer celui qui se joue.
        if (before != null && before.id != next.id && !before.over && before.state != "WAITING") return
        _state.update { it.copy(duel = it.duel.mergedWith(next), searching = false, invitation = null, notice = null, pendingChoice = it.pendingChoice?.takeIf { p -> p.first == next.round && next.current?.myChoice == null }) }
        if (next.over && before?.over != true) loadHistory()
    }

    private suspend fun sync() {
        try {
            val current = _state.value.duel
            if (current != null) return apply(repo.get(current.id))
            val q = repo.queue()
            val id = q.duelId
            if (id != null) apply(repo.get(id)) else _state.update { it.copy(searching = q.status == "searching") }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // La prochaine tentative ou la reconnexion rattrapera l'état.
        }
    }

    private fun loadHistory() { attempt({ _state.update { it.copy(history = it.history.orEmpty()) } }) { val h = repo.history(); _state.update { it.copy(history = h) } } }

    private fun act(block: suspend () -> Unit) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null, notice = null) }
        attempt({ e -> _state.update { it.copy(busy = false, error = e) } }) { block(); _state.update { it.copy(busy = false) } }
    }

    fun search(kind: String) = act { repo.search(kind); _state.update { it.copy(searching = true) }; sync() }
    fun stopSearch() = act { repo.stopSearch(); _state.update { it.copy(searching = false) }; sync() }
    fun invite(friend: String? = null) = act { apply(repo.invite(friend)) }
    fun join(code: String) = act { apply(repo.join(code)) }
    fun acceptInvitation() = act { val id = _state.value.invitation ?: return@act; _state.update { it.copy(invitation = null) }; apply(repo.accept(id)) }
    fun declineInvitation() = act { val id = _state.value.invitation ?: return@act; _state.update { it.copy(invitation = null) }; repo.decline(id) }
    fun cancelInvite() = act { _state.value.duel?.let { repo.decline(it.id) }; leave() }
    fun forfeit() = act { _state.value.duel?.let { apply(repo.forfeit(it.id)) } }
    fun rematch() = act { _state.value.duel?.let { val next = repo.rematch(it.id); _state.update { s -> s.copy(duel = next) } } }
    fun leave() = _state.update { it.copy(duel = null, pendingChoice = null, error = null) }

    fun answer(choice: String) {
        val d = _state.value.duel ?: return
        val r = d.current ?: return
        if (d.state != "IN_PROGRESS" || r.myChoice != null || _state.value.pendingChoice != null) return
        _state.update { it.copy(pendingChoice = d.round to choice, error = null) }
        attempt({ e ->
            // « Manche fermée » n'est pas une panne : l'instantané suivant dira ce qui s'est passé.
            _state.update { it.copy(pendingChoice = null, error = e.takeUnless { x -> (x as? ApiException)?.code == "round_closed" }) }
        }) { apply(repo.answer(d.id, d.round, choice)) }
    }
}
