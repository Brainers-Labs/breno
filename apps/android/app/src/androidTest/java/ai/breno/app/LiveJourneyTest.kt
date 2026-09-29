package ai.breno.app

import android.graphics.Bitmap
import android.os.Build
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.rule.GrantPermissionRule
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

/**
 * End-to-end against a real Breno API. Skipped unless the runner gets the
 * server and an account, e.g.:
 *
 *   ./gradlew connectedDebugAndroidTest \
 *     -Pandroid.testInstrumentationRunnerArguments.brenoServer=http://10.0.2.2:8080 \
 *     -Pandroid.testInstrumentationRunnerArguments.brenoEmail=… \
 *     -Pandroid.testInstrumentationRunnerArguments.brenoPassword=…
 *
 * Start from a signed-out app (adb shell pm clear ai.breno.app). The
 * local-network permission is granted up front so no system dialog appears.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class LiveJourneyTest {
    @get:Rule(order = 0) val localNetwork: GrantPermissionRule =
        if (Build.VERSION.SDK_INT >= 37) GrantPermissionRule.grant("android.permission.ACCESS_LOCAL_NETWORK")
        else GrantPermissionRule.grant()

    @get:Rule(order = 1) val rule = createAndroidComposeRule<MainActivity>()

    private val args = InstrumentationRegistry.getArguments()

    @Test fun signInAndVisitEveryScreen() {
        val server = args.getString("brenoServer")
        val email = args.getString("brenoEmail")
        val password = args.getString("brenoPassword")
        assumeTrue("live server not configured", server != null && email != null && password != null)

        rule.waitUntilAtLeastOneExists(hasTestTag("signin.email"), 20_000)
        rule.onNodeWithText("Server ▾").performClick()
        rule.onNodeWithTag("signin.server").performTextClearance()
        rule.onNodeWithTag("signin.server").performTextInput(server!!)
        rule.onNodeWithTag("signin.email").performTextInput(email!!)
        rule.onNodeWithTag("signin.password").performTextInput(password!!)
        shot("01-signin")
        rule.onNodeWithTag("signin.submit").performClick()

        try {
            rule.waitUntilAtLeastOneExists(hasTestTag("tab.home"), 30_000)
        } catch (e: Throwable) {
            shot("00-signin-failed")
            throw e
        }
        // The briefing is generated on first open; give it time.
        rule.waitUntil(120_000) { rule.onAllNodes(hasTestTag("status.loading")).fetchSemanticsNodes().isEmpty() }
        rule.waitForIdle()
        shot("02-home")

        rule.onNodeWithTag("tab.capture").performClick()
        rule.onNodeWithTag("capture.input").performTextInput("Priya owns the Android beta checklist.")
        rule.onNodeWithTag("capture.save").performClick()
        rule.waitUntilAtLeastOneExists(hasTestTag("capture.status"), 30_000)
        rule.onNodeWithTag("capture.status").assertTextContains("Remembered", substring = true)
        shot("03-capture-saved")

        rule.onNodeWithTag("tab.ask").performClick()
        rule.onNodeWithTag("ask.input").performTextInput("What did Ahmed agree to?")
        rule.onNodeWithTag("ask.send").performClick()
        rule.waitUntilAtLeastOneExists(hasTestTag("ask.answer"), 120_000)
        // Memory lines have no chunk id; the API must not echo invented ones.
        rule.onAllNodes(hasText("Chunk ID: long_term", substring = true)).assertCountEquals(0)
        rule.onAllNodes(hasText("memory]", substring = true)).assertCountEquals(0)
        shot("04-ask")

        rule.onNodeWithTag("tab.approvals").performClick()
        rule.waitUntil(30_000) {
            rule.onAllNodes(hasText("Nothing waiting") or hasText("Exactly what will be sent") or hasText("·", substring = true))
                .fetchSemanticsNodes().isNotEmpty()
        }
        shot("05-approvals")
        // When something is waiting, its detail shows exactly what would be sent.
        if (rule.onAllNodes(hasTestTag("approval.row")).fetchSemanticsNodes().isNotEmpty()) {
            rule.onAllNodes(hasTestTag("approval.row"))[0].performClick()
            rule.waitUntilAtLeastOneExists(hasText("EXACTLY WHAT WILL BE SENT"), 10_000)
            shot("05b-approval-detail")
            androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
            rule.waitForIdle()
        }

        rule.onNodeWithTag("tab.you").performClick()
        rule.waitUntilAtLeastOneExists(hasText(email), 10_000)
        rule.onNodeWithTag("you.signout").assertExists()
        shot("06-you")
    }

    private fun shot(name: String) {
        rule.waitForIdle()
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val bitmap = instrumentation.uiAutomation.takeScreenshot() ?: return
        val dir = File(instrumentation.targetContext.getExternalFilesDir(null), "screenshots").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }
}
