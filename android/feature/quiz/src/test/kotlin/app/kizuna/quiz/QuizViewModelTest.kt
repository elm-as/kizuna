package app.kizuna.quiz

import app.kizuna.domain.Answer
import app.kizuna.domain.AnswerResult
import app.kizuna.domain.Cached
import app.kizuna.domain.Category
import app.kizuna.domain.Home
import app.kizuna.domain.Leaderboard
import app.kizuna.domain.NetworkException
import app.kizuna.domain.Option
import app.kizuna.domain.Question
import app.kizuna.domain.QuizRepository
import app.kizuna.domain.Session
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

private fun question(i: Int, interaction: String = "choice") = Question(
    i, interaction, "?", 1, "shonen", emptyList(), listOf(Option("o1", "A"), Option("o2", "B"), Option("o3", "C")),
    listOf(Option("l1", "L1"), Option("l2", "L2")), listOf(Option("r1", "R1"), Option("r2", "R2")), listOf("h1"), 3, 20_000, 20_000, 150,
)

private fun session(q: Question?, status: String = "active") = Session("s", "quick", null, status, 2, q?.index ?: 2, 0, 0, 0, question = q)

private class FakeRepo(var interaction: String = "choice") : QuizRepository {
    val sent = mutableListOf<Answer?>()
    var gate: CompletableDeferred<Unit>? = null
    var failure: Exception? = null

    override suspend fun home(): Cached<Home> = error("inutilisé")
    override suspend fun leaderboard(board: String, period: String, scope: String): Leaderboard = error("inutilisé")
    override suspend fun categories() = listOf(Category("shonen", "Shonen", "", 5), Category("vide", "Vide", "", 0))
    override suspend fun start(mode: String, category: String?) = session(question(0, interaction))
    override suspend fun next(session: String) = session(question(1, interaction))
    override suspend fun answer(session: String, index: Int, answer: Answer?): AnswerResult {
        gate?.await()
        failure?.let { throw it }
        sent += answer
        return AnswerResult(index, true, false, 100, Answer("o1"), "", if (index == 1) session(null, "completed") else session(null))
    }
    override suspend fun hint(session: String, index: Int, known: Int) = session(question(index, interaction).copy(hints = listOf("h1", "h2"), maxPoints = 100))
    override suspend fun abandon(session: String) = Unit
    override suspend fun reportQuestion(session: String, index: Int, reason: String) = Unit
}

@OptIn(ExperimentalCoroutinesApi::class)
class QuizViewModelTest {
    @Before fun before() = Dispatchers.setMain(UnconfinedTestDispatcher())
    @After fun after() = Dispatchers.resetMain()

    private fun started(repo: FakeRepo) = QuizViewModel(repo, QuizEntry.Mode("quick", false)).also { it.start(null) }

    @Test fun `une categorie sans question n'est pas proposee`() {
        val vm = QuizViewModel(FakeRepo(), QuizEntry.Mode("quick", false))
        assertEquals(listOf("shonen"), (vm.state.value.stage as QuizStage.Setup).categories.map { it.id })
    }

    @Test fun `partie complete`() {
        val vm = started(FakeRepo())
        vm.choose("o1"); assertTrue(vm.state.value.stage is QuizStage.Verdict)
        vm.next(); assertEquals(1, (vm.state.value.stage as QuizStage.Asking).question.index)
        vm.choose("o2"); vm.next()
        assertTrue(vm.state.value.stage is QuizStage.Finished)
    }

    @Test fun `un double appui n'envoie qu'une reponse`() {
        val repo = FakeRepo().apply { gate = CompletableDeferred() }
        val vm = started(repo)
        vm.choose("o1"); vm.choose("o2"); vm.timeUp()
        repo.gate!!.complete(Unit)
        assertEquals(listOf<Answer?>(Answer(choice = "o1")), repo.sent)
    }

    @Test fun `une coupure garde la question et permet de renvoyer`() {
        val repo = FakeRepo().apply { failure = NetworkException() }
        val vm = started(repo)
        vm.choose("o1")
        assertNotNull(vm.state.value.error)
        assertEquals("o1", (vm.state.value.stage as QuizStage.Asking).draft.choice)
        repo.failure = null
        vm.submit()
        assertTrue(vm.state.value.stage is QuizStage.Verdict)
    }

    @Test fun `au temps ecoule seule une reponse complete part`() {
        val repo = FakeRepo("ordering")
        val vm = started(repo)
        vm.draft { it.toggleOrder("o1") }
        vm.timeUp()
        assertNull(repo.sent.single())
    }

    @Test fun `un indice ne perd pas le brouillon`() {
        val vm = started(FakeRepo("text"))
        vm.draft { Answer(text = "Bers") }
        vm.hint()
        val a = vm.state.value.stage as QuizStage.Asking
        assertEquals(2, a.question.hints.size)
        assertEquals("Bers", a.draft.text)
    }

    @Test fun `ordre et associations`() {
        assertEquals(listOf("b"), Answer().toggleOrder("a").toggleOrder("b").toggleOrder("a").order)
        assertEquals(mapOf("l2" to "r1"), Answer().pair("l1", "r1").pair("l2", "r1").pairs)
    }
}
