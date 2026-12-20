```TypeScript
await fetch("/api/auth/login", {
  method: "POST",
  headers: {
    "Content-Type": "application/json",
    "X-PES-Request": "1",
  },
  credentials: "same-origin",
  body: JSON.stringify({ username, password }),
});
```
