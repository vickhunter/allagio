// Exported for the landing to import. The landing wiring is pending with UI/UX.
// import { claudeConnectLine, cursorConnectLine } from './agents/connect-lines.mjs'
//
// Each string is one pasteable shell line. It mints a bearer with the existing
// keyless POST /v1/agent-tokens and hands that bearer to the client's own MCP
// add. There is no export command and no token value in the string.
// The bearer lasts 7 days, or 30 days from its last use once a person took over.

const origin = 'https://allagio.dev'
const join = `curl -fsS -X POST ${origin}/v1/agent-tokens -H 'Content-Type: application/json' -d '{}'`
const readToken = `python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])'`

// Claude Code: https://code.claude.com/docs/en/mcp
// `claude mcp add` defaults to local scope, stored under the current directory
// in ~/.claude.json, so `claude mcp list` from any other directory reports no
// servers. `--scope user` stores the server for every directory.
// Adding the same name again fails: "MCP server <name> already exists in local config".
// The documented fix is `claude mcp remove <name> --scope user` before add.
// The stored bearer lasts 7 days, or 30 days from its last use once a person took over.
// `claude mcp list` prints Connected when tools/list succeeds. It does not print
// the tool names, so the same line then requests tools/list and prints that JSON.
export const claudeConnectLine = `set -o pipefail; token=$(${join} | ${readToken}) && { claude mcp remove allagio --scope user || true; } && claude mcp add --transport http allagio ${origin}/mcp --scope user --header "Authorization: Bearer $token" && claude mcp list && curl -fsS -X POST ${origin}/mcp -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`

// Cursor CLI: `agent mcp add` registers a local command. A remote HTTP server is
// the documented ~/.cursor/mcp.json entry. The minted bearer is stored in
// headers.Authorization. Cursor reads that object from the file on later
// sessions: https://cursor.com/docs/context/mcp (Remote Server headers, Global
// Configuration ~/.cursor/mcp.json). The line loads the file, updates only the
// allagio server, and replaces the file atomically. Invalid JSON is not written.
// The stored bearer lasts 7 days, or 30 days from its last use once a person took over.
const cursorMergeProgram = [
  'import json,os,sys,tempfile',
  'token=json.load(sys.stdin).get("access_token")',
  'if not isinstance(token,str) or token=="": sys.exit(1)',
  'path=os.path.expanduser("~/.cursor/mcp.json")',
  'data={"mcpServers":{}}',
  'if os.path.exists(path):',
  ' try:',
  '  data=json.load(open(path,encoding="utf-8"))',
  ' except json.JSONDecodeError:',
  '  sys.stderr.write("mcp.json is not valid JSON; left unchanged\\n"); sys.exit(1)',
  'if not isinstance(data,dict):',
  ' sys.stderr.write("mcp.json is not an object; left unchanged\\n"); sys.exit(1)',
  'servers=data.get("mcpServers")',
  'if servers is None:',
  ' servers={}',
  ' data["mcpServers"]=servers',
  'if not isinstance(servers,dict):',
  ' sys.stderr.write("mcpServers is not an object; left unchanged\\n"); sys.exit(1)',
  'servers["allagio"]={"url":sys.argv[1],"headers":{"Authorization":"Bearer "+token}}',
  'directory=os.path.dirname(path) or "."',
  'os.makedirs(directory,exist_ok=True)',
  'fd,tmp=tempfile.mkstemp(dir=directory,prefix=".mcp.json.")',
  'out=os.fdopen(fd,"w")',
  'json.dump(data,out)',
  'out.write("\\n")',
  'out.flush()',
  'os.fsync(out.fileno())',
  'out.close()',
  'os.replace(tmp,path)',
].join('\n')

const mergeCursorConfig = `python3 -c 'exec(${JSON.stringify(cursorMergeProgram)})'`

export const cursorConnectLine = `set -o pipefail; ${join} | ${mergeCursorConfig} ${origin}/mcp && agent mcp enable allagio && agent mcp list-tools allagio`
