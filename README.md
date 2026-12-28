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

## Documentation

* [Product requirements](docs/prd.md)
* [Architecture](docs/architecture.md)
* [Contributing](CONTRIBUTING.md)

## License

[Apache 2.0](LICENSE)
