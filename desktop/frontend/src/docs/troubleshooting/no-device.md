# No Device Found

If Nepsis shows "No device connected" even though a device is plugged in:

## Check USB debugging

1. On the device go to **Settings → About phone**
2. Tap **Build number** 7 times to enable Developer options
3. Go to **Settings → Developer options**
4. Enable **USB debugging**

## Check the USB prompt

When you connect the device, Android shows a prompt asking whether to trust this computer. Tap **Allow**.

## Check whether the phone locks the USB port

Some Android versions, GrapheneOS among them, switch the USB port to charging-only while the phone is locked. The phone then appears in Nepsis while you are using it and vanishes as soon as the screen turns off, often partway through a step.

Keep the phone unlocked and awake, or allow USB connections while locked under **Settings → Security**.

## Try a different cable

Some USB cables only carry power and do not support data. Use a cable that came with the device or a known-good data cable.

## Restart ADB

Unplug the device, wait 5 seconds, plug it back in. Nepsis will reconnect automatically.
