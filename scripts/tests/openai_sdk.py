"""Run through go test -tags nomsgpack,sdk ./internal/modules/gateway -run TestPythonSDK."""

import sys
import httpx
import openai
from function_tools import exercise_tools

url = sys.argv[1]
h = httpx.Client(base_url=url + "/api/", trust_env=False)
h.headers["Authorization"] = (
    "Bearer "
    + h.post(
        "register", json=dict(email="sdk@example.org", password="fixture-password")
    ).json()["token"]
)
h.post(
    "models",
    json=dict(Alias="chat", Name="upstream", Provider="OpenAI", Key="fixture-key"),
).raise_for_status()
key = h.post("keys", json=dict(scope="project")).json()["key"]
c = openai.OpenAI(base_url=url + "/v1", api_key=key, max_retries=0, timeout=5)
assert c.models.list().data[0].id == "chat"
assert c.models.retrieve("chat").id == "chat"
assert (
    c.chat.completions.create(
        model="chat", messages=[dict(role="user", content="你好")]
    )
    .choices[0]
    .message.content
    == "你好"
)
assert c.responses.create(model="chat", input="hi").output_text == "hello"
assert c.responses.retrieve("resp_1").id == "resp_1"
assert c.embeddings.create(model="chat", input="hi", encoding_format="float").data[
    0
].embedding == [0.5]
assert c.completions.create(model="chat", prompt="hi").choices[0].text == "ok"
assert not c.moderations.create(model="chat", input="hi").results[0].flagged
assert c.images.generate(model="chat", prompt="test").data[0].b64_json == "AQI="
assert (
    c.audio.transcriptions.create(model="chat", file=("a.wav", b"audio-bytes")).text
    == "audio"
)
assert (
    c.audio.speech.create(model="chat", voice="alloy", input="hello").content == b"mp3"
)
assert c.files.create(file=("test.txt", b"abc"), purpose="assistants").id == "file-1"
assert c.files.content("file-1").content == b"abc"
assert c.files.delete("file-1").deleted
print(openai.__version__, "14 checks passed")


exercise_tools(c, "chat")
print("Chat parallel calls, streaming, Responses and tool outputs passed")
