package ai.breno.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Verified
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import ai.breno.app.core.ApprovalItem
import ai.breno.app.core.AppModel
import ai.breno.app.core.Briefing
import ai.breno.app.core.userMessage
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/**
 * Today at a glance: greeting, schedule, what you promised, recent decisions,
 * and anything waiting for your approval — all from the API, never filler.
 */
@Composable
fun HomeScreen(model: AppModel, openApprovals: () -> Unit) {
    var briefing by remember { mutableStateOf<Briefing?>(null) }
    var pending by remember { mutableIntStateOf(0) }
    var loading by remember { mutableStateOf(true) }
    var refreshing by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var showCommitments by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    if (showCommitments) {
        CommitmentsScreen(model, onBack = { showCommitments = false })
        return
    }

    suspend fun load(force: Boolean) {
        loading = true
        try {
            kotlinx.coroutines.coroutineScope {
                val approvals = async { runCatching { model.api.get<List<ApprovalItem>>("approvals?status=pending") }.getOrNull().orEmpty() }
                briefing = if (force) model.api.post("assistant/briefing/refresh") else model.api.get("assistant/briefing/today")
                pending = approvals.await().count { it.canDecide }
            }
            error = null
        } catch (e: Exception) {
            model.handle(e)
            error = e.userMessage("Couldn't load today.")
        } finally {
            loading = false
        }
    }

    LaunchedEffect(Unit) { load(force = false) }

    ScreenScaffold(title = model.activeWorkspace?.name ?: "Home") {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { scope.launch { refreshing = true; load(force = true); refreshing = false } },
            modifier = Modifier.fillMaxSize(),
        ) {
            Column(
                Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                val firstName = model.profile?.name?.substringBefore(' ')?.takeIf { it.isNotBlank() }
                Text(
                    briefing?.greeting ?: ("Hello" + (firstName?.let { ", $it" } ?: "")),
                    style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold, color = Breno.colors.textPrimary,
                )
                briefing?.executiveSummary?.takeIf { it.isNotBlank() }?.let { Text(it, color = Breno.colors.textSecondary) }

                val b = briefing
                when {
                    loading && b == null -> StatusView(Status.Loading)
                    error != null && b == null -> StatusView(Status.Error(error!!)) { scope.launch { load(force = false) } }
                    else -> {
                        if (pending > 0) ApprovalsCard(pending, openApprovals)
                        if (b != null) BriefingCards(b, onOpenCommitments = { showCommitments = true })
                    }
                }
            }
        }
    }
}

@Composable
private fun ApprovalsCard(count: Int, onClick: () -> Unit) {
    BrenoCard(Modifier.clickable(onClick = onClick)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Filled.Verified, contentDescription = null, tint = Breno.colors.action)
            Spacer(Modifier.width(10.dp))
            Text(
                if (count == 1) "1 action needs your approval" else "$count actions need your approval",
                fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary, modifier = Modifier.weight(1f),
            )
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = Breno.colors.textSecondary)
        }
    }
}

private val timeFormat = DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)

@Composable
private fun BriefingCards(b: Briefing, onOpenCommitments: () -> Unit) {
    val schedule = b.schedule.orEmpty()
    val obligations = b.obligations.orEmpty()
    val decisions = b.recentDecisions.orEmpty()

    // The summary already says the day is clear when there is one.
    if (schedule.isEmpty() && obligations.isEmpty() && decisions.isEmpty() && b.executiveSummary.isNullOrBlank()) {
        StatusView(Status.Empty("A clear day", "Nothing scheduled or promised yet. Capture something and Breno will keep track of it."))
    }
    if (schedule.isNotEmpty()) {
        BrenoCard {
            SectionTitle("Schedule")
            schedule.forEach { e ->
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        e.start?.atZoneSameInstant(ZoneId.systemDefault())?.format(timeFormat) ?: "",
                        color = Breno.colors.textSecondary, style = MaterialTheme.typography.bodyMedium,
                    )
                    Text(e.title, color = Breno.colors.textPrimary)
                }
            }
        }
    }
    if (obligations.isNotEmpty()) {
        BrenoCard {
            Row(Modifier.clickable(onClick = onOpenCommitments), verticalAlignment = Alignment.CenterVertically) {
                SectionTitle("You promised")
                Spacer(Modifier.weight(1f))
                Text("See all", style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold, color = Breno.colors.action)
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = Breno.colors.textSecondary)
            }
            obligations.forEach { o ->
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Box(
                        Modifier.padding(top = 7.dp).size(8.dp)
                            .background(if (o.overdue) Breno.colors.danger else Breno.colors.intelligence, CircleShape),
                    )
                    Column {
                        Text(o.text, color = Breno.colors.textPrimary)
                        if (o.overdue) Text("Overdue", style = MaterialTheme.typography.labelSmall, color = Breno.colors.danger)
                    }
                }
            }
        }
    } else {
        // Nothing due soon, but the full list (including done ones) is still
        // worth a discoverable way in.
        BrenoCard(Modifier.clickable(onClick = onOpenCommitments)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Commitments", fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary, modifier = Modifier.weight(1f))
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = Breno.colors.textSecondary)
            }
        }
    }
    if (decisions.isNotEmpty()) {
        BrenoCard {
            SectionTitle("Recent decisions")
            decisions.forEach { Text(it, color = Breno.colors.textPrimary) }
        }
    }
}
