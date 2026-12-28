"""Exercise the actual StatusNotifierItem and D-Bus menu without a panel."""

import os
import pathlib
import subprocess as sp
import time

import dbus

if not pathlib.Path("/run/ancale-test").is_file():
    raise SystemExit("Use e2e/run.sh")
out = pathlib.Path(os.environ["OUT"])
app = sp.Popen(["/run/ancale", "--hide-window"])
bus = dbus.SessionBus()
time.sleep(3)
name = next(n for n in bus.list_names() if n.startswith("org.kde.StatusNotifierItem-"))
menu = dbus.Interface(bus.get_object(name, "/MenuBar"), "com.canonical.dbusmenu")


def items():
    _, root = menu.GetLayout(0, -1, ["label"])
    return {
        str(fields["label"]): int(item_id)
        for item_id, fields, _ in root[2]
        if "label" in fields
    }


def press(label):
    menu.Event(items()[label], "clicked", dbus.Int32(0, variant_level=1), 0)
    time.sleep(0.6)


def visible():
    return (
        sp.run(
            ["xdotool", "search", "--onlyvisible", "--name", "^Ancale$"],
            check=False,
            stdout=sp.DEVNULL,
        ).returncode
        == 0
    )


print("Tray", items(), flush=True)
assert not visible()
press("Show")
assert visible()
assert "Disconnect" in items()
if "Disconnect" in items():
    press("Disconnect")
    for _ in range(40):
        if "Connect" in items():
            break
        time.sleep(0.2)
    print("After disconnect", items(), flush=True)
    press("Connect")
    for _ in range(65):
        if "Enable exit node" in items():
            break
        time.sleep(0.2)
    print("After reconnect", items(), flush=True)
    assert "Disconnect" in items()
sp.run(["import", "-window", "root", out / "tray-activation.png"], check=True)
press("Quit")
assert app.wait(timeout=6) == 0
print("PASS: D-Bus tray", flush=True)
