# Doomsday

Message people close by when the internet is off.

One person runs a small program on a laptop. Nearby phones join over Wi-Fi using their normal browser. Phones install nothing, and no part of it contacts the internet.

**Chat is not private.** Anyone on the same network can read it, and names are not verified.

## Status

Version 1 is under construction. There is no release yet.

## Run from source

You need Go 1.25 or newer.

```
go run .
```

The program prints an address such as `http://192.168.1.5:4141`. Join the same Wi-Fi on a phone and open it.

## Firewall and security warnings

[START-HERE.txt](START-HERE.txt) covers running a release on Windows or Mac, allowing it through the firewall and fixing connection problems.

## Check a copy before running it

Copies passed between people can be altered. While you have internet, save the checksums from the [releases page](https://github.com/AntipasBen23/Doomsday/releases) somewhere separate from the folder. Compare them before the first run with `Get-FileHash` on Windows or `shasum -a 256` on a Mac.

The `SHA256SUMS.txt` inside the folder only catches damage, since anyone who changes a program can change that file too. Releases are not signed yet.

## Documentation

* [Product requirements](docs/prd.md)
* [Architecture](docs/architecture.md)
* [Contributing](CONTRIBUTING.md)

## License

[Apache 2.0](LICENSE)
