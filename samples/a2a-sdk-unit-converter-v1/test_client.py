"""Talks to the agent the way any A2A client would: resolve the card, then stream.

    python test_client.py                                    # local agent
    python test_client.py https://<gateway>/<agent> --api-key <key>
    python test_client.py http://localhost:9999 --rest "70 F to C"

The client reads the card at the root and follows its interface URLs to /v1.
"""

import argparse
import asyncio
import uuid

import httpx
from a2a.client import ClientConfig, create_client
from a2a.helpers import get_stream_response_text
from a2a.types import Message, Part, Role, SendMessageRequest, TaskState
from a2a.utils.constants import TransportProtocol


async def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("url", nargs="?", default="http://localhost:9999")
    parser.add_argument("text", nargs="?", default="5 km to mi, 70 F to C and 2 lb to kg")
    parser.add_argument("--api-key", help="sent as X-API-Key, for agents behind AMP's gateway")
    parser.add_argument("--rest", action="store_true", help="use HTTP+JSON instead of JSON-RPC")
    args = parser.parse_args()

    headers = {"X-API-Key": args.api_key} if args.api_key else {}
    binding = TransportProtocol.HTTP_JSON if args.rest else TransportProtocol.JSONRPC

    async with httpx.AsyncClient(headers=headers, timeout=60) as http:
        client = await create_client(
            args.url,
            client_config=ClientConfig(
                httpx_client=http,
                supported_protocol_bindings=[binding],
            ),
            resolver_http_kwargs={"headers": headers},
        )
        request = SendMessageRequest(
            message=Message(
                message_id=str(uuid.uuid4()),
                role=Role.ROLE_USER,
                parts=[Part(text=args.text)],
            )
        )
        async for response in client.send_message(request):
            kind = response.WhichOneof("payload")
            if kind == "status_update":
                kind = TaskState.Name(response.status_update.status.state)
            print(f"[{kind}] {get_stream_response_text(response).strip()}")


if __name__ == "__main__":
    asyncio.run(main())
