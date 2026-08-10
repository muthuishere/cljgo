package dev.cljgo.s81

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val store = Store(rowCount = BuildConfig.ROW_COUNT)
        setContent {
            MaterialTheme {
                val state by store.state.collectAsStateWithLifecycle()
                TaskListScreen(state = state, dispatch = store::dispatch)
            }
        }
    }
}
