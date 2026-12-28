# 0001: Log recovery and retention

## Context

An append only file can end in a torn line after a crash or a failed write. Skipping that line is not enough: the next append would join it and make a confirmed message unreadable. The log also has to stay bounded at 5,000 messages.

## Decision

* On start, truncate anything after the last newline before accepting writes.
* A complete line that does not parse is skipped and left in place.
* If a write fails, truncate back to the previous length. If the truncate or a sync fails, refuse further writes until restart, because the state on disk is unknown.
* Let the file grow to 10,000 messages, then rewrite it with the latest 5,000 into a temporary file, sync it and rename it over the log. The log ID and every `seq` are preserved.

## Consequences

Appends stay cheap and compaction is rare. A crash during compaction leaves either the old file or the new one. A leftover temporary file is removed on start.
