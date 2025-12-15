# 🚶‍♂️ Treadmill Automation

## Goal

Automatically vary walking pad speed randomly within a fixed range to alter step cadence while walking.

## Quick Start

**Device:** URTM030
**Address:** `12345678-1234-1234-1234-1234567890AB`

**Commands:**
```bash
# Scan for devices
uv run python main.py

# Inspect device services
uv run python main.py inspect 12345678-1234-1234-1234-1234567890AB

# Monitor notifications
uv run python main.py monitor 12345678-1234-1234-1234-1234567890AB

# Interactive keyboard control (↑/↓ arrows, q to quit)
uv run python main.py control 12345678-1234-1234-1234-1234567890AB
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

**Speed Protocol Discovered:**

STATUS format: `05 [low_byte] [high_byte]`
- 16-bit little-endian speed value
- Formula: `speed_value = mph × 160`

**Tested Speeds:**
```
0.6 mph: 05 60 00  (0x0060 = 96)
0.8 mph: 05 80 00  (0x0080 = 128)
1.0 mph: 05 a0 00  (0x00a0 = 160)
1.2 mph: 05 c1 00  (0x00c1 = 193)
1.4 mph: 05 e1 00  (0x00e1 = 225)
1.6 mph: 05 01 01  (0x0101 = 257)
1.8 mph: 05 21 01  (0x0121 = 289)
```

**Working Range:** 0.6-1.4 mph (96-225 / 0x60-0xe1)


### 4. Automate Random Speed Changes

```python
import random
import asyncio

async def random_speed_loop(client, uuid, min_speed, max_speed):
    while True:
        speed = random.randint(min_speed, max_speed)
        await client.write_gatt_char(uuid, bytes([speed]))
        await asyncio.sleep(30)  # Change every 30s
```


## Next Steps

1. Run scanner to find walking pad's Bluetooth address
2. Inspect characteristics to find speed control UUID
3. Test writing values to control speed
4. Implement random speed variation loop
