# Unit Converter Agent, /v1 base path (A2A Python SDK)

The same agent as [`a2a-sdk-unit-converter`](../a2a-sdk-unit-converter), but both
transports share one base path, `/v1`. Use it to check that a deployment routes
and rewrites interface URLs that are not at the root.

| Path | What |
|---|---|
| `GET /.well-known/agent-card.json` | Agent card (at the root, as the A2A spec places it) |
| `POST /v1` | A2A JSON-RPC |
| `POST /v1/message:send`, `POST /v1/message:stream`, `GET /v1/tasks/{id}`, ... | A2A HTTP+JSON |

The card advertises both interfaces at `<PUBLIC_URL>/v1`. Nothing is served at `POST /`.

Send it any text with `<number> <unit> to <unit>` phrases ("5 km to mi and 70 F to C").
Each conversion is streamed as a chunk of one `conversions` artifact. A message with no
conversion in it puts the task in `input-required`.

## Run locally

```bash
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
python __main__.py          # listens on :9999 (--port to change)
```

In another shell:

```bash
python test_client.py                                    # JSON-RPC via the card
python test_client.py http://localhost:9999 --rest "3 gal to l"
curl -s localhost:9999/v1 -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' -d '{
  "jsonrpc": "2.0", "id": 1, "method": "SendMessage",
  "params": {"message": {"messageId": "m1", "role": "ROLE_USER", "parts": [{"text": "5 km to mi"}]}}
}'
```

## Deploy in Agent Manager

Platform-hosted agent, interface **A2A Agent**:

| Field | Value |
|---|---|
| App path | `samples/a2a-sdk-unit-converter-v1` |
| Language / version | Python `3.12` |
| Start command | `python __main__.py` |
| Port | `9999` |
| Base path | `/v1` |

Then, through the gateway:

```bash
python test_client.py https://<gateway>/<agent-name> --api-key <agent-api-key>
python test_client.py https://<gateway>/<agent-name> --api-key <agent-api-key> --rest
```
