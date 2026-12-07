#!/usr/bin/env python3
"""Loopback-only SMTP/TLS inbox for browser tests. Never used by the application."""
import email
import email.policy
import http.server
import json
import pathlib
import re
import socketserver
import ssl
import subprocess
import tempfile
import threading
import urllib.parse

messages = []
lock = threading.Lock()
cert_dir = pathlib.Path(tempfile.gettempdir()) / "simcomtrack-e2e-mail"
cert_dir.mkdir(mode=0o700, exist_ok=True)
cert = cert_dir / "ca.pem"
key = cert_dir / "key.pem"
subprocess.run([
    "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
    "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1",
    "-keyout", str(key), "-out", str(cert),
], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
key.chmod(0o600)
tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
tls.load_cert_chain(cert, key)


class SMTP(socketserver.StreamRequestHandler):
    def handle(self):
        self.wfile.write(b"220 localhost test SMTP\r\n")
        recipient = ""
        while True:
            line = self.rfile.readline(65536)
            if not line:
                return
            command = line.decode("utf-8", "replace").strip()
            verb = command.split(" ", 1)[0].upper()
            if verb in ("EHLO", "HELO"):
                self.wfile.write(b"250 localhost\r\n")
            elif verb == "MAIL":
                self.wfile.write(b"250 OK\r\n")
            elif verb == "RCPT":
                recipient = command.split("<", 1)[-1].split(">", 1)[0].lower()
                self.wfile.write(b"250 OK\r\n")
            elif verb == "DATA":
                self.wfile.write(b"354 End with dot\r\n")
                parts = []
                while True:
                    data = self.rfile.readline(65536)
                    if data in (b".\r\n", b""):
                        break
                    parts.append(data[1:] if data.startswith(b"..") else data)
                message = email.message_from_bytes(b"".join(parts), policy=email.policy.default)
                body = message.get_body(preferencelist=("plain",))
                text = body.get_content() if body else ""
                code = re.search(r"(?:code:|OTP:|Code)\s*(\d{6})\b", text, re.I)
                token = re.search(r"token=([a-f0-9]{64})", text)
                with lock:
                    messages.append({"to": recipient, "subject": str(message["Subject"]),
                                     "code": code.group(1) if code else None,
                                     "token": token.group(1) if token else None})
                self.wfile.write(b"250 Captured\r\n")
            elif verb == "QUIT":
                self.wfile.write(b"221 Bye\r\n")
                return
            else:
                self.wfile.write(b"250 OK\r\n")


class TLSInbox(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True

    def get_request(self):
        conn, addr = super().get_request()
        conn.settimeout(15)
        try:
            return tls.wrap_socket(conn, server_side=True), addr
        except Exception:
            conn.close()
            raise


class API(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_GET(self):
        query = urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query)
        recipient = query.get("to", [""])[0].lower()
        with lock:
            result = [m for m in messages if m["to"] == recipient]
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(result).encode())


smtp = TLSInbox(("127.0.0.1", 1465), SMTP)
threading.Thread(target=smtp.serve_forever, daemon=True).start()
http.server.ThreadingHTTPServer(("127.0.0.1", 18081), API).serve_forever()
