# 0003: Power loss

## Context

Power cuts are likely when Doomsday is needed.

## Decision

A confirmed message must survive a power cut.

* Every message is flushed before "ok" (`fsync` on Linux, `F_FULLFSYNC` on macOS, `FlushFileBuffers` on Windows).
* Creating or replacing the log syncs the directory. Windows cannot, so compaction uses a write through move.

## Limits

Some drives report a flush before the data is stored. No software can fix that. Creating a brand new log on Windows relies on the file system journal.

This has not yet been tested by cutting power to a real machine. Issue 2 tracks that test.
