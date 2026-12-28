# 0002: Sustained send limit

## Context

20 messages in 10 seconds stops bursts but lets one device replace all 5,000 retained messages in about 42 minutes.

## Decision

Also limit each device address to 200 messages in 10 minutes.

## Consequences

One device now needs more than four hours. Normal chat and draining an outbox are unaffected. Several devices together, or one that changes its address, can still do it faster. Identity would be needed to prevent that, and version 1 has none.
