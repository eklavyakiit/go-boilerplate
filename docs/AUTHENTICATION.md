# Authentication and authorization

Registration normalizes email and uses bcrypt at the library's default cost. Passwords must contain 12 to 72 bytes. Login compares a dummy bcrypt digest when the email is absent and returns a generic credential error. Duplicate registration still returns 409.

`auth.Tokens` uses jwt/v5 with HS256 and validates the algorithm, issuer, audience, expiration, issued-at, and numeric user subject. Keep the signing key in a secret store. Coordinate changing it because a single current key signs and verifies tokens.

A refresh token is 32 random bytes encoded for transport. PostgreSQL stores its SHA-256 digest. Each rotation records the old token as used and issues a successor with the original family deadline. A family-level transaction lock serializes rotation, reuse detection, and logout. Reuse revokes the whole family. Clients should serialize refresh requests and save the new token before making another call.

Authentication identifies the requester. Authorization scopes every task and job lookup or mutation to that requester's database ID. Logout and reuse detection revoke refresh tokens. Access JWTs remain usable until their short expiry. Keep tokens out of URLs, metrics, and logs. Browser clients require a separately designed storage and CSRF policy if they move refresh credentials into cookies.
