#!/usr/bin/env python3
import argparse
import json
import statistics
import sys
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor, as_completed


def percentile(values, pct):
    if not values:
        return 0.0
    ordered = sorted(values)
    index = int(round((pct / 100.0) * (len(ordered) - 1)))
    return ordered[index]


def run_request(url, method, headers, body):
    req = urllib.request.Request(
        url,
        data=body,
        headers=headers,
        method=method,
    )
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            _ = resp.read()
            latency_ms = (time.perf_counter() - started) * 1000.0
            return {"ok": 200 <= resp.status < 300, "status": resp.status, "latency_ms": latency_ms}
    except urllib.error.HTTPError as exc:
        latency_ms = (time.perf_counter() - started) * 1000.0
        return {"ok": False, "status": exc.code, "latency_ms": latency_ms}
    except Exception:
        latency_ms = (time.perf_counter() - started) * 1000.0
        return {"ok": False, "status": 0, "latency_ms": latency_ms}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", required=True)
    parser.add_argument("--method", default="GET")
    parser.add_argument("--header", action="append", default=[])
    parser.add_argument("--body", default="")
    parser.add_argument("--total", type=int, default=200)
    parser.add_argument("--concurrency", type=int, default=20)
    args = parser.parse_args()

    headers = {}
    for item in args.header:
        if ":" not in item:
            raise ValueError(f"invalid header: {item}")
        key, value = item.split(":", 1)
        headers[key.strip()] = value.strip()
    body = args.body.encode() if args.body else None

    started = time.perf_counter()
    results = []
    with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
        futures = [
            pool.submit(run_request, args.url, args.method.upper(), headers, body)
            for _ in range(args.total)
        ]
        for future in as_completed(futures):
            results.append(future.result())
    elapsed = time.perf_counter() - started

    latencies = [item["latency_ms"] for item in results]
    status_counts = {}
    for item in results:
        status_counts[str(item["status"])] = status_counts.get(str(item["status"]), 0) + 1
    success = sum(1 for item in results if item["ok"])

    print(json.dumps(
        {
            "total": len(results),
            "success": success,
            "failure": len(results) - success,
            "elapsed_s": round(elapsed, 4),
            "rps": round(len(results) / elapsed, 2) if elapsed else 0.0,
            "latency_ms": {
                "min": round(min(latencies), 2) if latencies else 0.0,
                "mean": round(statistics.mean(latencies), 2) if latencies else 0.0,
                "p50": round(percentile(latencies, 50), 2),
                "p95": round(percentile(latencies, 95), 2),
                "p99": round(percentile(latencies, 99), 2),
                "max": round(max(latencies), 2) if latencies else 0.0,
            },
            "status_counts": status_counts,
        },
        ensure_ascii=True,
    ))


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        sys.exit(130)

