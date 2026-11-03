#!/usr/bin/env python3
"""Offline by default; optional, bounded Ark benchmark with explicitly chosen references."""
import argparse
import base64
import hashlib
import json
import os
import re
from pathlib import Path
import time
from urllib.error import HTTPError, URLError
from urllib.request import HTTPRedirectHandler, Request, build_opener

ROOT = Path(__file__).resolve().parents[1]
FIXTURE = ROOT / "docs/examples/t04-three-panels.json"
MODEL = "doubao-seedream-5-0-flash-260915"
ENDPOINT = "https://ark.cn-beijing.volces.com/api/v3/images/generations"
PRICE_FEN = 12
MAX_IMAGE_BYTES = 8 * 1024 * 1024
MAX_RESPONSE_BYTES = 24 * 1024 * 1024


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def write_json(path, value):
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    tmp.replace(path)


def image_kind(data):
    if data.startswith(b"\x89PNG\r\n\x1a\n"):
        return "png"
    if data.startswith(b"\xff\xd8\xff"):
        return "jpeg"
    raise ValueError("仅接受 PNG 或 JPEG")


def read_reference(path):
    with path.open("rb") as stream:
        data = stream.read(MAX_IMAGE_BYTES + 1)
    if len(data) > MAX_IMAGE_BYTES:
        raise ValueError("单张参考图不能超过 8 MiB")
    mime = image_kind(data)
    return hashlib.sha256(data).hexdigest(), f"data:image/{mime};base64," + base64.b64encode(data).decode("ascii")


def prompt_for(fixture, panel):
    return "\n".join([
        fixture["story"], fixture["style"], fixture["continuity"],
        fixture["references"]["hero"], fixture["references"]["cat"],
        "参考图仅锁定角色造型，重新构图；不要复制参考图姿势或背景。",
        f'镜头：{panel["shot"]}。动作：{panel["beat"]}',
    ])


def generate(payload, key):
    request = Request(ENDPOINT, data=json.dumps(payload).encode(), headers={
        "Authorization": "Bearer " + key, "Content-Type": "application/json",
    }, method="POST")
    with build_opener(NoRedirect()).open(request, timeout=120) as response:
        raw = response.read(MAX_RESPONSE_BYTES + 1)
        request_id = response.headers.get("x-request-id")
    if len(raw) > MAX_RESPONSE_BYTES:
        raise ValueError("响应超过上限")
    result = json.loads(raw)
    if result.get("error") or len(result["data"]) != 1:
        raise ValueError("未返回恰好一张图片")
    item = result["data"][0]
    data = base64.b64decode(item["b64_json"], validate=True)
    kind = image_kind(data)
    return data, kind, request_id, item.get("size")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True, help="必须是不存在的新目录")
    parser.add_argument("--execute", action="store_true", help="明确授权发出真实付费请求")
    parser.add_argument("--budget-fen", type=int, help="已确认的本次预算（人民币分）")
    parser.add_argument("--panel", choices=["P01", "P02", "P03"], action="append",
                        help="仅运行指定分镜，可重复指定；默认运行全部三格")
    parser.add_argument("--hero", type=Path)
    parser.add_argument("--cat", type=Path)
    args = parser.parse_args()
    fixture = json.loads(FIXTURE.read_text(encoding="utf-8"))
    panels = fixture["panels"]
    if [p["id"] for p in panels] != ["P01", "P02", "P03"]:
        parser.error("测试包必须恰好包含 P01–P03")
    if args.panel:
        panels = [panel for panel in panels if panel["id"] in args.panel]
    estimate = PRICE_FEN * len(panels)
    refs = []
    key = ""
    if args.execute:
        key = os.environ.get("ARK_API_KEY", "").strip()
        if not key or not args.hero or not args.cat or (args.budget_fen or 0) < estimate:
            parser.error(f"真实运行需要 ARK_API_KEY、两张授权参考图及至少 {estimate} 分的已确认预算")
        try:
            refs = [read_reference(args.hero), read_reference(args.cat)]
        except (OSError, ValueError) as error:
            parser.error(f"无法读取参考图：{error}")
        if refs[0][0] == refs[1][0]:
            parser.error("两个角色必须使用不同的参考图")
    try:
        args.out.mkdir(parents=True, exist_ok=False, mode=0o700)
    except OSError as error:
        parser.error(str(error))
    manifest = {
        "benchmark": fixture["id"], "model": MODEL,
        "mode": "live" if args.execute else "offline_plan",
        "estimated_max_fen": estimate, "billing_verified": False,
        "reference_sha256": [ref[0] for ref in refs], "panels": [],
    }
    for panel in panels:
        payload = {
            "model": MODEL, "prompt": prompt_for(fixture, panel),
            "size": "1792x1344", "response_format": "b64_json", "watermark": True,
        }
        entry = {"id": panel["id"], "review": panel["review"], "request_without_images": payload, "status": "not_sent"}
        manifest["panels"].append(entry)
    report = args.out / "manifest.json"
    write_json(report, manifest)
    if not args.execute:
        print(f"离线计划已写入 {report}；0 次 API 调用。")
        return 0
    for entry in manifest["panels"]:
        start = time.monotonic()
        entry["status"] = "submitted_outcome_unknown"
        write_json(report, manifest)
        try:
            data, kind, request_id, size = generate({
                **entry["request_without_images"], "image": [ref[1] for ref in refs],
            }, key)
            file = args.out / f'{entry["id"]}.{kind}'
            file.write_bytes(data)
            entry.update(status="image_received", file=file.name, request_id=request_id, size=size)
        except HTTPError as error:
            entry.update(status="http_error_check_billing", http_status=error.code)
            with error:
                try:
                    code = json.loads(error.read(8192))["error"]["code"]
                except (OSError, ValueError, KeyError, TypeError):
                    code = None
            if isinstance(code, str) and re.fullmatch(r"[A-Za-z][A-Za-z0-9_.-]{0,100}", code):
                entry["provider_error_code"] = code
        except (URLError, OSError, ValueError, TypeError, KeyError, AttributeError):
            entry["status"] = "failed_outcome_unknown"
        entry["elapsed_ms"] = round((time.monotonic() - start) * 1000)
        write_json(report, manifest)
        if entry["status"] != "image_received":
            print(f'{entry["id"]} 未完成：已停止，无自动重试；请核对账单与 {report}')
            return 1
    print(f"已收到 {len(panels)} 格，等待人工评分及账单核对：{report}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
