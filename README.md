# Treadmill Automation

Go TUI for an FTMS-compatible walking pad.

## Device

- Model: `URTM030`
- Current address: `12345678-1234-1234-1234-1234567890AB`
- Address is hardcoded in `main.go`

## Run

```bash
mise run run
```

Build a local binary:

```bash
mise run build-dev
./tread
```

## Behavior

- Connects to the hardcoded treadmill over BLE
- Requests FTMS control, subscribes to treadmill data, shows current speed
- Uses intensity levels `1..7`
- Changes speed on a timer
- May pause for one interval based on the configured pause chance

## Controls

- `Left` / `Right`: decrease or increase intensity
- `Up` / `Down`: increase or decrease change interval
- `q`: quit

## Speed Protocol

- FTMS service: `0x1826`
- Treadmill data: `0x2ACD`
- Control point: `0x2AD9`
- Request control: `00`
- Start or resume: `07`
- Pause: `08 02`
- Set speed: `02 [low] [high]`

Speed is encoded in `0.01 km/h` units, little-endian.
