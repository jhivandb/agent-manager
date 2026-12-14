import asyncio

from a2a.helpers import new_task_from_user_message, new_text_message, new_text_part
from a2a.server.agent_execution import AgentExecutor, RequestContext
from a2a.server.events import EventQueue
from a2a.server.tasks import TaskUpdater

from agent import SUPPORTED_UNITS, UnsupportedConversion, convert, find_queries


class UnitConverterAgentExecutor(AgentExecutor):
    """Converts every '<number> <unit> to <unit>' phrase in the user's message.

    Each conversion is streamed as its own chunk of one `conversions` artifact,
    so a streaming client sees the lines arrive one by one. A message with no
    conversion in it moves the task to input-required; the client answers on
    the same task id and the executor is called again.
    """

    async def execute(self, context: RequestContext, event_queue: EventQueue) -> None:
        task = context.current_task
        if task is None:
            task = new_task_from_user_message(context.message)
            await event_queue.enqueue_event(task)

        updater = TaskUpdater(event_queue, task.id, task.context_id)
        queries = find_queries(context.get_user_input())

        if not queries:
            await updater.requires_input(
                new_text_message(
                    f"Ask me something like '5 km to mi' or '70 F to C'. Units I know: {SUPPORTED_UNITS}.",
                    context_id=task.context_id,
                    task_id=task.id,
                )
            )
            return

        await updater.start_work(
            new_text_message(
                f"Converting {len(queries)} value(s)...",
                context_id=task.context_id,
                task_id=task.id,
            )
        )

        artifact_id = "conversions"
        for index, (value, source, target) in enumerate(queries):
            try:
                line = str(convert(value, source, target))
            except UnsupportedConversion as error:
                line = f"{value:g} {source} to {target}: {error}"
            await updater.add_artifact(
                [new_text_part(line + "\n")],
                artifact_id=artifact_id,
                name="conversions",
                append=index > 0,
                last_chunk=index == len(queries) - 1,
            )
            await asyncio.sleep(0.2)  # makes the streaming visible

        await updater.complete()

    async def cancel(self, context: RequestContext, event_queue: EventQueue) -> None:
        updater = TaskUpdater(event_queue, context.task_id, context.context_id)
        await updater.cancel()
