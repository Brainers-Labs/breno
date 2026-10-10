package ai.breno.app.ui

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import ai.breno.app.core.Answer
import ai.breno.app.core.AnswerContext
import ai.breno.app.core.parseApiDate
import ai.breno.app.core.AppModel
import ai.breno.app.core.AskRequest
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch
import java.util.UUID

private data class Turn(val question: String, val streamingText: String = "", val answer: Answer? = null, val error: String? = null)

/**
 * Ask Breno: questions answered from this workspace's knowledge and your
 * memory, with the evidence behind every answer one tap away.
 */
@Composable
fun AskScreen(model: AppModel) {
    val turns = remember { mutableStateListOf<Turn>() }
    var draft by rememberSaveable { mutableStateOf("") }
    var asking by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf<String?>(null) }
    // One thread per session of asking; the API groups turns by this id.
    val conversationId = rememberSaveable { UUID.randomUUID().toString() }
    val list = rememberLazyListState()
    val focus = LocalFocusManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    val scope = rememberCoroutineScope()

    LaunchedEffect(turns.size) { if (turns.isNotEmpty()) list.animateScrollToItem(turns.lastIndex) }

    fun ask() {
        val question = draft.trim()
        if (question.isEmpty() || asking) return
        draft = ""
        focus.clearFocus() // make room for the answer
        keyboard?.hide()
        asking = true
        turns += Turn(question)
        val index = turns.lastIndex
        scope.launch {
            try {
                val answer = model.api.askStream(question, conversationId) { chunk ->
                    turns[index] = turns[index].copy(streamingText = turns[index].streamingText + chunk)
                }
                turns[index] = turns[index].copy(answer = answer)
            } catch (e: Exception) {
                // Streaming can fail for reasons that have nothing to do with
                // whether Breno can answer — the flag off, a proxy hiccup, a
                // stream that dropped mid-generation. Recover with the
                // blocking path exactly like the web client does, rather than
                // surfacing a transport error for what the server may answer
                // just fine.
                try {
                    val answer: Answer = model.api.post("search/ask", AskRequest(question, conversationId))
                    turns[index] = turns[index].copy(answer = answer)
                } catch (e2: Exception) {
                    model.handle(e2)
                    turns[index] = turns[index].copy(error = e2.userMessage("Couldn't get an answer."))
                }
            } finally {
                asking = false
            }
        }
    }

    ScreenScaffold(title = "Ask") {
        Column(Modifier.fillMaxSize().imePadding()) {
            LazyColumn(
                state = list,
                modifier = Modifier.weight(1f).fillMaxWidth(),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                if (turns.isEmpty()) {
                    item {
                        StatusView(Status.Empty("Ask anything", "“What did we decide about pricing?” · “What did Ahmed agree to?” Answers come with their sources."))
                    }
                }
                itemsIndexed(turns) { _, turn -> TurnView(turn) }
            }
            notice?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary, modifier = Modifier.padding(horizontal = 16.dp))
            }
            Row(
                Modifier.fillMaxWidth().padding(12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedTextField(
                    value = draft, onValueChange = { draft = it },
                    placeholder = { Text("Ask Breno…") }, maxLines = 4, shape = FieldShape, colors = fieldColors(),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                    keyboardActions = KeyboardActions(onSend = { ask() }),
                    modifier = Modifier.weight(1f).testTag("ask.input"),
                )
                MicButton(model, onText = { draft = it; notice = null }, onError = { notice = it })
                IconButton(
                    onClick = ::ask,
                    enabled = !asking && draft.isNotBlank(),
                    colors = IconButtonDefaults.iconButtonColors(
                        containerColor = Breno.colors.action, contentColor = Color.White,
                        disabledContainerColor = Breno.colors.action.copy(alpha = 0.4f), disabledContentColor = Color.White,
                    ),
                    modifier = Modifier.size(44.dp).testTag("ask.send"),
                ) { Icon(Icons.Filled.ArrowUpward, contentDescription = "Send") }
            }
        }
    }
}

@Composable
private fun TurnView(turn: Turn) {
    var showSources by rememberSaveable { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterEnd) {
            Text(
                turn.question, color = Breno.colors.textPrimary,
                modifier = Modifier.background(Breno.colors.surfaceSubtle, RoundedCornerShape(16.dp)).padding(12.dp),
            )
        }
        val answer = turn.answer
        when {
            answer != null -> BrenoCard(Modifier.animateContentSize().testTag("ask.answer")) {
                Text(inlineMarkdown(answer.answer), color = Breno.colors.textPrimary)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("${(answer.confidence * 100).toInt()}% confident", style = MaterialTheme.typography.labelSmall, color = Breno.colors.textSecondary)
                    if (answer.insufficientEvidence == true) {
                        Text("Limited evidence", style = MaterialTheme.typography.labelSmall, color = Breno.colors.textSecondary)
                    }
                }
                answer.context?.takeIf { !it.isEmpty }?.let { RememberedView(it) }
                val sources = answer.evidence.orEmpty()
                if (sources.isNotEmpty()) {
                    Row(
                        Modifier.clickable { showSources = !showSources }.padding(vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "Why Breno knows this · ${sources.size} source${if (sources.size == 1) "" else "s"}",
                            style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, color = Breno.colors.action,
                        )
                        Icon(
                            Icons.AutoMirrored.Filled.ArrowForward, contentDescription = null, tint = Breno.colors.action,
                            modifier = Modifier.padding(start = 4.dp).size(14.dp),
                        )
                    }
                    if (showSources) {
                        sources.forEach {
                            Text(it.text, style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary, maxLines = 5)
                        }
                    }
                }
            }
            turn.error != null -> Text(turn.error, style = MaterialTheme.typography.bodySmall, color = Breno.colors.danger)
            turn.streamingText.isNotEmpty() -> BrenoCard(Modifier.animateContentSize()) {
                Text(turn.streamingText, color = Breno.colors.textPrimary)
            }
            else -> Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                CircularProgressIndicator(Modifier.size(16.dp), color = Breno.colors.action, strokeWidth = 2.dp)
                Text("Thinking…", style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary)
            }
        }
    }
}


private val dayFormat = java.time.format.DateTimeFormatter.ofLocalizedDate(java.time.format.FormatStyle.MEDIUM)

private fun day(raw: String?): String =
    raw?.let { parseApiDate(it) }?.atZoneSameInstant(java.time.ZoneId.systemDefault())?.format(dayFormat) ?: ""

private fun validity(f: AnswerContext.Fact): String =
    if (f.validUntil != null) "true ${day(f.validFrom)} – ${day(f.validUntil)}" else "true since ${day(f.validFrom)}"

/** What Breno remembered for an answer: decisions and facts with when they were true. */
@Composable
private fun RememberedView(c: AnswerContext) {
    var open by rememberSaveable { mutableStateOf(false) }
    val decisions = c.decisions.orEmpty()
    val facts = c.shownFacts
    val changes = c.changes.orEmpty()
    val parts = buildList {
        if (decisions.isNotEmpty()) add("${decisions.size} decision${if (decisions.size == 1) "" else "s"}")
        if (facts.isNotEmpty()) add("${facts.size} remembered fact${if (facts.size == 1) "" else "s"}")
        if (changes.isNotEmpty()) add("${changes.size} change${if (changes.size == 1) "" else "s"}")
    }
    var label = "Based on " + parts.joinToString(", ")
    if (c.intent.kind == "as_of" && c.intent.asOf != null) label += " · as of ${day(c.intent.asOf)}"
    Column(verticalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.testTag("ask.remembered")) {
        Text(
            (if (open) "▾ " else "▸ ") + label,
            style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, color = Breno.colors.action,
            modifier = Modifier.clickable { open = !open },
        )
        if (open) {
            val small = MaterialTheme.typography.bodySmall
            decisions.forEach { d ->
                Text(d.name, style = small, fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary)
                Text(
                    "Decided ${day(d.decidedAt)}${if (d.sourceType == "meeting") " in a meeting" else ""}. " +
                        (d.rationale?.let { "Why: $it" } ?: "No rationale was recorded."),
                    style = small, color = Breno.colors.textSecondary,
                )
            }
            facts.forEach { f ->
                Text(
                    (if (f.private) "🔒 " else "") + f.text + " · " + (if (f.kind == "correction") "your correction" else validity(f)),
                    style = small, color = Breno.colors.textSecondary,
                )
            }
            c.laterVersions.orEmpty().forEach { f ->
                Text("Changed later: ${f.text} · ${validity(f)}", style = small, color = Breno.colors.textSecondary)
            }
            changes.forEach { ch ->
                val text = when {
                    ch.kind == "replaced" && ch.previous != null -> "“${ch.fact.text}” replaced “${ch.previous.text}” on ${day(ch.fact.validFrom)}"
                    ch.kind == "ended" -> "“${ch.fact.text}” stopped being true"
                    else -> "New: “${ch.fact.text}” on ${day(ch.fact.validFrom)}"
                }
                Text(text, style = small, color = Breno.colors.textSecondary)
            }
        }
    }
}
