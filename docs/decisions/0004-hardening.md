# 0004: Hardening after the first attack test

## Context

A test of the running program found that two copies could write to one log, one device could take every stream, stalled requests were never released and a damaged log was trusted too far.

## Decision

* One writer, enforced by an operating system lock on `doomsday.log.lock`.
* 4 streams and 16 connections per address, 512 connections in total. A new stream replaces that address's oldest.
* A 15 second read timeout.
* Serve only private, loopback, link local and shared (100.64.0.0/10) addresses.
* Ignore records that are oversized or carry an impossible `seq`, and require a well formed log ID.
* Refuse names that are invisible or reverse the direction of text.

## Consequences

A network that gives phones public addresses is refused. Someone who can claim many addresses on the local network can still exhaust the limits.
