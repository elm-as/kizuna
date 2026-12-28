package app.kizuna.data

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import app.kizuna.domain.Tokens
import app.kizuna.network.KizunaJson
import app.kizuna.network.TokenStore
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

private val Context.vault by preferencesDataStore("vault")
private val Context.settings by preferencesDataStore("settings")
private val Context.cache by preferencesDataStore("cache")

/** Jetons chiffrés en AES-GCM ; la clé ne quitte pas l'Android Keystore. */
class TokenVault(private val context: Context, scope: CoroutineScope) : TokenStore {
    private val key = stringPreferencesKey("tokens")
    private val lock = Mutex()
    private var loaded = false
    private var current: Tokens? = null
    private val _signedIn = MutableStateFlow<Boolean?>(null)
    val signedIn: StateFlow<Boolean?> = _signedIn.asStateFlow()

    init { scope.launch { read() } }

    override suspend fun read(): Tokens? = lock.withLock {
        if (!loaded) {
            // Une clé perdue (restauration sur un autre appareil) vaut simplement « déconnecté ».
            current = withContext(Dispatchers.IO) { runCatching { context.vault.data.first()[key]?.let(::decrypt) }.getOrNull() }
            loaded = true
            _signedIn.value = current != null
        }
        current
    }

    override suspend fun write(tokens: Tokens?) = lock.withLock {
        withContext(Dispatchers.IO) { context.vault.edit { if (tokens == null) it.remove(key) else it[key] = encrypt(tokens) } }
        current = tokens
        loaded = true
        _signedIn.value = tokens != null
    }

    private fun secret(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
            init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .build(),
            )
        }.generateKey()
    }

    private fun encrypt(tokens: Tokens): String {
        val cipher = Cipher.getInstance(TRANSFORM).apply { init(Cipher.ENCRYPT_MODE, secret()) }
        return Base64.encodeToString(cipher.iv + cipher.doFinal(KizunaJson.encodeToString(tokens).encodeToByteArray()), Base64.NO_WRAP)
    }

    private fun decrypt(text: String): Tokens {
        val raw = Base64.decode(text, Base64.NO_WRAP)
        val cipher = Cipher.getInstance(TRANSFORM).apply { init(Cipher.DECRYPT_MODE, secret(), GCMParameterSpec(128, raw, 0, IV)) }
        return KizunaJson.decodeFromString(cipher.doFinal(raw, IV, raw.size - IV).decodeToString())
    }

    private companion object {
        const val ALIAS = "kizuna.tokens"
        const val TRANSFORM = "AES/GCM/NoPadding"
        const val IV = 12
    }
}

enum class ThemeChoice { SYSTEM, LIGHT, DARK }

class AppSettings(private val context: Context) {
    private val key = stringPreferencesKey("theme")
    val theme: Flow<ThemeChoice> = context.settings.data
        .map { p -> ThemeChoice.entries.find { it.name == p[key] } ?: ThemeChoice.SYSTEM }
        .distinctUntilChanged()

    suspend fun setTheme(choice: ThemeChoice) { context.settings.edit { it[key] = choice.name } }
}

/** Dernière réponse connue de quelques écrans, pour rester lisible hors ligne. Jamais utilisée en partie. */
class ResponseCache(private val context: Context) {
    private fun key(name: String): Preferences.Key<String> = stringPreferencesKey(name)
    suspend fun read(name: String): String? = context.cache.data.first()[key(name)]
    suspend fun write(name: String, value: String) { context.cache.edit { it[key(name)] = value } }
    suspend fun clear() { context.cache.edit { it.clear() } }
}
