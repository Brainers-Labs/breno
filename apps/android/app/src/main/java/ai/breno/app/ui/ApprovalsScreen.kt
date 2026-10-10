package ai.breno.app.ui

import android.text.format.DateUtils
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.ApprovalItem
import ai.breno.app.core.DecisionNote
import ai.breno.app.core.DecisionResult
import ai.breno.app.core.Ignored
import ai.breno.app.core.parseApiDate
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch

/**
 * The approvals inbox: actions people or agents prepared and workflow steps
 * waiting for someone with authority. Nothing runs until it's approved here
 * (or on the web).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ApprovalsScreen(model: AppModel) {
    var items by remember { mutableStateOf<List<ApprovalItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var refreshing by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var notice by remember { mutableStateOf<String?>(null) }
    var selected by remember { mutableStateOf<ApprovalItem?>(null) }
    val scope = rememberCoroutineScope()

    suspend fun load() {
        loading = true
        try {
            items = model.api.get("approvals?status=pending")
            error = null
        } catch (e: Exception) {
            model.handle(e)
            error = e.userMessage("Couldn't load approvals.")
        } finally {
            loading = false
        }
    }

    LaunchedEffect(Unit) { load() }

    ScreenScaffold(title = "Approvals") {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { scope.launch { refreshing = true; load(); refreshing = false } },
            modifier = Modifier.fillMaxSize(),
        ) {
            LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                notice?.let { n -> item { Text(n, style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary, modifier = Modifier.testTag("approvals.notice")) } }
                when {
                    loading && items.isEmpty() -> item { StatusView(Status.Loading) }
                    error != null && items.isEmpty() -> item { StatusView(Status.Error(error!!)) { scope.launch { load() } } }
                    items.isEmpty() -> item {
                        StatusView(Status.Empty("Nothing waiting", "When Breno or an agent prepares a message, an issue or a workflow step, it waits here for your go-ahead."))
                    }
                    else -> items(items, key = { it.id }) { item ->
                        BrenoCard(Modifier.clickable { selected = item }.testTag("approval.row")) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(item.title, fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary, modifier = Modifier.weight(1f))
                                RiskBadge(item.risk)
                            }
                            Text(
                                "${item.requesterLabel(model.profile?.id)} · expires ${relative(item.expiresAt)}",
                                style = MaterialTheme.typography.labelSmall, color = Breno.colors.textSecondary,
                            )
                        }
                    }
                }
            }
        }
    }

    selected?.let { item ->
        val sheet = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        ModalBottomSheet(onDismissRequest = { selected = null }, sheetState = sheet, containerColor = Breno.colors.canvas) {
            ApprovalDetail(model, item) { message ->
                selected = null
                notice = message
                scope.launch { load() }
            }
        }
    }
}

@Composable
fun RiskBadge(risk: String) {
    val color = when (risk) {
        "low" -> Breno.colors.textSecondary
        "medium" -> Color(0xFFB45309)
        else -> Breno.colors.danger
    }
    Surface(shape = RoundedCornerShape(50), color = Color.Transparent, border = BorderStroke(1.dp, Breno.colors.border)) {
        Text(
            "${risk.uppercase()} RISK", color = color, style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.Bold,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
        )
    }
}

@Composable
private fun ApprovalDetail(model: AppModel, item: ApprovalItem, onDone: (String) -> Unit) {
    var busy by remember { mutableStateOf(false) }
    var note by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    fun decide(approve: Boolean) {
        busy = true
        scope.launch {
            try {
                val result: DecisionResult = model.api.post("approvals/${item.id}/${if (approve) "approve" else "reject"}", DecisionNote(note))
                var message = if (approve) "Approved: ${item.title}" else "Rejected: ${item.title}"
                if (result.subjectError != null) {
                    message = "Approved, but ${result.subjectError}"
                } else if (approve && item.subjectType == "action" && item.requestedByKind == "user" && item.requestedBy == model.profile?.id) {
                    // A person's own action runs when they send it; an agent's
                    // runs as soon as it's approved.
                    model.api.post<Ignored>("actions/${item.subjectId}/execute")
                    message = "Sent: ${item.title}"
                }
                onDone(message)
            } catch (e: Exception) {
                model.handle(e)
                error = e.userMessage("That didn't go through.")
            } finally {
                busy = false
            }
        }
    }

    Column(
        Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(16.dp).navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(item.title, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, color = Breno.colors.textPrimary, modifier = Modifier.weight(1f))
            RiskBadge(item.risk)
        }
        Text("${item.requesterLabel(model.profile?.id)} · expires ${relative(item.expiresAt)}", style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary)
        if (item.reason.isNotBlank()) Text(item.reason, color = Breno.colors.textPrimary)
        BrenoCard(Modifier.testTag("approval.payload")) {
            SectionTitle(if (item.subjectType == "workflow_step") "What the workflow continues with" else "Exactly what will be sent")
            item.fields.forEach { (key, value) ->
                Column {
                    Text(key.replace('_', ' ').replaceFirstChar { it.uppercase() }, style = MaterialTheme.typography.labelSmall, color = Breno.colors.textSecondary)
                    Text(value, color = Breno.colors.textPrimary)
                }
            }
        }
        error?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = Breno.colors.danger) }
        if (item.canDecide && !model.isReadOnly) {
            OutlinedTextField(
                value = note, onValueChange = { note = it }, placeholder = { Text("Add a note (optional)") },
                singleLine = true, shape = FieldShape, colors = fieldColors(), modifier = Modifier.fillMaxWidth(),
            )
            PrimaryButton(if (item.subjectType == "action") "Approve & send" else "Approve", onClick = { decide(true) }, busy = busy)
            TextButton(onClick = { decide(false) }, enabled = !busy, modifier = Modifier.fillMaxWidth()) {
                Text("Reject", color = Breno.colors.danger)
            }
        } else {
            Text(item.whoCanDecide, style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary)
        }
    }
}

private fun relative(raw: String): String {
    val at = parseApiDate(raw)?.toInstant()?.toEpochMilli() ?: return ""
    return DateUtils.getRelativeTimeSpanString(at, System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS).toString()
        .replaceFirstChar { it.lowercase() } // "expires in 23 hours"
}
