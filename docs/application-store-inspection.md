# Store Inspection Application

## Scenario

This project is now scoped as a lightweight edge application for store shelf inspection.

Typical flow:

1. A store-side edge box is connected to one or more cameras.
2. The cloud control plane submits a `store_image_inspection` task.
3. The scheduler selects an online edge node tagged with `camera=true`.
4. The edge agent executes a local inspection command or model wrapper.
5. The task returns a structured JSON result for shelf, price tag, or display status.

## Why This Scenario Fits

- It uses edge execution because image data is generated near the camera.
- It benefits from low latency and reduced bandwidth.
- It maps naturally to task scheduling, retries, and audit logging.

## Task Example

See [examples/store-inspection-task.json](/home/sealessland/backend/examples/store-inspection-task.json).

The demo command wrapper is:

- [scripts/demo/store_inspection_stub.sh](/home/sealessland/backend/scripts/demo/store_inspection_stub.sh)

It emits JSON so the current `task.result` can directly hold inspection output.

