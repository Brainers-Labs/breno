package ai.breno.app.ui

import android.text.format.DateUtils
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.Commitment
import ai.breno.app.core.Ignored
import ai.breno.app.core.UpdateCommitmentRequest
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch
import java.time.OffsetDateTime
import java.time.format.DateTimeFormatter

/**
 * Everything you've promised (GET /commitments) — not just what's due soon,
 * which the Home briefing already covers. Mark done, or snooze to a later
 * date; both are real server actions, not local-only checkmarks.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CommitmentsScreen(model: AppModel, onBack: () -> Unit) {
    var items by remember { mutableStateOf<List<Commitment>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var refreshing by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var busyId by remember { mutableStateOf<String?>(null) }
    var snoozing by remember { mutableStateOf<Commitment?>(null) }
    val scope = rememberCoroutineScope()

    suspend fun load() {
        loading = true
        try {
            items = model.api.get("commitments")
            error = null
        } catch (e: Exception) {
            model.handle(e)
            error = e.userMessage("Couldn't load your commitments.")
        } finally {
            loading = false
        }
    }

    fun update(c: Commitment, status: String?, due: String?) {
        busyId = c.id
        scope.launch {
            try {
                model.api.patch<UpdateCommitmentRequest, Ignored>("commitments/${c.id}/status", UpdateCommitmentRequest(status, due))
                load()
            } catch (e: Exception) {
                model.handle(e)
            } finally {
                busyId = null
            }
        }
    }

    LaunchedEffect(Unit) { load() }

    ScreenScaffold(title = "Commitments", onBack = onBack) {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { scope.launch { refreshing = true; load(); refreshing = false } },
            modifier = Modifier.fillMaxSize(),
        ) {
            Column(
                Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                val open = items.filter { it.status != "done" }
                val done = items.filter { it.status == "done" }
                when {
                    loading && items.isEmpty() -> StatusView(Status.Loading)
                    error != null && items.isEmpty() -> StatusView(Status.Error(error!!)) { scope.launch { load() } }
                    open.isEmpty() && done.isEmpty() ->
                        StatusView(Status.Empty("Nothing yet", "What you promise — in a message, a meeting or a capture — shows up here."))
                    else -> {
                        if (open.isNotEmpty()) {
                            BrenoCard {
                                SectionTitle("Open")
                                open.forEach { CommitmentRow(it, busy = busyId == it.id, onDone = { update(it, "done", null) }, onSnooze = { snoozing = it }) }
                            }
                        }
                        if (done.isNotEmpty()) {
                            BrenoCard {
                                SectionTitle("Done")
                                done.forEach { CommitmentRow(it, busy = false, onDone = {}, onSnooze = {}) }
                            }
                        }
                    }
                }
            }
        }
    }

    snoozing?.let { c ->
        val sheet = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(onDismissRequest = { snoozing = null }, sheetState = sheet, containerColor = Breno.colors.canvas) {
            SnoozeSheet(c) { due ->
                snoozing = null
                update(c, null, due)
            }
        }
    }
}

@Composable
private fun CommitmentRow(c: Commitment, busy: Boolean, onDone: () -> Unit, onSnooze: () -> Unit) {
    val due = c.due
    val overdue = c.status != "done" && due != null && due.isBefore(OffsetDateTime.now())
    Row(verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Box(
            Modifier.padding(top = 6.dp).size(8.dp)
                .background(
                    if (c.status == "done") Breno.colors.intelligence else if (overdue) Breno.colors.danger else Breno.colors.surfaceSubtle,
                    CircleShape,
                ),
        )
        Column(Modifier.weight(1f)) {
            Text(c.text, color = Breno.colors.textPrimary, textDecoration = if (c.status == "done") TextDecoration.LineThrough else null)
            if (due != null && c.status != "done") {
                Text(
                    (if (overdue) "Overdue — was due " else "Due ") + relativeDate(due),
                    style = MaterialTheme.typography.labelSmall,
                    color = if (overdue) Breno.colors.danger else Breno.colors.textSecondary,
                )
            }
        }
        if (busy) {
            CircularProgressIndicator(Modifier.size(20.dp), color = Breno.colors.action, strokeWidth = 2.dp)
        } else if (c.status != "done") {
            IconButton(onClick = onSnooze) { Icon(Icons.Outlined.Schedule, contentDescription = "Snooze", tint = Breno.colors.textSecondary) }
            IconButton(onClick = onDone) { Icon(Icons.Filled.CheckCircle, contentDescription = "Mark done", tint = Breno.colors.action) }
        }
    }
}

/** A short list of snooze options rather than a full date picker, matching how little chrome the rest of the app has. */
@Composable
private fun SnoozeSheet(commitment: Commitment, onPick: (String) -> Unit) {
    val now = OffsetDateTime.now()
    val options = listOf(
        "Later today" to now.plusHours(3),
        "Tomorrow morning" to now.plusDays(1).withHour(9).withMinute(0).withSecond(0).withNano(0),
        "Next week" to now.plusDays(7),
    )
    Column(Modifier.fillMaxWidth().padding(bottom = 16.dp).navigationBarsPadding()) {
        Text(commitment.text, style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textSecondary, modifier = Modifier.padding(16.dp))
        options.forEach { (label, date) ->
            Row(
                Modifier.fillMaxWidth().clickable { onPick(date.format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)) }.padding(16.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(label, color = Breno.colors.textPrimary)
                Text(relativeDate(date), color = Breno.colors.textSecondary)
            }
            HorizontalDivider(color = Breno.colors.border)
        }
    }
}

private fun relativeDate(at: OffsetDateTime): String =
    DateUtils.getRelativeTimeSpanString(at.toInstant().toEpochMilli(), System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS).toString()
