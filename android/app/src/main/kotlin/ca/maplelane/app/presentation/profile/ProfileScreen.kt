package ca.maplelane.app.presentation.profile

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.designsystem.*
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.ScoringModel
import kotlinx.coroutines.launch

/**
 * Holds no business rules of its own, and as of v0.3.0 neither does the domain:
 * the scoring model lives in the backend. Validation is still attempted locally
 * for instant form feedback, but the service's answer is the one that counts.
 */
class ProfileState(private val dependencies: AppDependencies) {
    var yearsLicensed by mutableStateOf(0)
    var licenceClass by mutableStateOf(LicenceClass.G2)
    var atFaultCollisions by mutableStateOf(0)
    var insuranceClaims by mutableStateOf(0)
    var saved by mutableStateOf<Driver?>(null)
        private set
    var errorMessage by mutableStateOf<String?>(null)
        private set

    /**
     * The score for whatever is currently in the form, as computed by the
     * service. Null until the first preview lands, or while the form does not
     * describe a real driver.
     */
    var previewScore by mutableStateOf<RoadScore?>(null)
        private set

    /**
     * True when [saved] came from the cache rather than the network. The
     * screen says so: a stale score presented as current would be a quieter
     * version of the drift this migration exists to remove.
     */
    var isShowingCachedScore by mutableStateOf(false)
        private set

    /** True when the service could not be reached for a live preview. */
    var isOffline by mutableStateOf(false)
        private set

    /**
     * The weighting the service is currently using, so the band scale is drawn
     * from the live model rather than from constants in this APK.
     */
    var scoringModel by mutableStateOf(ScoringModel.FALLBACK)
        private set

    private val history: DrivingHistory?
        get() = runCatching {
            DrivingHistory(yearsLicensed, licenceClass, atFaultCollisions, insuranceClaims)
        }.getOrNull()

    /**
     * The score to put on screen: the live preview when the service answered,
     * otherwise the last one it gave us.
     *
     * Never a locally computed number — there is no local scoring model. When
     * both are absent the card simply does not appear, which is the honest
     * outcome for "we have never managed to ask".
     */
    val displayedScore: RoadScore?
        get() = previewScore ?: saved?.score

    val contributions: List<RoadScore.Contribution>
        get() = displayedScore?.contributions ?: emptyList()

    /**
     * True when the number on screen came from the cache rather than this
     * session's network call, so the screen can say so. A stale score
     * presented as current would be a quieter version of the drift this
     * migration exists to remove.
     */
    val isScoreStale: Boolean
        get() = (isOffline || isShowingCachedScore) && previewScore == null && saved != null

    /**
     * Why the number is stale. Mentions when it describes the *saved* answers
     * rather than the ones currently in the form.
     */
    val staleReason: String?
        get() = when {
            !isScoreStale -> null
            hasUnsavedChanges -> "Offline. Showing your last saved score, not the answers above."
            else -> "Offline. Showing your last saved score."
        }

    /** Whether the form differs from what was last saved. */
    val hasUnsavedChanges: Boolean
        get() = saved?.let {
            it.history.yearsLicensed != yearsLicensed ||
                it.history.licenceClass != licenceClass ||
                it.history.atFaultCollisions != atFaultCollisions ||
                it.history.insuranceClaims != insuranceClaims
        } ?: true

    /** Whether the form describes a driver the service would accept. */
    val isFormValid: Boolean get() = history != null

    suspend fun load() {
        scoringModel = dependencies.loadScoringModel()

        val cached = dependencies.loadDriver.withFreshness()
        isShowingCachedScore = cached.isCached

        cached.driver?.let { driver ->
            saved = driver
            yearsLicensed = driver.history.yearsLicensed
            licenceClass = driver.history.licenceClass
            atFaultCollisions = driver.history.atFaultCollisions
            insuranceClaims = driver.history.insuranceClaims
        }
        refreshScorePreview()
    }

    /**
     * Asks the service to score the current form without saving it.
     *
     * There is no local fallback by design: a number this app made up would be
     * indistinguishable on screen from one the service stands behind.
     */
    suspend fun refreshScorePreview() {
        val current = history
        if (current == null) {
            previewScore = null
            return
        }
        runCatching { dependencies.previewScore(current) }
            .onSuccess { previewScore = it; isOffline = false }
            .onFailure { previewScore = null; isOffline = true }
    }

    suspend fun save() {
        errorMessage = null
        runCatching {
            dependencies.saveDrivingHistory(
                yearsLicensed, licenceClass, atFaultCollisions, insuranceClaims
            )
        }.onSuccess { saved = it; isShowingCachedScore = false; isOffline = false }
            // The domain says what is wrong; this layer phrases it.
            .onFailure { errorMessage = it.message ?: "That profile could not be saved." }
    }

    suspend fun clear() {
        dependencies.clearDriverProfile()
        saved = null
        yearsLicensed = 0
        licenceClass = LicenceClass.G2
        atFaultCollisions = 0
        insuranceClaims = 0
        errorMessage = null
        previewScore = null
        isShowingCachedScore = false
    }
}

@Composable
fun ProfileScreen(dependencies: AppDependencies, modifier: Modifier = Modifier) {
    val scope = rememberCoroutineScope()
    val state = remember { ProfileState(dependencies) }
    LaunchedEffect(Unit) { state.load() }

    // Re-ask the service whenever an answer changes. Keyed on all four so a
    // single recomposition per edit, not one per keystroke.
    LaunchedEffect(
        state.yearsLicensed, state.licenceClass,
        state.atFaultCollisions, state.insuranceClaims
    ) {
        kotlinx.coroutines.delay(250)
        state.refreshScorePreview()
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(Spacing.m),
        verticalArrangement = Arrangement.spacedBy(Spacing.m)
    ) {
        Text(
            "Your profile",
            fontSize = 28.sp,
            fontWeight = FontWeight.Bold,
            color = Palette.Paint
        )

        state.displayedScore?.let { score -> ScoreCard(score, state.scoringModel, state.staleReason) }

        Text(
            "Four questions. No name, no licence number, no plate.",
            fontSize = 13.sp,
            color = Palette.PaintDim
        )

        Column(
            modifier = Modifier.cardStyle(),
            verticalArrangement = Arrangement.spacedBy(Spacing.m)
        ) {
            TokenLabel("Your experience")

            Counter("Years licensed", state.yearsLicensed, 0..DrivingHistory.MAX_YEARS) {
                state.yearsLicensed = it
            }

            Column(verticalArrangement = Arrangement.spacedBy(Spacing.s)) {
                Text("Licence class", fontSize = 14.sp, color = Palette.PaintDim)
                Row(horizontalArrangement = Arrangement.spacedBy(Spacing.s)) {
                    LicenceClass.values().forEach { licence ->
                        val isSelected = state.licenceClass == licence
                        Surface(
                            color = if (isSelected) Palette.Brick else Palette.Asphalt600,
                            shape = RoundedCornerShape(6.dp),
                            modifier = Modifier.weight(1f)
                        ) {
                            Text(
                                licence.displayName,
                                modifier = Modifier
                                    .clickable { state.licenceClass = licence }
                                    .padding(vertical = 8.dp),
                                textAlign = TextAlign.Center,
                                fontFamily = FontFamily.Monospace,
                                color = if (isSelected) Palette.Asphalt900 else Palette.PaintDim
                            )
                        }
                    }
                }
                Text(
                    state.licenceClass.longDescription,
                    fontSize = 12.sp,
                    color = Palette.PaintFaint
                )
            }

            Counter("At-fault collisions", state.atFaultCollisions, 0..20, "Last five years") {
                state.atFaultCollisions = it
            }
            Counter("Insurance claims", state.insuranceClaims, 0..20, "Last five years") {
                state.insuranceClaims = it
            }
        }

        if (state.contributions.isNotEmpty()) {
            Column(
                modifier = Modifier.cardStyle(),
                verticalArrangement = Arrangement.spacedBy(Spacing.m)
            ) {
                TokenLabel("What builds it")
                state.contributions.forEach { item -> ContributionRow(item) }
            }
        }

        state.previewScore?.let { score ->
            Row(
                modifier = Modifier.cardStyle(),
                horizontalArrangement = Arrangement.spacedBy(Spacing.s)
            ) {
                Column {
                    Text(
                        "What other drivers see",
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Palette.Paint
                    )
                    Text(
                        "Only the word ${score.band.displayName}. Never your number, " +
                            "never these answers.",
                        fontSize = 12.sp,
                        color = Palette.PaintDim
                    )
                }
            }
        }

        state.errorMessage?.let { message ->
            Text(message, color = Palette.MapleRed, fontSize = 13.sp)
        }

        Button(
            onClick = { scope.launch { state.save() } },
            modifier = Modifier.fillMaxWidth(),
            colors = ButtonDefaults.buttonColors(containerColor = Palette.Brick)
        ) {
            Text("Save profile", color = Palette.Asphalt900, fontWeight = FontWeight.SemiBold)
        }

        if (state.saved != null) {
            TextButton(
                onClick = { scope.launch { state.clear() } },
                modifier = Modifier.fillMaxWidth()
            ) {
                Text("Clear my profile", color = Palette.MapleRed, fontSize = 13.sp)
            }
        }
    }
}

@Composable
private fun ScoreCard(score: RoadScore, model: ScoringModel, staleReason: String? = null) {
    Column(
        modifier = Modifier.cardStyle(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(Spacing.s)
    ) {
        TokenLabel("Road score")
        Text(
            "${score.value}",
            fontSize = 56.sp,
            fontWeight = FontWeight.SemiBold,
            fontFamily = FontFamily.Monospace,
            color = if (staleReason != null) Palette.PaintDim else Palette.Paint
        )
        BandChip(score.band)

        // The whole 0-100 scale with the four bands in proportion, so a driver
        // sees where they sit rather than just reading a number.
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(8.dp)
                .padding(top = Spacing.xs)
        ) {
            // Widths come from the model the service published, not from
            // constants compiled into this APK: the band boundaries are
            // provisional and will be recalibrated.
            model.bands.forEach { band ->
                Box(
                    Modifier
                        .weight(band.widthFraction(model.span).toFloat())
                        .fillMaxHeight()
                        .background(band.band.tint)
                )
            }
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(
                "${model.minimum}", fontSize = 10.sp,
                fontFamily = FontFamily.Monospace, color = Palette.PaintFaint
            )
            Text(
                "${model.maximum}", fontSize = 10.sp,
                fontFamily = FontFamily.Monospace, color = Palette.PaintFaint
            )
        }

        // A stale number presented as current would be a quieter version of
        // the drift this migration exists to remove.
        if (staleReason != null) {
            Text(
                staleReason,
                fontSize = 11.sp,
                color = Palette.PaintFaint,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = Spacing.xs)
            )
        }
    }
}

@Composable
private fun ContributionRow(item: RoadScore.Contribution) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(item.label, fontSize = 14.sp, color = Palette.PaintDim)
            Text(
                if (item.points > 0) "+${item.points}" else "${item.points}",
                fontSize = 14.sp,
                fontFamily = FontFamily.Monospace,
                fontWeight = FontWeight.SemiBold,
                color = if (item.isPenalty) Palette.MapleRed else Palette.Paint
            )
        }
        Box(
            Modifier
                .fillMaxWidth()
                .height(4.dp)
                .background(Palette.Asphalt600, RoundedCornerShape(2.dp))
        ) {
            Box(
                Modifier
                    .fillMaxWidth(item.fraction.toFloat())
                    .fillMaxHeight()
                    .background(
                        if (item.isPenalty) Palette.MapleRed else Palette.Brick,
                        RoundedCornerShape(2.dp)
                    )
            )
        }
    }
}

@Composable
private fun Counter(
    label: String,
    value: Int,
    range: IntRange,
    caption: String? = null,
    onChange: (Int) -> Unit
) {
    Column {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(label, fontSize = 14.sp, color = Palette.PaintDim)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "$value",
                    fontSize = 18.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.SemiBold,
                    color = Palette.Paint,
                    modifier = Modifier.padding(end = Spacing.s)
                )
                StepButton("−") { if (value > range.first) onChange(value - 1) }
                Spacer(Modifier.width(6.dp))
                StepButton("+") { if (value < range.last) onChange(value + 1) }
            }
        }
        caption?.let {
            Text(it, fontSize = 11.sp, color = Palette.PaintFaint)
        }
    }
}

@Composable
private fun StepButton(symbol: String, onClick: () -> Unit) {
    Surface(
        color = Palette.Asphalt600,
        shape = RoundedCornerShape(6.dp),
        modifier = Modifier.size(34.dp)
    ) {
        Box(Modifier.clickable { onClick() }, contentAlignment = Alignment.Center) {
            Text(symbol, color = Palette.Paint, fontSize = 18.sp)
        }
    }
}
