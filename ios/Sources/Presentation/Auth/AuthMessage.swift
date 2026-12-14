import Foundation

/// Turns a thrown error into the sentence a person reads.
///
/// One place, because both auth screens have to make the same choice and the
/// choice is the interesting part: **when the service has said something, that
/// is what is shown.** Sign-in is the case that matters. The contract has the
/// service answer a wrong address and a wrong password with one message —
/// "That email and password do not match." — precisely so a guesser cannot
/// learn which half was right. An app that replaced that with its own copy
/// would either leak the distinction back or contradict the service, and both
/// are worse than passing the sentence through.
enum AuthMessage {

    static func text(for error: Error) -> String {
        switch error {
        case let failure as APIClient.Failure:
            return text(for: failure)
        case let credential as CredentialError:
            // A domain error carries its own phrasing, which is the only
            // wording this app authors.
            return credential.errorDescription ?? fallback
        default:
            return (error as? LocalizedError)?.errorDescription ?? fallback
        }
    }

    private static func text(for failure: APIClient.Failure) -> String {
        switch failure {
        case .unauthorized(let message),
             .conflict(let message),
             .rateLimited(let message),
             .validation(let message):
            return message

        case .unreachable:
            return "Could not reach Maple Lane. Check your connection and try again."

        case .notFound:
            // An endpoint that is not there: a service built without accounts,
            // most likely. Say what it looks like rather than blaming the
            // password, because blaming the password sends somebody to reset
            // one they cannot reset.
            return "This Maple Lane service is not offering accounts."

        case .server(let status):
            return "Maple Lane had a problem at its end (\(status)). Try again shortly."

        case .decoding:
            return fallback
        }
    }

    private static let fallback = "Something went wrong. Try again."
}
