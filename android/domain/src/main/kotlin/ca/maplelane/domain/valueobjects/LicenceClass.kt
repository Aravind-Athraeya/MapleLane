package ca.maplelane.domain.valueobjects

/**
 * Ontario's graduated licensing levels.
 *
 * The single most useful thing one driver can know about another, and the thing
 * the UK's L plate communicates with a sticker. Maple Lane communicates it
 * digitally and in both directions.
 */
enum class LicenceClass(val displayName: String, val scoreContribution: Int) {
    G1("G1", 0),
    G2("G2", 12),
    G("G", 24);

    val longDescription: String
        get() = when (this) {
            G1 -> "Learner. Must drive with a fully licensed driver."
            G2 -> "Can drive alone. Restrictions still apply."
            G -> "Full licence."
        }
}
