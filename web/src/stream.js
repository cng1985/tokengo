// Decode the byte stream incrementally so UTF-8 and SSE boundaries can split across reads.
export async function readChat(response, onText, onUsage) {
  let done = false,
    received = false;
  function event(data) {
    if (data === "[DONE]") {
      done = true;
      return;
    }
    const part = JSON.parse(data);
    if (part.error) throw Error("模型返回了错误，请检查配置或重试");
    const choice = part.choices?.[0];
    const text = choice?.delta?.content ?? choice?.message?.content;
    if (typeof text === "string" && text) {
      onText(text);
      received = true;
    }
    if (part.usage) onUsage(part.usage);
  }
  if (response.headers.get("content-type")?.includes("text/event-stream")) {
    const reader = response.body
      .pipeThrough(new TextDecoderStream())
      .getReader();
    let pending = "";
    function line(s) {
      if (s.startsWith("data:") && s.slice(5).trim()) event(s.slice(5).trim());
    }
    try {
      for (;;) {
        const chunk = await reader.read();
        if (chunk.done) {
          line(pending);
          break;
        }
        const lines = (pending + chunk.value).split("\n");
        pending = lines.pop();
        for (const s of lines) line(s);
      }
    } finally {
      await reader.cancel().catch(() => {});
    }
    if (!done) throw Error("连接提前结束，回复可能不完整");
  } else {
    event(await response.text());
  }
  if (!received) throw Error("没有收到文本回复，请检查模型是否支持文本对话");
}
