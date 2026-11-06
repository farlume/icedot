#!/usr/bin/env python3
"""icedot sandbox egress proxy.

Sandbox containers sit on an internal Docker network with no route out; this
proxy is their only way to the internet. It speaks plain HTTP proxying and
CONNECT (for HTTPS, git, pip, …) and refuses any destination that resolves to
a non-public address — loopback, private LAN, link-local (cloud metadata),
carrier-grade NAT, the Docker host — so commands cannot reach the server's
own network. It connects to the address it checked, so DNS rebinding can't
swap in a private one afterwards.

Environment:
  PORT         listen port (default 3128)
  ALLOW_HOSTS  optional comma-separated domains; when set, only these (and
               their subdomains) are reachable
  ALLOW_PORTS  destination ports (default "80,443")
  ALLOW_CIDRS  extra address ranges to treat as reachable, e.g. "198.18.0.0/15"
               when the host's DNS is a fake-IP proxy (Clash/Surge TUN mode)
"""
import asyncio
import ipaddress
import os
import socket
import sys
import time

PORT = int(os.environ.get("PORT", "3128"))
ALLOW_HOSTS = [h.strip().lower().strip(".") for h in os.environ.get("ALLOW_HOSTS", "").split(",") if h.strip()]
ALLOW_PORTS = {int(p) for p in os.environ.get("ALLOW_PORTS", "80,443").split(",") if p.strip()}
ALLOW_CIDRS = [ipaddress.ip_network(c.strip()) for c in os.environ.get("ALLOW_CIDRS", "").split(",") if c.strip()]
MAX_HEAD = 64 * 1024
CONNECT_TIMEOUT = 15
MAX_CLIENTS = 256

slots = asyncio.Semaphore(MAX_CLIENTS)


class Refused(Exception):
    pass


def log(*parts):
    print(time.strftime("%H:%M:%S"), *parts, file=sys.stderr, flush=True)


def host_allowed(host):
    if not ALLOW_HOSTS:
        return True
    host = host.lower().rstrip(".")
    return any(host == a or host.endswith("." + a) for a in ALLOW_HOSTS)


def is_public(ip):
    a = ipaddress.ip_address(ip)
    if a.version == 6 and a.ipv4_mapped:
        a = a.ipv4_mapped
    if any(a in n for n in ALLOW_CIDRS if n.version == a.version):
        return True
    return a.is_global and not a.is_multicast


async def resolve(host, port):
    """Returns a public address of host to connect to, or raises Refused."""
    if port not in ALLOW_PORTS:
        raise Refused(f"port {port} not allowed")
    if not host_allowed(host):
        raise Refused(f"host {host} not in allow list")
    try:
        ips = [str(ipaddress.ip_address(host))]
    except ValueError:
        try:
            infos = await asyncio.get_running_loop().getaddrinfo(host, port, type=socket.SOCK_STREAM)
        except socket.gaierror:
            raise Refused(f"cannot resolve {host}")
        ips = list(dict.fromkeys(i[4][0] for i in infos))
    if not ips:
        raise Refused(f"cannot resolve {host}")
    # Prefer IPv4 (Docker networks rarely route IPv6); connect only to an
    # address that passed the check.
    ips.sort(key=lambda ip: ":" in ip)
    for ip in ips:
        if is_public(ip):
            return ip
    raise Refused(f"{host} resolves to non-public address {ips[0]}")


def split_hostport(s, default_port):
    if s.startswith("["):  # [v6]:port
        host, _, rest = s[1:].partition("]")
        port = rest[1:] if rest.startswith(":") else ""
    elif s.count(":") == 1:
        host, port = s.split(":")
    else:
        host, port = s, ""
    return host, int(port) if port else default_port


async def pipe(reader, writer):
    try:
        while data := await reader.read(65536):
            writer.write(data)
            await writer.drain()
    except (ConnectionError, asyncio.CancelledError):
        pass
    finally:
        try:
            writer.close()
        except Exception:
            pass


async def reply(writer, status, text):
    body = (text + "\n").encode()
    writer.write(f"HTTP/1.1 {status}\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: {len(body)}\r\nConnection: close\r\n\r\n".encode() + body)
    try:
        await writer.drain()
    finally:
        writer.close()


async def handle(reader, writer):
    async with slots:
        try:
            head = await asyncio.wait_for(reader.readuntil(b"\r\n\r\n"), 30)
        except (asyncio.IncompleteReadError, asyncio.LimitOverrunError, asyncio.TimeoutError, ConnectionError):
            writer.close()
            return
        lines = head.decode("latin-1").split("\r\n")
        try:
            method, target, version = lines[0].split(" ", 2)
        except ValueError:
            return await reply(writer, "400 Bad Request", "icedot egress: bad request")

        try:
            if method == "CONNECT":
                host, port = split_hostport(target, 443)
            elif target.startswith("http://"):
                hostport, _, path = target[7:].partition("/")
                host, port = split_hostport(hostport, 80)
            else:
                return await reply(writer, "400 Bad Request", "icedot egress: use me as an HTTP proxy")
            ip = await resolve(host, port)
        except Refused as e:
            log("refused", method, target, "-", e)
            return await reply(writer, "403 Forbidden", f"icedot egress: refused: {e}")

        try:
            up_r, up_w = await asyncio.wait_for(asyncio.open_connection(ip, port), CONNECT_TIMEOUT)
        except (OSError, asyncio.TimeoutError) as e:
            return await reply(writer, "502 Bad Gateway", f"icedot egress: cannot connect to {host}:{port}: {e}")

        if method == "CONNECT":
            writer.write(b"HTTP/1.1 200 Connection Established\r\n\r\n")
            await writer.drain()
        else:
            # Forward as an origin-form request, one per connection.
            out = [f"{method} /{path} {version}"]
            for h in lines[1:]:
                k = h.split(":", 1)[0].strip().lower()
                if h and k not in ("proxy-connection", "proxy-authorization", "connection", "keep-alive"):
                    out.append(h)
            out.append("Connection: close")
            up_w.write(("\r\n".join(out) + "\r\n\r\n").encode("latin-1"))
            await up_w.drain()
        await asyncio.gather(pipe(reader, up_w), pipe(up_r, writer))


async def main():
    server = await asyncio.start_server(handle, "0.0.0.0", PORT, limit=MAX_HEAD)
    log(f"icedot egress listening on :{PORT}; ports={sorted(ALLOW_PORTS)} hosts={ALLOW_HOSTS or 'any public'} extra={[str(n) for n in ALLOW_CIDRS]}")
    async with server:
        await server.serve_forever()


if __name__ == "__main__":
    asyncio.run(main())
