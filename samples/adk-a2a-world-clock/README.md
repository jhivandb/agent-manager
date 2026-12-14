# World Clock Agent (Google ADK + A2A)

An [ADK](https://google.github.io/adk-docs/) `LlmAgent` with two plain-Python tools
(`get_current_time`, `convert_time`), exposed over A2A with ADK's `to_a2a()`. ADK
builds the agent card from the agent and its tools, and serves:

| Path | What |
|---|---|
| `GET /.well-known/agent-card.json` | Agent card |
| `POST /` | A2A JSON-RPC (`SendMessage`, `SendStreamingMessage`, `GetTask`, ...) |

```
world_clock/
  __init__.py
  agent.py          # root_agent + a2a_app = to_a2a(root_agent)
test_client.py      # resolves the card and streams a message
```

## Run locally

```bash
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
cp .env.example .env    # then set GOOGLE_API_KEY, or MODEL + that provider's key
set -a; source .env; set +a

uvicorn world_clock.agent:a2a_app --host 0.0.0.0 --port 8001
```

In another shell:

```bash
python test_client.py
python test_client.py http://localhost:8001 "What is 18:00 in London in Tokyo?"
```

`adk web` works on the same folder too (`adk web .`), if you want the ADK dev UI.

## Deploy in Agent Manager

Platform-hosted agent, interface **A2A Agent**:

| Field | Value |
|---|---|
| App path | `samples/adk-a2a-world-clock` |
| Language / version | Python `3.12` (ADK needs 3.11+) |
| Start command | `uvicorn world_clock.agent:a2a_app --host 0.0.0.0 --port 8001` |
| Port | `8001` |

Environment variables:

| Key | Value |
|---|---|
| `GOOGLE_API_KEY` | Gemini API key (sensitive). Needed for the default model. |
| `MODEL` | Optional. Defaults to `gemini-3.5-flash`. Any LiteLLM string also works, e.g. `openai/gpt-4o-mini` together with `OPENAI_API_KEY`. |

With amctl:

```bash
amctl agent create world-clock \
  --subtype a2a-agent --port 8001 \
  --repo-url https://github.com/<you>/agent-manager --repo-branch <branch> \
  --repo-path /samples/adk-a2a-world-clock \
  --build-type buildpack --language python --language-version 3.12 \
  --run-command "uvicorn world_clock.agent:a2a_app --host 0.0.0.0 --port 8001" \
  --env-secret GOOGLE_API_KEY=<key>
amctl agent build create world-clock && amctl agent deploy world-clock
```

Then point the client at the gateway URL:

```bash
python test_client.py https://<gateway>/<agent-name> --api-key <agent-api-key>
```

The card ADK generates advertises `http://localhost:8001/`. The gateway rewrites the
card it serves, so clients that resolve it through the gateway dial the gateway.
