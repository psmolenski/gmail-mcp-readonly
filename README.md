# gmail-mcp

An **MCP (Model Context Protocol) stdio server** that provides **read-only Gmail access** via the Gmail API.

It exposes two tools:
- **`list_emails`**: list recent emails (optionally filtered with a Gmail search query)
- **`get_email`**: fetch a specific email (plain-text body; truncated)

This repo is designed to be run **in Docker** and used from **Cursor MCP**.

## How it works

- On startup, the server authenticates to Google using OAuth2 **Gmail read-only scope** (`gmail.readonly`).
- It then starts an MCP server over **stdio** (Cursor connects to it as a local MCP tool server).
- Your OAuth artifacts live in a local **data directory** (not committed).

## Repo structure

- **`main.go`**: MCP server definition + tool registration
- **`gmail.go`**: Gmail API client + `listEmails` / `getEmail` + message body extraction
- **`auth.go`**: OAuth flow + token persistence
- **`Dockerfile`**: multi-stage build; distroless runtime
- **`run.sh`**: convenience script to build/run the container
- **`.cursor/mcp.json`**: project-level Cursor MCP configuration
- **`data/`**: expected location for `credentials.json` and `token.json` (ignored by git)

## Requirements

- Docker Desktop (or compatible Docker runtime)
- A Google Cloud project with **Gmail API enabled**
- An OAuth client JSON downloaded as **`data/credentials.json`**

## Credentials you need

You do **not** use your Gmail password.

You need **Google OAuth client credentials**:
- Create an OAuth client in **Google Cloud Console → APIs & Services → Credentials**
- Download the client JSON and save it as:

```
data/credentials.json
```

The app will create:

```
data/token.json
```

after you complete the OAuth login once.

## OAuth redirect URI (important)

This server runs a small local callback HTTP listener (used only for login / token refresh).

By default, the redirect URI is:

```
http://127.0.0.1:8099/oauth2/callback
```

You must add that exact URI to your OAuth client’s **Authorized redirect URIs** in Google Cloud Console.

If you change the port, update the redirect URI in the console to match.

## Running (recommended)

### 1) Put credentials in `data/`

```
mkdir -p data
# copy your downloaded OAuth client JSON here:
cp /path/to/downloaded-client.json data/credentials.json
```

### 2) Build

```
./run.sh --build
```

### 3) First-time login (OAuth)

OAuth requires a published callback port. Run:

```
./run.sh --oauth --tty
```

Follow the printed instructions, approve access, and you’ll end up with `data/token.json`.

### 4) Normal MCP usage (no OAuth port needed)

Once `data/token.json` exists:

```
./run.sh
```

This runs the MCP server over stdio for Cursor. It typically **prints very little**—Cursor is the client.

## Using it in Cursor

This repo includes a project MCP config at **`.cursor/mcp.json`** that starts `run.sh`.

After opening this folder in Cursor:
- Restart Cursor (MCP servers are usually started at app startup)
- Confirm the server appears and exposes **`list_emails`** / **`get_email`**

Then in chat, request tool usage such as:
- “Use `list_emails` with `max_results: 3` and show the results.”
- “Fetch the latest email body using `get_email`.”

## Environment variables

### Data directory

- **`GMAIL_MCP_DATA_DIR`**: directory where `credentials.json` and `token.json` live.
  - Local default: `data`
  - Docker default in `Dockerfile`: `/data`

### OAuth flow

- **`GMAIL_MCP_OAUTH_PORT`** (used by `run.sh --oauth`): host port for the callback (default `8099`)
- **`GMAIL_MCP_OAUTH_REDIRECT`**: redirect URL registered in Google Cloud (default `http://127.0.0.1:8099/oauth2/callback`)
- **`GMAIL_MCP_OAUTH_LISTEN`**: address to bind inside the process/container (default derived from redirect; Docker uses `0.0.0.0:8099`)
- **`GMAIL_MCP_OAUTH_TIMEOUT`**: how long to wait for the callback (default `5m`)

## Troubleshooting

### `localhost refused to connect` after Google login

- The callback listener wasn’t reachable. Use:
  - `./run.sh --oauth --tty`
- Ensure your OAuth client has the redirect URI:
  - `http://127.0.0.1:8099/oauth2/callback`

### `Bind for 127.0.0.1:8099 failed: port is already allocated`

- Another process/container is using 8099.
- Options:
  - Don’t run OAuth: use `./run.sh` (no `--oauth`) once you already have `data/token.json`
  - Or pick a different port:

```
GMAIL_MCP_OAUTH_PORT=8100 ./run.sh --oauth --tty
```

Then add `http://127.0.0.1:8100/oauth2/callback` to your OAuth client’s redirect URIs.

### `Auth failed: read credentials.json: ...`

- Ensure `data/credentials.json` exists (or set `GMAIL_MCP_DATA_DIR` accordingly).

### Gmail API errors (permission/disabled API)

- Confirm **Gmail API** is enabled in the Google Cloud project used by your OAuth client.
- If your Cloud project was shut down, create a new project, enable Gmail API, and download a new `credentials.json`.

