# End-to-end remediation and acceptance plan

Target: production-quality flows with reproducible evidence, rather than an unsupported numerical guarantee.

1. Close OTP bypasses: strict six-digit codes for reset/MFA, activation-only bearer proof, expiry/attempt/replay/version tests against memory and PostgreSQL.
2. Separate suspension from pending activation; block recovery/activation/session use for suspended accounts. Preserve existing disabled accounts during migration. Activate new bootstrap administrators explicitly.
3. Complete activation atomically (proof, account status, optional password). Support email + code and bearer link confirmation. Validate before consuming proof. GET must not consume links. Handle persistence/delivery failures honestly.
4. Unify MFA delivery: track the actual verification channel, never verify a phone using email proof, bound synchronous delivery, invalidate failed challenges, redact recipient/provider details from logs.
5. Remove embedded provider credentials; use configured public application URL; document provider-side rotation as an external prerequisite. Fix SMTP cancellation races.
6. Connect web and Flutter activation, resend, failure recovery and dual authentication. Update browser fixtures to use a local email capture service, exercise activation/recovery and preserve ownership journeys.
7. Apply battery alert policy to HTTP and MQTT ingestion, include zero, retry after failed delivery and avoid alerts to former owners.
8. Synchronize API schemas, deployment routing/environment examples and operational documentation. Tighten quality gates and eliminate lint warnings.
9. Verify: Go race/vet plus PostgreSQL, web lint/unit/build/browser, Flutter analyze/tests, tracker tests/build, contract checks and available deployment smoke checks. Add focused negative, concurrency and delivery-failure regressions.
10. Report verified outcomes and remaining external gates: provider credential rotation, real Google/provider delivery, production rollout/restore and tracker/Android/iOS hardware. Do not claim these passed without evidence.

## Implementation status

Software changes for steps 1–8 are implemented. Step 9 has passing Go/PostgreSQL race/vet, web lint/unit/build/browser, Flutter analysis/tests, firmware/tracker checks, API contract and local HTTPS deployment verification. Evidence and limitations are recorded in `docs/REMEDIATION_REPORT.md`.

Step 10 is delivered as `docs/REMEDIATION_ROLLOUT.md`: provider rotation, real OAuth/provider delivery, production restore/rollout and physical-device acceptance remain explicit external gates. They have not been represented as completed.
