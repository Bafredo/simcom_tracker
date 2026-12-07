# Remediation rollout

## Before release

- Revoke and replace the previously committed Resend and TextSMS credentials in the provider consoles. Removing source defaults does not revoke leaked values or remove Git history. Configure replacement credentials using the deployment secret store; do not paste them into code or reports.
- Configure exactly one email transport: `RESEND_API_KEY` / `RESEND_FROM`, or SMTP host, port, from, optional authentication and TLS mode. SMTP verifies certificates; do not disable certificate verification. Set `PUBLIC_APP_URL` to the public HTTPS app URL, optionally ending in `/track`. The production compose overlay derives it from `APP_DOMAIN`.
- Take a database backup and run a restore drill. Review authentication/audit logs for use of the prior OTP bypass and reset credentials for affected accounts. Provider delivery, Google client configuration and domain DNS must be checked using controlled staging accounts.

## Migration and rollout

1. Deploy backend and web/mobile clients together so email+code activation is supported consistently. Keep hardware commands disabled until the tracker has passed physical tests.
2. Migration 009 conservatively marks all previously inactive accounts as suspended: historical data cannot distinguish a registration awaiting email from an administrator's suspension. It also revokes pre-upgrade sessions/challenges. Active users sign in again.
3. Review inactive users before enabling them in administrator People management. Do not bulk enable all inactive users. A legitimate pending user can be enabled explicitly by an administrator. If every historical administrator is inactive, an operator with database access must review and enable one known administrator in a transaction:

   ```sql
   BEGIN;
   UPDATE users
   SET is_active=true, disabled=false, auth_version=auth_version+1, updated_at=NOW()
   WHERE LOWER(email)=LOWER('REVIEWED_ADMIN_EMAIL') AND role='admin';
   -- Check that exactly the intended row was updated before committing.
   COMMIT;
   ```

   `ADMIN_EMAIL` / `ADMIN_PASSWORD` bootstraps a new administrator only; it deliberately does not override suspension of existing administrators.
4. Check readiness, HTTPS, `/track` assets, activation confirmation at `/activate` and `/track/activate`, new-user email activation, expired/replayed proof rejection, forgot-password recovery and Google+password login for the same account.
5. Verify suspension immediately rejects existing access/refresh credentials and does not issue self-activation/recovery challenges. Verify ownership transfer removes the former owner's history and live access.
6. Monitor 401/403/429/503 rates and delivery-failure logs. Failures are logged without recipient PII or OTPs. Delivery alerts are best effort; battery throttling is process-local and can duplicate after a restart.

## External acceptance gates

- Resend/SMTP delivery, TextSMS delivery and fallback, and real Google sign-in with staging credentials.
- Android and iOS: Google consent, secure storage, background/reconnect, OTP entry/autofill, large text and password recovery.
- Tracker: GNSS cold/warm start, battery readings including zero, network outage/replay, signed command expiry/retry and physical acknowledgement. Test power interruption and transfer while a command is in flight before enabling hardware control.
- Production restore/rollback rehearsal and post-release monitoring. Keep an explicit list of passed devices and software versions.

No hardware was available during this implementation. These gates cannot be certified by unit tests, simulators or a build alone.
