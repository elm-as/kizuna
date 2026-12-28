package app.kizuna

import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.ViewRootForTest
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.assertHasNoClickAction
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performSemanticsAction
import app.kizuna.auth.AuthScreen
import app.kizuna.battles.DuelScreen
import app.kizuna.domain.DuelResult
import app.kizuna.domain.NetworkException
import app.kizuna.domain.QuizMode
import app.kizuna.home.HomeScreen
import app.kizuna.profile.ProfileScreen
import app.kizuna.quiz.QuizEntry
import app.kizuna.quiz.QuizScreen
import app.kizuna.rankings.RankingScreen
import app.kizuna.ui.KizunaTheme
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Les vrais écrans, avec des données fictives : comportement vérifié et image enregistrée dans build/screens. */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "fr-w392dp-h850dp-port-xhdpi")
class ScreensTest {
    @get:Rule val rule = createComposeRule()

    private fun show(dark: Boolean = false, content: @Composable () -> Unit) {
        // Le décompte redemande une image en continu : on avance l'horloge à la main.
        rule.mainClock.autoAdvance = false
        rule.setContent { KizunaTheme(dark) { Surface { content() } } }
        settle()
    }
    private fun settle(ms: Long = 400) {
        rule.mainClock.advanceTimeBy(ms)
        rule.waitForIdle() // une boîte de dialogue s'ouvre dans sa propre fenêtre, au tour suivant
        rule.mainClock.advanceTimeBy(50)
    }
    /** Le clic du lecteur d'écran : il ne demande pas de défilement, qui n'avancerait pas avec l'horloge arrêtée. */
    private fun SemanticsNodeInteraction.press() { performSemanticsAction(SemanticsActions.OnClick); settle() }
    private fun tap(text: String) = rule.onNodeWithText(text).press()
    private fun shot(name: String) {
        val file = File(System.getProperty("kizuna.shots")!!, "$name.png").apply { parentFile!!.mkdirs() }
        // captureToImage attend une image de plus, que l'horloge arrêtée ne donnera pas : on dessine la vue nous-mêmes.
        val view = (rule.onRoot().fetchSemanticsNode().root as ViewRootForTest).view
        val bitmap = Bitmap.createBitmap(view.width, view.height, Bitmap.Config.ARGB_8888)
        rule.runOnUiThread { view.draw(Canvas(bitmap)) }
        file.outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Composable private fun Home(quiz: FakeQuiz = FakeQuiz(), onMode: (QuizMode) -> Unit = {}) = HomeScreen(quiz, PaddingValues(), onMode, {}, {}, {})
    @Composable private fun Quiz(quiz: FakeQuiz = FakeQuiz()) = QuizScreen(quiz, QuizEntry.Mode("classic", true), PaddingValues()) {}

    @Test fun home() {
        val opened = mutableListOf<String>()
        show { Home(onMode = { opened += it.code }) }
        shot("home")
        tap("Jouer")
        assertEquals(listOf("daily"), opened)
        rule.onNodeWithText("Défi de la semaine", substring = true).press() // déjà joué : ne doit rien ouvrir
        assertEquals(listOf("daily"), opened)
    }

    @Test fun homeDark() { show(dark = true) { Home() }; shot("home-dark") }

    @Test @Config(qualifiers = "fr-w1100dp-h800dp-land-mdpi") fun homeTablet() { show { Home() }; shot("home-tablet") }

    @Test @Config(fontScale = 2f) fun homeLargeText() { show { Home() }; shot("home-large-text") }

    @Test fun homeOffline() {
        show { Home(FakeQuiz(home = { throw NetworkException() })) }
        rule.onNodeWithText("Réessayer").assertIsDisplayed()
    }

    @Test fun registerNeedsValidFields() {
        show { AuthScreen(FakeAccount()) }
        shot("auth")
        rule.onNodeWithText("Créer un compte").assertIsNotEnabled()
        tap("J'ai déjà un compte")
        rule.onNodeWithText("Mot de passe oublié").assertExists()
    }

    @Test fun quizChoiceToResult() {
        show { Quiz() }
        shot("quiz")
        tap("Miyamoto Musashi")
        rule.onAllNodesWithText("Bonne réponse", substring = true)[0].assertIsDisplayed()
        shot("quiz-verdict")
        tap("Question suivante")
        rule.onNodeWithText("Succès débloqué").assertExists()
        shot("quiz-result")
    }

    @Test fun quizTimeRunsOut() {
        show { Quiz() }
        settle(15_000)
        rule.onNodeWithText("Mauvaise réponse").assertExists()
        shot("quiz-wrong")
    }

    @Test fun quizMatching() {
        show(dark = true) { Quiz(FakeQuiz(matching)) }
        rule.onNodeWithText("Valider").assertIsNotEnabled()
        tap("Berserk"); tap("Kentarō Miura") // passe seul à l'œuvre suivante
        tap("Eiichirō Oda")
        rule.onNodeWithText("2. One Piece").assertExists()
        shot("quiz-matching-dark")
    }

    @Test fun duelLobby() { show { DuelScreen(FakeDuels(null), PaddingValues()) }; shot("duel-lobby") }

    @Test fun duelMatchSendsOneChoice() {
        val repo = FakeDuels(duel("IN_PROGRESS", duelRound))
        show { DuelScreen(repo, PaddingValues()) }
        tap("Edward Elric")
        rule.onNodeWithText("Roy Mustang").assertHasNoClickAction()
        assertEquals(listOf("o1"), repo.answers)
        shot("duel-match")
        tap("Déclarer forfait")
        rule.onNodeWithText("Votre adversaire remportera le duel.").assertExists()
    }

    @Test fun duelResult() {
        show { DuelScreen(FakeDuels(duel("FINISHED", result = DuelResult("win", "completed", 1184, 18, 60)).let { it.copy(me = it.me?.copy(score = 754, correct = 6), opponent = it.opponent?.copy(score = 508, correct = 4)) }), PaddingValues()) }
        rule.onNodeWithText("Victoire").assertIsDisplayed()
        shot("duel-result")
    }

    @Test fun duelReady() {
        show { DuelScreen(FakeDuels(duel("READY")), PaddingValues()) }
        rule.onNodeWithText("Préparez-vous").assertExists()
        shot("duel-ready")
    }

    @Test fun duelLost() {
        show(dark = true) { DuelScreen(FakeDuels(duel("FINISHED", result = DuelResult("loss", "completed", 1184, -16, 20))), PaddingValues()) }
        rule.onNodeWithText("Défaite").assertIsDisplayed()
        shot("duel-lost-dark")
    }

    @Test fun tabBar() {
        var opened = 0
        show { Scaffold(bottomBar = { Tabs({ it === tabs[0] }) { opened = it.label } }) { HomeScreen(FakeQuiz(), it, {}, {}, {}, {}) } }
        shot("home-tabs")
        tap("Duels")
        assertEquals(tabs[1].label, opened)
    }

    @Test fun ranking() {
        show { RankingScreen(FakeQuiz(), PaddingValues()) }
        shot("ranking")
        tap("Amis")
        rule.onNodeWithText("Personne ici", substring = true).assertExists()
    }

    @Test fun profile() {
        val account = FakeAccount()
        var challenged = ""
        show { ProfileScreen(account, account, PaddingValues(), "SYSTEM", {}) { challenged = it } }
        shot("profile")
        tap("Défier")
        assertEquals("Awa_reads", challenged)
        rule.onAllNodesWithText("Bloquer")[0].press()
        rule.onNodeWithText("Bloquer Awa_reads ?").assertExists()
        rule.onNodeWithText("Annuler").press()
        assertEquals(emptyList<String>(), account.blocked)
        tap("English")
        assertEquals("en", account.changes.single().language)
    }
}
