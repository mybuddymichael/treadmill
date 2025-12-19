# 🚶‍♂️ Treadmill Automation

## Goal

Automatically vary walking pad speed randomly within a fixed range to alter step cadence while walking.

## Quick Start

**Device:** URTM030
**Address:** `12345678-1234-1234-1234-1234567890AB`

**Go CLI Commands:**
```bash
# Scan for devices
./tread

# Connect and handshake with device
./tread 12345678-1234-1234-1234-1234567890AB
```

**Python CLI Commands:**
```bash
# Scan for devices
uv run python main.py

# Inspect device services
uv run python main.py inspect 12345678-1234-1234-1234-1234567890AB

# Monitor notifications
uv run python main.py monitor 12345678-1234-1234-1234-1234567890AB

# Interactive keyboard control (↑/↓ arrows, q to quit)
uv run python main.py control 12345678-1234-1234-1234-1234567890AB

# Test characteristic writes (for debugging)
uv run python main.py test 12345678-1234-1234-1234-1234567890AB 00002ad9-0000-1000-8000-00805f9b34fb '02 a0 00'
```


## Approach

### 1. Connect & Inspect Bluetooth API

**Tools:**
- `blueutil` - Control Bluetooth from CLI (`brew install blueutil`)
- LightBlue app (Mac App Store) - Discover services/characteristics
- Python `bleak` library - Programmatic BLE interaction (`pip install bleak`)


### 2. Discover Device & Services

```python
import asyncio
from bleak import BleakScanner, BleakClient

# Scan for device
async def scan():
    devices = await BleakScanner.discover()
    for d in devices:
        print(f"{d.name}: {d.address}")

# Inspect services/characteristics
async def inspect(address):
    async with BleakClient(address) as client:
        for service in client.services:
            print(f"\n[Service] {service.uuid}")
            for char in service.characteristics:
                print(f"  - {char.uuid} (props: {char.properties})")

asyncio.run(scan())
```


### 3. Reverse Engineer Speed Control ✅

**Device:** URTM030 (12345678-1234-1234-1234-1234567890AB)

**FTMS Characteristics:**
- `0x2ACD` - Treadmill Data (notify)
- `0x2ADA` - Fitness Machine Status (notify)
- `0x2AD9` - Fitness Machine Control Point (write)

**Control Protocol (Standard FTMS):**

1. Request Control: `00`
2. Set Speed: `02 [low_byte] [high_byte]`
   - Opcode `0x02` = Set Target Speed
   - Speed in 0.01 km/h units (little-endian)
   - Formula: `value = int(mph × 1.60934 × 100)`

**Tested Speeds:**
```
0.6 mph: 02 60 00  (0x0060 = 96 = 0.96 km/h)
0.8 mph: 02 81 00  (0x0081 = 129 = 1.29 km/h)
1.0 mph: 02 a0 00  (0x00A0 = 160 = 1.60 km/h)
1.2 mph: 02 c1 00  (0x00C1 = 193 = 1.93 km/h)
1.4 mph: 02 e1 00  (0x00E1 = 225 = 2.25 km/h)
```

**STATUS Notifications:**
Device reports current speed as `05 [low] [high]` (observe-only, not for writing)

**Working Range:** 0.6-1.4 mph


### 4. Speed Distribution Strategy (Markov Chain)

Goal: Median speed 0.6 mph with distribution:
- 60% time at 0.6 mph (low)
- 30% time at 0.8 mph (medium)
- 10% time at 1.0 mph (high)

Constraint: Max ±0.2 mph change, every 3 minutes.

**Solution: Use a Markov chain with state-dependent transition probabilities.**

From each state, calculate reachable states and renormalize the desired distribution to them:

| Current State | Reachable | Transition Probabilities |
|---|---|---|
| **0.6 mph** | 0.6, 0.8 | 66.7% → 0.6, 33.3% → 0.8 |
| **0.8 mph** | 0.6, 0.8, 1.0 | 60% → 0.6, 30% → 0.8, 10% → 1.0 |
| **1.0 mph** | 0.8, 1.0 | 75% → 0.8, 25% → 1.0 |

*Calculation:* From 0.6, reachable distribution is {60%, 30%}. Normalize: 60/(60+30) = 66.7%, 30/(60+30) = 33.3%.


## Next Steps

1. ~~Run scanner to find walking pad's Bluetooth address~~ ✅
2. ~~Inspect characteristics to find speed control UUID~~ ✅
3. ~~Test writing values to control speed~~ ✅
4. Implement random speed variation loop
