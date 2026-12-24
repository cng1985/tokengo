import test from "node:test";
import assert from "node:assert/strict";
import { readChat } from "./stream.js";

function stream(text) {
  const bytes = new TextEncoder().encode(text);
  return new Response(
    new ReadableStream({
      start(controller) {
        for (const byte of bytes) controller.enqueue(Uint8Array.of(byte));
        controller.close();
      },
    }),
    { headers: { "Content-Type": "text/event-stream; charset=utf-8" } },
  );
}
test("split UTF-8 and SSE frames", async () => {
  const result = [],
    usage = [];
  const response = stream(
    'data: {"choices":[{"delta":{"content":"你好"}}]}\r\n\r\ndata: {"choices":[],"usage":{"total_tokens":7}}\n\ndata: [DONE]',
  );
  await readChat(
    response,
    (t) => result.push(t),
    (n) => usage.push(n.total_tokens),
  );
  assert.deepEqual(result, ["你好"]);
  assert.deepEqual(usage, [7]);
});
test("interrupted stream", async () => {
  await assert.rejects(
    readChat(
      stream("data: {}\n"),
      () => {},
      () => {},
    ),
    /提前结束/,
  );
});
test("JSON fallback", async () => {
  let text = "";
  await readChat(
    new Response('{"choices":[{"message":{"content":"OK"}}]}'),
    (t) => (text += t),
    () => {},
  );
  assert.equal(text, "OK");
});
