#!/usr/bin/env python3
import argparse
import json
import statistics
import sys
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor, as_completed


TERMINAL = {"succeeded", "failed", "canceled", "timeout"}


def percentile(values, pct):
    if not values:
        return 0.0
    ordered = sorted(values)
    index = int(round((pct / 100.0) * (len(ordered) - 1)))
    return ordered[index]


def create_task(base_url, token, workspace_id, index):
    payload = {
        "workspace_id": workspace_id,
        "name": f"perf-e2e-task-{index}",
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
    with urllib.request.urlopen(req, timeout=10) as resp:
        body = json.loads(resp.read().decode())
        return body["data"]["id"], (time.perf_counter() - started) * 1000.0


def get_task(base_url, token, task_id):
    req = urllib.request.Request(
        f"{base_url}/api/v1/tasks/{task_id}",
        headers={"Authorization": f"Bearer {token}"},
        method="GET",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        body = json.loads(resp.read().decode())
        return body["data"]["task"]["status"]


def run_case(base_url, token, workspace_id, index, poll_interval, timeout_s):
    started = time.perf_counter()
    try:
        task_id, create_latency_ms = create_task(base_url, token, workspace_id, index)
    except Exception as exc:
        return {"ok": False, "status": "create_failed", "error": str(exc)}

    deadline = time.perf_counter() + timeout_s
    while time.perf_counter() < deadline:
        status = get_task(base_url, token, task_id)
        if status in TERMINAL:
            total_latency_ms = (time.perf_counter() - started) * 1000.0
            return {
                "ok": status == "succeeded",
                "status": status,
                "create_latency_ms": create_latency_ms,
                "total_latency_ms": total_latency_ms,
                "task_id": task_id,
            }
        time.sleep(poll_interval)
    return {"ok": False, "status": "timeout", "task_id": task_id}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", required=True)
    parser.add_argument("--token", required=True)
    parser.add_argument("--workspace-id", required=True)
    parser.add_argument("--total", type=int, default=20)
    parser.add_argument("--concurrency", type=int, default=5)
    parser.add_argument("--poll-interval", type=float, default=0.1)
    parser.add_argument("--timeout", type=float, default=30.0)
    args = parser.parse_args()

    started = time.perf_counter()
    results = []
    with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
        futures = [
            pool.submit(
                run_case,
                args.base_url,
                args.token,
                args.workspace_id,
                i,
                args.poll_interval,
                args.timeout,
            )
            for i in range(args.total)
        ]
        for future in as_completed(futures):
            results.append(future.result())
    elapsed = time.perf_counter() - started

    create_latencies = [item["create_latency_ms"] for item in results if "create_latency_ms" in item]
    total_latencies = [item["total_latency_ms"] for item in results if "total_latency_ms" in item]
    status_counts = {}
    for item in results:
        status_counts[item["status"]] = status_counts.get(item["status"], 0) + 1

    print(json.dumps(
        {
            "total": len(results),
            "elapsed_s": round(elapsed, 4),
            "throughput_tasks_per_s": round(len(results) / elapsed, 2) if elapsed else 0.0,
            "success": sum(1 for item in results if item.get("status") == "succeeded"),
            "status_counts": status_counts,
            "create_latency_ms": {
                "mean": round(statistics.mean(create_latencies), 2) if create_latencies else 0.0,
                "p50": round(percentile(create_latencies, 50), 2),
                "p95": round(percentile(create_latencies, 95), 2),
                "p99": round(percentile(create_latencies, 99), 2),
            },
            "end_to_end_latency_ms": {
                "mean": round(statistics.mean(total_latencies), 2) if total_latencies else 0.0,
                "p50": round(percentile(total_latencies, 50), 2),
                "p95": round(percentile(total_latencies, 95), 2),
                "p99": round(percentile(total_latencies, 99), 2),
                "max": round(max(total_latencies), 2) if total_latencies else 0.0,
            },
        },
        ensure_ascii=True,
    ))


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        sys.exit(130)

