"""Verify the Pages downloads and regenerate the public release metadata and installation guide."""
from hashlib import sha256
import json
from zipfile import ZipFile

from build import RELEASE_DIR, SITE, VERSION


def main():
    packages = []
    for app in ("claude", "codex"):
        for platform in ("windows-x64", "macos-universal"):
            label = "codex-" if app == "codex" else ""
            suffix = "zip" if app == "codex" else "mcpb"
            name = f"garmin-activities-{label}{platform}.{suffix}"
            artifact = RELEASE_DIR / name
            manifest = "plugins/garmin-activities/plugin.json" if app == "codex" else "manifest.json"
            with ZipFile(artifact) as archive:
                version = json.loads(archive.read(manifest))["version"]
            digest = sha256(artifact.read_bytes()).hexdigest()
            packages.append(dict(app=app, platform=platform, version=version,
                                 path=f"releases/{version}/{name}", sha256=digest, size=artifact.stat().st_size))
    versions = {item["version"] for item in packages}
    if versions != {VERSION}:
        raise ValueError("All plugin archives must match the build version")
    version = versions.pop()
    index = (SITE / "index.html").read_text(encoding="utf-8")
    for item in packages:
        if f'href="{item["path"]}"' not in index or f"Version {version}" not in index:
            raise ValueError("Update the download page to match the current release")
    (SITE / "release.json").write_text(json.dumps({"name":"Garmin Activities", "version":version,
        "packages":packages}, indent=2)+"\n", encoding="utf-8")
    sums = "".join(f'{item["sha256"]}  {item["path"]}\n' for item in packages)
    (SITE / "SHA256SUMS.txt").write_text(sums, encoding="utf-8")
    instructions = f"""# Garmin Activities desktop installation · {version}

This guide is for a person or a desktop chat helping its user install Garmin Activities.
Use the steps for the current desktop app and operating system. A browser-only chat
can provide the matching link and instructions. Opening this guide by itself
does not install software. Installation needs local desktop access and the user's approval.

## Select and verify the download

Release metadata: ./release.json
Checksums: ./SHA256SUMS.txt
Resolve all relative links against the URL from which you fetched this guide.
Use the same HTTPS origin as this guide when fetching the packages.
The checksums below identify the published bytes.

"""
    for item in packages:
        instructions += f'- {item["app"]} / {item["platform"]}: ./{item["path"]}\n  SHA-256: {item["sha256"]}\n'
    instructions += """
Save the file locally. Compute its SHA-256 with Get-FileHash -Algorithm SHA256
on Windows or shasum -a 256 on macOS. Stop if its digest differs.
These are unsigned development builds. macOS execution and a live real-account
query have not yet been verified. Respect OS and workspace installation policies.

## Claude Desktop

Download the MCPB for this computer. Open it in Claude Desktop; the user
reviews the extension and confirms installation. Alternatively use Settings >
Desktop app > Extensions > Advanced settings > Install Extension and select
the downloaded file. Start a new chat in a desktop mode that supports local tools.

## Codex Desktop (local session)

Download the Codex ZIP for this computer. Extract it to a dedicated, permanent
folder for this release under the current user's files. Preserve the hidden
.agents directory and executable permission on macOS. Windows Expand-Archive
and macOS ditto -x -k support their respective archives. Keep existing
unrelated files and installations intact.

From the extracted directory containing .agents and plugins, run:

    codex plugin marketplace add .
    codex plugin add garmin-activities@garmin-local

If this release is already installed, skip reinstalling it. To verify, use:

    codex plugin list --marketplace garmin-local --json

With the graphical installer, open the extracted folder as a Codex local
project, restart the desktop app, open Plugins, select Garmin desktop plugins,
and install Garmin Activities. Start a new local chat after installation.

## Connect Garmin

1. The user creates their own key at https://connect.garmin.com/app/settings/personalApiToken.
2. Ask "Connect Garmin." The plugin opens a separate, masked desktop window.
3. The user pastes the key there and selects Save and connect. Keep the key out of
   chat, shell commands, web forms and tool arguments.
4. After the window confirms the save, try "How far did I run last week?"

The plugins share the key in Windows Credential Manager or macOS Keychain for
the same OS account. Results go to the requesting chat. Ask "Disconnect Garmin"
to remove the local key, or revoke it through Garmin Connect.
"""
    (SITE / "install.txt").write_text(instructions, encoding="utf-8")


if __name__ == "__main__":
    main()
