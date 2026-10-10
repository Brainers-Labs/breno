package ai.breno.app.ui

import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle

/**
 * Renders the inline markdown answers use — **bold**, *italic* and `code` —
 * and leaves everything else as typed. Unclosed markers stay literal;
 * underscores are left alone so snake_case identifiers survive.
 */
fun inlineMarkdown(text: String): AnnotatedString = buildAnnotatedString {
    var i = 0
    while (i < text.length) {
        val marker = when {
            text.startsWith("**", i) -> "**"
            text[i] == '*' || text[i] == '`' -> text[i].toString()
            else -> null
        }
        val close = marker?.let { text.indexOf(it, i + it.length) } ?: -1
        // Require a non-empty span that doesn't start with a space ("2 * 3 * 4").
        if (marker != null && close > i + marker.length && !text[i + marker.length].isWhitespace()) {
            val inner = text.substring(i + marker.length, close)
            val style = when (marker) {
                "**" -> SpanStyle(fontWeight = FontWeight.SemiBold)
                "`" -> SpanStyle(fontFamily = FontFamily.Monospace)
                else -> SpanStyle(fontStyle = FontStyle.Italic)
            }
            withStyle(style) { append(if (marker == "`") inner else inlineMarkdown(inner)) }
            i = close + marker.length
        } else {
            append(text[i])
            i++
        }
    }
}
