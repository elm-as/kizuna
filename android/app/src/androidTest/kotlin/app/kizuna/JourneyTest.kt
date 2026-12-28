package app.kizuna

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import app.kizuna.core.ui.R
import org.junit.Rule
import org.junit.Test

/** Parcours réel sur appareil : inscription, puis partie rapide jusqu'au premier verdict. Exige l'API locale. */
@OptIn(ExperimentalTestApi::class)
class JourneyTest {
    @get:Rule val rule = createAndroidComposeRule<MainActivity>()
    private fun text(id: Int, vararg args: Any) = rule.activity.getString(id, *args)

    @Test
    fun registerThenPlay() {
        val name = "Droid${(100_000..999_999).random()}"
        rule.waitUntilAtLeastOneExists(hasText(text(R.string.email)), 15_000)
        rule.onNode(hasSetTextAction() and hasText(text(R.string.email))).performTextInput("$name@example.test")
        rule.onNode(hasSetTextAction() and hasText(text(R.string.username))).performTextInput(name)
        rule.onNode(hasSetTextAction() and hasText(text(R.string.password))).performTextInput("un secret assez long")
        rule.onNodeWithText(text(R.string.create_account)).performScrollTo().performClick()
        rule.waitUntilAtLeastOneExists(hasText(text(R.string.level_n, 1)), 15_000)
        rule.onNodeWithText(text(R.string.play)).performScrollTo().performClick() // défi du jour
        rule.waitUntilAtLeastOneExists(hasText(text(R.string.skip)), 15_000)
        rule.onNodeWithText(text(R.string.skip)).performScrollTo().performClick()
        rule.waitUntilAtLeastOneExists(hasText(text(R.string.next)), 15_000)
        check(rule.onAllNodesWithText(text(R.string.wrong)).fetchSemanticsNodes().isNotEmpty())
    }
}
