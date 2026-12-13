package ca.maplelane.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import ca.maplelane.app.designsystem.MapleLaneTheme

class MainActivity : ComponentActivity() {

    // Owned here and handed down, so there is exactly one container per run.
    // `live` points at the Go service; see ApiClient.LOCAL_BASE_URL for why
    // that is 10.0.2.2 rather than localhost on the emulator.
    private val dependencies by lazy { AppDependencies.live(applicationContext) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MapleLaneTheme {
                RootScreen(dependencies)
            }
        }
    }
}
