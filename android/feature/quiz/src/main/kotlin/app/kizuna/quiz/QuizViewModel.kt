package app.kizuna.quiz

import androidx.lifecycle.ViewModel
import app.kizuna.domain.Answer
import app.kizuna.domain.AnswerResult
import app.kizuna.domain.Category
import app.kizuna.domain.Question
import app.kizuna.domain.QuizRepository
import app.kizuna.domain.Session
import app.kizuna.ui.attempt
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Comment la partie s'ouvre : nouveau mode, ou reprise d'une partie existante. */
sealed interface QuizEntry {
    data class Mode(val code: String, val challenge: Boolean) : QuizEntry
    data class Resume(val session: String) : QuizEntry
}

sealed interface QuizStage {
    data object Loading : QuizStage
    data class Setup(val categories: List<Category>) : QuizStage
    data class Asking(val question: Question, val draft: Answer = Answer(), val sending: Boolean = false) : QuizStage
    data class Verdict(val question: Question, val given: Answer?, val result: AnswerResult) : QuizStage
    data class Finished(val session: Session) : QuizStage
    data class Failed(val error: Throwable) : QuizStage
}

data class QuizState(
    val stage: QuizStage = QuizStage.Loading,
    val session: Session? = null,
    /** Échec d'une action en cours de partie : la question reste affichée. */
    val error: Throwable? = null,
    val reported: Boolean = false,
)

class QuizViewModel(private val repo: QuizRepository, private val entry: QuizEntry) : ViewModel() {
    private val _state = MutableStateFlow(QuizState())
    val state = _state.asStateFlow()
    private var category: String? = null

    init { open() }

    fun open() {
        _state.value = QuizState()
        attempt(::fail) {
            when (entry) {
                is QuizEntry.Resume -> show(repo.next(entry.session))
                is QuizEntry.Mode ->
                    if (entry.challenge) show(repo.start(entry.code))
                    else _state.update { it.copy(stage = QuizStage.Setup(repo.categories().filter { c -> c.questions > 0 })) }
            }
        }
    }

    private fun fail(e: Throwable) = _state.update { it.copy(stage = QuizStage.Failed(e)) }

    fun start(category: String?) {
        this.category = category
        val mode = (entry as? QuizEntry.Mode)?.code ?: _state.value.session?.mode ?: return
        _state.value = QuizState()
        attempt(::fail) { show(repo.start(mode, category)) }
    }

    fun replay() = start(category)

    private fun show(s: Session) {
        val q = s.question
        _state.value = QuizState(if (s.active && q != null) QuizStage.Asking(q) else QuizStage.Finished(s), s)
    }

    fun draft(change: (Answer) -> Answer) = _state.update { st ->
        val a = st.stage as? QuizStage.Asking
        if (a == null || a.sending) st else st.copy(stage = a.copy(draft = change(a.draft)))
    }

    /** Un choix unique s'envoie d'un seul geste : le chronomètre tourne. */
    fun choose(option: String) {
        draft { Answer(choice = option) }
        submit()
    }

    fun submit() = send((_state.value.stage as? QuizStage.Asking)?.draft)

    /** Temps écoulé : une réponse déjà composée est envoyée, le serveur jugera si elle est arrivée à temps. */
    fun timeUp() {
        val a = _state.value.stage as? QuizStage.Asking ?: return
        send(a.draft.takeIf { it.isComplete(a.question) })
    }

    fun skip() = send(null)

    private fun send(answer: Answer?) {
        val stage = _state.value.stage as? QuizStage.Asking ?: return
        val session = _state.value.session ?: return
        if (stage.sending) return
        _state.update { it.copy(stage = stage.copy(sending = true), error = null) }
        attempt({ e -> _state.update { it.copy(stage = stage.copy(sending = false), error = e) } }) {
            val r = repo.answer(session.id, stage.question.index, answer)
            _state.update { QuizState(QuizStage.Verdict(stage.question, answer, r), r.session) }
        }
    }

    fun next() {
        val session = _state.value.session ?: return
        if (!session.active) return show(session)
        attempt({ e -> _state.update { it.copy(error = e) } }) { show(repo.next(session.id)) }
    }

    fun hint() {
        val stage = _state.value.stage as? QuizStage.Asking ?: return
        val session = _state.value.session ?: return
        attempt({ e -> _state.update { it.copy(error = e) } }) {
            val updated = repo.hint(session.id, stage.question.index, stage.question.hints.size).question ?: return@attempt
            _state.update { st ->
                val a = st.stage as? QuizStage.Asking
                if (a?.question?.index != updated.index) st else st.copy(stage = a.copy(question = a.question.copy(hints = updated.hints, maxPoints = updated.maxPoints)))
            }
        }
    }

    fun report(reason: String) {
        val stage = _state.value.stage as? QuizStage.Verdict ?: return
        val session = _state.value.session ?: return
        attempt({ e -> _state.update { it.copy(error = e) } }) {
            repo.reportQuestion(session.id, stage.question.index, reason)
            _state.update { it.copy(reported = true) }
        }
    }

    fun quit() {
        val s = _state.value.session ?: return
        if (s.active) attempt({}) { repo.abandon(s.id) }
    }
}

fun Answer.isComplete(q: Question): Boolean = when (q.interaction) {
    "ordering" -> order.orEmpty().size == q.options.size
    "matching" -> pairs.orEmpty().size == q.left.size
    "text" -> !text.isNullOrBlank()
    else -> choice != null
}

/** Retire l'élément s'il est déjà placé, sinon l'ajoute à la suite. */
fun Answer.toggleOrder(id: String): Answer = order.orEmpty().let { copy(order = if (id in it) it - id else it + id) }

/** Un élément de droite ne sert qu'une fois : l'associer ailleurs libère sa paire précédente. */
fun Answer.pair(left: String, right: String): Answer = copy(pairs = pairs.orEmpty().filterValues { it != right } + (left to right))
