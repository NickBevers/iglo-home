"""Loopback sample services for the real Iglo Home executable."""

import hashlib
import json
import os
import pathlib
import socket
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import artwork
import films
import music


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, format, *args):
        return

    def send(self, value, status=200, content_type='application/json'):
        if value is None:
            self.send_error(404)
            return
        payload = value if isinstance(value, bytes) else json.dumps(value).encode()
        self.send_response(status)
        self.send_header('Content-Type', content_type)
        self.send_header('Content-Length', str(len(payload)))
        self.end_headers()
        if payload:
            self.wfile.write(payload)

    def do_GET(self):
        target = urllib.parse.urlsplit(self.path)
        path = target.path
        parts = [urllib.parse.unquote(part) for part in path.strip('/').split('/')]
        query = urllib.parse.parse_qs(target.query)
        if path == '/api/state':
            self.send(self.server.player.state())
        elif path.startswith('/library/api/'):
            if len(parts) == 5 and parts[2] == 'albums' and parts[4] == 'cover':
                self.send(artwork.cover(parts[3], shape='square'), content_type='image/png')
            else:
                self.send(music.library(parts[2:], query))
        elif len(parts) >= 4 and parts[0] == 'Items' and parts[2] == 'Images':
            media = films.ITEMS.get(parts[1])
            backdrop = parts[3] == 'Backdrop'
            if backdrop and parts[1] in ('winter', 'forest', 'forest-s1-e4'):
                self.send(self.server.forest, content_type='image/jpeg')
            else:
                wide = backdrop or (media is not None and media['Type'] == 'Episode')
                self.send(artwork.cover(parts[1], shape='wide' if wide else 'poster'), content_type='image/png')
        else:
            self.send(films.response(path, query))

    def do_POST(self):
        target = urllib.parse.urlsplit(self.path)
        if target.path.startswith('/api/') and self.headers.get('X-Iglo-Request') == '1':
            try:
                size = int(self.headers.get('Content-Length', '0'))
                if size > 65536 or size < 0:
                    self.send_error(413)
                    return
                body = json.loads(self.rfile.read(size)) if size else {}
            except (ValueError, UnicodeError):
                self.send_error(400)
                return
            if isinstance(body, dict) and self.server.player.change(target.path[5:], body):
                self.send(b'', 204)
                return
        self.send_error(404)


def main():
    directory, forest = (pathlib.Path(arg) for arg in sys.argv[1:])
    server = ThreadingHTTPServer(('127.0.0.1', 0), Fixture)
    server.player = music.Player()
    server.forest = forest.read_bytes()
    origin = f'http://127.0.0.1:{server.server_port}'
    device = hashlib.sha256(f'iglo-home:{socket.gethostname()}'.encode()).hexdigest()
    directory.joinpath('jellyfin-session.json').write_text(json.dumps({
        'Server': origin, 'DeviceID': device, 'UserID': 'demo', 'Token': 'demo-session',
    }))
    directory.joinpath('idle-dimming').write_text('Off\n')
    pending = directory / '.demo.json'
    pending.write_text(json.dumps({
        'state_dir': str(directory), 'jellyfin': {'url': origin}, 'music': {'url': origin},
    }))
    os.replace(pending, directory / 'demo.json')
    server.serve_forever()


if __name__ == '__main__':
    main()
