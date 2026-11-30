"""Check both release formats and exercise each native package on the current OS."""
import json
import hashlib
import os
from pathlib import Path
import platform
import struct
import subprocess
import tempfile
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]


def check_rpc(binary, expected_version):
    proc = subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    messages = [
        {"id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"release-check","version":"1"}}},
        {"method":"notifications/initialized"}, {"id":2,"method":"tools/list","params":{}},
        {"id":3,"method":"tools/call","params":{"name":"activity_summary","arguments":{"start_date":"invalid","end_date":"invalid"}}},
        {"id":4,"method":"tools/call","params":{"name":"daily_wellness","arguments":{"metric":"steps","start_date":"invalid","end_date":"invalid"}}},
    ]
    # Keep stdin open while the SDK dispatches the requests.
    import threading
    timer = threading.Timer(20, proc.kill)
    timer.start()
    try:
        for obj in messages:
            proc.stdin.write(json.dumps({**obj,"jsonrpc":"2.0"}).encode()+b"\n")
            proc.stdin.flush()
            if "id" not in obj:
                continue
            while True:
                reply = json.loads(proc.stdout.readline())
                if reply.get("id")==obj["id"]:
                    break
            result = reply["result"]
            if obj["id"]==1:
                assert result["serverInfo"]["name"]=="garmin-activities"
                assert result["serverInfo"]["version"]==expected_version
            if obj["id"]==2:
                tools = {t["name"]:t for t in result["tools"]}
                assert set(tools)=={"connect_garmin","disconnect_garmin","garmin_status","list_activities","activity_summary","daily_wellness"}
                assert not tools["connect_garmin"]["inputSchema"].get("properties")
                assert set(tools["list_activities"]["inputSchema"]["required"])=={"start_date","end_date"}
                assert "include_metrics" in tools["list_activities"]["inputSchema"]["properties"]
                assert set(tools["daily_wellness"]["inputSchema"]["required"])=={"metric","start_date","end_date"}
            if obj["id"] in (3,4):
                assert result["isError"]
        proc.stdin.close()
        assert proc.wait(timeout=10)==0
    finally:
        timer.cancel()
        if proc.poll() is None:
            proc.kill()
            proc.wait()


def check_bundle(archive, temp, version):
    claude = archive.suffix==".mcpb"
    windows = "windows" in archive.name
    with ZipFile(archive) as z:
        assert z.testzip() is None
        if claude:
            manifest = json.loads(z.read("manifest.json"))
            assert manifest["version"]==version
            entry = manifest["server"]["entry_point"]
            assert manifest["server"]["mcp_config"]["command"]=="${__dirname}/"+entry
        else:
            catalog=json.loads(z.read(".agents/plugins/marketplace.json"))
            plugin=catalog["plugins"][0]["source"]["path"].removeprefix("./")+"/"
            manifest=json.loads(z.read(plugin+"plugin.json"))
            assert manifest["version"]==version and manifest["extensions"]["com.openai"]["requires_local_executor"]
            config=json.loads(z.read(plugin+"mcp.json"))
            command=config["mcpServers"]["garmin-activities"]["command"]
            assert command.startswith("./")
            entry=plugin+command[2:]
            assert (plugin+"skills/garmin-activities/SKILL.md") in z.namelist()
        assert z.getinfo(entry).external_attr >> 16 & 0o111
        binary=z.read(entry)
        if windows:
            assert binary[:2]==b"MZ"
        else:
            assert struct.unpack_from(">II",binary)==(0xCAFEBABE,2)
            cpus=set()
            for index in (0,1):
                cpu,_,offset,size,_=struct.unpack_from(">IIIII",binary,8+index*20)
                assert size>0 and offset+size<=len(binary)
                assert binary[offset:offset+4]==b"\xcf\xfa\xed\xfe"
                cpus.add(cpu)
            assert cpus=={0x01000007,0x0100000c}
        if (windows and os.name=="nt") or (not windows and platform.system()=="Darwin"):
            path=temp/Path(entry).name
            path.write_bytes(binary)
            path.chmod(0o755)
            check_rpc(path, version)
    print(archive.name, "OK")
    return hashlib.sha256(binary).hexdigest()


if __name__=="__main__":
    site = ROOT/"docs"
    release = json.loads((site/"release.json").read_text(encoding="utf-8"))
    version = release["version"]
    packages = {(p["app"], p["platform"]): p for p in release["packages"]}
    assert len(release["packages"])==len(packages)==4
    with tempfile.TemporaryDirectory(prefix="garmin-package-test-") as directory:
        for target in ("windows-x64","macos-universal"):
            binary_hashes = []
            for app in ("claude","codex"):
                info = packages[app,target]
                archive = site/info["path"]
                assert info["version"]==version and archive.stat().st_size==info["size"]
                assert hashlib.sha256(archive.read_bytes()).hexdigest()==info["sha256"]
                binary_hashes.append(check_bundle(archive, Path(directory), version))
            assert binary_hashes[0]==binary_hashes[1], f"{target} bundles contain different helpers"
