#!/usr/bin/env python3
"""Disposable test-only HTTPS fixture serving exact unpublished Calden assets."""
import datetime, hashlib, http.server, json, pathlib, shutil, socketserver, ssl, sys
from urllib.parse import urlsplit
root=pathlib.Path(sys.argv[1]); cert=sys.argv[2]; key=sys.argv[3]
tag="v1.5.2"
names=("calden-linux-amd64.tar.gz","calden-linux-arm64.tar.gz","SHA256SUMS")
base="https://github.com/gigabytegrove/calden/releases/download/"+tag+"/"
assets=[]
for name in names:
    p=root/name
    assets.append({"name":name,"browser_download_url":base+name,"state":"uploaded","size":p.stat().st_size,"digest":"sha256:"+hashlib.sha256(p.read_bytes()).hexdigest()})
release={"tag_name":tag,"name":tag,"draft":False,"prerelease":False,"published_at":datetime.datetime.now(datetime.timezone.utc).isoformat(),"assets":assets}
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        path=urlsplit(self.path).path
        api="/repos/gigabytegrove/calden/releases"
        if path in (api,api+"/latest",api+"/tags/"+tag):
            data=json.dumps([release] if path==api else release).encode()
            self.send_response(200);self.send_header("Content-Length",str(len(data)));self.send_header("Content-Type","application/json");self.end_headers();self.wfile.write(data);return
        prefix="/gigabytegrove/calden/releases/download/"+tag+"/"
        if path.startswith(prefix) and path[len(prefix):] in names:
            p=root/path[len(prefix):]
            self.send_response(200);self.send_header("Content-Length",str(p.stat().st_size));self.send_header("Content-Type","application/octet-stream");self.end_headers()
            with p.open("rb") as f:shutil.copyfileobj(f,self.wfile)
            return
        self.send_error(404)
context=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);context.load_cert_chain(cert,key)
class Connect(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(120)
        first=self.rfile.readline(4096).decode("ascii","replace").strip().split()
        if len(first)!=3 or first[0]!="CONNECT" or first[1] not in ("api.github.com:443","github.com:443"):
            self.wfile.write(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n");return
        for _ in range(100):
            line=self.rfile.readline(8192)
            if not line or line==b"\r\n":break
        else:return
        self.wfile.write(b"HTTP/1.1 200 Connection Established\r\n\r\n");self.wfile.flush()
        with context.wrap_socket(self.connection,server_side=True) as tls:Handler(tls,self.client_address,self.server)
class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address=True
    daemon_threads=True
with Server(("127.0.0.1",18443),Connect) as server:server.serve_forever()
