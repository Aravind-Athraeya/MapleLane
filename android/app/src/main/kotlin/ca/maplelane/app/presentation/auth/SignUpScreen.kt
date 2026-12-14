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
 * What the sign-up screen knows.
 *
 * Three rules, all of them checked here before anything is sent: the address
 * has the shape of an address, the password is at least
 * [Credentials.MINIMUM_PASSWORD_LENGTH] characters, and the two password boxes
 * agree. The service checks the first two again and is the authority on them;
 * it never sees the third, because a confirmation box is a typo guard and not a
 * credential.
 *
 * The one thing this screen cannot know in advance is whether the address is
 * already registered. That comes back as a 409 with the service's own sentence,
 * and it is shown as-is.
 */
class SignUpState(private val dependencies: AppDependencies) {

    var email by mutableStateOf("")
    var password by mutableStateOf("")
    var confirmation by mutableStateOf("")

    var isSubmitting by mutableStateOf(false)
        private set

    var errorMessage by mutableStateOf<String?>(null)
        private set

    var account by mutableStateOf<Account?>(null)
        private set

    val emailProblem: String?
        get() = if (email.isBlank()) null else Credentials.emailProblem(email)?.message

    val passwordProblem: String?
        get() = if (password.isEmpty()) null else Credentials.passwordProblem(password)?.message

    /**
     * Silent until the confirmation has as many characters as the password.
     *
     * Otherwise every sign-up shows "those two passwords are not the same"
     * throughout, which trains a person to ignore it — and the one time it is
     * true, they will.
     */
    val confirmationProblem: String?
        get() = when {
            confirmation.isEmpty() -> null
            confirmation.length < password.length -> null
            else -> Credentials.confirmationProblem(password, confirmation)?.message
        }

    val canSubmit: Boolean
        get() = !isSubmitting &&
            Credentials.of(email, password) != null &&
            Credentials.confirmationProblem(password, confirmation) == null

    suspend fun submit() {
        if (isSubmitting) return

        // Every local rule, before the network. A mismatch in particular must
        // never be sent: the service has no confirmation field, so it would
        // happily create an account around whichever of the two was typed
        // first, and the driver would find out at their next sign-in.
        val problem = Credentials.emailProblem(email)
            ?: Credentials.passwordProblem(password)
            ?: Credentials.confirmationProblem(password, confirmation)
        if (problem != null) {
            errorMessage = problem.message
            return
        }

        errorMessage = null
        isSubmitting = true
        try {
            account = dependencies.signUp(email, password, confirmation)
            password = ""
            confirmation = ""
        } catch (failure: Exception) {
            // "That email is already registered" is the service's phrasing to
            // choose, not ours.
            errorMessage = failure.message ?: FALLBACK_MESSAGE
        } finally {
            isSubmitting = false
        }
    }

    private companion object {
        const val FALLBACK_MESSAGE = "That account could not be created."
    }
}

@Composable
fun SignUpScreen(
    dependencies: AppDependencies,
    modifier: Modifier = Modifier,
    onSignedUp: (Account) -> Unit,
    onSignIn: () -> Unit
) {
    val scope = rememberCoroutineScope()
    val state = remember { SignUpState(dependencies) }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(Spacing.m),
        verticalArrangement = Arrangement.spacedBy(Spacing.m)
    ) {
        Text(
            "Create an account",
            fontSize = 28.sp,
            fontWeight = FontWeight.Bold,
            color = Palette.Paint
        )
        Text(
            "An email address and a password. No name, no licence number, " +
                "no plate — an account is not a driving record.",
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

            CredentialField(
                label = "Password again",
                value = state.confirmation,
                problem = state.confirmationProblem,
                isEnabled = !state.isSubmitting,
                isPassword = true
            ) { state.confirmation = it }

            // Said once, plainly, rather than appearing as a rejection after
            // somebody has chosen a password they liked.
            Text(
                "At least ${Credentials.MINIMUM_PASSWORD_LENGTH} characters. " +
                    "Length is what makes a password hard to guess, so there " +
                    "are no rules about symbols.",
                fontSize = 11.sp,
                color = Palette.PaintFaint
            )
        }

        state.errorMessage?.let { message ->
            Text(message, color = Palette.MapleRed, fontSize = 13.sp)
        }

        Button(
            onClick = {
                scope.launch {
                    state.submit()
                    state.account?.let(onSignedUp)
                }
            },
            enabled = state.canSubmit,
            modifier = Modifier.fillMaxWidth(),
            colors = ButtonDefaults.buttonColors(
                containerColor = Palette.Brick,
                disabledContainerColor = Palette.Asphalt600
            )
        ) {
            if (state.isSubmitting) {
                CircularProgressIndicator(
                    modifier = Modifier.size(18.dp),
                    strokeWidth = 2.dp,
                    color = Palette.Asphalt900
                )
            } else {
                Text(
                    "Create account",
                    color = Palette.Asphalt900,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }

        TextButton(onClick = onSignIn, modifier = Modifier.fillMaxWidth()) {
            Text("I already have an account", color = Palette.Brick, fontSize = 13.sp)
        }

        // Both gaps named rather than discovered. Neither is a bug; both are
        // reasons not to treat this address as proven.
        Text(
            "There is no confirmation email yet, so nothing checks that this " +
                "address is yours — and there is no password reset, so a " +
                "forgotten password cannot be recovered.",
            fontSize = 11.sp,
            color = Palette.PaintFaint
        )
    }
}
