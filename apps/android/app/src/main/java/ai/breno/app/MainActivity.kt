package ai.breno.app

import android.Manifest
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import ai.breno.app.core.AppModel
import ai.breno.app.ui.BrenoRoot
import ai.breno.app.ui.BrenoTheme

class MainActivity : ComponentActivity() {
    private val model: AppModel by viewModels()

    // Lint's fragment-version check doesn't apply here — this app is 100%
    // Compose and pulls in no androidx.fragment dependency at all, so lint
    // can't see any fragment version to confirm, hence the false positive.
    @Suppress("InvalidFragmentVersionForActivityResult")
    private val requestNotificationPermission = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        // Android 13+ shows no push (or any other notification) without this
        // — a decline just means push silently has nowhere to land, same as
        // push not being configured at all.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            requestNotificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        setContent {
            BrenoTheme { BrenoRoot(model) }
        }
    }
}
