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
    page_links = ["install.txt", "release.json"] + [p["path"] for p in packages]
    if f"Version {version}" not in index or any(f'href="{link}"' not in index for link in page_links):
        raise ValueError("Update the download page to match the current release")
    (SITE / "release.json").write_text(json.dumps({"name":"Garmin Activities", "version":version,
        "packages":packages}, indent=2)+"\n", encoding="utf-8")
    sums = "".join(f'{item["sha256"]}  {item["path"]}\n' for item in packages)
    (SITE / "SHA256SUMS.txt").write_text(sums, encoding="utf-8")
    instructions = f"""# Garmin Activities desktop installation · {version}

When the user asks you to install Garmin Activities, perform the steps your desktop
session supports. Use the client's normal approval prompts for local actions.
Install for the requesting app only unless the user asks for both. If you
cannot identify their desktop app or OS, ask which they use. Supported computers
are Windows x64 and macOS on Apple silicon or Intel.

If you can only read the web, give Claude Desktop users the matching extension
link. For ChatGPT Desktop, choose Codex > This computer and use the package
marked "codex" below. Regular Chat and cloud sessions cannot run this local
plugin. OpenAI documents local plugin support in Work > Local; Garmin Activities
has not been tested in that mode. Use the Codex path for verified installation.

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
These are unsigned development builds. Keep the app and OS approval prompts.
If installation is blocked by the OS or workspace policy, report the blocker.

## Claude Desktop

With local tools, download the correct MCPB to Downloads, verify its SHA-256
against the entry above, and open the intact file in Claude Desktop for the user
to review and click Install. Stop on a checksum mismatch. With only web access,
give the user the direct MCPB link and ask them to open it in Claude Desktop.
If file association is unavailable, point to Settings > Desktop app > Extensions >
Advanced settings > Install Extension and the downloaded file. Claude launches
the bundled helper. Keep the MCPB intact throughout. On Windows, if an older
release installed successfully but the Connect Garmin window never appeared,
install this release, restart Claude Desktop, and ask "Connect Garmin" in a
new chat.

## ChatGPT Desktop (Codex > This computer)

Check the installed version before deciding whether to skip installation. With
the Codex CLI, use:

    codex plugin list --marketplace garmin-local --json

If there is no such marketplace yet, proceed with the new install below. If
this exact release is installed and enabled, go to Connect Garmin in a new
local chat. For an older version, prepare the new folder before updating.
If an earlier attempt already registered the verified release folder,
resume at 'codex plugin add'. Preserve unrelated marketplaces.

For a new install, download the matching Codex archive to a local file. Carry out
the following recipe yourself in a local shell with the user's approval. Supply
the actual downloaded file path as the variable named in the recipe. Use the
matching published digest below. Give the user the resulting folder link if a
graphical step is needed. They do not need to open the ZIP or type commands.
"""
    digests = {p["platform"]: p["sha256"] for p in packages if p["app"] == "codex"}
    recipes = (SITE.parent / "packaging" / "codex-install.txt").read_text(encoding="utf-8")
    instructions += recipes.replace("@WINDOWS_DIGEST@", digests["windows-x64"]).replace(
        "@MACOS_DIGEST@", digests["macos-universal"])
    instructions += """

For an update, inspect 'codex plugin marketplace list --json' and the existing
catalog. Only replace garmin-local if it is the local, Garmin-only marketplace.
Keep the old path and files for recovery. After staging the verified new folder,
use 'codex plugin marketplace remove garmin-local', then register and install as
below. If replacement fails, re-register the old path and reinstall its plugin.
The saved Garmin key is independent of the install folder.

Register the resulting permanent folder using the local Codex CLI. Pass its
actual absolute path as a single argument. Run each command only after the
previous one succeeds:

    codex plugin marketplace add "<prepared folder>"
    codex plugin add garmin-activities@garmin-local
    codex plugin list --marketplace garmin-local --json

Confirm installed=true, enabled=true, and the expected plugin version. If
Codex reports the marketplace name already belongs to another source, keep that
source intact and explain the conflict. If the CLI is unavailable, the files
are ready: help the user open the prepared folder as a local project, restart
Codex, then choose Plugins > Garmin desktop plugins > Garmin Activities > Install.
After an upgrade, restart the desktop app and start a fresh local chat. Update
both desktop plugins if both are installed so they share the new disconnect behavior.

## Connect Garmin

1. Use garmin_status. When key_saved is true, reuse the saved key unless the user
   requested replacement. Garmin checks its validity on the next request.
2. For a first connection, show the official Garmin key page:
   https://connect.garmin.com/app/settings/personalApiToken. The user signs in,
   creates a key and copies it. Handle the credential only in the private window.
3. Call connect_garmin to open the masked window. The user pastes the key there
   and clicks Save and connect. If a fresh chat is needed, ask them to say
   "Connect Garmin" there. Keep the key out of chat, shell and tool arguments.
4. The tool reports success, cancellation or failure to chat. Only confirm a
   connection after a successful save. Try "How far did I run last week?" or
   "Show my daily steps and stress for the past week."

The plugins share the key in Windows Credential Manager or macOS Keychain for
the same OS account. Requested activity and wellness results go to the chat.
Ask "Disconnect Garmin"
to remove the local key, or revoke it through Garmin Connect.
"""
    (SITE / "install.txt").write_text(instructions, encoding="utf-8")


if __name__ == "__main__":
    main()
