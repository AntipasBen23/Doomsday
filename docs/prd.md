# Product requirements

Doomsday lets people message others close by when the internet is off. One person runs a small program on a laptop, and nearby phones join through their normal browser. It is open source and free, and phones install nothing.

## Who it is for

* **Host:** has a Windows or Mac laptop and gets Doomsday before it is needed.
* **Guest:** has any phone with a browser and may know nothing about software.
* **Contributor:** a developer who wants to improve it.

## Scope of version 1

One laptop, one Wi-Fi network, one shared room. Text messages with a name and a time. Unsent messages wait on the phone. Messages survive a restart. The release is one folder that can be copied by USB stick or Bluetooth.

## Not in version 1

A phone app, phones talking with no laptop, messages between distant places, private chats, passwords, encryption, photos, voice notes and files.

## Requirements

Version 1 is finished when every check passes on real devices with the internet disconnected.

| ID | Requirement | It passes when |
| --- | --- | --- |
| L1 | Runs without installing anything | It opens on a clean Windows laptop and a clean Mac |
| L2 | Shows the address to open | A guest can type it and reach the chat |
| L3 | Saves before confirming | Force closing loses no confirmed message |
| L4 | Sends to every phone | All phones show it within 2 seconds |
| L5 | Ignores repeats | The same message sent twice shows once |
| L6 | Explains problems | Says what to do if the port is busy or there is no network |
| L7 | Limits abuse | One phone cannot send more than 20 messages in 10 seconds, or 200 in 10 minutes |
| P1 | Works in current Safari and Chrome | An iPhone and an Android phone can chat |
| P2 | Loads nothing from the internet | Looks and works the same offline |
| P3 | Asks for a name first | An empty name cannot send |
| P4 | Keeps unsent messages | A message sent while the laptop is off arrives when it returns, with the page open |
| P5 | Catches up after a break | A returning phone gets only what it missed |
| P6 | Shows connection state | Device count, or "Out of reach" |
| P7 | Shows plain text | HTML appears as typed |
| P8 | Warns that chat is not private | The warning is always visible |

## Limits

| Item | Limit |
| --- | --- |
| Message | 1,000 characters |
| Name | 30 characters |
| Saved messages | Latest 5,000 |
| Messages shown to a new phone | Latest 200 |
| Connected devices | 200 (a hotspot may allow far fewer) |

## Device tests

| Test | Expected result |
| --- | --- |
| Router on, internet cable unplugged | Phones can chat |
| Phone hotspot with mobile data off | Phones can chat |
| iPhone and Android together | Both send and receive |
| Screen locked for 10 minutes | Catches up after unlocking |
| Laptop asleep, then awake | Waiting messages arrive once |
| Guest walks away and returns | Missed messages appear |
| 10 phones connected | Everyone gets every message |
| Windows firewall access refused | The README explains how to fix it |

## Roadmap

Each stage starts only after the previous one works with real people: **Close by** (version 1), **Carry**, **Link**, **Direct**, **Far away**.
