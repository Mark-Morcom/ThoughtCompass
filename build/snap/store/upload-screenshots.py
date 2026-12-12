#!/usr/bin/env python3
"""Upload store listing screenshots for thoughtstudio via the Snap Store API.

Uses the snapcraft CLI's bundled craft_store client, so it piggybacks on the
existing `snapcraft login` credentials. Reusable for future releases.

Usage: python3 upload-screenshots.py shot1.png shot2.png ...
Order of arguments becomes the display order on the store page.
"""
import hashlib
import json
import sys

sys.path.insert(0, "/snap/snapcraft/current/lib/python3.12/site-packages")

from snapcraft.store.client import get_client

SNAP_NAME = "thoughtstudio"
SERIES = "16"


def main(paths):
    client = get_client(ephemeral=False)
    base_url = client._base_url

    account = client.request(
        "GET", base_url + "/dev/api/account", headers={"Accept": "application/json"}
    ).json()
    snap_id = account["snaps"][SERIES][SNAP_NAME]["snap-id"]
    print(f"snap-id: {snap_id}")

    api = base_url + f"/dev/api/snaps/{snap_id}/binary-metadata"
    headers = {"Accept": "application/json"}

    current = client.request("GET", api, headers=headers).json()
    icons = [m for m in current if m.get("type") == "icon"]

    info = list(icons)  # keep existing icon; replace screenshot set wholesale
    files = {}
    for path in paths:
        filename = path.split("/")[-1]
        with open(path, "rb") as f:
            digest = hashlib.sha256(f.read()).hexdigest()
        info.append(
            {
                "key": filename,
                "type": "screenshot",
                "filename": filename,
                "hash": digest,
            }
        )
        files[filename] = open(path, "rb")

    data = {"info": json.dumps(info)}
    resp = client.request("POST", api, data=data, files=files, headers=headers)
    print("response:", resp.status_code)
    if not resp.ok:
        print(resp.text[:2000])
        sys.exit(1)
    print("screenshots uploaded")


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(2)
    main(sys.argv[1:])
