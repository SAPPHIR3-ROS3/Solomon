import json
import os
import termios
import time
import unittest
from pathlib import Path

import sidebar as sidebar_support

SECRET = "hunter2-swordfish"
REQUEST = {"id": "one", "label": "Password for root@server", "reason": "Restart nginx"}


class Handler(sidebar_support.Handler):
    def do_GET(self):
        if not self.path.startswith("/__solomon/secret-requests?"):
            return super().do_GET()
        self.server.authorized.append(self.headers.get("Authorization"))
        self.reply(self.server.pending if "chat=site" in self.path else [])

    def do_POST(self):
        if not self.path.startswith("/__solomon/secret-requests?"):
            return self.change()
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.answers.append(body)
        if self.server.refusals:
            return self.reply({"error": self.server.refusals.pop()}, 400)
        self.server.pending = []
        self.reply({})


class SecretTests(sidebar_support.SidebarTests):
    test_versions_completion_and_persistence = None
    test_narrow_terminal_uses_the_whole_screen = None

    def setUp(self):
        super().setUp()
        self.daemon.RequestHandlerClass = Handler
        self.daemon.pending, self.daemon.answers, self.daemon.refusals, self.daemon.authorized = [], [], [], []
        (Path(self.home.name) / "run" / "server" / "web-approval-token").write_text("test-token")
        self.output = b""
        self.start()
        self.until("new thread")
        self.send(b"/sidebar v2\r")
        self.until("Completed", "Site chat")
        self.click("Site chat")
        self.until("saved website prompt")

    def read(self, duration=0.1):
        data = sidebar_support.terminal_support.TerminalTests.drain(self, self.master, duration)
        self.output += data
        self.screen.feed(data)
        return self.screen.text()

    def mode(self):
        flags = termios.tcgetattr(self.master)[3]
        return bool(flags & termios.ICANON), bool(flags & termios.ECHO)

    def ask(self):
        self.daemon.pending = [REQUEST]
        self.until("Secret request", "Restart nginx", "Password for root@server", "Type the secret")

    def type_secret(self):
        self.send(b"\x1b[B")
        self.until("› Type the secret")
        self.send(b"\r")
        self.until("Type it now and press Enter")
        self.wait(lambda: self.mode() == (True, False))

    def wait(self, ready):
        end = time.monotonic() + 6
        while not ready():
            self.assertLess(time.monotonic(), end, self.screen.text())
            self.read(0.05)

    def finish(self, *answers):
        self.until("Ask Solomon", absent=("Secret request",))
        self.assertEqual(self.daemon.answers, list(answers))
        self.assertEqual(self.mode(), (False, False))
        self.assertNotIn(b"hunter2", self.output)
        self.assertEqual(set(self.daemon.authorized), {"Bearer test-token"})
        self.send(b"still works")
        self.until("still works")
        for path in Path(self.home.name).rglob("*"):
            if path.is_file():
                self.assertNotIn(b"hunter2", path.read_bytes(), path)
        self.quit()

    def test_secret_is_hidden_and_sent_once(self):
        self.ask()
        self.send(b"\r")
        self.assertIn("Type the secret", self.read(0.3))
        self.type_secret()
        self.send(SECRET.encode() + b"x\x7f\r")
        self.finish({"id": "one", "value": SECRET})

    def test_pasted_secret(self):
        self.ask()
        self.type_secret()
        self.send(b"\x1b[200~" + SECRET.encode() + b"\x1b[201~\r")
        self.finish({"id": "one", "value": SECRET})

    def test_ctrl_c_while_typing_declines(self):
        self.ask()
        self.type_secret()
        self.send(b"hunter2\x03")
        self.finish({"id": "one", "decline": True})

    def test_escape_declines(self):
        self.ask()
        self.send(b"\x1b")
        self.finish({"id": "one", "decline": True})

    def test_special_keys_and_refusals_can_be_retried(self):
        self.daemon.refusals = ["the secret is too long"]
        self.ask()
        self.type_secret()
        self.send(b"hunter2\x1b[A\r")
        self.until("special keys")
        self.assertEqual(self.daemon.answers, [])
        self.type_secret()
        self.send(SECRET.encode() + b"\r")
        self.until("the secret is too long")
        self.type_secret()
        self.send(SECRET.encode() + b"\r")
        self.finish({"id": "one", "value": SECRET}, {"id": "one", "value": SECRET})

    def test_request_answered_elsewhere_discards_the_typed_keys(self):
        self.ask()
        self.type_secret()
        self.send(b"hunter2")
        self.daemon.pending = []
        self.finish()


if __name__ == "__main__":
    unittest.main()
