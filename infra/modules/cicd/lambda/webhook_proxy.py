import base64
import hashlib
import hmac
import json
import os
import urllib.error
import urllib.request

import boto3

JENKINS_PRIVATE_IP = os.environ["JENKINS_PRIVATE_IP"]
JENKINS_PORT = os.environ["JENKINS_PORT"]
WEBHOOK_SECRET_ARN = os.environ["WEBHOOK_SECRET_ARN"]
ALLOWED_PATH = "/github-webhook"
JENKINS_WEBHOOK_PATH = "/github-webhook/"
MAX_PAYLOAD_BYTES = 2 * 1024 * 1024

_secrets_client = boto3.client("secretsmanager")
_cached_secret = None


def _get_webhook_secret() -> str:
    global _cached_secret
    if _cached_secret is None:
        resp = _secrets_client.get_secret_value(SecretId=WEBHOOK_SECRET_ARN)
        _cached_secret = resp["SecretString"]
    return _cached_secret


def _json_response(status_code: int, message: str) -> dict:
    return {
        "statusCode": status_code,
        "headers": {"Content-Type": "application/json"},
        "body": json.dumps({"message": message}),
    }


def _verify_signature(raw_body: bytes, signature_header: str, secret: str) -> bool:
    if not signature_header or not signature_header.startswith("sha256="):
        return False
    expected = "sha256=" + hmac.new(
        secret.encode("utf-8"),
        raw_body,
        hashlib.sha256,
    ).hexdigest()
    return hmac.compare_digest(expected, signature_header)


def lambda_handler(event, _context):
    http_info = event.get("requestContext", {}).get("http", {})
    method = http_info.get("method", "").upper()
    path = event.get("rawPath", "")

    if method != "POST":
        return _json_response(405, "method not allowed")
    if path != ALLOWED_PATH:
        return _json_response(404, "not found")

    raw_body_str = event.get("body") or ""
    if event.get("isBase64Encoded"):
        raw_body = base64.b64decode(raw_body_str)
    else:
        raw_body = raw_body_str.encode("utf-8")

    if len(raw_body) > MAX_PAYLOAD_BYTES:
        return _json_response(413, "payload too large")

    headers = {k.lower(): v for k, v in (event.get("headers") or {}).items()}
    signature = headers.get("x-hub-signature-256", "")

    try:
        secret = _get_webhook_secret()
    except Exception as exc:
        print(f"failed to load webhook secret: {exc}")
        return _json_response(500, "internal configuration error")

    if not _verify_signature(raw_body, signature, secret):
        return _json_response(401, "invalid webhook signature")

    forward_headers = {}
    for src_key, dst_key in [
        ("content-type", "Content-Type"),
        ("x-github-event", "X-GitHub-Event"),
        ("x-github-delivery", "X-GitHub-Delivery"),
        ("x-hub-signature-256", "X-Hub-Signature-256"),
        ("user-agent", "User-Agent"),
    ]:
        if src_key in headers:
            forward_headers[dst_key] = headers[src_key]

    target_url = f"http://{JENKINS_PRIVATE_IP}:{JENKINS_PORT}{JENKINS_WEBHOOK_PATH}"
    req = urllib.request.Request(
        target_url,
        data=raw_body,
        headers=forward_headers,
        method="POST",
    )

    try:
        with urllib.request.urlopen(req, timeout=7) as resp:
            resp_body = resp.read().decode("utf-8", errors="replace")
            return {
                "statusCode": resp.status,
                "headers": {"Content-Type": resp.headers.get("Content-Type", "text/plain")},
                "body": resp_body,
            }
    except urllib.error.HTTPError as exc:
        err_body = exc.read().decode("utf-8", errors="replace")
        return {
            "statusCode": exc.code,
            "headers": {"Content-Type": "text/plain"},
            "body": err_body,
        }
    except Exception as exc:
        print(f"failed to forward webhook to jenkins: {exc}")
        return _json_response(502, "jenkins unreachable (instance may be stopped)")