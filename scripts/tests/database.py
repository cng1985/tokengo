"""Smoke-test a disposable PostgreSQL or MySQL container. Run after scripts/build.sh."""
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def docker(*args, env=None):
    return subprocess.check_output(["docker", *args], env=env, text=True).strip()


def run(driver):
    image, port, user, var = {
        "postgres": ("postgres:16-alpine", "5432", "postgres", "POSTGRES_PASSWORD"),
        "mysql": ("mysql:8.4", "3306", "root", "MYSQL_ROOT_PASSWORD"),
    }[driver]
    secret = secrets.token_hex(20)
    setup = {var: secret, "MYSQL_DATABASE": "tokengo", "POSTGRES_DB": "tokengo"}
    container = docker("run", "--rm", "-d", "-p", "127.0.0.1::" + port,
                       "-e", var, "-e", "MYSQL_DATABASE", "-e", "POSTGRES_DB",
                       image, env={**os.environ, **setup})
    try:
        db_port = docker("port", container, port + "/tcp").split(":")[-1]
        with tempfile.TemporaryDirectory() as tmp:
            with socket.socket() as sock:
                sock.bind(("127.0.0.1", 0))
                address = "127.0.0.1:" + str(sock.getsockname()[1])
            dsn = (f"{user}:{secret}@tcp(127.0.0.1:{db_port})/tokengo?parseTime=true"
                   if driver == "mysql" else
                   f"host=127.0.0.1 port={db_port} dbname=tokengo user={user} password={secret} sslmode=disable")
            env = {k: v for k, v in os.environ.items() if not k.startswith(("APP_", "GITGO_", "ADMIN_"))}
            # Refuse upstream connections locally. This test never sends a key to a provider.
            env.update(HTTPS_PROXY="http://127.0.0.1:1", NO_PROXY="", APP_DATA_DIR=tmp, GITGO_DB_DRIVER=driver, GITGO_DB_DSN=dsn,
                       LISTEN_ADDR=address, ADMIN_EMAIL="root@example.com", ADMIN_PASSWORD=secrets.token_hex(16))

            def call(path, body=None, token="", method=None, status=200):
                request = urllib.request.Request("http://" + address + path, method=method,
                    data=json.dumps(body).encode() if body is not None else None,
                    headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
                try:
                    with urllib.request.urlopen(request, timeout=5) as res:
                        assert status == res.status, path
                        return json.load(res) if path.startswith(("/v1/", "/api/")) else res.read()
                except urllib.error.HTTPError as err:
                    if err.code != status:
                        raise AssertionError((path, status, err.code)) from None

            for _ in range(90):
                try:
                    with socket.create_connection(("127.0.0.1", int(db_port)), timeout=1) as db:
                        if driver == "mysql":
                            if not db.recv(64):
                                raise ConnectionError
                        else:
                            db.sendall(bytes.fromhex("0000000804d2162f"))
                            if db.recv(1) not in (b"S", b"N"):
                                raise ConnectionError
                        break
                except OSError:
                    time.sleep(1)
            else:
                raise RuntimeError("database not ready")
            for phase in ("create", "reopen"):
                proc = subprocess.Popen(["./tokengo"], env=env, stdout=subprocess.DEVNULL)
                try:
                    for _ in range(40):
                        if proc.poll() is not None:
                            raise RuntimeError("server startup failed")
                        try:
                            if call("/health/ready") == b"ok":
                                break
                        except OSError:
                            time.sleep(0.25)
                    else:
                        raise RuntimeError("service not ready")
                    if phase == "create":
                        login = dict(Email="person@example.com", Password=secrets.token_hex(16))
                        session = call("/api/register", login)["token"]
                        call("/api/models", dict(Alias="chat", Name="model", Provider="OpenAI",
                                                 Key=secrets.token_hex(32)), session)
                        key = call("/api/keys", {}, session)["key"]
                        call("/api/admin/users", token=session, status=403)
                        call("/api/models/test", {"model": "chat"}, session, status=502)
                        call("/api/admin/usage", token=session, status=403)
                    summary = call("/api/usage", token=session)["summary"]
                    assert summary["requests"] == summary["failures"] == summary["missing"] == 1
                    assert call("/v1/models", token=key)["data"][0]["id"] == "chat"
                    if phase == "reopen":
                        admin = call("/api/login", dict(Email=env["ADMIN_EMAIL"], Password=env["ADMIN_PASSWORD"], Admin=True))["token"]
                        assert call("/api/admin/usage", token=admin)["summary"] == summary
                        users = call("/api/admin/users?q=person", token=admin)
                        assert users["total"] == 1
                        target = "/api/admin/users/" + str(users["users"][0]["ID"])
                        call(target, dict(Disabled=True), admin)
                        call("/v1/models", token=key, status=401)
                        call(target, dict(Disabled=False), admin)
                        session = call("/api/login", login)["token"]
                        profile = call("/api/me", token=session)
                        for kind in ("models", "keys"):
                            call("/api/" + kind + "/" + str(profile[kind][0]["ID"]), token=session, method="DELETE")
                        call("/v1/models", token=key, status=401)
                finally:
                    proc.terminate()
                    proc.wait(timeout=15)
        print(image, "passed")
    finally:
        docker("stop", container)


if __name__ == "__main__":
    os.chdir(Path(__file__).resolve().parents[2])
    run(sys.argv[1])
