#!/usr/bin/env python3
"""Print MCP tool names from the local server named in ~/.cursor/mcp.json."""

import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

def redact(text):
    return re.sub(r"orat_[A-Za-z0-9_-]+", "orat_REDACTED", text)

def fail(message):
    sys.stderr.write(redact(message) + "\n")
    sys.exit(1)

path = os.path.join(os.path.expanduser("~"), ".cursor", "mcp.json")
try:
    with open(path, encoding="utf-8") as handle:
        config = json.load(handle)
except OSError as err:
    fail(f"mcp.json: {err}")

try:
    server = config["mcpServers"]["allagio"]
    url = server["url"]
    header = server["headers"]["Authorization"]
except (KeyError, TypeError):
    fail("mcp.json is missing the allagio url and Authorization header")

token = os.environ.get("ALLAGIO_TOKEN", "")
header = header.replace("${env:ALLAGIO_TOKEN}", token)
if not token or "${" in header or not header.startswith("Bearer ") or header == "Bearer ":
    fail("ALLAGIO_TOKEN was not passed to the agent process")

host = urllib.parse.urlparse(url).hostname
if host not in ("127.0.0.1", "localhost"):
    fail("refusing non-local MCP host")

request = urllib.request.Request(
    url,
    data=b'{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}',
    headers={
        "Authorization": header,
        "Content-Type": "application/json",
        "Accept": "application/json, text/event-stream",
        "User-Agent": "AllagioConnect/1.0",
    },
    method="POST",
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = response.read().decode()
except urllib.error.HTTPError as err:
    fail(f"tools/list HTTP {err.code}: {err.read().decode(errors='replace')}")
except urllib.error.URLError as err:
    fail(f"tools/list: {err}")

if "orat_" in body:
    fail("tools/list echoed a bearer")

try:
    payload = json.loads(body)
    tools = payload["result"]["tools"]
except (json.JSONDecodeError, KeyError, TypeError):
    fail(f"tools/list body: {body}")

names = []
for tool in tools:
    name = tool.get("name") if isinstance(tool, dict) else None
    if not name:
        fail("tools/list entry has no name")
    names.append(name)
    print(name)
if not names:
    fail("tools/list was empty")
