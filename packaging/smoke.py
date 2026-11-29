"""Check both release formats and exercise each native package on the current OS."""
import json
import os
from pathlib import Path
import platform
import struct
import subprocess
import tempfile
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]


def check_rpc(binary):
    proc = subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    messages = [
        {"id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"release-check","version":"1"}}},
        {"method":"notifications/initialized"}, {"id":2,"method":"tools/list","params":{}},
        {"id":3,"method":"tools/call","params":{"name":"activity_summary","arguments":{"start_date":"invalid","end_date":"invalid"}}},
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
            if obj["id"]==2:
                tools = {t["name"]:t for t in result["tools"]}
                assert set(tools)=={"connect_garmin","disconnect_garmin","garmin_status","list_activities","activity_summary"}
                assert not tools["connect_garmin"]["inputSchema"].get("properties")
                assert set(tools["list_activities"]["inputSchema"]["required"])=={"start_date","end_date"}
            if obj["id"]==3:
                assert result["isError"]
        proc.stdin.close()
        assert proc.wait(timeout=10)==0
    finally:
        timer.cancel()
        if proc.poll() is None:
            proc.kill()
            proc.wait()


def check_bundle(archive, temp):
    claude = archive.suffix==".mcpb"
    windows = "windows" in archive.name
    with ZipFile(archive) as z:
        assert z.testzip() is None
        if claude:
            manifest = json.loads(z.read("manifest.json"))
            entry = manifest["server"]["entry_point"]
            assert manifest["server"]["mcp_config"]["command"]=="${__dirname}/"+entry
        else:
            catalog=json.loads(z.read(".agents/plugins/marketplace.json"))
            plugin=catalog["plugins"][0]["source"]["path"].removeprefix("./")+"/"
            assert json.loads(z.read(plugin+"plugin.json"))["extensions"]["com.openai"]["requires_local_executor"]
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
            check_rpc(path)
    print(archive.name, "OK")


if __name__=="__main__":
    version = json.loads((ROOT/"docs/release.json").read_text(encoding="utf-8"))["version"]
    with tempfile.TemporaryDirectory(prefix="garmin-package-test-") as directory:
        for target in ("windows-x64","macos-universal"):
            for name in (f"garmin-activities-{target}.mcpb", f"garmin-activities-codex-{target}.zip"):
                check_bundle(ROOT/"docs/releases"/version/name, Path(directory))
