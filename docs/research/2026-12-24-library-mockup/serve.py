"""Serve this folder on 8744, or the port given.

Browsers are told to keep nothing, so a changed mockup is never shown stale.
"""

import sys
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


class Fresh(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def copyfile(self, source, outputfile):
        try:
            super().copyfile(source, outputfile)
        except (BrokenPipeError, ConnectionResetError):
            pass  # The browser left the page before the file had arrived.

    def log_message(self, *args):
        pass


# Python queues five connections by default. Three browsers testing at once
# overflow that, and pages then time out.
ThreadingHTTPServer.request_queue_size = 256
ThreadingHTTPServer(
    ("127.0.0.1", int(sys.argv[1]) if len(sys.argv) > 1 else 8744),
    partial(Fresh, directory=str(Path(__file__).resolve().parent)),
).serve_forever()
