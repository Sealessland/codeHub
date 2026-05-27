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


def post_task(base_url, token, workspace_id, index):
    payload = {
        "workspace_id": workspace_id,
        "name": f"perf-edge-task-{index}",
        "target_policy": "edge",
        "priority": 5,
        "security_level": "medium",
        "required_tags": {"camera": "true"},
        "resource": {"cpu": 1, "memory_mb": 64},
        "runtime": {"type": "shell", "command": "echo hello genie"},
    }
    req = urllib.request.Request(
        f"{base_url}/api/v1/tasks",
        data=json.dumps(payload).encode(),
        headers={
            "Content-Type": "application/json",
            "Authorization": f"Bearer {token}",
        },
        method="POST",
    )
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            body = json.loads(resp.read().decode())
            latency_ms = (time.perf_counter() - started) * 1000.0
            return {
                "ok": 200 <= resp.status < 300,
                "status": resp.status,
                "latency_ms": latency_ms,
                "task_id": body.get("data", {}).get("id", ""),
            }
    except urllib.error.HTTPError as exc:
        latency_ms = (time.perf_counter() - started) * 1000.0
        return {"ok": False, "status": exc.code, "latency_ms": latency_ms, "task_id": ""}
    except Exception:
        latency_ms = (time.perf_counter() - started) * 1000.0
        return {"ok": False, "status": 0, "latency_ms": latency_ms, "task_id": ""}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", required=True)
    parser.add_argument("--token", required=True)
    parser.add_argument("--workspace-id", required=True)
    parser.add_argument("--total", type=int, default=100)
    parser.add_argument("--concurrency", type=int, default=20)
    args = parser.parse_args()

    started = time.perf_counter()
    results = []
    with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
        futures = [
            pool.submit(post_task, args.base_url, args.token, args.workspace_id, i)
            for i in range(args.total)
        ]
        for future in as_completed(futures):
            results.append(future.result())
    elapsed = time.perf_counter() - started

    latencies = [item["latency_ms"] for item in results]
    success = [item for item in results if item["ok"]]
    status_counts = {}
    for item in results:
        status_counts[item["status"]] = status_counts.get(item["status"], 0) + 1

    print(json.dumps(
        {
            "total": len(results),
            "success": len(success),
            "failure": len(results) - len(success),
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

