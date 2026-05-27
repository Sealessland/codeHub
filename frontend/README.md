# Genie EdgeCloud Console

A minimal Vite + React operational hello console for the Genie EdgeCloud Task Platform.

## Prerequisites

Install dependencies first:

```bash
npm install
```

## Commands

- `npm run dev` — start the Vite dev server  
- `npm run build` — build for production  
- `npm run preview` — preview the production build locally

## Local Development

1. Start the Go API server (default `:8080`, or override with `HTTP_ADDR`):

   ```bash
   HTTP_ADDR=:18080 go run -buildvcs=false ./cmd/api-server
   ```

2. Run the Vite dev server with the proxy target set:

   ```bash
   VITE_API_PROXY_TARGET=http://127.0.0.1:18080 npm run dev
   ```

3. Leave the **API Base URL** field blank (same-origin).  
   Vite proxies `/healthz` and `/api/v1` to `VITE_API_PROXY_TARGET` automatically.
4. Click **Check /healthz** to verify connectivity to the backend.

## Notes

- The API Base URL field defaults to same-origin when left blank, which is also correct when the frontend is served by the Go backend in production.
