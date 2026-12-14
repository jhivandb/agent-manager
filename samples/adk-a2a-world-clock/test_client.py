"""Talks to the agent the way any A2A client would: resolve the card, then stream.

    python test_client.py                                    # local agent
    python test_client.py https://<gateway>/<agent> --api-key <key>
    python test_client.py http://localhost:8001 "What time is it in Tokyo?"

ADK's to_a2a() serves JSON-RPC only, so there is no --rest here.
"""

import argparse
import asyncio
import uuid

import httpx
from a2a.client import ClientConfig, create_client
from a2a.helpers import get_stream_response_text
from a2a.types import Message, Part, Role, SendMessageRequest, TaskState


async def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("url", nargs="?", default="http://localhost:8001")
    parser.add_argument("text", nargs="?", default="What time is it in Colombo, and what is 09:30 there in New York?")
    parser.add_argument("--api-key", help="sent as X-API-Key, for agents behind AMP's gateway")
    args = parser.parse_args()

    headers = {"X-API-Key": args.api_key} if args.api_key else {}

    async with httpx.AsyncClient(headers=headers, timeout=60) as http:
        client = await create_client(
            args.url,
            client_config=ClientConfig(httpx_client=http),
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
