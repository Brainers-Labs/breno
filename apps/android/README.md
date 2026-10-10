# Breno for Android

Native Kotlin + Jetpack Compose client for the Breno API (see
[ADR-012](../../docs/adr/adr-012-native-mobile.md)). It has the same five screens
as the iOS app: Home, Ask, Capture, Approvals and You.

## Build

Use a current Android Studio (the project uses AGP 9.4 and Gradle 9.8), or the
command line with Android Studio's bundled JDK:

```sh
export JAVA_HOME="/Applications/Android Studio.app/Contents/jbr/Contents/Home"
./gradlew :app:assembleDebug          # app/build/outputs/apk/debug
./gradlew :app:testDebugUnitTest      # JVM tests: API contract, token refresh
```

The debug build points at `http://10.0.2.2:8080`, which is the emulator's alias
for the host's localhost. You can change the server on the sign-in screen
under **Server**.

## Live end-to-end test

With the API running and an emulator or device connected:

```sh
adb shell pm clear ai.breno.app
./gradlew :app:connectedDebugAndroidTest \
  -Pandroid.testInstrumentationRunnerArguments.brenoServer=http://10.0.2.2:8080 \
  -Pandroid.testInstrumentationRunnerArguments.brenoEmail=you@example.com \
  -Pandroid.testInstrumentationRunnerArguments.brenoPassword=…
```

The test signs in and visits every screen. Without the arguments it is
skipped.

It also saves screenshots to
`/sdcard/Android/data/ai.breno.app/files/screenshots`. Gradle uninstalls the
app after a connected run, so to keep them, install both APKs
(`assembleDebug assembleDebugAndroidTest`) and run
`adb shell am instrument -w -e brenoServer … -e brenoEmail … -e brenoPassword … ai.breno.app.test/androidx.test.runner.AndroidJUnitRunner`
before pulling them with `adb pull`.
