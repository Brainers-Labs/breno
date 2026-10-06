import XCTest

/// Drives the real app against a running Breno API (not mocks). Run with the
/// BrenoLive scheme and BRENO_UITEST_SERVER / _EMAIL / _PASSWORD set; skipped
/// otherwise. Attaches a screenshot of every screen.
final class LiveJourneyUITests: XCTestCase {
    private func env(_ key: String) -> String? {
        let v = ProcessInfo.processInfo.environment[key]
        return (v?.isEmpty == false) ? v : nil
    }

    private func snap(_ app: XCUIApplication, _ name: String) {
        let a = XCTAttachment(screenshot: app.screenshot())
        a.name = name
        a.lifetime = .keepAlways
        add(a)
    }

    func testSignInAndVisitEveryScreen() throws {
        guard let server = env("BRENO_UITEST_SERVER"), let email = env("BRENO_UITEST_EMAIL"), let password = env("BRENO_UITEST_PASSWORD") else {
            throw XCTSkip("Set BRENO_UITEST_SERVER, BRENO_UITEST_EMAIL and BRENO_UITEST_PASSWORD to run the live journey")
        }
        let app = XCUIApplication()
        app.launchArguments += ["-breno.api.baseURL", server]
        app.launch()

        // Sign in (skip if a session from a previous run is still valid).
        let emailField = app.textFields["Email"]
        if emailField.waitForExistence(timeout: 5) {
            snap(app, "01-sign-in")
            emailField.tap()
            emailField.typeText(email)
            let pw = app.secureTextFields["Password"]
            pw.tap()
            pw.typeText(password)
            app.buttons["Sign in"].tap()
        }

        let tabs = app.tabBars.firstMatch
        XCTAssertTrue(tabs.waitForExistence(timeout: 20), "signed-in tab bar never appeared")
        // iOS offers to save the password after a sign-in (and may offer
        // dictation later); decline system prompts whenever they appear.
        addUIInterruptionMonitor(withDescription: "system prompt") { alert in
            if alert.buttons["Not Now"].exists { alert.buttons["Not Now"].tap(); return true }
            return false
        }
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for host in [app, springboard] where host.buttons["Not Now"].waitForExistence(timeout: 4) {
            host.buttons["Not Now"].tap()
        }
        sleep(3)
        // Approvals are hidden for the knowledge MVP: Home is about knowledge.
        XCTAssertFalse(tabs.buttons["Approvals"].exists)
        XCTAssertTrue(app.staticTexts["QUICK CAPTURE"].waitForExistence(timeout: 10))
        snap(app, "02-home")

        tabs.buttons["Capture"].tap()
        let editor = app.descendants(matching: .any)["capture.input"]
        XCTAssertTrue(editor.waitForExistence(timeout: 5))
        editor.tap()
        editor.typeText("Ahmed agreed the API deadline is October 12.")
        app.buttons["Save to knowledge"].tap()
        // A rerun against the same server captures identical bytes, so either
        // outcome proves the note reached the Knowledge library.
        let status = app.staticTexts["capture.status"]
        XCTAssertTrue(status.waitForExistence(timeout: 15))
        XCTAssertTrue(["Added to your knowledge.", "Already in your knowledge."].contains(status.label), status.label)
        snap(app, "03-capture-saved")

        tabs.buttons["Ask"].tap()
        let field = app.descendants(matching: .any)["ask.input"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("What did Ahmed agree to?")
        app.buttons["Send"].tap()
        XCTAssertTrue(app.staticTexts["What did Ahmed agree to?"].waitForExistence(timeout: 5))
        sleep(12)
        for host in [app, springboard] where host.buttons["Not Now"].exists { host.buttons["Not Now"].tap() }
        snap(app, "04-ask")

        // The capture shows up on Home under "Recently added".
        tabs.buttons["Home"].tap()
        XCTAssertTrue(app.staticTexts["RECENTLY ADDED"].waitForExistence(timeout: 10))
        snap(app, "05-home-recent")

        tabs.buttons["You"].tap()
        XCTAssertTrue(app.staticTexts["Maya Okafor's workspace"].waitForExistence(timeout: 5))
        snap(app, "06-you")
    }
}
