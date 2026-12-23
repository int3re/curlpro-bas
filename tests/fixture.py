"""Loopback-only fixture for the interactive BAS integration project."""

import asyncio
import base64
import json
import ssl
from pathlib import Path

from aiohttp import web


async def handler(request):
    if request.path == "/fundata-proof":
        tls = request.transport.get_extra_info("ssl_object")
        proof = {
            "tls": tls.version() if tls else "",
            "dpr": request.headers.get("dpr", ""),
            "memory": request.headers.get("device-memory", ""),
            "memoryCH": request.headers.get("sec-ch-device-memory", ""),
            "dprCH": request.headers.get("sec-ch-dpr", ""),
            "viewport": request.headers.get("viewport-width", ""),
            "viewportCH": request.headers.get("sec-ch-viewport-width", ""),
            "height": request.headers.get("sec-ch-viewport-height", ""),
            "ect": request.headers.get("ect", ""),
            "rtt": request.headers.get("rtt", ""),
            "downlink": request.headers.get("downlink", ""),
        }
        print("FUNDATA " + json.dumps(proof), flush=True)
        return web.json_response(proof, headers={"Accept-CH":"dpr, sec-ch-dpr, device-memory, sec-ch-device-memory, viewport-width, sec-ch-viewport-width, sec-ch-viewport-height, ect, rtt, downlink"})
    if request.path == "/preset-proof":
        agent = request.headers.get("User-Agent", "")
        kind = request.query.get("type")
        expected = {"jvm": "CurlPro-Local/JVM", "desktop": "CurlPro-Local/Desktop"}
        valid = ("Chrome/158." in agent and "Windows" in agent) if kind == "default" else agent == expected.get(kind)
        return web.Response(text="ok" if valid else "unexpected")
    if request.path == "/v12-pages":
        page = int(request.query["page"])
        return web.json_response({"items": [page] if page < 4 else [], "env": request.query.get("env")})
    if request.path == "/v12-file":
        return web.Response(body=bytes(range(256)) * 512, headers={"ETag": '"v12"'})
    if request.path == "/v12-events":
        return web.Response(text="id: 1\ndata: one\n\nevent: next\ndata: two\n\n",
                            content_type="text/event-stream")
    if request.path == "/v12-graphql":
        document = await request.json()
        return web.json_response({"data": {"title": document["variables"]["name"]}})
    if request.path == "/v12-slow":
        await asyncio.sleep(1)
        return web.Response(text="slow")
    if request.path == "/v12-fail":
        return web.Response(status=400)
    if request.path == "/trace-text":
        return web.Response(text="start|" + ("A" * 140000) + "|Привет|end")
    if request.path == "/trace-binary":
        # A unique final Base64 group makes a cross-page search unambiguous.
        data = (bytes(range(256)) * 384)[:-6] + b"BAS111"
        return web.Response(body=data, content_type="application/octet-stream")
    if request.path == "/trace-retry":
        count = int(request.cookies.get("trace_step", "0"))
        if count < 2:
            response = web.Response(status=503, text=("r" * 70000) + f"|attempt-{count + 1}")
            response.set_cookie("trace_step", str(count + 1), path="/trace-retry")
        else:
            response = web.Response(text="success on third send")
            response.del_cookie("trace_step", path="/trace-retry")
        return response
    if request.path == "/ws-refused":
        return web.Response(status=403, text="upgrade declined", headers={"X-Reason": "fixture"})
    if request.path == "/ws-trace":
        socket = web.WebSocketResponse(compress=False)
        await socket.prepare(request)
        await socket.ping(b"probe")
        await socket.send_str("control ready")
        async for message in socket:
            if message.type == web.WSMsgType.BINARY:
                await socket.send_bytes(message.data)
                await socket.close(code=1000, message=b"fixture done")
                break
        return socket
    if request.path == "/sniffer-redirect":
        return web.Response(status=303, headers=[("Location", "/sniffer-result?token=local-test"),
            ("Set-Cookie", "sniffer_session=local-session; Path=/; HttpOnly"),
            ("Set-Cookie", "sniffer_empty=; Path=/; SameSite=Lax")])
    if request.path == "/sniffer-result":
        return web.json_response({"cookie": request.headers.get("Cookie", ""),
            "authorization": request.headers.get("Authorization", ""),
            "key": request.headers.get("X-API-Key", "")}, headers=[
            ("Set-Cookie", "same=root; Path=/; HttpOnly"),
            ("Set-Cookie", "same=nested; Path=/api; SameSite=None; Secure; Partitioned"),
            ("X-Repeat", "one"), ("X-Repeat", "two")])
    if request.path == "/chips-opaque":
        return web.Response(content_type="text/html",text='<iframe credentialless src="http://127.0.0.1:18762/chips-set?value=opaque"></iframe>')
    if request.path == "/chips-top":
        return web.Response(content_type="text/html",text='<iframe src="http://127.0.0.1:18762/chips-set?value=cross"></iframe>')
    if request.path == "/chips-nested":
        return web.Response(content_type="text/html",text='<iframe src="http://localhost:18762/chips-top"></iframe>')
    if request.path == "/chips-set":
        value = request.query.get("value", "same")
        if value not in ("same", "cross", "opaque"):
            raise web.HTTPBadRequest()
        return web.Response(content_type="text/html",text="<p>Partition test</p>",headers={"Set-Cookie":f"chips={value}; Path=/chips-proof; SameSite=None; Secure; HttpOnly; Partitioned"})
    if request.path == "/chips-proof":
        raw=request.headers.get("Cookie","")
        return web.json_response({"same":"chips=same" in raw,"cross":"chips=cross" in raw,"opaque":"chips=opaque" in raw})
    if request.path == "/ws":
        if request.query.get("verify") and request.headers.get("X-Test") != "socket":
            raise web.HTTPBadRequest()
        ws = web.WebSocketResponse(protocols=("echo",))
        await ws.prepare(request)
        if request.query.get("verify"):
            await ws.send_str(ws.ws_protocol or "missing")
        async for message in ws:
            if message.type == web.WSMsgType.TEXT:
                await ws.send_str(message.data)
            elif message.type == web.WSMsgType.BINARY:
                await ws.send_bytes(message.data)
        return ws
    if request.path == "/cookie-setup":
        response=web.Response(content_type="text/html",text="<p>CurlPro browser cookie test</p>")
        response.set_cookie("session_id","test-session",httponly=True,path="/")
        response.set_cookie("visible","test-visible",path="/")
        response.set_cookie("empty","",path="/")
        response.set_cookie("persistent","test-permanent",max_age=3600,path="/")
        response.set_cookie("same","root",path="/")
        response.headers.add("Set-Cookie","same=nested; Path=/cookie-scope")
        response.set_cookie("tls_cookie","tls-only",secure=True,path="/")
        return response
    if request.path == "/cookie-client":
        response=web.Response(text="set")
        response.set_cookie("client_only","kept",path="/")
        return response
    if request.path in ("/cookie-proof","/cookie-scope/proof"):
        raw=request.headers.get("Cookie","")
        # Only report predicates. Test-session values stay inside the fixture.
        return web.json_response({
            "httpOnly":"session_id=test-session" in raw,
            "visible":"visible=test-visible" in raw,
            "empty":"empty=" in raw,
            "persistent":"persistent=test-permanent" in raw,
            "root":"same=root" in raw,"scoped":"same=nested" in raw,
            "secureAbsent":"tls_cookie=" not in raw,
            "clientOnly":"client_only=kept" in raw,
            "header":request.headers.get("X-Test")=="retained"})
    if request.path == "/page":
        return web.Response(content_type="text/html", text="""<!doctype html>
        <title>curlPro local test</title><script>document.cookie="curlpro_pref_theme=blue; Path=/; SameSite=Strict"</script>
        <p>curlPro BAS local fixture</p>""")
    if request.path == "/redirect":
        raise web.HTTPFound(location="/hello")
    if request.path == "/cached":
        return web.Response(text=request.headers.get("X-Test", "unset"),
                            headers={"Cache-Control": "public, max-age=300"})
    if request.path == "/echo":
        return web.Response(body=await request.read(), content_type="application/octet-stream")
    if request.path == "/multipart":
        if request.content_type != "multipart/form-data":
            raise web.HTTPBadRequest(text="expected multipart/form-data")
        # Inspect the transmitted test bytes in memory, without creating files.
        fields = {}
        reader = await request.multipart()
        async for part in reader:
            if part.filename:
                data = await part.read()
                fields[part.name] = {"filename": part.filename, "base64": base64.b64encode(data).decode("ascii")}
            else:
                fields[part.name] = await part.text()
        return web.json_response(fields)
    if request.path == "/json":
        if request.query.get("delay") == "1":
            await asyncio.sleep(0.1)
        return web.json_response({"message": "Привет", "items": [1, 2, 3]})
    if request.path == "/charset":
        return web.Response(body="Кодировка".encode("cp1251"), headers={"Content-Type": "text/plain; charset=windows-1251"})
    if request.path == "/empty":
        return web.Response(status=204)
    if request.path == "/retry":
        # Store only a test counter in the current client. Independent runs do
        # not depend on global server state, even after an interrupted project.
        attempt = request.cookies.get("curlpro_pref_attempt", "0")
        if attempt in ("0", "1"):
            response = web.Response(text="retry", status=503)
            response.set_cookie("curlpro_pref_attempt", str(int(attempt) + 1), path="/retry")
        else:
            response = web.Response(text="ready")
            response.del_cookie("curlpro_pref_attempt", path="/retry")
        return response
    if request.path == "/rollback":
        response = web.Response(text="temporary", status=503)
        response.set_cookie("curlpro_pref_theme", "temporary", path="/")
        return response
    if request.path == "/check":
        return web.Response(text=request.cookies.get("curlpro_pref_theme", "none"))
    if request.path == "/set":
        response = web.Response(text="set")
        response.set_cookie("curlpro_pref_theme", "green", path="/", samesite="Strict")
        return response
    response = web.Response(text=request.headers.get("X-Test", "default"), status=201)
    response.headers.add("X-Answer", "one")
    response.headers.add("X-Answer", "two")
    return response


if __name__ == "__main__":
    app = web.Application()
    app.router.add_route("*", "/{tail:.*}", handler)
    async def serve():
        runner = web.AppRunner(app)
        await runner.setup()
        await web.TCPSite(runner, "127.0.0.1", 18762).start()
        # The browser creates Secure CHIPS on trustworthy loopback HTTP.
        # curlPro checks the same cookies over this local TLS endpoint.
        certs=Path(__file__).parent / "certs"
        ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(certs / "localhost.crt", certs / "localhost.key")
        await web.TCPSite(runner, "127.0.0.1", 18763, ssl_context=ctx).start()
        try: await asyncio.Event().wait()
        finally: await runner.cleanup()
    asyncio.run(serve())
