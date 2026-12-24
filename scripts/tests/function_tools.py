"""Exercise both function-calling protocols through a TokenGo test instance."""

import json


def exercise_tools(client, model):
    fn = dict(
        name="lookup",
        parameters=dict(type="object", properties={"id": {"type": "integer"}}),
    )
    tool = dict(type="function", function=fn)
    messages = [dict(role="user", content="Look up 7 and 8")]
    chat = client.chat.completions.create
    response = chat(
        model=model,
        messages=messages,
        tools=[tool],
        tool_choice="required",
        parallel_tool_calls=True,
    )
    msg = response.choices[0].message
    assert response.choices[0].finish_reason == "tool_calls"
    assert [c.id for c in msg.tool_calls] == ["call_7", "call_8"]
    follow = [*messages, msg]
    for call in msg.tool_calls:
        assert call.function.name == "lookup"
        value = json.loads(call.function.arguments)["id"]
        follow.append(dict(role="tool", tool_call_id=call.id, content=str(value * 2)))
    assert (
        chat(model=model, messages=follow, tools=[tool]).choices[0].message.content
        == "14,16"
    )

    # Responses-style definitions supplied to Chat. Arguments arrive in fragments.
    stream = chat(
        model=model,
        messages=messages,
        tools=[dict(type="function", **fn)],
        tool_choice=dict(type="function", name="lookup"),
        stream=True,
    )
    pieces = []
    for chunk in stream:
        for choice in chunk.choices:
            for part in choice.delta.tool_calls or []:
                assert part.index == 0
                if not pieces:
                    assert part.id == "call_7" and part.function.name == "lookup"
                pieces.append(part.function.arguments)
    assert len(pieces) == 2 and json.loads("".join(pieces)) == {"id": 7}

    # Chat-style definitions supplied to Responses.
    result = client.responses.create(
        model=model,
        input="Look up 7",
        tools=[tool],
        tool_choice=dict(type="function", function=dict(name="lookup")),
    )
    item = result.output[0]
    assert item.type == "function_call" and item.name == "lookup"
    assert item.call_id == "call_7" and json.loads(item.arguments) == {"id": 7}
    final = client.responses.create(
        model=model,
        previous_response_id=result.id,
        input=[dict(type="function_call_output", call_id=item.call_id, output="14")],
    )
    assert final.output_text == "14"
