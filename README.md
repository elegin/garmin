# Garmin Activities desktop plugins

Ask Claude Desktop or local Codex about your Garmin activities, steps, stress, sleep, overnight HRV and Body Battery. Both plugins use the same saved key on the same computer and OS account. Each includes its own executable. No separate runtime, browser extension, or hosting account is required.

## Install

| Desktop app | Windows x64 | macOS, Apple Silicon or Intel |
| --- | --- | --- |
| Claude Desktop | [Windows extension](docs/releases/0.2.0/garmin-activities-windows-x64.mcpb) | [Mac extension](docs/releases/0.2.0/garmin-activities-macos-universal.mcpb) |
| Codex Desktop | [Install with a local chat](docs/install.txt) | [Install with a local chat](docs/install.txt) |

**Claude Desktop.** Open the matching `.mcpb` in Claude Desktop and confirm installation. The manual install option is under Settings → Desktop app → Extensions → Advanced settings → Install Extension. These are locally distributed development builds. A managed workspace may require its administrator to allow the extension. [Claude installation guide](https://support.claude.com/en/articles/10949351-getting-started-with-local-mcp-servers-on-claude-desktop)

**Codex Desktop.** Choose **This computer**, give the chat the published site's URL, and ask it to install Garmin Activities and connect Garmin. With local file and command access, Codex downloads the release, checks its digest, unpacks it, registers the plugin, and verifies installation. Approve local actions when prompted. If the Codex command is unavailable, the chat can still prepare the files. Open the prepared folder as a local project, restart the app, and select **Plugins → Garmin desktop plugins → Garmin Activities → Install**. Start a fresh local chat if the new tools are missing from the install conversation. [OpenAI local marketplace guide](https://developers.openai.com/plugins/build/plugins)

## Connect and ask

To update Claude Desktop, open the latest extension, confirm installation, restart Claude Desktop and start a new chat. The updated extension uses your existing saved key.

1. Create a Personal API key in [Garmin Connect](https://connect.garmin.com/app/settings/personalApiToken). Garmin shows the key once.
2. On the first connection, ask **“Connect Garmin.”** Paste the key into the separate masked desktop window and select **Save and connect**. The chat reports the result. A second plugin on the same computer and OS account can use that saved key immediately.
3. Ask **“How far did I run last week?”** for totals or **“List my bike rides in October 2026”** for individual activities. The plugin uses inclusive activity dates, pages through the results, and reports recorded distance and duration. The summary identifies activities missing either measurement.
4. Ask **“What were my average heart rate, cadence and elevation gain on yesterday’s run?”** for workout measurements, or **“Show my daily steps, stress and Body Battery for last week”** for daily summaries. Sleep results can include total time, stages and score. Overnight HRV includes the nightly average, seven-day average and Garmin status when available.

## Credentials and data

The helper saves the Personal API key in Windows Credential Manager or the macOS login Keychain. For each data request, it exchanges the key directly with Garmin and processes the token and results in memory. The plugin has no operator service, activity or wellness database, telemetry, or request logs. The signed-in OS user controls the credential. Anyone with access to that user's authorized chat tools can request results.

A totals question sends dates, sport, count, recorded totals, and missing-measurement counts to the requesting chat. An activity list also includes titles and local start times. Requests for workout measurements can include heart rate, elevation and sport-specific cadence summaries. Each wellness request shares dated summaries for the selected measure. The plugin omits routes, coordinates, sleep notes, profile identifiers and raw Garmin responses. Your chat provider can retain answers under its own settings.

Ask **“Disconnect Garmin”** and confirm in the local window to forget the key in both apps. Uninstalling a plugin leaves the shared credential available to the other app. To invalidate the key and its tokens, delete it in Garmin Connect. To replace an expired key, use **Connect Garmin** again. [Garmin Personal API FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/)

When upgrading from 0.1.0, update both installed plugins and restart the desktop apps. They reuse the existing key. Version 0.1.1 records a random value in a per-user lock file so disconnecting in either app invalidates older setup windows in both updated apps.

## Edit the site and publish with GitHub Pages

The static website lives in `docs/`. Edit `docs/index.html`, `style.css` or `page.js` there. Preview it locally with `python -m http.server 8000 --directory docs` and open <http://localhost:8000/>. The current installers are under `docs/releases/0.2.0/`. The page and the chat guide use relative download links so both work at a GitHub project URL or a custom domain.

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

For a new version, update the version in `desktop/main.go` and `packaging/build.py`, and change the release links and version in `docs/index.html` and this README. The build writes packages directly to the versioned release folder. The staging script regenerates `docs/release.json`, `docs/SHA256SUMS.txt` and `docs/install.txt`. Edit the chat instructions in `packaging/stage_site.py` and the extraction recipes in `packaging/codex-install.txt`. Commit the updated website and release together.

Tests use simulated Garmin responses. On an interactive Windows desktop, set `GARMIN_TEST_WINDOWS_DIALOG=1` to check that the real key window is visible, masks input, and returns a synthetic key through its Save button. Set `GARMIN_TEST_NATIVE_VAULT=1` to include a synthetic save/read/delete check in a separate OS credential entry. The smoke check exercises both package formats for the current OS over stdio and checks all four archives. The Windows build has no Authenticode signature. The macOS build is cross-compiled and has no Developer ID notarization. [Garmin Personal API docs](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/)
