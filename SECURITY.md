# Security

Report vulnerabilities privately through the "Report a vulnerability" button on the repository's Security tab. Include the version or commit, the steps to reproduce and the impact.

## Known and accepted

These are design limits of version 1, not vulnerabilities:

* Traffic is plain http, so anyone on the network can read messages.
* Names are not verified and can be copied.
* Someone can run a fake Doomsday server. Guests should confirm the address with the host in person.
* The host can read, change or delete every message.

Anything that lets a guest run code in another guest's browser, reach the host machine beyond the chat, lose a confirmed message or crash the program is in scope.
