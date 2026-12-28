package app.kizuna

import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import app.kizuna.auth.AuthScreen
import app.kizuna.battles.DuelScreen
import app.kizuna.core.ui.R as Ui
import app.kizuna.data.ThemeChoice
import app.kizuna.home.HomeScreen
import app.kizuna.profile.ProfileScreen
import app.kizuna.quiz.QuizEntry
import app.kizuna.quiz.QuizScreen
import app.kizuna.rankings.RankingScreen
import app.kizuna.ui.Ink
import androidx.compose.ui.graphics.Color as Tint
import app.kizuna.ui.KizunaTheme
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable object HomeRoute
@Serializable data class DuelsRoute(val challenge: String? = null)
@Serializable object RankingRoute
@Serializable object ProfileRoute
@Serializable data class QuizRoute(val mode: String? = null, val challenge: Boolean = false, val session: String? = null)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        val splash = installSplashScreen()
        super.onCreate(savedInstanceState)
        val app = (application as KizunaApp).container
        // L'écran de démarrage reste tant qu'on ignore si une session existe : pas d'écran de connexion fugitif.
        splash.setKeepOnScreenCondition { app.auth.signedIn.value == null }
        setContent {
            val choice by app.settings.theme.collectAsStateWithLifecycle(ThemeChoice.SYSTEM)
            val dark = when (choice) { ThemeChoice.SYSTEM -> isSystemInDarkTheme(); ThemeChoice.DARK -> true; ThemeChoice.LIGHT -> false }
            LaunchedEffect(dark) {
                val style = if (dark) SystemBarStyle.dark(Color.TRANSPARENT) else SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                enableEdgeToEdge(style, style)
            }
            val signedIn by app.auth.signedIn.collectAsStateWithLifecycle()
            KizunaTheme(dark) {
                Surface(Modifier.fillMaxSize()) {
                    when (signedIn) {
                        true -> Main(app, choice)
                        false -> AuthScreen(app.auth)
                        null -> Unit
                    }
                }
            }
        }
    }
}

internal class Tab(val route: Any, val icon: Int, val label: Int)

internal val tabs = listOf(
    Tab(HomeRoute, Ui.drawable.icone_accueil, Ui.string.tab_home),
    Tab(DuelsRoute(), Ui.drawable.icone_duels, Ui.string.tab_duels),
    Tab(RankingRoute, Ui.drawable.icone_classement, Ui.string.tab_ranking),
    Tab(ProfileRoute, Ui.drawable.icone_profil, Ui.string.tab_profile),
)

private fun NavHostController.openTab(route: Any) = navigate(route) {
    popUpTo(graph.findStartDestination().id) { saveState = true }
    launchSingleTop = true
    restoreState = true
}

@Composable
internal fun Tabs(selected: (Tab) -> Boolean, onOpen: (Tab) -> Unit) = NavigationBar(containerColor = Ink, contentColor = Tint.White) {
    val colors = NavigationBarItemDefaults.colors(selectedIconColor = Ink, selectedTextColor = Tint.White, indicatorColor = Tint.White, unselectedIconColor = Tint.White, unselectedTextColor = Tint(0xFFC9C8D0))
    tabs.forEach { t -> NavigationBarItem(selected(t), { onOpen(t) }, { Icon(painterResource(t.icon), null, Modifier.size(26.dp)) }, label = { Text(stringResource(t.label), maxLines = 1) }, colors = colors) }
}

@Composable
private fun Main(app: AppContainer, theme: ThemeChoice) {
    val nav = rememberNavController()
    val here = nav.currentBackStackEntryAsState().value?.destination
    val inGame = here?.hasRoute<QuizRoute>() == true
    fun selected(t: Tab) = here?.hasRoute(t.route::class) == true
    BoxWithConstraints(Modifier.fillMaxSize()) {
        // Rail latéral dès 600 dp de large : tablette, pliable ouvert, téléphone en paysage.
        val wide = maxWidth >= 600.dp
        Scaffold(
            contentWindowInsets = WindowInsets.safeDrawing,
            bottomBar = {
                if (!wide && !inGame) Tabs(::selected) { nav.openTab(it.route) }
            },
        ) { padding ->
            Row(Modifier.fillMaxSize()) {
                if (wide && !inGame) NavigationRail(Modifier.windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Start))) {
                    tabs.forEach { t -> NavigationRailItem(selected(t), { nav.openTab(t.route) }, { Icon(painterResource(t.icon), null, Modifier.size(26.dp)) }, label = { Text(stringResource(t.label)) }) }
                }
                Screens(app, nav, theme, padding, Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun Screens(app: AppContainer, nav: NavHostController, theme: ThemeChoice, padding: PaddingValues, modifier: Modifier) {
    val scope = rememberCoroutineScope()
    NavHost(nav, HomeRoute, modifier) {
        composable<HomeRoute> {
            HomeScreen(
                app.quiz, padding,
                onMode = { nav.navigate(QuizRoute(mode = it.code, challenge = it.challenge.isNotEmpty())) },
                onResume = { nav.navigate(QuizRoute(session = it)) },
                onDuels = { nav.openTab(DuelsRoute()) },
                onRanking = { nav.openTab(RankingRoute) },
            )
        }
        composable<QuizRoute> { entry ->
            val r = entry.toRoute<QuizRoute>()
            QuizScreen(app.quiz, r.session?.let { QuizEntry.Resume(it) } ?: QuizEntry.Mode(r.mode ?: "quick", r.challenge), padding) { nav.popBackStack() }
        }
        composable<DuelsRoute> { DuelScreen(app.duels, padding, it.toRoute<DuelsRoute>().challenge) }
        composable<RankingRoute> { RankingScreen(app.quiz, padding) }
        composable<ProfileRoute> {
            ProfileScreen(app.profile, app.auth, padding, theme.name, { name -> scope.launch { app.settings.setTheme(ThemeChoice.valueOf(name)) } }) { nav.navigate(DuelsRoute(it)) }
        }
    }
}
