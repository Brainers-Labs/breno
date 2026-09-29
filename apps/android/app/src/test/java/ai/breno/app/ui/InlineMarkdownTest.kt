package ai.breno.app.ui

import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import org.junit.Assert.assertEquals
import org.junit.Test

class InlineMarkdownTest {
    @Test fun boldAndItalic() {
        val s = inlineMarkdown("We know **what** he agreed to, not *when*.")
        assertEquals("We know what he agreed to, not when.", s.text)
        val styles = s.spanStyles.associate { s.text.substring(it.start, it.end) to it.item }
        assertEquals(FontWeight.SemiBold, styles["what"]?.fontWeight)
        assertEquals(FontStyle.Italic, styles["when"]?.fontStyle)
    }

    @Test fun leavesLiteralsAlone() {
        assertEquals("2 * 3 * 4 and snake_case_name and **open", inlineMarkdown("2 * 3 * 4 and snake_case_name and **open").text)
    }
}

class PrivateNetworkHostTest {
    @Test fun classifiesHosts() {
        listOf("10.0.2.2", "192.168.1.20", "172.20.0.5", "169.254.1.1", "breno.local").forEach {
            org.junit.Assert.assertTrue(it, isPrivateNetworkHost(it))
        }
        listOf("127.0.0.1", "localhost", "api.breno.ai", "8.8.8.8", "172.32.0.1").forEach {
            org.junit.Assert.assertFalse(it, isPrivateNetworkHost(it))
        }
    }
}
