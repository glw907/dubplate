# 83. Music apps sign in with app passwords under a key serve mints

## Status

Accepted

## Context

The legacy Subsonic token is the MD5 of the password and a salt, so the server needs the plaintext. The streamer
spec put the key in the estate's age store, and Geoff ruled on 2026-12-10 that the product takes no dependency on
age. The plainest option is a key file serve mints itself.

## Decision

Each app password is stored sealed by AES-GCM with a random nonce and a domain label, beside the SHA-256 of its
plaintext for an `apiKey` lookup. The key is 32 random bytes in `auth/app-passwords.key` under the state directory,
mode 0600, minted by serve on first start, and in no backup. A member's cap is a row of `app_password_caps`, or
`DUBPLATE_APP_PASSWORD_CAP`. Each row records the key's id, and a row under another key reads as unreadable. One app
password serves both schemes. This replaces the streamer spec's age-store key.

## Consequences

A stolen snapshot reveals no app password. Holding it costs every app password on a restore to a new box. Undoing it means a new record that names another home for the key.
