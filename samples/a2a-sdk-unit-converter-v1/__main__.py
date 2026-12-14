import argparse
import logging
import os

import uvicorn
from a2a.server.request_handlers import DefaultRequestHandler
from a2a.server.routes import (
    create_agent_card_routes,
    create_jsonrpc_routes,
    create_rest_routes,
)
from a2a.server.tasks import InMemoryTaskStore
from a2a.types import AgentCapabilities, AgentCard, AgentInterface, AgentSkill
from a2a.utils.constants import TransportProtocol
from starlette.applications import Starlette

from agent_executor import UnitConverterAgentExecutor

parser = argparse.ArgumentParser()
parser.add_argument("--host", default="0.0.0.0")
parser.add_argument("--port", type=int, default=9999)
args = parser.parse_args()

# Both transports live under one base path: JSON-RPC at /v1, HTTP+JSON at
# /v1/message:send, /v1/tasks/{id}, ... The card stays at the root well-known path.
BASE_PATH = "/v1"

# The address clients should dial. AMP's gateway rewrites the card it serves,
# so this only matters when you run the agent on its own.
PUBLIC_URL = os.getenv("PUBLIC_URL", f"http://localhost:{args.port}").rstrip("/")
INTERFACE_URL = PUBLIC_URL + BASE_PATH

skill = AgentSkill(
    id="convert_units",
    name="Convert units",
    description="Converts length, mass, volume and temperature values.",
    tags=["units", "conversion"],
    examples=["5 km to mi", "70 F to C", "2.5 lb to kg and 3 gal to l"],
)

agent_card = AgentCard(
    name="Unit Converter Agent (v1)",
    description="Converts between metric and imperial units, served under /v1. No LLM, no API key.",
    version="1.0.0",
    supported_interfaces=[
        AgentInterface(
            url=INTERFACE_URL,
            protocol_binding=TransportProtocol.JSONRPC,
            protocol_version="1.0",
        ),
        AgentInterface(
            url=INTERFACE_URL,
            protocol_binding=TransportProtocol.HTTP_JSON,
            protocol_version="1.0",
        ),
    ],
    capabilities=AgentCapabilities(streaming=True),
    default_input_modes=["text/plain"],
    default_output_modes=["text/plain"],
    skills=[skill],
)

request_handler = DefaultRequestHandler(
    agent_executor=UnitConverterAgentExecutor(),
    task_store=InMemoryTaskStore(),
    agent_card=agent_card,
)

app = Starlette(
    routes=[
        *create_agent_card_routes(agent_card),
        *create_jsonrpc_routes(request_handler, rpc_url=BASE_PATH),
        *create_rest_routes(request_handler, path_prefix=BASE_PATH),
    ]
)

if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    uvicorn.run(app, host=args.host, port=args.port)
