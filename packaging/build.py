"""Build the native binaries and installable Claude and Codex desktop packages."""
import argparse
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
NAME = "garmin-activities"
VERSION = "0.2.0"
DESCRIPTION = "Ask about your Garmin activities, daily steps, stress, HRV, sleep and Body Battery using the key saved on this device."
SITE = ROOT / "docs"
RELEASE_DIR = SITE / "releases" / VERSION


def json_file(value):
    return (json.dumps(value, indent=2) + "\n").encode()


def universal_mac(slices):
    # FAT_MAGIC with aligned, independently ad-hoc-signed Go Mach-O slices.
    buf = bytearray(struct.pack(">II", 0xCAFEBABE, len(slices)) + bytes(20 * len(slices)))
    for i, binary in enumerate(slices):
        cpu, subtype = struct.unpack_from("<II", binary, 4)
        buf.extend(bytes((-len(buf)) % 16384))
        struct.pack_into(">IIIII", buf, 8 + i * 20, cpu, subtype, len(buf), len(binary), 14)
        buf.extend(binary)
    return bytes(buf)


def package(path, files):
    with ZipFile(path, "w") as archive:
        for name, (data, executable) in files.items():
            info = ZipInfo(name)
            info.create_system = 3
            info.external_attr = (0o100755 if executable else 0o100644) << 16
            archive.writestr(info, data, compress_type=ZIP_DEFLATED)


def build(go, platform, directory):
    os_name = "windows" if platform == "windows-x64" else "darwin"
    arches = ["amd64"] if os_name == "windows" else ["amd64", "arm64"]
    slices = []
    module_dirs = set()
    for arch in arches:
        env = dict(os.environ, CGO_ENABLED="0", GOOS=os_name, GOARCH=arch)
        binary = directory / f"{os_name}-{arch}"
        flags = "-s -w" + (" -H=windowsgui" if os_name == "windows" else "")
        subprocess.run([go, "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags", flags,
                        "-o", str(binary), "./desktop"], cwd=ROOT, env=env, check=True)
        slices.append(binary.read_bytes())
        modules = subprocess.check_output([go, "list", "-mod=readonly", "-deps", "-f",
            "{{if .Module}}{{if not .Module.Main}}{{.Module.Dir}}{{end}}{{end}}", "./desktop"],
            cwd=ROOT, env=env, text=True)
        module_dirs.update(Path(line) for line in modules.splitlines() if line)
    goroot = Path(subprocess.check_output([go, "env", "GOROOT"], text=True).strip())
    notices = [("Go", goroot / "LICENSE")]
    for module in sorted(module_dirs):
        licenses = [p for p in module.iterdir() if p.is_file() and (p.name.upper().startswith("LICENSE") or p.name.upper().startswith("NOTICE") or p.name.upper()=="PATENTS")]
        if not licenses:
            raise ValueError(f"No license found in {module.name}")
        notices.extend((module.name, p) for p in sorted(licenses))
    attribution = b"\n\n".join(n.encode()+b"\n"+p.read_bytes() for n, p in notices)
    binary = slices[0] if len(slices)==1 else universal_mac(slices)
    executable = "server/garmin-activities" + (".exe" if os_name=="windows" else "")
    common = {executable: (binary, True), "THIRD-PARTY-NOTICES.txt": (attribution, False)}
    claude = {"manifest_version":"0.3","name":NAME,"display_name":"Garmin Activities","version":VERSION,
              "description":DESCRIPTION,"author":{"name":"Garmin Activities project"},
              "server":{"type":"binary","entry_point":executable,
                        "mcp_config":{"command":"${__dirname}/"+executable,"args":[]}},
              "compatibility":{"platforms":["win32" if os_name=="windows" else "darwin"]}}
    RELEASE_DIR.mkdir(parents=True, exist_ok=True)
    package(RELEASE_DIR / f"{NAME}-{platform}.mcpb", {**common, "manifest.json":(json_file(claude),False)})
    plugin = {"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
              "name":NAME,"version":VERSION,"description":DESCRIPTION,
              "extensions":{"com.openai":{"requires_local_executor":True,"interface":{"displayName":"Garmin Activities"}}}}
    servers = {"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json",
               "mcpServers":{NAME:{"type":"stdio","command":"./"+executable,"args":[],"cwd":"${PLUGIN_ROOT}"}}}
    marketplace = {"name":"garmin-local","interface":{"displayName":"Garmin desktop plugins"},
                   "plugins":[{"name":NAME,"source":{"source":"local","path":"./plugins/"+NAME},
                               "policy":{"installation":"AVAILABLE","authentication":"ON_INSTALL"},"category":"Productivity"}]}
    payload = {**common, "plugin.json":(json_file(plugin),False), "mcp.json":(json_file(servers),False),
               "skills/garmin-activities/SKILL.md":((ROOT / "packaging/skills/garmin-activities/SKILL.md").read_bytes(),False)}
    files = {"plugins/"+NAME+"/"+name:entry for name,entry in payload.items()}
    files[".agents/plugins/marketplace.json"] = (json_file(marketplace),False)
    package(RELEASE_DIR / f"{NAME}-codex-{platform}.zip", files)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--go", default=shutil.which("go") or "go")
    parser.add_argument("--platform", choices=["windows-x64", "macos-universal", "all"], default="all")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="garmin-build-") as scratch:
        for target in (["windows-x64", "macos-universal"] if args.platform=="all" else [args.platform]):
            build(args.go, target, Path(scratch))
