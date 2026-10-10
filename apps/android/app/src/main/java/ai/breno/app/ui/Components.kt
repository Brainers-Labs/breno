package ai.breno.app.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** A quiet card on the canvas. */
@Composable
fun BrenoCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = Breno.colors.surface,
        border = BorderStroke(1.dp, Breno.colors.border),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), content = content)
    }
}

@Composable
fun PrimaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, busy: Boolean = false) {
    Button(
        onClick = onClick,
        enabled = enabled && !busy,
        modifier = modifier.fillMaxWidth().heightIn(min = 48.dp),
        colors = ButtonDefaults.buttonColors(containerColor = Breno.colors.action, contentColor = Color.White),
    ) {
        if (busy) CircularProgressIndicator(Modifier.size(20.dp), color = Color.White, strokeWidth = 2.dp)
        else Text(text, fontWeight = FontWeight.SemiBold)
    }
}

@Composable
fun SectionTitle(text: String) {
    Text(
        text.uppercase(),
        style = MaterialTheme.typography.labelSmall,
        fontWeight = FontWeight.Bold,
        letterSpacing = 0.8.sp,
        color = Breno.colors.textSecondary,
    )
}

/** Loading / empty / error states — never placeholder data. */
sealed interface Status {
    data object Loading : Status
    data class Empty(val title: String, val detail: String) : Status
    data class Error(val message: String) : Status
}

@Composable
fun StatusView(status: Status, retry: (() -> Unit)? = null) {
    Column(
        Modifier.fillMaxWidth().padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        when (status) {
            Status.Loading -> CircularProgressIndicator(Modifier.testTag("status.loading"), color = Breno.colors.action)
            is Status.Empty -> {
                Text(status.title, style = MaterialTheme.typography.titleMedium, color = Breno.colors.textPrimary)
                Text(status.detail, style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textSecondary, textAlign = TextAlign.Center)
            }
            is Status.Error -> {
                Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = Breno.colors.textSecondary)
                Text(status.message, style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textSecondary, textAlign = TextAlign.Center)
                if (retry != null) TextButton(onClick = retry) { Text("Try again", color = Breno.colors.action) }
            }
        }
    }
}

/** Text field styling shared by every input. */
@Composable
fun fieldColors() = OutlinedTextFieldDefaults.colors(
    focusedContainerColor = Breno.colors.surface,
    unfocusedContainerColor = Breno.colors.surface,
    disabledContainerColor = Breno.colors.surface,
    focusedBorderColor = Breno.colors.action,
    unfocusedBorderColor = Breno.colors.border,
    cursorColor = Breno.colors.action,
)

val FieldShape = RoundedCornerShape(14.dp)
