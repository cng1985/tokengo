export function client(store, onExpired) {
  return async function api(path, body, method = body ? "POST" : "GET") {
    const res = await fetch("/api/" + path, {
      method,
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
    const data = await res.json();
    if (!res.ok) throw Error(data.error.message);
    return data;
  };
}
