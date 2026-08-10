package dev.cljgo.s81

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
// NOTE: no `import ...layout.weight`. `Modifier.weight()` is a member of
// RowScope / ColumnScope, not a free extension — importing the top-level name
// resolves to the internal RowColumnParentData one and fails to compile.
// Emitter consequence: some modifiers are SCOPE-DEPENDENT, so the emitter must
// know a node's parent to know which modifiers are legal. Recorded in PLAN.md.
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.outlined.Circle
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

// Hand-written target output. Every construct here is one the emitter must be
// able to produce. Constraints held deliberately:
//   * every list item carries an explicit stable key
//   * props are primitives or @Immutable types — never a persistent collection
//   * handlers are `dispatch(<event value>)` — a constructor call, never a body
//   * modifier ORDER is semantic in Compose, so the emitter needs an ordered
//     modifier table, not a map

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TaskListScreen(state: AppState, dispatch: (Event) -> Unit) {
    Scaffold(topBar = { TopAppBar(title = { Text("Tasks") }) }) { padding ->
        LazyColumn(modifier = Modifier.padding(padding)) {
            // Explicit stable key. Without it Compose falls back to position
            // and reuses the wrong slots on insert/remove.
            items(items = state.tasks, key = { it.id }) { task ->
                TaskRow(task = task, dispatch = dispatch)
            }
            item(key = "draft") {
                DraftForm(draft = state.draft, dispatch = dispatch)
            }
        }
    }
}

@Composable
fun TaskRow(task: Task, dispatch: (Event) -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { dispatch(Event.TaskToggled(task.id)) }
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Literal if/else inside the composable body — the direct analogue of
        // the SwiftUI builder rule.
        if (task.done) {
            Icon(Icons.Filled.CheckCircle, contentDescription = "done")
        } else {
            Icon(Icons.Outlined.Circle, contentDescription = "not done")
        }
        Spacer(Modifier.padding(horizontal = 4.dp))
        Text(text = task.title, modifier = Modifier.weight(1f))
    }
}

@Composable
fun DraftForm(draft: String, dispatch: (Event) -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Two-way binding as one-way dispatch: every keystroke crosses the
        // boundary. This is precisely what measurement 7 prices.
        TextField(
            value = draft,
            onValueChange = { dispatch(Event.DraftChanged(it)) },
            modifier = Modifier.weight(1f),
        )
        Button(
            onClick = { dispatch(Event.DraftSubmitted) },
            enabled = draft.isNotEmpty(),
        ) { Text("Add") }
    }
}
