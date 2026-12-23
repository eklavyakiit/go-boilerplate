# Middleware

`routes.New` resolves the route template first for bounded metrics labels. Request ID and observers wrap recovery so recovered errors appear in logs and metrics. Security headers and CORS run before body controls. Preflight can finish before request rate limiting. Route-specific limiters run before token verification and handlers. Auth routes have a second stricter limiter.

The observer wraps response status and size and exposes the original writer through `Unwrap` for `http.ResponseController`. This API uses ordinary HTTP responses and does not use streaming or hijacking. Time limits propagate through context to database and Redis work, with server deadlines bounding network I/O.
