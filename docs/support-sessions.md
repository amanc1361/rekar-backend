# Platform support access

Platform admin → Users → ورود پشتیبانی. A reason of 5–500 characters is required. The selected user must be active and verified. Access lasts 30 minutes and has no refresh token. Normal customer access/refresh tokens and last-login timestamps are never updated.

Deploy migration 000226 with the backend and frontend together. No production migration or deployment was performed during implementation.

A distinct `support` JWT is accepted only by the customer authentication middleware. Platform-admin and refresh validators reject it. Every request checks the session plus current admin and user status in PostgreSQL and records method/path before execution. Database errors deny access. Session records retain actor ID, target ID, reason, start, expiry and explicit end; request records are access attempts, not proof of successful business changes. Bodies and query strings are not recorded. Existing tenant permissions still apply. Account profile, password, avatar and ordinary logout endpoints are denied.

The `rekar_support` HTTP-only cookie temporarily overrides customer authentication in this browser without replacing ordinary cookies or `pa_token`. It persists beyond JWT expiry intentionally: expired support access cannot silently fall back to another customer's refresh token. The exit action revokes the database session before clearing the support cookies; normal logout during support uses this same exit flow. If admin authentication expired, sign into platform admin again to revoke. With no admin cookie, local exit clears support cookies and server access expires within 30 minutes.

Browser cookies are shared across tabs. Use a separate browser profile for concurrent support sessions. Dashboard and retail show a support banner; the expired-session page also provides exit. Business changes during support are real. No read-only simulation is implied. Old open tabs should be reloaded after switching identity.

Validation: Go packages for platform admin, auth middleware, JWT and container; middleware tests cover token-type separation, identity, revoked sessions and protected account endpoints. Frontend type checking and cookie/file-session tests passed. Real browser and PostgreSQL migration execution remain unverified.
