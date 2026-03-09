# Treadmill Automation

Walking pads are great, but they're monotonous. This program lets me randomly vary the speed of my bluetooth-connected walking treadmill. (I use a UREVO Strol 2E.)

## My device

- Model: `URTM030`
- Bluetooth address: stored locally in `.env` as `TREADMILL_ADDRESS`

## Run the program

Create a local config file first:

```bash
cp .env.example .env
```

Then set `TREADMILL_ADDRESS` in `.env`.

```bash
mise run run
```

Build a local binary:

```bash
mise run build-dev
./tread
```

## What it does

- Connects to the configured treadmill address over bluetooth
- Requests FTMS control, subscribes to treadmill data, shows current speed
- Uses intensity levels `1..7`
- Changes speed on a timer
- May pause for one interval based on the configured pause chance

## Controls

- `Left` / `Right`: decrease or increase intensity
- `Up` / `Down`: increase or decrease change interval
- `q`: quit

## Speed protocol

- FTMS service: `0x1826`
- Treadmill data: `0x2ACD`
- Control point: `0x2AD9`
- Request control: `00`
- Start or resume: `07`
- Pause: `08 02`
- Set speed: `02 [low] [high]`

Speed is encoded in `0.01 km/h` units, little-endian.
