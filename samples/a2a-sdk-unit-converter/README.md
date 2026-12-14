# Unit Converter Agent (A2A Python SDK)

A minimal A2A server written directly against [`a2a-sdk`](https://github.com/a2aproject/a2a-python)
1.x. No LLM and no API key, so it is the quickest way to check an A2A deployment end to end.

Send it any text with `<number> <unit> to <unit>` phrases ("5 km to mi and 70 F to C").
Each conversion is streamed as a chunk of one `conversions` artifact. A message with no
conversion in it puts the task in `input-required`; reply on the same task to continue.

| Path | What |
|---|---|
| `GET /.well-known/agent-card.json` | Agent card |
| `POST /` | A2A JSON-RPC |
| `POST /message:send`, `POST /message:stream`, `GET /tasks/{id}`, ... | A2A HTTP+JSON |

```
agent.py            # conversion logic, no A2A
agent_executor.py   # AgentExecutor: task lifecycle + streamed artifact
__main__.py         # agent card, request handler, Starlette routes
test_client.py      # resolves the card and streams a message
```

## Run locally

```bash
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
python __main__.py          # listens on :9999 (A2A_PORT to change)
```

In another shell:

```bash
python test_client.py
python test_client.py http://localhost:9999 --rest "3 gal to l"
python test_client.py http://localhost:9999 "hello"      # -> input-required
```

Or with curl:

```bash
curl -s localhost:9999/ -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' -d '{
  "jsonrpc": "2.0", "id": 1, "method": "SendMessage",
  "params": {"message": {"messageId": "m1", "role": "ROLE_USER", "parts": [{"text": "5 km to mi"}]}}
}'
```

## Deploy in Agent Manager

Platform-hosted agent, interface **A2A Agent**:

| Field | Value |
|---|---|
| App path | `samples/a2a-sdk-unit-converter` |
| Language / version | Python `3.12` |
| Start command | `python __main__.py` |
| Port | `9999` |

No environment variables are needed. `PUBLIC_URL` sets the address the card
advertises when you run it on its own; the gateway rewrites the card it serves.

With amctl:

```bash
amctl agent create unit-converter \
  --subtype a2a-agent --port 9999 \
  --repo-url https://github.com/<you>/agent-manager --repo-branch <branch> \
  --repo-path /samples/a2a-sdk-unit-converter \
  --build-type buildpack --language python --language-version 3.12 \
  --run-command "python __main__.py"
amctl agent build create unit-converter && amctl agent deploy unit-converter
```

Then:

```bash
python test_client.py https://<gateway>/<agent-name> --api-key <agent-api-key>
python test_client.py https://<gateway>/<agent-name> --api-key <agent-api-key> --rest
```
