#!/bin/bash
# Paste-test the hosted MCP server from each client's official snippet.
# Read-only: initialize and tools/list. Keyless join, then revoke.
# No account, no sign-in, no write tool.
#
#   sudo docker pull node:22-bookworm
#   bash docs/internal/d186/paste-clients.sh
#
# Docker is one way to run this script. The recorded paste used a fresh
# throwaway HOME, no existing client config. The host log is redacted.

set -euo pipefail

IMAGE="${PASTE_IMAGE:-node:22-bookworm}"
ORIGIN="${PASTE_ORIGIN:-https://allagio.dev}"
UA='AllagioPasteTest/1.0 (+https://allagio.dev)'

redact() {
  sed -E 's/orat_[A-Za-z0-9_-]+/orat_REDACTED/g'
}

run_container() {
  local name="$1"
  local script="$2"
  echo "=== ${name} ==="
  echo "sudo docker run --rm ${IMAGE} bash -lc <${name}>"
  sudo docker run --rm \
    -e PASTE_ORIGIN="$ORIGIN" \
    -e PASTE_UA="$UA" \
    "$IMAGE" \
    bash -lc "$script" 2>&1 | redact
}

claude_script=$(cat <<'EOF'
set -euo pipefail
export npm_config_update_notifier=false
npm install -g @anthropic-ai/claude-code@2.1.337
claude --version
json=$(curl -fsS -X POST "$PASTE_ORIGIN/v1/agent-tokens" -H 'Content-Type: application/json' -H "User-Agent: $PASTE_UA" -d '{}')
token=$(node -e 'const j=JSON.parse(process.argv[1]); if(!j.access_token) process.exit(2); process.stdout.write(j.access_token)' "$json")
revoke() { curl -sS -o /dev/null -w 'revoke:%{http_code}\n' -X POST "$PASTE_ORIGIN/v1/agent-tokens/revoke" -H "Authorization: Bearer $token" -H "User-Agent: $PASTE_UA" -H 'Content-Type: application/json' -d '{}'; }
trap revoke EXIT
# https://code.claude.com/docs/en/mcp
claude mcp add --transport http allagio "$PASTE_ORIGIN/mcp" --header "Authorization: Bearer $token"
claude mcp list
list=$(claude mcp list)
printf '%s\n' "$list"
case "$list" in
  *Connected*) echo CLAUDE_TOOLS_OK ;;
  *) echo CLAUDE_TOOLS_FAILED; exit 1 ;;
esac
EOF
)

agent_script=$(cat <<'EOF'
set -euo pipefail
curl -fsSL https://cursor.com/install | bash
export PATH="$HOME/.local/bin:$PATH"
agent --version
if command -v grok >/dev/null 2>&1; then
  echo GROK_BINARY_PRESENT
  grok --version || true
else
  echo GROK_BINARY_MISSING
fi
json=$(curl -fsS -X POST "$PASTE_ORIGIN/v1/agent-tokens" -H 'Content-Type: application/json' -H "User-Agent: $PASTE_UA" -d '{}')
token=$(node -e 'const j=JSON.parse(process.argv[1]); if(!j.access_token) process.exit(2); process.stdout.write(j.access_token)' "$json")
revoke() { curl -sS -o /dev/null -w 'revoke:%{http_code}\n' -X POST "$PASTE_ORIGIN/v1/agent-tokens/revoke" -H "Authorization: Bearer $token" -H "User-Agent: $PASTE_UA" -H 'Content-Type: application/json' -d '{}'; }
trap revoke EXIT
export ALLAGIO_TOKEN="$token"
export API_TOKEN="$token"
mkdir -p "$HOME/.cursor" /work/.cursor
# https://cursor.com/docs/mcp  (remote server, header from the environment)
cat > "$HOME/.cursor/mcp.json" <<JSON
{"mcpServers":{"allagio":{"url":"${PASTE_ORIGIN}/mcp","headers":{"Authorization":"Bearer \${env:ALLAGIO_TOKEN}"}}}}
JSON
cp "$HOME/.cursor/mcp.json" /work/.cursor/mcp.json
cd /work
if command -v grok >/dev/null 2>&1; then
  # https://docs.grok.com/build/features/mcp-servers
  grok mcp add --transport http allagio "$PASTE_ORIGIN/mcp" --header "Authorization: Bearer ${API_TOKEN}" || true
fi
agent mcp enable allagio
tools=$(agent mcp list-tools allagio)
printf '%s\n' "$tools"
count=$(printf '%s\n' "$tools" | sed -n 's/.*(\([0-9][0-9]*\)).*/\1/p' | head -n 1)
echo "AGENT_TOOL_COUNT:${count}"
test -n "$count"
EOF
)

codex_script=$(cat <<'EOF'
set -euo pipefail
export npm_config_update_notifier=false
npm install -g @openai/codex@0.174.0
codex --version
json=$(curl -fsS -X POST "$PASTE_ORIGIN/v1/agent-tokens" -H 'Content-Type: application/json' -H "User-Agent: $PASTE_UA" -d '{}')
token=$(node -e 'const j=JSON.parse(process.argv[1]); if(!j.access_token) process.exit(2); process.stdout.write(j.access_token)' "$json")
revoke() { curl -sS -o /dev/null -w 'revoke:%{http_code}\n' -X POST "$PASTE_ORIGIN/v1/agent-tokens/revoke" -H "Authorization: Bearer $token" -H "User-Agent: $PASTE_UA" -H 'Content-Type: application/json' -d '{}'; }
trap revoke EXIT
export ALLAGIO_TOKEN="$token"
# https://learn.chatgpt.com/docs/extend/mcp  (url + bearer_token_env_var)
codex mcp add allagio --url "$PASTE_ORIGIN/mcp" --bearer-token-env-var ALLAGIO_TOKEN
codex mcp list
set +e
timeout 20 codex exec --skip-git-repo-check 'List the Allagio MCP tool names. Do not call any other tool.' > /tmp/codex.out 2>&1
status=$?
set -e
redacted=$(sed -E 's/orat_[A-Za-z0-9_-]+/orat_REDACTED/g' /tmp/codex.out | head -n 40)
printf '%s\n' "$redacted"
if printf '%s' "$redacted" | grep -q 'approve_deal'; then
  echo CODEX_TOOLS_OK
else
  echo "CODEX_UNTESTED exit:${status}"
fi
EOF
)

echo "sudo docker pull ${IMAGE}"
sudo docker pull "$IMAGE"

run_container claude "$claude_script"
run_container cursor "$agent_script"
run_container grok "$agent_script"

run_container codex "$codex_script"

echo "=== missing-user-agent ==="
echo "curl -A libwww-perl/6.72 -X POST ${ORIGIN}/mcp"
body=$(mktemp)
code=$(curl -sS -o "$body" -w '%{http_code}' -A 'libwww-perl/6.72' -X POST "$ORIGIN/mcp" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  --data '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"allagio-paste-test","version":"0"}}}')
echo "status:${code}"
cat "$body"
echo
if [ "$code" != "403" ] || ! grep -q 'error code: 1010' "$body"; then
  echo 'MISSING_UA_UNEXPECTED'
  rm -f "$body"
  exit 1
fi
echo 'MISSING_UA_1010'
rm -f "$body"
echo 'The edge body does not name the fix. allagio try prints it: Send a named User-Agent, such as AllagioCLI/0.1.0 (+https://allagio.dev).'
