# 103. A signed-out session is refused

## Status

Accepted

## Context

Record 0054 makes a session a signed cookie that the server never stores, so sign-out only cleared the browser's
copy. A request answered after sign-out could set a fresh cookie and sign the member back in. The plainest
option is to raise the member's epoch, which signs out every device.

## Decision

Sign-out verifies the cookie and writes a record named by the session's address and anchor, in `auth/signout/`,
before it answers. The verifier refuses a session with a record, straight after the epoch check, and an unreadable
record refuses too. A record lasts until the anchor plus the cap's ceiling, 17,520 hours, and is swept after. A failed
write answers 500 and keeps the cookie. Sign-out with no valid cookie writes nothing. This amends record 0054: the
server now remembers the sessions that signed out.

## Consequences

Holding it costs one file check a request and one small file a sign-out. A sign-in by the same member in
the anchor's own second is refused too. Other devices stay signed in. Undoing it means deleting the
check; the leftover records are inert. `TestSignedOutSessionIsRefused` and `TestSignOutRecords` hold it.
