package ca.maplelane.app.presentation.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.RootScreen
import ca.maplelane.app.designsystem.Palette
import ca.maplelane.app.designsystem.Spacing
import ca.maplelane.domain.entities.Account

/**
 * Whether this phone has a session, and whether this deployment cares.
 *
 * Two independent questions, and conflating them is how `MAPLELANE_AUTH_MODE`
 * gets broken. The app has run without accounts since v0.1.0 and still must:
 * with accounts switched off, a driver who has never signed in goes straight to
 * the map, exactly as they do today. With accounts required, the same driver
 * sees sign-in first. Both answers come from an explicit flag the service
 * publishes — see [ca.maplelane.domain.valueobjects.ClientConfig.accountsRequired]
 * — rather than from catching a 401 somewhere in a screen, which is the
 * crash-shaped version of asking.
 */
class SessionState(private val dependencies: AppDependencies) {

    enum class Status {
        /** Asking the service what it wants and trying the stored token. */
        Checking,
        SignedOut,
        SignedIn
    }

    var status by mutableStateOf(Status.Checking)
        private set

    var account by mutableStateOf<Account?>(null)
        private set

    /** Whether this deployment insists on an account. */
    var accountsRequired by mutableStateOf(false)
        private set

    /**
     * Set when a signed-out driver asks for the sign-in screen on a deployment
     * that does not require one. Without this there would be no way to reach
     * sign-in during development, which is where the flow is actually used.
     */
    var isAskingToSignIn by mutableStateOf(false)
        private set

    /** True when the sign-up screen is showing instead of sign-in. */
    var isCreatingAccount by mutableStateOf(false)
        private set

    val showsAuthentication: Boolean
        get() = status == Status.SignedOut && (accountsRequired || isAskingToSignIn)

    val showsApp: Boolean
        get() = status == Status.SignedIn ||
            (status == Status.SignedOut && !accountsRequired && !isAskingToSignIn)

    init {
        // A refresh the service refuses ends the session from underneath
        // whichever screen happened to make the call. Without this the app
        // would sit on dead data until somebody tapped something.
        dependencies.authRepository.onSessionEnded {
            account = null
            status = Status.SignedOut
        }
    }

    /**
     * Resolves both questions on launch.
     *
     * The configuration call is wrapped because a deployment that cannot be
     * reached must not become a deployment that demands an account: the app
     * would then show a sign-in screen that cannot possibly succeed. Falling
     * back to "not required" leaves the driver with the cached profile and the
     * screens that already say they are offline.
     */
    suspend fun restore() {
        accountsRequired = runCatching {
            dependencies.clientConfigRepository.current().accountsRequired
        }.getOrDefault(false)

        account = runCatching { dependencies.restoreSession() }.getOrNull()
        status = if (account == null) Status.SignedOut else Status.SignedIn
    }

    fun signedIn(account: Account) {
        this.account = account
        status = Status.SignedIn
        isAskingToSignIn = false
        isCreatingAccount = false
    }

    fun askToSignIn() {
        isAskingToSignIn = true
    }

    fun showSignUp() {
        isCreatingAccount = true
    }

    fun showSignIn() {
        isCreatingAccount = false
    }

    suspend fun signOut() {
        dependencies.signOut()
        account = null
        status = Status.SignedOut
        isAskingToSignIn = false
    }
}

/**
 * The shell above the shell: sign-in, sign-up, or the four-tab app.
 *
 * [RootScreen] is untouched by all of this. It receives the same dependencies
 * it always has and does not know whether anybody is signed in, which is the
 * property that keeps `MAPLELANE_AUTH_MODE=off` working rather than merely
 * compiling.
 */
@Composable
fun AuthGate(dependencies: AppDependencies, modifier: Modifier = Modifier) {
    val state = remember { SessionState(dependencies) }
    LaunchedEffect(Unit) { state.restore() }

    when {
        state.status == SessionState.Status.Checking ->
            Box(
                modifier = modifier
                    .fillMaxSize()
                    .background(Palette.Asphalt900),
                contentAlignment = Alignment.Center
            ) {
                CircularProgressIndicator(color = Palette.Brick)
            }

        state.showsAuthentication ->
            if (state.isCreatingAccount) {
                SignUpScreen(
                    dependencies = dependencies,
                    modifier = modifier,
                    onSignedUp = state::signedIn,
                    onSignIn = state::showSignIn
                )
            } else {
                SignInScreen(
                    dependencies = dependencies,
                    modifier = modifier,
                    onSignedIn = state::signedIn,
                    onSignUp = state::showSignUp
                )
            }

        else -> Column(modifier = modifier.fillMaxSize()) {
            // Accounts are optional here and nobody is signed in. Rather than
            // hide the flow entirely — which would leave it unreachable in the
            // mode the app is developed in — say so in one line and offer it.
            if (state.account == null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(Palette.Asphalt800)
                        .clickable { state.askToSignIn() }
                        .padding(horizontal = Spacing.m, vertical = Spacing.s),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        "Accounts are optional on this deployment.",
                        fontSize = 12.sp,
                        color = Palette.PaintDim
                    )
                    Text(
                        "Sign in",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Palette.Brick
                    )
                }
            }
            RootScreen(dependencies)
        }
    }
}
