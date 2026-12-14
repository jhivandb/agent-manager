import os
from datetime import datetime
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from google.adk.a2a.utils.agent_to_a2a import to_a2a
from google.adk.agents import Agent


def get_current_time(timezone: str) -> dict:
    """Returns the current local time in a timezone.

    Args:
        timezone: An IANA timezone name, such as "Asia/Colombo" or "America/New_York".

    Returns:
        A dict with status "success" and the time, or status "error" and a message.
    """
    try:
        now = datetime.now(ZoneInfo(timezone))
    except ZoneInfoNotFoundError:
        return {"status": "error", "error_message": f"Unknown timezone '{timezone}'."}
    return {
        "status": "success",
        "timezone": timezone,
        "local_time": now.strftime("%Y-%m-%d %H:%M"),
        "utc_offset": now.strftime("%z"),
    }


def convert_time(time: str, from_timezone: str, to_timezone: str) -> dict:
    """Converts a wall-clock time today from one timezone to another.

    Args:
        time: The time to convert, as HH:MM in 24-hour format, such as "09:30".
        from_timezone: The IANA timezone the time is in.
        to_timezone: The IANA timezone to convert it to.

    Returns:
        A dict with status "success" and the converted time, or status "error" and a message.
    """
    try:
        source, target = ZoneInfo(from_timezone), ZoneInfo(to_timezone)
        hour, minute = (int(part) for part in time.split(":"))
    except (ZoneInfoNotFoundError, ValueError):
        return {"status": "error", "error_message": "Use HH:MM and IANA timezone names."}
    moment = datetime.now(source).replace(hour=hour, minute=minute, second=0, microsecond=0)
    converted = moment.astimezone(target)
    return {
        "status": "success",
        "from": f"{moment:%H:%M} {from_timezone}",
        "to": f"{converted:%H:%M} {to_timezone}",
        "day_shift": (converted.date() - moment.date()).days,
    }


root_agent = Agent(
    name="world_clock_agent",
    # Any LiteLLM model string works too, e.g. "openai/gpt-4o-mini" with OPENAI_API_KEY.
    model=os.getenv("MODEL", "gemini-3.5-flash"),
    description="Tells the current time anywhere in the world and converts times between timezones.",
    instruction=(
        "You help people coordinate across timezones. Map city or country names to IANA "
        "timezone names yourself, then use the tools: get_current_time for 'what time is it "
        "in X', convert_time for 'what is 9:00 in X in Y'. Never guess a time without a tool. "
        "Answer in one or two short sentences."
    ),
    tools=[get_current_time, convert_time],
)

# The A2A server: agent card at /.well-known/agent-card.json, JSON-RPC at /.
# Run it with: uvicorn world_clock.agent:a2a_app --host 0.0.0.0 --port 8001
a2a_app = to_a2a(root_agent, port=int(os.getenv("A2A_PORT", "8001")))
