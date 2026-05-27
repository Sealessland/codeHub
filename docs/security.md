# Security Design

## Current MVP

The current implementation covers the first security layer needed for a runnable backend:

- password hashing with PBKDF2-HMAC-SHA256
- signed JWT access tokens
- workspace membership authorization checks

This keeps the MVP secure enough for local development while staying dependency-free.

## Planned V2 Security Stack

### API Layer

- JWT authentication
- RBAC authorization
- audit logs
- nonce and timestamp checks for anti-replay protection

### Edge-Cloud Transport

- TLS or mTLS between platform and agent
- certificate validation on both sides
- connection-level identity binding

### Sensitive Data

- AES-GCM encryption for task secrets before persistence
- RSA-encrypted session key exchange for bootstrap demos
- centralized secret-loading policy for runtime config

## Interview Framing

The key point is that security is treated as a layered system:

1. identity
2. authorization
3. transport encryption
4. secret-at-rest protection
5. auditability
6. anti-replay protections

