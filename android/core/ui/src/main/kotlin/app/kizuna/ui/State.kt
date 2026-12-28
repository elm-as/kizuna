package app.kizuna.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

sealed interface Load<out T> {
    data object Loading : Load<Nothing>
    data class Failed(val error: Throwable) : Load<Nothing>
    data class Ready<T>(val value: T) : Load<T>
}

val <T> Load<T>.value: T? get() = (this as? Load.Ready)?.value

/** Lance [block] et confie tout échec à [onError], sauf l'annulation qui doit suivre son cours. */
fun ViewModel.attempt(onError: (Throwable) -> Unit, block: suspend () -> Unit): Job = viewModelScope.launch {
    try {
        block()
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        onError(e)
    }
}

@Composable
inline fun <reified T : ViewModel> screenModel(key: String? = null, crossinline create: () -> T): T {
    val factory: ViewModelProvider.Factory = remember(key) { viewModelFactory { initializer { create() } } }
    return viewModel(key = key, factory = factory)
}
