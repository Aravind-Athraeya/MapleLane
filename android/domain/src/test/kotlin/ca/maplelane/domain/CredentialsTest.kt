package ca.maplelane.domain

import ca.maplelane.domain.valueobjects.Credentials
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull

/**
 * The rules that decide whether a credential is worth sending.
 *
 * These are not the rules that decide whether somebody may sign in — the
 * service owns those, and these tests would be worthless as a stand-in for
 * them. What is protected here is narrower and still worth pinning: that a
 * mistake the app can recognise is caught before a round trip, and that a
 * perfectly ordinary address is never rejected by a regex somebody was clever
 * with.
 */
class CredentialsTest {

    private val longEnough = "a-very-long-password"

    @Test
    fun `an ordinary address is accepted`() {
        assertNull(Credentials.emailProblem("someone@example.com"))
    }

    @Test
    fun `the awkward but legal addresses are accepted`() {
        // Every one of these is somebody's real address, and every one of them
        // is rejected by at least one popular "email regex". A false rejection
        // here is a person who cannot use the app at all, which is a far worse
        // outcome than letting the service refuse something odd.
        listOf(
            "first.last@example.co.uk",
            "someone+maplelane@example.com",
            "a@b.ca",
            "under_score@sub.domain.example.org",
            "O'Brien@example.com",
            "1234567890@example.com"
        ).forEach { address ->
            assertNull(Credentials.emailProblem(address), "$address should be accepted")
        }
    }

    @Test
    fun `an address with no at sign is refused`() {
        assertEquals(
            ValidationError.MalformedEmail,
            Credentials.emailProblem("someone.example.com")
        )
    }

    @Test
    fun `the obvious mistakes are refused`() {
        listOf(
            "",                      // nothing typed
            "someone@",              // stopped halfway
            "@example.com",          // no local part
            "someone@example",       // no dot, so no domain
            "someone@@example.com",  // two at signs
            "some one@example.com",  // a space, usually a pasted name
            "someone@example..com"   // a doubled dot
        ).forEach { address ->
            assertNotNull(Credentials.emailProblem(address), "$address should be refused")
        }
    }

    @Test
    fun `an address is normalised before it is judged`() {
        // A password manager pastes a trailing space and a phone keyboard
        // capitalises the first letter. Both would otherwise create a second
        // account indistinguishable on screen from the first.
        assertNull(Credentials.emailProblem("  Someone@Example.COM "))
        assertEquals("someone@example.com", Credentials.normalisedEmail("  Someone@Example.COM "))
    }

    @Test
    fun `a password shorter than twelve characters is refused`() {
        // Eleven, deliberately: the off-by-one is the case a length check gets
        // wrong, and the contract says "shorter than 12" fails.
        assertEquals(
            ValidationError.PasswordTooShort(12),
            Credentials.passwordProblem("elevenchars")
        )
        assertEquals(11, "elevenchars".length)
    }

    @Test
    fun `exactly twelve characters is accepted`() {
        assertNull(Credentials.passwordProblem("twelvechars!"))
        assertEquals(12, "twelvechars!".length)
    }

    @Test
    fun `there is no rule about symbols or digits`() {
        // Length is what costs an attacker something. A symbol requirement
        // reliably produces `Password1!`, which is twelve characters of
        // nothing. Four words is a better password and must not be refused.
        assertNull(Credentials.passwordProblem("correct horse battery staple"))
    }

    @Test
    fun `two different passwords do not match`() {
        assertEquals(
            ValidationError.PasswordsDoNotMatch,
            Credentials.confirmationProblem(longEnough, "a-very-long-passwore")
        )
    }

    @Test
    fun `a confirmation that differs only in case does not match`() {
        // Passwords are case sensitive, so "nearly" is not "yes". Being lenient
        // here would create an account whose password is not what the person
        // believes they chose.
        assertEquals(
            ValidationError.PasswordsDoNotMatch,
            Credentials.confirmationProblem("a-very-long-password", "A-Very-Long-Password")
        )
    }

    @Test
    fun `constructing credentials is itself the check`() {
        assertFailsWith<ValidationError.MalformedEmail>("a malformed address cannot be sent") {
            Credentials("not-an-address", longEnough)
        }
        assertFailsWith<ValidationError.PasswordTooShort>("a short password cannot be sent") {
            Credentials("someone@example.com", "short")
        }
    }

    @Test
    fun `the non-throwing door returns null rather than credentials`() {
        assertNull(Credentials.of("someone@example.com", "short"))
        assertNotNull(Credentials.of("someone@example.com", longEnough))
    }

    @Test
    fun `a password never appears in the printed form`() {
        // A data class prints its fields. The first time one of these lands in
        // a log line or a crash report, the password is on disk — which the
        // contract forbids in so many words.
        val credentials = Credentials("someone@example.com", "a-very-long-password")

        val printed = credentials.toString()

        assertEquals(false, printed.contains("a-very-long-password"), printed)
        assertEquals(true, printed.contains("someone@example.com"))
    }
}
