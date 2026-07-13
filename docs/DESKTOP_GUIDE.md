# Company Brain — Desktop Client Distribution Guide
## Packaging and Deploying Cross-Platform Desktop Versions

This guide outlines the production packaging and compilation standards for building Company Brain's desktop app client (compiled via **Tauri** wrapping our Next.js frontend).

---

## 1. Compilation Framework (Tauri + Rust)

We use **Tauri** as the application shell because it compiles directly to native binaries (leveraging the OS webview) rather than shipping a full Chromium runtime (reducing package sizes to <15MB vs. >100MB for Electron).

### Prerequisites
* **Rust & Cargo** (v1.75 or higher)
* **Node.js** (v20.x or higher)
* **Tauri CLI**: Install via `npm install -g @tauri-apps/cli`

---

## 2. Windows Deployment (MSI / EXE)

### Installation Formats
* **Silent MSI Installers**: Suited for enterprise IT departments to deploy globally via Active Directory or Microsoft Intune.
* **Winget**: Standard CLI package distribution.

### Configuration
1. Configure the Tauri configuration file (`src-tauri/tauri.conf.json`) to define bundle formats:
   ```json
   "bundle": {
     "active": true,
     "targets": ["msi", "nsis"],
     "identifier": "com.companybrain.desktop"
   }
   ```
2. **Antivirus Exclusions**: Because the local sync engine connects to SQLite and streams loopback connections, ensure Windows Defender policies allow loopback traffic for the binary executable.

---

## 3. macOS Deployment (Universal Binary & Notarization)

To comply with macOS security requirements, our desktop builds must be signed and notarized by Apple.

### Compilation
Build a universal binary supporting both Intel (x86_64) and Apple Silicon (aarch64):
```bash
tauri build --target universal-apple-darwin
```

### macOS Code Signing & Notarization
1. **Certificate Acquisition**: Obtain a Developer ID Application certificate from the Apple Developer Portal.
2. **App signing**: Use `codesign` to sign the compiled `.app` bundle, including the `com.apple.security.network.client` entitlement.
3. **Notarization**: Submit the zipped app package to the Apple Notary Service using the Xcode CLI:
   ```bash
   xcrun notarytool submit company-brain.zip --keychain-profile "Developer-Account" --wait
   ```
4. **Stapling**: Staple the notarization ticket to the app installer:
   ```bash
   xcrun stapler staple Company_Brain.dmg
   ```

---

## 4. Linux Deployment (AppImage & deb)

### Linux Formats
We support two primary installation formats:
* **Debian Packages (`.deb`)**: Native installation for Ubuntu/Debian environments.
* **AppImage**: Portable execution package across different Linux distributions.

### Auto-boot Background Daemons
To enable local synchronization even when the desktop app is closed, configure a local systemd user service:
1. Create `~/.config/systemd/user/company-brain.service`:
   ```ini
   [Unit]
   Description=Company Brain Synchronization Agent
   After=network.target

   [Service]
   ExecStart=/usr/bin/brainers serve sync
   Restart=on-failure

   [Install]
   WantedBy=default.target
   ```
2. Enable and start the service:
   ```bash
   systemd --user enable company-brain.service
   systemd --user start company-brain.service
   ```
