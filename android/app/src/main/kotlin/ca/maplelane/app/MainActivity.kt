package ca.maplelane.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import ca.maplelane.app.designsystem.MapleLaneTheme

class MainActivity : ComponentActivity() {

    // Owned here and handed down, so there is exactly one container per run.
    private val dependencies = AppDependencies()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MapleLaneTheme {
                RootScreen(dependencies)
            }
        }
    }
}
