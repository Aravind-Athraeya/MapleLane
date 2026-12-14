package ca.maplelane.app

import android.Manifest
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import ca.maplelane.app.designsystem.MapleLaneTheme
import ca.maplelane.app.presentation.auth.AuthGate

class MainActivity : ComponentActivity() {

    // Owned here and handed down, so there is exactly one container per run.
    // `live` points at the Go service; see ApiClient.LOCAL_BASE_URL for why
    // that is 10.0.2.2 rather than localhost on the emulator.
    private val dependencies by lazy { AppDependencies.live(applicationContext) }

    /**
     * Asked once, at launch. Permission is a property of the app rather than
     * of whichever screen happened to open first, and a denial is not an
     * error: the screens fall back to Mount Hope and say so.
     */
    private val requestLocation = registerForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions()
    ) { dependencies.location?.start() }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        if (dependencies.location?.isAuthorized == true) {
            dependencies.location?.start()
        } else {
            requestLocation.launch(
                arrayOf(
                    Manifest.permission.ACCESS_FINE_LOCATION,
                    Manifest.permission.ACCESS_COARSE_LOCATION
                )
            )
        }

        setContent {
            MapleLaneTheme {
                // The gate, not the shell. It decides whether this deployment
                // wants an account before anything else and hands off to the
                // same RootScreen either way.
                AuthGate(dependencies)
            }
        }
    }

    // Foreground only: a position broadcast while the driver believes they
    // have stopped is the "only while moving" rule broken quietly.
    override fun onStart() {
        super.onStart()
        if (dependencies.location?.isAuthorized == true) dependencies.location?.start()
    }

    override fun onStop() {
        super.onStop()
        dependencies.location?.stop()
    }
}
