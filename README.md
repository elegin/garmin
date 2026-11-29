# Garmin Activities desktop plugins

Ask Claude Desktop or local Codex about past activities in your own Garmin Connect account. Both plugins use the same saved key on the same computer and OS account. Each includes its own executable. No separate runtime, browser extension, or hosting account is required.

## Install

| Desktop app | Windows x64 | macOS, Apple Silicon or Intel |
| --- | --- | --- |
| Claude Desktop | [Windows extension](docs/releases/0.1.0/garmin-activities-windows-x64.mcpb) | [Mac extension](docs/releases/0.1.0/garmin-activities-macos-universal.mcpb) |
| Codex Desktop | [Windows local marketplace](docs/releases/0.1.0/garmin-activities-codex-windows-x64.zip) | [Mac local marketplace](docs/releases/0.1.0/garmin-activities-codex-macos-universal.zip) |

**Claude Desktop.** Open the matching `.mcpb` in Claude Desktop and confirm installation. The manual install option is under Settings → Desktop app → Extensions → Advanced settings → Install Extension. These are locally distributed development builds. A managed workspace may require its administrator to allow the extension. [Claude installation guide](https://support.claude.com/en/articles/10949351-getting-started-with-local-mcp-servers-on-claude-desktop)

**Codex Desktop.** Extract the matching ZIP to a permanent folder. Open the extracted folder containing `.agents` and `plugins` as a local project, restart the desktop app, then open the Plugins Directory, select **Garmin desktop plugins**, and install **Garmin Activities**. Alternatively, from that folder, the Codex CLI can install it with the commands below. Start a new local chat after installation. [OpenAI local marketplace guide](https://developers.openai.com/plugins/build/plugins)

```sh
codex plugin marketplace add .
codex plugin add garmin-activities@garmin-local
```

## Connect and ask

1. Create a Personal API key in [Garmin Connect](https://connect.garmin.com/app/settings/personalApiToken). Garmin shows the key once.
2. In either app, ask **“Connect Garmin.”** Paste the key into the separate masked desktop window and select **Save and connect**. Wait for **Garmin connected**. An existing key is replaced only after Garmin accepts the new one.
3. Ask **“How far did I run last week?”** for totals or **“List my bike rides in October 2026”** for individual activities. The plugin uses inclusive activity dates, pages through the results, and reports recorded distance and duration. The summary identifies activities missing either measurement.

## Credentials and data

The helper saves the Personal API key in Windows Credential Manager or the macOS login Keychain. It reads the key on each activity request, exchanges it directly with Garmin, and keeps the resulting bearer token in memory for that request. The plugin has no operator service, activity database, telemetry, or request logs. The signed-in OS user controls the credential. Anyone with access to that user's authorized chat tools can request results.

A totals question sends dates, sport, count, recorded totals, and missing-measurement counts to the requesting chat. A list question can also send activity titles and local start times. The plugin omits routes, coordinates, and raw Garmin responses. Your chat provider can retain answers under its own settings.

Ask **“Disconnect Garmin”** and confirm in the local window to forget the key in both apps. Uninstalling a plugin leaves the shared credential available to the other app. To invalidate the key and its tokens, delete it in Garmin Connect. To replace an expired key, use **Connect Garmin** again. [Garmin Personal API FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/)

## Edit the site and publish with GitHub Pages

The static website lives in `docs/`. Edit `docs/index.html`, `style.css` or `page.js` there. Preview it locally with `python -m http.server 8000 --directory docs` and open <http://localhost:8000/>. The four installers are checked in once under `docs/releases/0.1.0/`. The page and the chat guide use relative download links so both work at a GitHub project URL or a custom domain.

1. Create an empty repository on GitHub. In this local project, add it as `origin` and push the existing `main` branch.
2. Under **Settings -> Pages -> Build and deployment**, select **Deploy from a branch**, **main** and **/docs**. Subsequent pushes to `main` publish updates automatically.
3. To use `garmin.elegin.com`, set it as the custom domain in GitHub Pages settings, then add a DNS CNAME named `garmin` pointing to `elegin.github.io` if the repo is under the `elegin` account. Enable **Enforce HTTPS** after GitHub provisions the certificate. [GitHub Pages publishing sources](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site) | [Custom domains](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site/managing-a-custom-domain-for-your-github-pages-site)

## Build or update the plugins

Go sources and tests live in `desktop/`. Build with Go 1.25+ and Python 3.10+ on Windows or macOS. The site can be published or edited without rebuilding the plugins.

```sh
go test ./desktop
python packaging/build.py
python packaging/stage_site.py
python packaging/smoke.py
```

For a new version, update the version in `desktop/main.go` and `packaging/build.py`, and change the release links and version in `docs/index.html` and this README. The build writes packages directly to the versioned release folder. The staging script regenerates `docs/release.json`, `docs/SHA256SUMS.txt` and `docs/install.txt`. To change the generated chat instructions, edit `packaging/stage_site.py`. Commit the updated website and release together.

Tests use simulated Garmin responses. Set `GARMIN_TEST_NATIVE_VAULT=1` to include a synthetic save/read/delete check in a separate OS credential entry. The smoke check exercises both package formats for the current OS over stdio and checks all four archives. The Windows build has no Authenticode signature. The macOS build is cross-compiled and has no Developer ID notarization. [Garmin Personal API docs](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/)
