package app.kizuna.battles

import app.kizuna.domain.ApiException
import app.kizuna.domain.Duel
import app.kizuna.domain.DuelHistoryItem
import app.kizuna.domain.DuelRepository
import app.kizuna.domain.DuelRound
import app.kizuna.domain.LiveEvent
import app.kizuna.domain.Option
import app.kizuna.domain.QueueStatus
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

private fun duel(seq: Long, state: String = "IN_PROGRESS", round: Int = 1, id: String = "d", mine: String? = null) = Duel(
    id, seq, "casual", state, round, 7, 10_000,
    current = DuelRound(round, "?", listOf(Option("o1", "A"), Option("o2", "B")), 12_000, 10_000, myChoice = mine, explanation = "", myPoints = 0, opponentPoints = 0),
)

private class FakeDuels : DuelRepository {
    override val events = MutableSharedFlow<LiveEvent>(extraBufferCapacity = 10)
    var onServer: Duel? = null
    var reads = 0
    val answers = mutableListOf<Pair<Int, String>>()
    var gate: CompletableDeferred<Unit>? = null
    var failure: Exception? = null

    override suspend fun queue() = QueueStatus(if (onServer == null) "idle" else "matched", onServer?.id, 0)
    override suspend fun search(kind: String, category: String?) = Unit
    override suspend fun stopSearch() = Unit
    override suspend fun get(id: String): Duel { reads++; return onServer!! }
    override suspend fun answer(id: String, round: Int, choice: String): Duel {
        answers += round to choice
        gate?.await()
        failure?.let { throw it }
        return onServer!!
    }
    override suspend fun invite(friend: String?) = duel(1, "WAITING", 0)
    override suspend fun join(code: String) = duel(1)
    override suspend fun accept(id: String) = duel(1)
    override suspend fun decline(id: String) = Unit
    override suspend fun forfeit(id: String) = duel(9, "ABANDONED")
    override suspend fun rematch(id: String) = duel(1, "WAITING", 0, "e")
    override suspend fun history() = emptyList<DuelHistoryItem>()
}

@OptIn(ExperimentalCoroutinesApi::class)
class DuelViewModelTest {
    private val dispatcher = UnconfinedTestDispatcher()
    @Before fun before() = Dispatchers.setMain(dispatcher)
    @After fun after() = Dispatchers.resetMain()

    @Test fun `retrouve un duel deja en cours a l'ouverture`() {
        val vm = DuelViewModel(FakeDuels().apply { onServer = duel(4) }, null, null)
        assertEquals(4L, vm.state.value.duel?.seq)
    }

    @Test fun `un instantane ancien ou d'un autre duel est ignore`() {
        val repo = FakeDuels()
        val vm = DuelViewModel(repo, null, null)
        repo.events.tryEmit(LiveEvent.DuelState(duel(5, round = 2)))
        repo.events.tryEmit(LiveEvent.DuelState(duel(3, round = 1)))
        repo.events.tryEmit(LiveEvent.DuelState(duel(99, id = "autre")))
        assertEquals("d" to 5L, vm.state.value.duel!!.let { it.id to it.seq })
    }

    @Test fun `un seul choix part par manche et la manche suivante le libere`() {
        val repo = FakeDuels().apply { onServer = duel(1); gate = CompletableDeferred() }
        val vm = DuelViewModel(repo, null, null)
        vm.answer("o1"); vm.answer("o2")
        assertEquals(listOf(1 to "o1"), repo.answers)
        repo.onServer = duel(2, mine = "o1")
        repo.gate!!.complete(Unit)
        assertNull(vm.state.value.pendingChoice)
        repo.events.tryEmit(LiveEvent.DuelState(duel(3, round = 2)))
        vm.answer("o2")
        assertEquals(listOf(1 to "o1", 2 to "o2"), repo.answers)
    }

    @Test fun `une manche fermee n'affiche pas d'erreur`() {
        val repo = FakeDuels().apply { onServer = duel(1); failure = ApiException(409, "round_closed", "") }
        val vm = DuelViewModel(repo, null, null)
        vm.answer("o1")
        assertNull(vm.state.value.error)
        assertNull(vm.state.value.pendingChoice)
    }

    @Test fun `la lecture periodique ne sert que pendant une coupure`() = runTest(dispatcher) {
        val repo = FakeDuels().apply { onServer = duel(1) }
        val vm = DuelViewModel(repo, null, null)
        advanceTimeBy(10_000)
        assertEquals(1, repo.reads)
        repo.events.emit(LiveEvent.Disconnected)
        advanceTimeBy(6_100)
        assertTrue("lectures : ${repo.reads}", repo.reads >= 4)
        repo.onServer = duel(8, "FINISHED")
        advanceTimeBy(2_000)
        assertEquals("FINISHED", vm.state.value.duel?.state)
        val after = repo.reads
        advanceTimeBy(20_000)
        assertEquals(after, repo.reads)
    }

    @Test fun `une invitation n'interrompt pas un duel`() {
        val repo = FakeDuels().apply { onServer = duel(1) }
        val vm = DuelViewModel(repo, null, null)
        repo.events.tryEmit(LiveEvent.Invitation("x"))
        assertNull(vm.state.value.invitation)
    }
}
