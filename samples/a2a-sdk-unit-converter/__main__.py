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

HOST = os.getenv("HOST", "0.0.0.0")
PORT = int(os.getenv("A2A_PORT", "9999"))
# The address clients should dial. AMP's gateway rewrites the card it serves,
# so this only matters when you run the agent on its own.
PUBLIC_URL = os.getenv("PUBLIC_URL", f"http://localhost:{PORT}").rstrip("/")

skill = AgentSkill(
    id="convert_units",
    name="Convert units",
    description="Converts length, mass, volume and temperature values.",
    tags=["units", "conversion"],
    examples=["5 km to mi", "70 F to C", "2.5 lb to kg and 3 gal to l"],
)

agent_card = AgentCard(
    name="Unit Converter Agent",
    description="Converts between metric and imperial units. No LLM, no API key.",
    version="1.0.0",
    supported_interfaces=[
        AgentInterface(
            url=PUBLIC_URL,
            protocol_binding=TransportProtocol.JSONRPC,
            protocol_version="1.0",
        ),
        AgentInterface(
            url=PUBLIC_URL,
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
        *create_jsonrpc_routes(request_handler, rpc_url="/"),
        *create_rest_routes(request_handler),
    ]
)

if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    uvicorn.run(app, host=HOST, port=PORT)
