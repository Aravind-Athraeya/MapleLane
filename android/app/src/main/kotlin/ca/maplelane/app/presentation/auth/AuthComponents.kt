package ca.maplelane.app.presentation.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.sp
import ca.maplelane.app.designsystem.Palette
import ca.maplelane.app.designsystem.Spacing

/**
 * One text field for an email or a password, with its own message underneath.
 *
 * A single component because the two screens must not drift: a sign-up that
 * validates an address differently from sign-in is how somebody creates an
 * account they then cannot use.
 *
 * The message sits under the field it is about rather than in one list at the
 * bottom. "That does not look like an email address" is only actionable if a
 * person can see which box it belongs to.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CredentialField(
    label: String,
    value: String,
    problem: String?,
    isEnabled: Boolean,
    isPassword: Boolean,
    modifier: Modifier = Modifier,
    onChange: (String) -> Unit
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(Spacing.xs)) {
        OutlinedTextField(
            value = value,
            onValueChange = onChange,
            enabled = isEnabled,
            singleLine = true,
            isError = problem != null,
            label = { Text(label, color = Palette.PaintDim) },
            // The password never renders as glyphs, and the email keyboard
            // gets the "@" without a shift. Autocorrect is off for both: a
            // keyboard that helpfully capitalises an address creates one that
            // does not match, and one that learns a password remembers it.
            visualTransformation =
                if (isPassword) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(
                keyboardType = if (isPassword) KeyboardType.Password else KeyboardType.Email,
                autoCorrect = false,
                imeAction = ImeAction.Next
            ),
            colors = TextFieldDefaults.outlinedTextFieldColors(
                focusedTextColor = Palette.Paint,
                unfocusedTextColor = Palette.Paint,
                disabledTextColor = Palette.PaintDim,
                focusedBorderColor = Palette.Brick,
                unfocusedBorderColor = Palette.Asphalt600,
                errorBorderColor = Palette.MapleRed,
                cursorColor = Palette.Brick
            ),
            modifier = Modifier.fillMaxWidth()
        )

        problem?.let {
            Text(it, color = Palette.MapleRed, fontSize = 12.sp)
        }
    }
}
