"""Test-only starter for the Python program: `launch_py.py <factory.pyz> args...`.

Calls to api.github.com go to the local fake in `FACTORY_TEST_GITHUB`, which must be set.
`proxy` forwards to `FACTORY_TEST_ANTHROPIC`, or to a closed port.
The shipped program has no such switch: the redirect lives only here.
"""

import os
import sys

API = "https://api.github.com"


def main() -> int:
    pyz, args = sys.argv[1], sys.argv[2:]
    sys.path.insert(0, pyz)
    fake = os.environ.pop("FACTORY_TEST_GITHUB", None)  # unknown FACTORY_* names abort a job
    model = os.environ.pop("FACTORY_TEST_ANTHROPIC", None) or "http://127.0.0.1:9"
    youtrack = os.environ.pop("FACTORY_TEST_YOUTRACK", None)
    os.environ.pop("__CF_USER_TEXT_ENCODING", None)     # macOS adds it to Python processes

    from factory import cli, http, proxy

    if not fake:  # fail closed: a test starter never uses the real network
        sys.stderr.write("launch_py.py needs FACTORY_TEST_GITHUB\n")
        return 1
    import urllib.error
    import urllib.request
    # As the real transport: no proxies, no redirects.
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), http._NoRedirect())

    def send(self, request):
        for host, target in ((API, fake), ("https://yt.example.test", youtrack)):
            if target and request.url.startswith(host + "/"):
                break
        else:
            raise OSError("the test starter does not know this host")
        req = urllib.request.Request(target + request.url[len(host):], data=request.body,
                                     method=request.method, headers=dict(request.headers))
        try:
            return http._UrllibResponse(opener.open(req, timeout=request.timeout))
        except urllib.error.HTTPError as exc:
            return http._UrllibResponse(exc)

    http.UrllibTransport.send = send
    real = proxy.serve
    proxy.serve = lambda token, host, port: real(token, host, port, upstream=model)
    return cli.main(args)


if __name__ == "__main__":
    sys.exit(main())
