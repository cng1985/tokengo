export function client(store, onExpired) {
  return async function api(
    path,
    body,
    method = body ? "POST" : "GET",
    options = {},
  ) {
    const res = await fetch("/api/" + path, {
      method,
      signal: options.signal,
      headers: {
        Authorization: "Bearer " + (sessionStorage.getItem(store) || ""),
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
    });
    if (res.status === 401) {
      sessionStorage.removeItem(store);
      onExpired();
    }
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw Error(
        data?.error?.message || "请求失败（HTTP " + res.status + "）",
      );
    }
    if (options.stream) return res;
    return res.json();
  };
}
