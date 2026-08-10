package dev.cljgo.s81

import androidx.compose.runtime.Immutable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

// The seam. In the control this is plain Kotlin; in the real system the same
// surface is backed by the C++ core through a flat `extern "C"` ABI (JNI on
// Android), so the composables below do not change when the core lands.

// @Immutable is load-bearing, not decoration: Compose skips recomposition only
// for stable types. A Clojure persistent collection reaching a composable is
// NOT stable, so every frame would recompose. Props reduce to primitives or
// @Immutable types AT THE EMIT BOUNDARY.
@Immutable
data class Task(val id: Int, val title: String, val done: Boolean)

@Immutable
data class AppState(
    val tasks: List<Task> = emptyList(),
    val selectedId: Int? = null,
    val draft: String = "",
)

// Events are DATA, never lambdas — the DSL contract from PLAN.md. The emitter
// renders a constructor call, never a handler body.
sealed interface Event {
    data class TaskToggled(val id: Int) : Event
    data class TaskSelected(val id: Int) : Event
    data class DraftChanged(val text: String) : Event
    data object DraftSubmitted : Event
    data object DetailDismissed : Event
}

class Store(rowCount: Int) {
    private val _state = MutableStateFlow(
        AppState(tasks = (0 until rowCount).map { Task(it, "Task $it", it % 3 == 0) })
    )
    val state: StateFlow<AppState> = _state

    // The single entry point. Mirrors `cljg_dispatch(event)` across the C ABI.
    fun dispatch(event: Event) {
        when (event) {
            is Event.TaskToggled -> _state.update { s ->
                s.copy(tasks = s.tasks.map { if (it.id == event.id) it.copy(done = !it.done) else it })
            }
            is Event.TaskSelected -> _state.update { it.copy(selectedId = event.id) }
            is Event.DraftChanged -> _state.update { it.copy(draft = event.text) }
            Event.DraftSubmitted -> _state.update { s ->
                if (s.draft.isEmpty()) s
                else s.copy(
                    tasks = s.tasks + Task((s.tasks.lastOrNull()?.id ?: -1) + 1, s.draft, false),
                    draft = "",
                )
            }
            Event.DetailDismissed -> _state.update { it.copy(selectedId = null) }
        }
    }
}
