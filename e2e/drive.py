import http.client
import json
import os
import pathlib
import socket
import subprocess as sp
import time

out = pathlib.Path(os.environ["OUT"])
if not pathlib.Path("/run/ancale-test").is_file() or os.geteuid() != 0:
    raise SystemExit("Use e2e/run.sh to start the test container.")


class Local(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(25)
        self.sock.connect("/run/" + self.node + "/tailscaled.sock")


def api(node, path="status", data=None, method=None):
    c = Local("local-tailscaled.sock")
    c.node = node
    c.request(
        method or ("POST" if data else "GET"),
        "/localapi/v0/" + path,
        json.dumps(data) if data else None,
    )
    r = c.getresponse()
    b = r.read()
    assert r.status // 100 == 2, (path, r.status)
    return json.loads(b) if b else None


def wait(check):
    for i in range(90):
        if check():
            return
        time.sleep(0.2)
    snap("failure") if "snap" in globals() else None
    raise RuntimeError("condition timed out")


for node in ["tailscale", "peer"]:
    api(
        node,
        "start",
        {
            "AuthKey": json.loads(pathlib.Path("/run/key").read_text())["key"],
            "UpdatePrefs": {
                "ControlURL": "http://127.0.0.1:8080",
                "Hostname": node,
                "WantRunning": True,
                "CorpDNS": False,
            },
        },
    )
    api(node, "login-interactive", method="POST")
for node in ["tailscale", "peer"]:
    wait(lambda node=node: api(node)["BackendState"] == "Running")
    print(node, api(node)["BackendState"], api(node)["TailscaleIPs"], flush=True)
wait(lambda: api("tailscale")["Peer"])


def snap(name):
    time.sleep(0.45)
    sp.run(["import", "-window", "root", out / (name + ".png")], check=True)


sp.run(["python3", "e2e/tray.py"], check=True, timeout=40)
wait(lambda: api("tailscale")["BackendState"] == "Running")
app = sp.Popen(["/run/ancale"])
time.sleep(3)
snap("main")
assert app.poll() is None


def x(*args):
    sp.run(["xdotool", *map(str, args)], check=True)


def click(xpos, ypos):
    x("mousemove", 130 + xpos, 70 + ypos, "click", 1)
    time.sleep(0.45)


def prefs():
    return api("tailscale", "prefs")


def routes():
    return sorted(prefs().get("AdvertiseRoutes") or [])


x("mousemove", 300, 218)
x(
    "windowfocus",
    sp.check_output(["xdotool", "getmouselocation", "--shell"])
    .decode()
    .split("WINDOW=")[1]
    .strip(),
)
click(875, 435)
wait(lambda: len(routes()) == 2)
time.sleep(1)
x("mousemove", 666, 578, "click", "--repeat", 6, "--delay", 60, 5)
time.sleep(0.5)
click(480, 571)
snap("focused")
x("search", "--onlyvisible", "--name", "^Ancale$", "windowfocus", "--sync")
x("getwindowfocus", "getwindowname")
x(
    "key",
    "--delay",
    60,
    "1",
    "9",
    "2",
    "period",
    "1",
    "6",
    "8",
    "period",
    "4",
    "5",
    "period",
    "0",
    "slash",
    "2",
    "4",
)
snap("typed")
click(822, 571)
snap("routes")
wait(lambda: routes() == ["0.0.0.0/0", "192.168.45.0/24", "::/0"])
print("Dual-stack exit + subnet:", routes(), flush=True)
x("mousemove", 666, 578, "click", "--repeat", 8, "--delay", 60, 4)
time.sleep(0.5)
click(875, 435)
wait(lambda: routes() == ["192.168.45.0/24"])
click(875, 577)
wait(lambda: prefs()["RouteAll"])
x("key", "ctrl+f")
x("type", "pee 100.64")
snap("search")
click(115, 285)
snap("peer")
click(226, 75)
wait(lambda: api("tailscale")["BackendState"] == "Stopped")
snap("disconnected")
click(226, 75)
wait(lambda: api("tailscale")["BackendState"] == "Running")
time.sleep(1)
snap("reconnected")
print("PASS: connection and routes", flush=True)
import hashlib

sample = pathlib.Path("/run/sample")
(sample / "nested").mkdir(parents=True)
payload = os.urandom(65120)
(sample / "nested" / "data.bin").write_bytes(payload)
pathlib.Path("/run/direct.bin").write_bytes(payload)
sp.run(["/run/ancale", "/run/sample", "/run/direct.bin"], check=True, timeout=6)
snap("targets")
click(400, 125)
time.sleep(2)
snap("sent")


def inbox():
    return sorted(f["Name"] for f in (api("peer", "files/") or []))


print("Checking Taildrop", flush=True)
wait(lambda: inbox() == ["direct.bin", "sample.tar.zst"])
for name in inbox():
    c = Local("local-tailscaled.sock")
    c.node = "peer"
    c.request("GET", "/localapi/v0/files/" + name)
    data = c.getresponse().read()
    if name.endswith(".zst"):
        data = sp.check_output(["tar", "--zstd", "-xOf", "-"], input=data)
    assert data == payload
    print("PASS", name, hashlib.sha256(data).hexdigest(), flush=True)
snap("transferred")
click(115, 125)
x("mousemove", 666, 578, "click", "--repeat", 12, "--delay", 60, 5)
time.sleep(0.7)
snap("scrolled")
click(390, 668)
time.sleep(4)
x("mousemove", 666, 578, "click", "--repeat", 12, "--delay", 60, 5)
snap("network")
click(115, 690)
snap("settings")
click(875, 267)
time.sleep(0.5)
x("key", "ctrl+q")
app.wait(timeout=5)
config = pathlib.Path("/run/config/ancale/preferences.json")
settings = json.loads(config.read_text()) if config.exists() else {}
assert not settings["Offline"]
dest = pathlib.Path("/run/arrival")
dest.mkdir()
(dest / "original.bin").write_bytes(b"keep")
settings.update(Folder=str(dest), AutoSave=True)
config.write_text(json.dumps(settings))
app = sp.Popen(["/run/ancale"])
time.sleep(2)
target = api("tailscale")["Self"]["ID"]
c = Local("local-tailscaled.sock")
c.node = "peer"
c.request("PUT", "/localapi/v0/file-put/" + target + "/original.bin", payload)
assert c.getresponse().status == 200
wait(lambda: (dest / "original (1).bin").exists())
wait(lambda: not api("tailscale", "files/"))
assert (dest / "original.bin").read_bytes() == b"keep"
assert (dest / "original (1).bin").read_bytes() == payload
print("PASS: incoming collision, digest, acknowledgement", flush=True)
snap("received")
api(
    "peer",
    "prefs",
    {"AdvertiseRoutesSet": True, "AdvertiseRoutes": ["0.0.0.0/0", "::/0"]},
    "PATCH",
)
nodeid = api("peer")["Self"]["NodeID"]
sp.run(
    [
        "headscale",
        "-c",
        "e2e/headscale.yaml",
        "nodes",
        "approve-routes",
        "--identifier",
        str(nodeid),
        "--routes",
        "0.0.0.0/0,::/0",
    ],
    check=True,
)
wait(lambda: any(p["ExitNodeOption"] for p in api("tailscale")["Peer"].values()))
time.sleep(2)
click(115, 285)
snap("available-exit")
click(875, 337)
snap("using-exit")
wait(lambda: prefs().get("ExitNodeID") == api("peer")["Self"]["ID"])
click(875, 337)
wait(lambda: not prefs().get("ExitNodeID"))
click(115, 125)
click(875, 337)
wait(lambda: prefs().get("ExitNodeID") == api("peer")["Self"]["ID"])
snap("restored-exit")
print("PASS: select, disable and restore exit node", flush=True)

# Enable Tailscale SSH on peer, verify peer SSH card, SSH connect dialog,
# Ghostty-backed terminal window, and saved SSH user/TERM settings.
api("peer", "prefs", {"RunSSHSet": True, "RunSSH": True}, "PATCH")
wait(lambda: any(p.get("sshHostKeys") for p in api("tailscale")["Peer"].values()))
time.sleep(2)
click(115, 285)
snap("peer-ssh")
click(740, 45)
time.sleep(0.6)
snap("ssh-dialog")
x("key", "Return")
time.sleep(2.5)
snap("ssh-terminal")
if pathlib.Path("/build/ancale.deb").exists():
    maps = pathlib.Path(f"/proc/{app.pid}/maps").read_text()
    libraries = {line.split()[-1] for line in maps.splitlines() if "libghostty-vt" in line}
    (out / "terminal-library.txt").write_text("\n".join(sorted(libraries)) + "\n")
    assert libraries == {"/usr/lib/ancale/libghostty-vt.so"}, libraries
term_wins = (
    sp.run(
        ["xdotool", "search", "--onlyvisible", "--name", "peer"],
        check=False,
        capture_output=True,
        text=True,
    )
    .stdout.strip()
    .splitlines()
)
assert term_wins, "SSH Terminal window did not open"
x("windowfocus", "--sync", term_wins[-1])
x("key", "ctrl+shift+t")
time.sleep(0.8)
snap("ssh-terminal-tabs")
x("key", "ctrl+shift+w")
time.sleep(0.5)
x("key", "ctrl+shift+w")
time.sleep(0.8)
saved_ssh = json.loads(config.read_text())
assert saved_ssh.get("SSHUsers"), f"expected saved SSHUsers, got {saved_ssh}"
assert saved_ssh.get("TerminalTerm") == "xterm-256color"
print("PASS: Tailscale SSH peer UI, connect dialog, and Ghostty terminal", flush=True)
x("search", "--onlyvisible", "--name", "^Ancale$", "windowfocus", "--sync")
os.kill(int(pathlib.Path("/run/tailscale.pid").read_text()), 15)
time.sleep(5)
snap("daemon-down")
daemon = sp.Popen(
    [
        "tailscaled",
        "--tun=userspace-networking",
        "--socket=/run/tailscale/tailscaled.sock",
        "--statedir=/run/tailscale",
        "--state=/run/tailscale/ts.state",
        "--port=0",
    ],
    stdout=sp.DEVNULL,
    stderr=sp.DEVNULL,
)
time.sleep(2)
wait(lambda: api("tailscale")["BackendState"] == "Running")
time.sleep(3)
snap("daemon-back")
assert app.poll() is None
print("PASS: daemon restart", flush=True)
first = api("tailscale", "profiles/current")["ID"]
api("tailscale", "profiles/", method="PUT")
api(
    "tailscale",
    "start",
    {
        "AuthKey": json.loads(pathlib.Path("/run/key2").read_text())["key"],
        "UpdatePrefs": {
            "ControlURL": "http://127.0.0.1:8080",
            "Hostname": "other",
            "WantRunning": True,
            "CorpDNS": False,
        },
    },
)
api("tailscale", "login-interactive", method="POST")
wait(lambda: api("tailscale")["BackendState"] == "Running")
assert api("tailscale", "profiles/current")["ID"] != first
assert len(api("tailscale", "profiles/")) == 2
time.sleep(4)
click(115, 640)
snap("accounts")
click(115, 547)
snap("switched")
wait(lambda: api("tailscale", "profiles/current")["ID"] == first)
wait(lambda: api("tailscale")["BackendState"] == "Running")
time.sleep(2)
snap("original")
print("PASS: switch back to first account", flush=True)

# Ensure file arguments also reach a hidden instance via a second launch.
x("search", "--onlyvisible", "--name", "^Ancale$", "windowfocus", "--sync")
x("key", "ctrl+q")
app.wait(timeout=5)
os.environ["LANGUAGE"] = "zh_CN"
os.environ["MYGO_LOCALE"] = "zh-Hans"
app = sp.Popen(["/run/ancale", "--hide-window"])
time.sleep(3)
snap("hidden")


def visible():
    return (
        sp.run(
            ["xdotool", "search", "--onlyvisible", "--name", "^Ancale$"],
            check=False,
            stdout=sp.DEVNULL,
        ).returncode
        == 0
    )


assert not visible()
sp.run(["/run/ancale"], check=True, timeout=6)
wait(visible)
snap("chinese")
assert app.poll() is None
print("PASS: hidden launch, second activation", flush=True)
