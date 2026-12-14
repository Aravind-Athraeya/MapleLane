package ca.maplelane.data.remote

/**
 * The one client and the auth repository that share a session.
 *
 * They need each other: the client cannot attach a bearer token without asking
 * the repository, and the repository cannot get a new token without making an
 * HTTP call through the client. That knot has to be tied somewhere, and tying
 * it here keeps it out of the composition root — `AppDependencies` says what
 * the app is made of, not how two classes in `:data` reach each other.
 *
 * The lambda is what breaks the cycle: the client holds `{ repository }`, which
 * is not evaluated until the first request, by which time the property is set.
 * The alternative, a `lateinit var` on the client, would compile and would
 * throw on the first request made during construction.
 */
class AuthenticatedApi(
    baseUrl: String = ApiClient.LOCAL_BASE_URL,
    tokens: TokenStore = InMemoryTokenStore()
) {
    val client: ApiClient = ApiClient(baseUrl, authority = { authRepository })

    val authRepository: RemoteAuthRepository = RemoteAuthRepository(client, tokens)
}
