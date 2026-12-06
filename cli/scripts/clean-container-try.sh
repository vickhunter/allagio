#!/bin/sh
# Pack the CLI and run it in a clean node:22-slim container.
# Nothing in that image is preinstalled beyond Node. The tarball is the only input.
set -eu
cd "$(dirname "$0")/.."
out="${1:-/tmp/allagio-clean-try}"
rm -rf "$out"
mkdir -p "$out"
npm pack --pack-destination "$out" --json >"$out/pack.json"
tarball="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[0]["filename"])' "$out/pack.json")"
sha256sum "$out/$tarball" | tee "$out/sha256.txt"
sudo docker run --rm \
  -e NPM_CONFIG_UPDATE_NOTIFIER=false \
  -e npm_config_fund=false \
  -v "$out:/work:ro" \
  node:22-slim \
  sh -c '
    set -eu
    mkdir -p /tmp/run
    cp /work/'"$tarball"' /tmp/run/'"$tarball"'
    cd /tmp/run
    echo "=== mcp tools/list ==="
    start=$(node -e "process.stdout.write(String(Date.now()))")
    printf "%s\n" \
      "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\",\"capabilities\":{},\"clientInfo\":{\"name\":\"clean\",\"version\":\"0\"}}}" \
      "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}" \
      "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}" \
      | npx --yes --package=file:/tmp/run/'"$tarball"' allagio mcp
    end=$(node -e "process.stdout.write(String(Date.now()))")
    node -e "process.stdout.write(\"mcp_elapsed \" + ((process.argv[1] - process.argv[2]) / 1000).toFixed(3) + \" s\\n\")" "$end" "$start"
    echo "=== try ==="
    start=$(node -e "process.stdout.write(String(Date.now()))")
    npx --yes --package=file:/tmp/run/'"$tarball"' allagio try https://x.com/jack/status/20
    end=$(node -e "process.stdout.write(String(Date.now()))")
    node -e "process.stdout.write(\"try_elapsed \" + ((process.argv[1] - process.argv[2]) / 1000).toFixed(3) + \" s\\n\")" "$end" "$start"
  ' | tee "$out/transcript.txt"
echo "tarball $tarball"
cat "$out/sha256.txt"
