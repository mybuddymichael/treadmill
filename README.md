# 🚶‍♂️ Treadmill Automation

## Goal

Automatically vary walking pad speed randomly within a fixed range to alter step cadence while walking.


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


### 3. Reverse Engineer Speed Control

- Look for **writable characteristics** (likely speed control)
- Monitor **notifications** while using treadmill's app/remote
- Test sending different byte values to writable UUIDs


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
