import fcntl
import json
import os
import pty
import re
import struct
import subprocess
import tempfile
import termios
import threading
import time
import unittest
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import terminal as terminal_support
from screen import Screen

ROOT = terminal_support.ROOT


class Daemon(ThreadingHTTPServer):
    def __init__(self, home):
        super().__init__(("127.0.0.1", 0), Handler)
        self.version = "v2"
        self.requests = []
        now = datetime.now(timezone.utc)
        chat = lambda id, title, days, completed=False: {"id": id, "title": title, "completed": completed, "lastMessageAt": (now - timedelta(days=days)).isoformat()}
        self.projects = [
            {"id": "one", "name": "Solomon", "pinnedChats": ["pinned"], "chats": [chat("pinned", "Pinned chat", 2), chat("busy", "Rework sidebar", 0), chat("idle", "Fix the CI", 1), chat("old", "Old chat", 9, True), chat("older", "Older chat", 10, True), chat("oldest", "Oldest chat", 11, True)]},
            {"id": "two", "name": "Website", "chats": [chat("site", "Site chat", 12, True)]},
        ]
        self.state = {"pid": 123, "url": f"http://127.0.0.1:{self.server_port}", "home": home, "started_at": now.isoformat()}
        path = Path(home) / "run" / "server"
        path.mkdir(parents=True)
        (path / "state.json").write_text(json.dumps(self.state))

    def sidebar(self):
        projects = []
        for project in self.projects:
            chats = [dict(chat, completed=chat["completed"] and self.version == "v2") for chat in project["chats"]]
            projects.append(dict(project, chats=chats, completedCount=sum(chat["completed"] for chat in chats)))
        return {"projects": projects, "sidebarVersion": self.version}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def reply(self, value, status=200):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        path = self.path.split("?")[0]
        if path == "/health":
            return self.reply({"ok": True, "server": self.server.state})
        if path == "/__solomon/projects":
            return self.reply(self.server.sidebar())
        if path == "/__solomon/active-agents":
            agents = [{"kind": "subagent", "id": str(index), "status": "running", "provider": name, "rootChatID": "busy"} for index, name in enumerate(("openai", "anthropic"))]
            return self.reply({"awaitingInput": [], "projects": [{"agents": [{"kind": "chat", "id": "busy", "status": "running", "children": agents}]}]})
        if path == "/__solomon/projects/two/chats/site":
            return self.reply({"id": "site", "status": "idle", "messages": [{"role": "user", "content": "saved website prompt"}]})
        self.reply({}, 404)

    def change(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.requests.append(body)
        if self.path == "/__solomon/gui-settings":
            self.server.version = body["advanced"]["sidebar_version"]
        if self.path.endswith("/chat-completion"):
            for project in self.server.projects:
                for chat in project["chats"]:
                    if chat["id"] == body["chatID"]:
                        chat["completed"] = body["completed"]
        self.reply({"project": {"id": "one", "path": str(ROOT)}} if self.path == "/__solomon/projects" else {})

    do_POST = do_PATCH = change


class SidebarTests(unittest.TestCase):
    def setUp(self):
        self.home = tempfile.TemporaryDirectory(prefix="solomon-sidebar-")
        self.addCleanup(self.home.cleanup)
        self.daemon = Daemon(self.home.name)
        threading.Thread(target=self.daemon.serve_forever, daemon=True).start()
        self.addCleanup(self.daemon.server_close)
        self.addCleanup(self.daemon.shutdown)

    def start(self, columns=120, rows=40):
        self.master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
        env = dict(os.environ, TERM="xterm-256color", COLORTERM="truecolor", SOLOMON_HOME=self.home.name, SOLOMON_TUI_CONFIG=str(Path(self.home.name) / "tui" / "interface.json"))
        self.process = subprocess.Popen([str(ROOT / "mission")], stdin=slave, stdout=slave, stderr=slave, env=env)
        os.close(slave)
        self.screen = Screen(columns, rows)
        self.addCleanup(self.stop, self.process, self.master)

    def stop(self, process, master):
        if process.poll() is None:
            process.kill()
            process.wait()
        try:
            os.close(master)
        except OSError:
            pass

    def quit(self):
        os.write(self.master, b"\x03")
        self.read(0.2)
        self.process.wait(timeout=3)

    def read(self, duration=0.1):
        self.screen.feed(terminal_support.TerminalTests.drain(self, self.master, duration))
        return self.screen.text()

    def until(self, *present, absent=()):
        end = time.monotonic() + 6
        while time.monotonic() < end:
            text = self.read()
            if all(value in text for value in present) and not any(value in text for value in absent):
                return text
        self.fail(f"expected {present} without {absent} in:\n{text}")

    def send(self, value):
        os.write(self.master, value)

    def click(self, label):
        for y, line in enumerate(self.screen.text().split("\n"), 1):
            if label in line:
                x = line.index(label) + 1
                self.send(f"\x1b[<0;{x};{y}M\x1b[<0;{x};{y}m".encode())
                return
        self.fail(f"{label} is not on screen")

    def test_versions_completion_and_persistence(self):
        self.start()
        self.until("new thread", absent=("PROJECTS",))
        self.send(b"/sidebar v2\r")
        text = self.until("PROJECTS", "Completed", "Old chat", "ⓄⒶ", "✓ Complete", "Ask Solomon")
        self.assertRegex(text, r"Completed +4 ")
        if os.environ.get("SOLOMON_TEST_SCREENS"):
            print(text)
        self.send(b"/sidebar v1\r")
        text = self.until("Show more", absent=("Completed", "✓ Complete"))
        self.assertNotIn("Oldest chat", text)
        if os.environ.get("SOLOMON_TEST_SCREENS"):
            print(text)
        self.click("Show more")
        self.until("Oldest chat", absent=("Show more",))
        self.send(b"/sidebar v3\r")
        self.until("Use /sidebar v1 for the classic list")
        self.send(b"/sidebar v2\r")
        self.until("Completed")
        self.send(b"\x02")
        self.until("c complete")
        self.send(b"\x1b[B" * 3 + b"c")
        self.until("Completed", absent=("Fix the CI           ",))
        end = time.monotonic() + 3
        while time.monotonic() < end and not re.search(r"Completed +5 ", self.read()):
            pass
        self.assertRegex(self.screen.text(), r"Completed +5 ")
        self.assertEqual(self.daemon.requests[-1], {"chatID": "idle", "completed": True})
        self.click("Site chat")
        self.until("saved website prompt", absent=("c complete",))
        self.assertFalse(list(Path(self.home.name).glob("tui/sessions/[0-9a-f]*.json")))
        self.quit()
        self.start()
        self.until("PROJECTS", "Completed")
        self.send(b"/sidebar\r")
        self.until("new thread", absent=("PROJECTS",))
        self.quit()

    def test_narrow_terminal_uses_the_whole_screen(self):
        self.start(60, 30)
        self.until("Ask Solomon")
        self.send(b"\x02")
        self.until("PROJECTS", "Pinned chat", absent=("Ask Solomon",))
        self.send(b"\x1b")
        self.until("Ask Solomon", absent=("PROJECTS",))
        self.quit()


if __name__ == "__main__":
    unittest.main()
