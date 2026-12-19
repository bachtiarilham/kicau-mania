import os
import re
import sys
import tempfile
from pathlib import Path

START = "    # BEGIN kicau-webrtc-lab"
END = "    # END kicau-webrtc-lab"
MANAGED = re.compile(r"(?m)^" + re.escape(START) + r"\n[\s\S]*?^" + re.escape(END) + r"\n")
ANCHOR = re.compile(r"(?m)^([ \t]*server_name dev\.megaallstararena\.com;[ \t]*\n)")


def update_config(config, operation, location):
    starts = config.count(START)
    ends = config.count(END)
    matches = list(MANAGED.finditer(config))
    if starts != ends or starts != len(matches) or starts > 1:
        raise ValueError("Incomplete or duplicate lab gateway markers")
    clean = MANAGED.sub("", config)
    if operation == "rollback":
        return clean
    if re.search(r"(?m)^\s*location\s+[^\n{]*?/webrtc-lab(?:/|\s|\{)", clean):
        raise ValueError("Unmanaged /webrtc-lab location already exists")
    anchors = list(ANCHOR.finditer(clean))
    if len(anchors) != 1:
        raise ValueError("Expected one existing development HTTPS server")
    body = "\n".join("    " + line if line else "" for line in location.strip().splitlines())
    block = f"{START}\n{body}\n{END}\n"
    return clean[:anchors[0].end()] + block + clean[anchors[0].end():]


def main():
    operation, config_path, location_path = sys.argv[1:]
    if operation not in ("deploy", "rollback"):
        raise ValueError("Unknown gateway operation")
    config = Path(config_path)
    original = config.read_text()
    location = Path(location_path).read_text() if operation == "deploy" else ""
    updated = update_config(original, operation, location)
    if original == updated:
        return
    stat = config.stat()
    with tempfile.NamedTemporaryFile(mode="w", dir=config.parent, delete=False) as output:
        name = output.name
        output.write(updated)
    try:
        os.chmod(name, stat.st_mode & 0o777)
        os.chown(name, stat.st_uid, stat.st_gid)
        os.replace(name, config)
    finally:
        if os.path.exists(name):
            os.unlink(name)


if __name__ == "__main__":
    main()
