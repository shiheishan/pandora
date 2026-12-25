# 参照 App 用的假订阅兼假节点，只听本机 8088，由 ref-app.sh 在断网的命名空间里起。
# 任何地址都回同目录的 sub.yaml；sub.yaml 里的节点都是指回这里的 HTTP 代理，节点组的测速地址写成 http，App 发明文请求，所以测速能出数字（FlClash 缺省用 https，假服务答不了 TLS，会全是超时）。
# 地址带 ?slow=<秒> 时晚这么久才回订阅，用来截「导入中」这类一闪而过的画面。
import http.server
import urllib.parse
import os
import random
import time

with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "sub.yaml"), "rb") as f:
    BODY = f.read()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_CONNECT(self):
        time.sleep(random.choice([0.04, 0.06, 0.09, 0.12]))
        self.send_response(200)
        self.end_headers()
        while self.rfile.readline() not in (b"\r\n", b""):
            pass
        self.wfile.write(b"HTTP/1.1 204 No Content\r\nContent-Length: 0\r\n\r\n")
        self.close_connection = True

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        if self.path.endswith("/generate_204"):
            self.send_response(204)
            self.end_headers()
            return
        slow = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query).get("slow", ["0"])[0]
        time.sleep(min(float(slow), 30))
        self.send_response(200)
        self.send_header("Content-Type", "text/yaml; charset=utf-8")
        self.send_header("Subscription-Userinfo", "upload=1300000000; download=12014398509; total=214748364800; expire=1801000000")
        self.send_header("Content-Disposition", "attachment; filename*=UTF-8''%E6%A0%87%E5%87%86%E7%89%88")
        self.send_header("Content-Length", str(len(BODY)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(BODY)


http.server.ThreadingHTTPServer(("127.0.0.1", 8088), Handler).serve_forever()
