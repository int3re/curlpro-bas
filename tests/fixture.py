"""Loopback-only fixture for the interactive BAS integration project."""

from aiohttp import web


async def handler(request):
    if request.path == "/ws":
        ws = web.WebSocketResponse()
        await ws.prepare(request)
        async for message in ws:
            if message.type == web.WSMsgType.TEXT:
                await ws.send_str(message.data)
            elif message.type == web.WSMsgType.BINARY:
                await ws.send_bytes(message.data)
        return ws
    if request.path == "/page":
        return web.Response(content_type="text/html", text="""<!doctype html>
        <title>curlPro local test</title><script>document.cookie="curlpro_pref_theme=blue; Path=/; SameSite=Strict"</script>
        <p>curlPro BAS local fixture</p>""")
    if request.path == "/redirect":
        raise web.HTTPFound(location="/hello")
    if request.path == "/echo":
        return web.Response(body=await request.read(), content_type="application/octet-stream")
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
    web.run_app(app, host="127.0.0.1", port=18762)
