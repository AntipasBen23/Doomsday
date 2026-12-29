# Architecture

One process, one writer, one append only log. This keeps ordering, recovery and repeat handling small enough to test completely.

## Layout

| Path | Responsibility |
| --- | --- |
| `internal/store` | The log file: recovery, durable append, retention |
| `internal/chat` | The room: ordering, repeat removal, fan out to phones |
| `internal/server` | HTTP, Server-Sent Events, request checks |
| `internal/server/web` | The chat page |
| `main.go` | Flags, startup, messages for the host |

## Guarantees

| Property | Guarantee | Limit |
| --- | --- | --- |
| Durability | A confirmed message survives a program crash or a power cut | Power cuts rely on the drive honouring a flush. A lost disk loses it. See [decision 0003](decisions/0003-power-loss.md) |
| Delivery | Phones retry until confirmed | Only while the page is open |
| Repeats | A retried message is stored and shown once | Within the latest 5,000 messages |
| Order | Every phone sees the same order, set by `seq` | Arrival order, not typing order |
| Availability | The chat runs while the laptop runs | Single point of failure |
| Identity | None | Names can be copied |
| Privacy | None | Anyone on the network can read |

## Invariants

Tests must protect these.

1. No reply says "ok" before the message is synced to disk.
2. `seq` only increases within one log.
3. One `id` never has two `seq` values within the kept history.
4. Restarting never changes a confirmed message.

## Protocol

| Request | Purpose |
| --- | --- |
| `GET /` | The chat page |
| `GET /events` | Stream of messages. Resumes from `Last-Event-ID` or `?after=` as `<log>:<seq>` |
| `POST /messages` | `{"id","name","text"}`. `id` is 32 lowercase hex characters made by the phone |

A new phone, or one holding a different log ID, gets the latest 200 messages. A phone with this log ID gets everything newer than its `seq`. If some of that has been removed, the stream says so.

## Storage

The first line holds the log ID and format version. Every later line is one JSON message. See [decision 0001](decisions/0001-log-recovery-and-retention.md).

## Failures

| Failure | Result |
| --- | --- |
| Crash before the sync | No "ok". The phone retries |
| Crash after the sync | Saved. Phones receive it on reconnect |
| Crash during a write | The torn line is cut off on start |
| Disk full | Error reply. The message stays in the outbox |
| Sync fails | Writes stop until the program is restarted |
| Phone too slow | Disconnected, then catches up |
| Program started twice | The second copy cannot lock the log, or the port, and exits without touching it |

## Threat model

The host is trusted. Everyone else on the network is not.

| Threat | Response |
| --- | --- |
| Script in a message | `textContent` only, strict Content Security Policy |
| A website on the laptop posting into the chat | JSON content type required, origin checked, no CORS |
| DNS rebinding | Host must be an IP address or `localhost` |
| Flooding | Rate, size, stream and connection limits |
| Exposure on a public network | Only nearby address ranges are served |
| Eavesdropping, copied names, fake servers | Accepted and stated to users |
| Altered copies of the program | Published checksums |
