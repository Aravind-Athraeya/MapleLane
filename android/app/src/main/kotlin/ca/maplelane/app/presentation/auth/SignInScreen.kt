package ca.maplelane.app.presentation.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.designsystem.Palette
import ca.maplelane.app.designsystem.Spacing
import ca.maplelane.app.designsystem.TokenLabel
import ca.maplelane.app.designsystem.cardStyle
import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.valueobjects.Credentials
import kotlinx.coroutines.launch

/**
 * What the sign-in screen knows.
 *
 * Plain Kotlin over Compose's snapshot state, like [ca.maplelane.app.presentation.profile.ProfileState],
 * so the rules here are unit-tested on the JVM rather than through an emulator.
 *
 * The division of labour is the same as Profile's, and matters more here. Local
 * checks exist to save a round trip and to put a specific message under the
 * right box; they decide nothing. Whether an email and password actually match
 * is the service's to answer, and when it says no it says so in one sentence
 * covering both halves — "That email and password do not match." — because
 * telling them apart tells an attacker which half to keep. This class shows
 * that sentence and never improves on it.
 */
class SignInState(private val dependencies: AppDependencies) {

    var email by mutableStateOf("")
    var password by mutableStateOf("")

    /** True while a request is out. Submitting twice is how you lock yourself out. */
    var isSubmitting by mutableStateOf(false)
        private set

    var errorMessage by mutableStateOf<String?>(null)
        private set

    /** Non-null once the service has issued a session. */
    var account by mutableStateOf<Account?>(null)
        private set

    /**
     * The problem with what has been typed so far, or null.
     *
     * Silent while a box is empty: telling somebody their address is malformed
     * before they have finished typing it is noise, not help.
     */
    val emailProblem: String?
        get() = if (email.isBlank()) null else Credentials.emailProblem(email)?.message

    val passwordProblem: String?
        get() = if (password.isEmpty()) null else Credentials.passwordProblem(password)?.message

    /**
     * Whether the button does anything.
     *
     * False while a request is in flight, so a second tap cannot spend a second
     * attempt — the contract locks an account after ten consecutive failures,
     * and a double tap on a mistyped password is two of those ten.
     */
    val canSubmit: Boolean
        get() = !isSubmitting && Credentials.of(email, password) != null

    suspend fun submit() {
        if (isSubmitting) return

        // Refused here, before any socket is opened. The service would refuse
        // it too, but a person should not wait on a round trip to be told
        // their password is eleven characters long.
        val problem = Credentials.emailProblem(email) ?: Credentials.passwordProblem(password)
        if (problem != null) {
            errorMessage = problem.message
            return
        }

        errorMessage = null
        isSubmitting = true
        try {
            account = dependencies.signIn(email, password)
            // Dropped the moment it is no longer needed. Kept on a failure,
            // though: making somebody retype a twelve-character password
            // because a server was down is a punishment for the wrong party.
            password = ""
        } catch (failure: Exception) {
            // The service's own wording, whatever it is. This layer knows
            // nothing about why a sign-in failed and must not pretend to.
            errorMessage = failure.message ?: FALLBACK_MESSAGE
        } finally {
            // In a `finally` so a thrown failure cannot leave the button
            // disabled for the rest of the session.
            isSubmitting = false
        }
    }

    private companion object {
        const val FALLBACK_MESSAGE = "That sign-in could not be completed."
    }
}

@Composable
fun SignInScreen(
    dependencies: AppDependencies,
    modifier: Modifier = Modifier,
    onSignedIn: (Account) -> Unit,
    onSignUp: () -> Unit
) {
    val scope = rememberCoroutineScope()
    val state = remember { SignInState(dependencies) }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(Spacing.m),
        verticalArrangement = Arrangement.spacedBy(Spacing.m)
    ) {
        Text(
            "Sign in",
            fontSize = 28.sp,
            fontWeight = FontWeight.Bold,
            color = Palette.Paint
        )
        Text(
            "Your account keeps your profile when you change phones. " +
                "Other drivers still only ever see a band.",
            fontSize = 13.sp,
            color = Palette.PaintDim
        )

        Column(
            modifier = Modifier.cardStyle(),
            verticalArrangement = Arrangement.spacedBy(Spacing.m)
        ) {
            TokenLabel("Your account")

            CredentialField(
                label = "Email",
                value = state.email,
                problem = state.emailProblem,
                isEnabled = !state.isSubmitting,
                isPassword = false
            ) { state.email = it }

            CredentialField(
                label = "Password",
                value = state.password,
                problem = state.passwordProblem,
                isEnabled = !state.isSubmitting,
                isPassword = true
            ) { state.password = it }
        }

        state.errorMessage?.let { message ->
            Text(message, color = Palette.MapleRed, fontSize = 13.sp)
        }

        Button(
            onClick = {
                scope.launch {
                    state.submit()
                    state.account?.let(onSignedIn)
                }
            },
            enabled = state.canSubmit,
            modifier = Modifier.fillMaxWidth(),
            colors = ButtonDefaults.buttonColors(
                containerColor = Palette.Brick,
                disabledContainerColor = Palette.Asphalt600
            )
        ) {
            // The in-flight state has to be visible, not merely true: a button
            // that is disabled and looks identical reads as a broken button.
            if (state.isSubmitting) {
                CircularProgressIndicator(
                    modifier = Modifier.size(18.dp),
                    strokeWidth = 2.dp,
                    color = Palette.Asphalt900
                )
            } else {
                Text("Sign in", color = Palette.Asphalt900, fontWeight = FontWeight.SemiBold)
            }
        }

        TextButton(onClick = onSignUp, modifier = Modifier.fillMaxWidth()) {
            Text("Create an account", color = Palette.Brick, fontSize = 13.sp)
        }

        // Named rather than quietly absent. There is no mail sender, so a
        // forgotten password is unrecoverable today, and finding that out by
        // hunting for a link that does not exist is worse than being told.
        Text(
            "There is no password reset yet. A forgotten password cannot be " +
                "recovered, so keep this one somewhere safe.",
            fontSize = 11.sp,
            color = Palette.PaintFaint
        )
    }
}
