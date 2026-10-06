package ai.breno.app.ui

import android.text.format.DateUtils
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.PhotoCamera
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.DocumentSummary
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch

/** How many items Home's "Recently added" shows. */
const val HOME_RECENT_LIMIT = 5

/**
 * Your knowledge at a glance: a way to add to it and what was added most
 * recently — all from the API, never filler.
 *
 * The old briefing/approvals/commitments cards are hidden for the MVP
 * (ApprovalsScreen and CommitmentsScreen stay in the codebase, unreferenced).
 */
@Composable
fun HomeScreen(model: AppModel, openCapture: () -> Unit) {
    var recent by remember { mutableStateOf<List<DocumentSummary>?>(null) }
    var loading by remember { mutableStateOf(true) }
    var refreshing by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    suspend fun load() {
        loading = true
        try {
            recent = model.api.get<List<DocumentSummary>>("documents?limit=$HOME_RECENT_LIMIT")
            error = null
        } catch (e: Exception) {
            model.handle(e)
            error = e.userMessage("Couldn't load your knowledge.")
        } finally {
            loading = false
        }
    }

    LaunchedEffect(Unit) { load() }

    ScreenScaffold(title = model.activeWorkspace?.name ?: "Home") {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { scope.launch { refreshing = true; load(); refreshing = false } },
            modifier = Modifier.fillMaxSize(),
        ) {
            Column(
                Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                val firstName = model.profile?.name?.substringBefore(' ')?.takeIf { it.isNotBlank() }
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        "Hello" + (firstName?.let { ", $it" } ?: ""),
                        style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold, color = Breno.colors.textPrimary,
                    )
                    Text("Your knowledge stays with you.", color = Breno.colors.textSecondary)
                }

                QuickCaptureCard(enabled = !model.isReadOnly, onCapture = openCapture)

                val list = recent
                when {
                    loading && list == null -> StatusView(Status.Loading)
                    error != null && list == null -> StatusView(Status.Error(error!!)) { scope.launch { load() } }
                    list != null && list.isEmpty() ->
                        StatusView(Status.Empty("Nothing here yet", "Capture a note, voice memo, photo or link and it will show up here."))
                    list != null -> RecentCard(list)
                }
            }
        }
    }
}

@Composable
private fun QuickCaptureCard(enabled: Boolean, onCapture: () -> Unit) {
    BrenoCard(Modifier.testTag("home.capture")) {
        SectionTitle("Quick capture")
        Text(
            "A note, a voice memo, a photo or a link — it goes straight into your knowledge.",
            style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textSecondary,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            QuickButton("Note", Icons.Filled.Edit, enabled, onCapture)
            QuickButton("Voice", Icons.Filled.Mic, enabled, onCapture)
            QuickButton("Photo", Icons.Filled.PhotoCamera, enabled, onCapture)
            QuickButton("Link", Icons.Filled.Link, enabled, onCapture)
        }
    }
}

@Composable
private fun androidx.compose.foundation.layout.RowScope.QuickButton(label: String, icon: ImageVector, enabled: Boolean, onClick: () -> Unit) {
    Column(
        Modifier.weight(1f).heightIn(min = 56.dp)
            .background(Breno.colors.surfaceSubtle, RoundedCornerShape(14.dp))
            .clickable(enabled = enabled, onClick = onClick)
            .semantics { contentDescription = "Capture a ${label.lowercase()}" }
            .padding(vertical = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(icon, contentDescription = null, tint = Breno.colors.action)
        Text(label, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary)
    }
}

@Composable
private fun RecentCard(docs: List<DocumentSummary>) {
    BrenoCard(Modifier.testTag("home.recent")) {
        SectionTitle("Recently added")
        docs.forEach { doc ->
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.Top) {
                Icon(Icons.Outlined.Description, contentDescription = null, tint = Breno.colors.textSecondary, modifier = Modifier.size(20.dp))
                Column(Modifier.weight(1f)) {
                    Text(doc.title, color = Breno.colors.textPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text(
                        subtitle(doc),
                        style = MaterialTheme.typography.labelSmall,
                        color = if (doc.isFailed) Breno.colors.danger else Breno.colors.textSecondary,
                    )
                }
                if (!doc.isReady && !doc.isFailed) {
                    Box(
                        Modifier.padding(top = 7.dp).size(8.dp).background(Breno.colors.intelligence, CircleShape)
                            .semantics { contentDescription = "Processing" },
                    )
                }
            }
        }
    }
}

private fun subtitle(doc: DocumentSummary): String {
    val whenText = doc.created?.let {
        DateUtils.getRelativeTimeSpanString(it.toInstant().toEpochMilli(), System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS).toString()
    }.orEmpty()
    val state = when {
        doc.isFailed -> "Couldn't process"
        !doc.isReady -> "Processing"
        else -> null
    }
    return listOfNotNull(whenText.takeIf { it.isNotEmpty() }, state).joinToString(" · ")
}
