# Triumph Online

A top-down game of armies against alien bugs, based on *Triumph! War 2099* by Anthony Lopes (Darksun Games, 2001).
You lead a squad of AI troops through a campaign, skirmishes and, later, online matches.

**Status:** early development. There is nothing to play yet. See the [implementation plan](docs/implementation-plan.md).

## Building

You need Go 1.27 or newer. On Linux you also need a C compiler and the X11, OpenGL and ALSA development files.

```bash
go run ./cmd/triumph
```

```bash
go run ./cmd/triumph-server
```

Before committing, run all checks and build every platform into `build/`:

```bash
./scripts/check.sh
```

## Licence

The code is licensed under the [GNU GPL, version 3](LICENSE). Assets from the original game are not covered by it; see
[CREDITS.md](CREDITS.md).
