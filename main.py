import asyncio
import sys
import time
from datetime import datetime
from bleak import BleakScanner, BleakClient
from bleak.backends._manufacturers import MANUFACTURERS
from bleak.uuids import normalize_uuid_16
from pynput.keyboard import Key, Listener

# Bluetooth SIG standard service UUIDs (16-bit)
FTMS_UUID = normalize_uuid_16(0x1826)  # Fitness Machine Service
DEVICE_INFO_UUID = normalize_uuid_16(0x180A)  # Device Information
HEART_RATE_UUID = normalize_uuid_16(0x180D)  # Heart Rate

# FTMS Characteristic UUIDs (16-bit)
TREADMILL_DATA_UUID = normalize_uuid_16(0x2ACD)  # Treadmill Data (notify)
TREADMILL_STATUS_UUID = normalize_uuid_16(0x2ADA)  # Fitness Machine Status (notify)
TREADMILL_CONTROL_UUID = normalize_uuid_16(0x2AD9)  # Fitness Machine Control Point (write)


def mph_to_bytes(mph: float) -> bytes:
    """Convert mph to FTMS Set Target Speed command.

    FTMS Protocol:
    - Opcode 0x02 = Set Target Speed
    - Speed in 0.01 km/h units (little-endian)
    """
    kmh = mph * 1.60934  # Convert mph to km/h
    value = int(kmh * 100)  # Convert to 0.01 km/h units
    low = value & 0xFF
    high = (value >> 8) & 0xFF
    return bytes([0x02, low, high])


def validate_speed(mph: float) -> float:
    """Clamp speed to safe 0.6-1.4 mph range."""
    return max(0.6, min(1.4, round(mph, 1)))


def format_rssi(rssi):
    """Convert RSSI to visual indicator."""
    if rssi > -60:
        return f"{rssi} dBm [Strong]"
    elif rssi > -80:
        return f"{rssi} dBm [Medium]"
    else:
        return f"{rssi} dBm [Weak]"


def format_manufacturer_data(manufacturer_data):
    """Decode manufacturer data using official Bluetooth SIG assignments."""
    if not manufacturer_data:
        return "None"

    lines = []
    for mfg_id, data in manufacturer_data.items():
        name = MANUFACTURERS.get(mfg_id, f"Unknown")
        hex_data = data.hex()
        if name == "Unknown":
            lines.append(f"0x{mfg_id:04X}: {hex_data}")
        else:
            lines.append(f"{name} (0x{mfg_id:04X}): {hex_data}")
    return "\n  ".join(lines)


def format_service_uuids(service_uuids):
    """Format service UUIDs and highlight fitness services."""
    if not service_uuids:
        return "None"

    lines = []
    for uuid in service_uuids:
        uuid_lower = uuid.lower()
        if uuid_lower == FTMS_UUID:
            lines.append(f"{uuid} (Fitness Machine) ← LIKELY TREADMILL!")
        elif uuid_lower == DEVICE_INFO_UUID:
            lines.append(f"{uuid} (Device Information)")
        elif uuid_lower == HEART_RATE_UUID:
            lines.append(f"{uuid} (Heart Rate)")
        else:
            lines.append(uuid)
    return "\n  ".join(lines)


async def scan():
    """Scan for BLE devices with detailed advertisement data."""
    print("Scanning for BLE devices...\n")

    devices = await BleakScanner.discover(return_adv=True)

    # Sort by RSSI (strongest first)
    # devices is dict[str, tuple[BLEDevice, AdvertisementData]]
    sorted_devices = sorted(devices.values(), key=lambda x: x[1].rssi, reverse=True)

    if not sorted_devices:
        print("No devices found.")
        return

    for idx, (device, adv_data) in enumerate(sorted_devices, 1):
        print(f"=== Device {idx} ===")
        print(f"Name: {device.name or 'Unknown'}")
        print(f"Address: {device.address}")
        print(f"RSSI: {format_rssi(adv_data.rssi)}")

        if adv_data.local_name and adv_data.local_name != device.name:
            print(f"Local Name: {adv_data.local_name}")

        print(f"Services:\n  {format_service_uuids(adv_data.service_uuids)}")
        print(f"Manufacturer:\n  {format_manufacturer_data(adv_data.manufacturer_data)}")

        if adv_data.tx_power is not None:
            print(f"TX Power: {adv_data.tx_power} dBm")

        print()


async def inspect_device(address):
    """Inspect a specific device's services and characteristics."""
    print(f"Connecting to {address}...\n")

    try:
        async with BleakClient(address) as client:
            print(f"Connected: {client.is_connected}\n")

            for service in client.services:
                print(f"[Service] {service.uuid}")
                if service.description != "Unknown":
                    print(f"  Description: {service.description}")

                for char in service.characteristics:
                    props = ", ".join(char.properties)
                    print(f"  [Char] {char.uuid}")
                    if char.description != "Unknown":
                        print(f"    Description: {char.description}")
                    print(f"    Properties: {props}")
                    if "write" in char.properties or "write-without-response" in char.properties:
                        print(f"    ⚠️  WRITABLE - can test this!")

                print()

    except Exception as e:
        print(f"Error: {e}")


async def monitor_device(address):
    """Monitor FTMS notifications from treadmill."""
    print(f"Connecting to {address}...\n")

    # Track notification counts
    notification_counts = {}

    def notification_handler(sender, data):
        """Handle notifications with formatted output."""
        timestamp = datetime.now().strftime("%H:%M:%S.%f")[:-3]
        hex_bytes = " ".join(f"{b:02x}" for b in data)

        # Identify characteristic
        char_uuid = sender.uuid.lower()
        if char_uuid == TREADMILL_DATA_UUID:
            char_name = "TREADMILL_DATA"
        elif char_uuid == TREADMILL_STATUS_UUID:
            char_name = "STATUS"
        else:
            char_name = char_uuid

        # Track count
        if char_uuid not in notification_counts:
            notification_counts[char_uuid] = 0
        notification_counts[char_uuid] += 1

        print(f"[{timestamp}] {char_name} | {hex_bytes}")

    try:
        async with BleakClient(address) as client:
            print(f"Connected: {client.is_connected}\n")

            # Find FTMS service
            ftms_service = None
            for service in client.services:
                if service.uuid.lower() == FTMS_UUID:
                    ftms_service = service
                    break

            if not ftms_service:
                print("ERROR: FTMS service not found!")
                return

            # Start notifications on FTMS characteristics
            chars_to_monitor = [TREADMILL_DATA_UUID, TREADMILL_STATUS_UUID]
            monitored = []

            for char_uuid in chars_to_monitor:
                try:
                    char = None
                    for c in ftms_service.characteristics:
                        if c.uuid.lower() == char_uuid:
                            char = c
                            break

                    if char and "notify" in char.properties:
                        await client.start_notify(char, notification_handler)
                        print(f"✓ Monitoring {char_uuid}")
                        monitored.append(char)
                    elif char:
                        print(f"✗ {char_uuid} does not support notifications")
                    else:
                        print(f"✗ {char_uuid} not found")
                except Exception as e:
                    print(f"✗ Could not monitor {char_uuid}: {e}")

            if not monitored:
                print("\nNo characteristics to monitor!")
                return

            print("\n=== MONITORING ACTIVE ===")
            print("Use treadmill controls/app to generate notifications")
            print("Press Ctrl+C to stop\n")

            try:
                # Keep connection alive
                while True:
                    await asyncio.sleep(1)
            except KeyboardInterrupt:
                print("\n\n=== MONITORING STOPPED ===")
                print("Notification counts:")
                for uuid, count in notification_counts.items():
                    print(f"  {uuid}: {count}")

    except Exception as e:
        print(f"Error: {e}")


async def test_device(address, char_uuid, test_bytes_hex):
    """Test writing to a specific characteristic."""
    print(f"Connecting to {address}...\n")

    # Parse hex bytes
    try:
        test_bytes = bytes.fromhex(test_bytes_hex.replace(" ", ""))
        hex_str = " ".join(f"{b:02x}" for b in test_bytes)
        print(f"Will write: {hex_str} to {char_uuid}\n")
    except ValueError as e:
        print(f"Error parsing hex bytes: {e}")
        return

    def notification_handler(sender, data):
        """Handle notifications with formatted output."""
        timestamp = datetime.now().strftime("%H:%M:%S.%f")[:-3]
        hex_bytes = " ".join(f"{b:02x}" for b in data)
        char_uuid_lower = sender.uuid.lower()
        print(f"[{timestamp}] ← {sender.uuid}: {hex_bytes}")

    try:
        async with BleakClient(address) as client:
            print(f"Connected: {client.is_connected}\n")

            # Start all available notifications
            print("Starting notifications on all characteristics...\n")
            for service in client.services:
                for char in service.characteristics:
                    if "notify" in char.properties:
                        try:
                            await client.start_notify(char, notification_handler)
                            print(f"✓ Monitoring {char.uuid}")
                        except Exception as e:
                            print(f"✗ Could not monitor {char.uuid}: {e}")

            print(f"\n--- Baseline (waiting 2s) ---\n")
            await asyncio.sleep(2)

            # Attempt write
            print(f"\n--- Writing {hex_str} to {char_uuid} ---\n")
            try:
                await client.write_gatt_char(char_uuid, test_bytes, response=True)
                print(f"✓ Write SUCCESS\n")
            except Exception as e:
                print(f"✗ Write FAILED: {e}\n")
                import traceback
                traceback.print_exc()

            print(f"\n--- Post-write (waiting 5s for response) ---\n")
            await asyncio.sleep(5)

            print("\nTest complete. Press Ctrl+C to exit.\n")
            await asyncio.sleep(30)

    except Exception as e:
        print(f"Error: {e}")


async def control_device(address):
    """Interactive keyboard control for treadmill speed."""
    print(f"Connecting to {address}...\n")

    current_speed = 0.6

    def notification_handler(sender, data):
        """Handle notifications with formatted output."""
        timestamp = datetime.now().strftime("%H:%M:%S.%f")[:-3]
        hex_bytes = " ".join(f"{b:02x}" for b in data)

        char_uuid = sender.uuid.lower()
        if char_uuid == TREADMILL_DATA_UUID:
            char_name = "DATA"
        elif char_uuid == TREADMILL_STATUS_UUID:
            char_name = "STATUS"
        else:
            char_name = char_uuid

        print(f"[{timestamp}] ← {char_name}: {hex_bytes}")

    async def send_speed(client, mph):
        """Write speed to treadmill."""
        mph = validate_speed(mph)
        cmd = mph_to_bytes(mph)
        hex_str = " ".join(f"{b:02x}" for b in cmd)
        try:
            await client.write_gatt_char(TREADMILL_CONTROL_UUID, cmd, response=True)
            print(f"→ Write SUCCESS: {mph:.1f} mph (bytes: {hex_str}) to {TREADMILL_CONTROL_UUID}")
        except Exception as e:
            print(f"✗ Write FAILED: {e}")
            import traceback
            traceback.print_exc()

    try:
        async with BleakClient(address) as client:
            print(f"Connected: {client.is_connected}\n")

            # Start notifications
            await client.start_notify(TREADMILL_DATA_UUID, notification_handler)
            await client.start_notify(TREADMILL_STATUS_UUID, notification_handler)
            print("Monitoring: 0x2ACD (data), 0x2ADA (status)\n")

            # Request control (FTMS opcode 0x00)
            print("Requesting FTMS control...")
            await client.write_gatt_char(TREADMILL_CONTROL_UUID, bytes([0x00]))
            await asyncio.sleep(0.2)  # Brief delay for control grant
            print("✓ Control granted\n")

            # Send initial speed
            await send_speed(client, current_speed)
            print("\nControls: ↑ faster, ↓ slower, q quit")
            print(f"Current: {current_speed:.1f} mph\n")

            # Keyboard control loop
            loop = asyncio.get_event_loop()
            should_exit = False
            last_command_time = 0
            MIN_COMMAND_INTERVAL = 0.2

            def on_up():
                nonlocal current_speed, last_command_time
                now = time.time()
                if now - last_command_time < MIN_COMMAND_INTERVAL:
                    return
                last_command_time = now
                current_speed = validate_speed(current_speed + 0.2)
                asyncio.run_coroutine_threadsafe(send_speed(client, current_speed), loop)
                print(f"Current: {current_speed:.1f} mph\n")

            def on_down():
                nonlocal current_speed, last_command_time
                now = time.time()
                if now - last_command_time < MIN_COMMAND_INTERVAL:
                    return
                last_command_time = now
                current_speed = validate_speed(current_speed - 0.2)
                asyncio.run_coroutine_threadsafe(send_speed(client, current_speed), loop)
                print(f"Current: {current_speed:.1f} mph\n")

            def on_quit():
                nonlocal should_exit
                should_exit = True
                print("\nExiting...")

            def on_press(key):
                """Dispatch keyboard events to handlers."""
                try:
                    if key == Key.up:
                        on_up()
                    elif key == Key.down:
                        on_down()
                    elif hasattr(key, 'char') and key.char == 'q':
                        on_quit()
                except AttributeError:
                    pass

            listener = Listener(on_press=on_press)
            listener.start()

            # Keep connection alive
            try:
                while not should_exit:
                    await asyncio.sleep(0.1)
            except KeyboardInterrupt:
                print("\nStopping...")
            finally:
                print("Returning to minimum speed...")
                await send_speed(client, 0.6)

    except Exception as e:
        print(f"Error: {e}")
    finally:
        listener.stop()


async def main():
    """Main entry point."""
    if len(sys.argv) > 1:
        if sys.argv[1] == "inspect":
            if len(sys.argv) < 3:
                print("Usage: python main.py inspect <ADDRESS>")
                sys.exit(1)
            await inspect_device(sys.argv[2])
        elif sys.argv[1] == "monitor":
            if len(sys.argv) < 3:
                print("Usage: python main.py monitor <ADDRESS>")
                sys.exit(1)
            await monitor_device(sys.argv[2])
        elif sys.argv[1] == "control":
            if len(sys.argv) < 3:
                print("Usage: python main.py control <ADDRESS>")
                sys.exit(1)
            await control_device(sys.argv[2])
        elif sys.argv[1] == "test":
            if len(sys.argv) < 5:
                print("Usage: python main.py test <ADDRESS> <CHAR_UUID> <HEX_BYTES>")
                print("Example: python main.py test F96CA... 00002ad9-0000-1000-8000-00805f9b34fb '05 80 00'")
                sys.exit(1)
            await test_device(sys.argv[2], sys.argv[3], sys.argv[4])
        else:
            print("Usage: python main.py [scan|inspect <ADDRESS>|monitor <ADDRESS>|control <ADDRESS>|test <ADDRESS> <CHAR_UUID> <HEX_BYTES>]")
            sys.exit(1)
    else:
        await scan()


if __name__ == "__main__":
    asyncio.run(main())
