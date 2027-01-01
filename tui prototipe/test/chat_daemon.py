import json
import threading

import sidebar as sidebar_support


class Handler(sidebar_support.Handler):
    def do_POST(self):
        if self.path.endswith("/stop"):
            self.server.stops += 1
            self.server.stopped.set()
            return self.reply({}, 202)
        if self.path.endswith("/chats"):
            return self.reply({"id": "run", "projectID": "one"})
        if self.path.endswith("/messages"):
            return self.stream()
        self.change()

    def event(self, value):
        self.wfile.write(f"data: {json.dumps(value)}\n\n".encode())
        self.wfile.flush()

    def stream(self):
        self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        self.event({"type": "assistant_delta", "delta": "streamed "})
        while not self.server.stopped.wait(0.05):
            self.event({"type": "assistant_delta", "delta": "words "})
        self.event({"type": "chat_snapshot", "chat": {"status": "idle"}})


def start(test, home):
    daemon = sidebar_support.Daemon(home)
    daemon.RequestHandlerClass = Handler
    daemon.stopped = threading.Event()
    daemon.stops = 0
    threading.Thread(target=daemon.serve_forever, daemon=True).start()
    test.addCleanup(daemon.server_close)
    test.addCleanup(daemon.shutdown)
    test.addCleanup(daemon.stopped.set)
    return daemon
