package app.kizuna

import android.app.Application
import android.os.Build
import android.util.Log
import app.kizuna.data.AppSettings
import app.kizuna.data.DefaultAuthRepository
import app.kizuna.data.DefaultDuelRepository
import app.kizuna.data.DefaultProfileRepository
import app.kizuna.data.DefaultQuizRepository
import app.kizuna.data.ResponseCache
import app.kizuna.data.TokenVault
import app.kizuna.domain.AuthRepository
import app.kizuna.domain.DuelRepository
import app.kizuna.domain.ProfileRepository
import app.kizuna.domain.QuizRepository
import app.kizuna.network.KizunaApi
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob

/** Assemblage à la main : une dizaine d'objets ne justifient pas un cadre d'injection. */
class AppContainer(app: Application) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val vault = TokenVault(app, scope)
    private val cache = ResponseCache(app)
    private val api = KizunaApi(BuildConfig.API_URL, vault, deviceName = "${Build.MANUFACTURER} ${Build.MODEL}") { if (BuildConfig.DEBUG) Log.w("Kizuna", "temps réel", it) }
    val settings = AppSettings(app)
    val auth: AuthRepository = DefaultAuthRepository(api, vault, cache)
    val profile: ProfileRepository = DefaultProfileRepository(api, cache)
    val quiz: QuizRepository = DefaultQuizRepository(api, cache)
    val duels: DuelRepository = DefaultDuelRepository(api, scope)
}

class KizunaApp : Application() {
    val container by lazy { AppContainer(this) }
}
