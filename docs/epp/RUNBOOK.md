# EPP operator runbook

What to do when an EPP alert fires, and how to carry out the routine operations. Every setting and limit named here is in [POLICY_REFERENCE.md](POLICY_REFERENCE.md); this page says what to look at and what to change, and links there for the rules.

- **Alerts** are in [`prometheus/rules/epp.rules.yml`](../../prometheus/rules/epp.rules.yml). Each links to its section below. `critical` pages someone now, `warning` is looked at the same day, `info` is for a ticket.
- **The dashboard** is *EPP server* in Grafana ([`grafana/dashboards/epp.json`](../../grafana/dashboards/epp.json)), provisioned with the local stack (`docker compose --profile full up`).
- **Admin API calls** below need the permission named; with Auth0 off, the static admin token holds them all. `$API` is the admin API, `$CLID` the registrar, `$LOGIN` an EPP login.

---

## Alerts

### EPP server down

`EPPServerDown`: Prometheus cannot scrape a node's ops port for 2 minutes.

1. Is the process up? `GET /healthz` on the ops port (`EPP_OPS_PORT`, 9700). If it answers, the scrape path is the problem (network, Prometheus config), not the server.
2. If not, read the node's last logs. A node that will not start says why on its last lines: a configuration error (every one is listed, ADR 0018), the database unreachable, the schema guard, the repository ID changed (ADR 0017), or the server certificate missing.
3. `GET /readyz` answers 503 while a node starts or drains; the load balancer stops sending it sessions, which is expected during a deploy.

Registrars' sessions on a node that died are gone; their leases expire from the session registry within `EPP_SESSION_LEASE` (90s), after which they count against no cap.

### Rotate the server certificate

`EPPServerCertExpiresIn30Days` (warning), `EPPServerCertExpiresIn7Days` (critical), `EPPServerCertReloadFailing`.

Write the new key, then the new certificate, over the files at `EPP_TLS_KEY_PATH` and `EPP_TLS_CERT_PATH`. Each node picks them up within `EPP_TLS_RELOAD_INTERVAL` (1m) without dropping a session ([POLICY_REFERENCE.md § Server settings](POLICY_REFERENCE.md#server-settings-environment)). Check `epp_server_cert_not_after_timestamp_seconds` has moved on every node.

If `EPPServerCertReloadFailing` fires, the files on that node do not parse, do not match, or fail the checks; the node keeps serving its current certificate. Fix the files; the next check picks them up.

### A registrar certificate is expiring

`EPPClientCertExpiresIn30Days` (info), `EPPClientCertExpiresIn7Days` (warning), per registrar and login, from the certificate each login last logged in with. That is per node and kept until the login logs in again or the node restarts: a login that has switched to a new certificate but not logged in since still shows the old one, so check the registrar's pins (`GET $API/registrars/$CLID/epp`) before chasing it. The registry also records an `epp.certificate.expiring` event 30 and 7 days before a pin's end ([§ Events](POLICY_REFERENCE.md#events)).

The registrar pins its next certificate before the current one expires: `POST $API/registrars/$CLID/epp/certificate-pins` with the new certificate (`epp:credentials:admin`). Up to three pins are usable at once, so the next can be pinned ahead of the switch. Once the registrar has switched, retire the old pin (`POST …/certificate-pins/{id}/retire`, `{"kind": "normal"}`). See [§ Rotate a registrar's credentials](#rotate-a-registrars-credentials).

### A policy store is degraded

`EPPPolicyStoreDegraded`: a node cannot reach Redis for `store` (`sessions`, `lockout`, `rates`, `failed_creates`) and is counting on its own (fail-open, ADR 0013). `EPPSessionRegistryRenewalsFailing` usually fires with it.

Nothing is refused because of it, but caps hold per node rather than across the cluster: with N nodes, up to N times a session cap, rate or quota can pass. Restore Redis (`REDIS_HOST`, `REDIS_PORT`). When it answers, each node puts its sessions back within one heartbeat, and the gauge returns to 0 on its own. Lockouts and suspensions a node made on its own while degraded last their time and cannot be lifted through the API.

### Credentials or policies are stale

`EPPCredentialsStale`, `EPPPoliciesStale`: a node has not loaded registrar credentials, or EPP policies, for over 5 minutes (it tries every `EPP_CREDENTIAL_REFRESH_INTERVAL`, 30s).

The node keeps the set it last loaded, so open sessions are unaffected, but admin API changes do not reach it: a retired credential still works there, a new limit does not apply. New logins still check the database directly. Look for the database being unreachable from that node (`epp_credential_refresh_errors_total`, `epp_policy_refresh_errors_total`, and the node's logs).

### Audit records are failing

`EPPAuditRecordsLost` (critical): a node could not write EPP audit records at all. `EPPAuditWritesRetrying`: transform records could not be written before their response and were queued, or a queued batch keeps failing. `EPPEventsLost`: outbox events (lockouts, suspensions, quota, closes) could not be written; what they record still happened.

The audit log is in the database (`epp_transactions`), so these are database failures from that node: connections (`EPP_DB_MAX_OPEN_CONNS`), disk, or permissions. Lost records cannot be recovered; the node's logs name the svTRIDs. Fix the database, and the retrying records are written.

### A login was suspended

`EPPLoginSuspended`: a login was suspended for creating registered names past its failed-create budget ([§ Failed creates](POLICY_REFERENCE.md#failed-creates)). `EPPFailedCreateSpike` (info) shows a registrar with many such creates before any suspension.

1. See who and why: `GET $API/epp/suspensions?clid=$CLID` (`epp:policy:admin`) gives the scope (the registrar's own strikes or its family's) and when it ends. The `epp.login.suspended` event has the source address and strikes.
2. Look at the registrar's daily counts: `GET $API/registrars/$CLID/epp/create-outcomes`.
3. Usually nothing more: the suspension ends after 15 minutes. If the registrar has fixed its client, lift it ([§ Lift a suspension or a lockout](#lift-a-suspension-or-a-lockout)). If it keeps happening, give the registrar a stricter policy ([§ Change a registrar's limits](#change-a-registrars-limits)).

### A lockout storm

`EPPLockoutStorm`: many logins refused while locked out. `EPPLoginFailureStorm`: many failed logins.

`epp_login_failures_total{reason}` says why logins fail: a wrong password (counts towards lockouts), an unknown login, a source not allowed, a certificate not pinned, a registrar that is not connected (`registrar_not_connected`: its credentials are right and its onboarding is not finished; `PUT $API/registrars/{clid}/connection/connected` when it is). A storm of one registrar's wrong passwords is usually a client deployed with an old password; a storm of unknown logins or unpinned certificates from many sources is someone probing, and is refused before any password is checked. `GET $API/epp/lockouts?clid=` lists the locked (login, source) pairs.

For a registrar's own misconfigured client: once it is fixed, lift the lockouts ([§ Lift a suspension or a lockout](#lift-a-suspension-or-a-lockout)).

### A cap is saturated

- `EPPNodeConnectionCapReached`: a node refused connections at `EPP_MAX_CONNECTIONS` or `EPP_MAX_HANDSHAKES`. Add nodes, or raise the cap if the node has room (memory, file descriptors).
- `EPPSessionCapsSaturated` (info): logins refused at a registrar's, login's or family's session cap. If it is one registrar that needs more, give it a policy with more sessions; `GET $API/epp/sessions?clid=` shows what is open.
- `EPPCreateQueueTimeouts`: domain creates refused because no create slot freed within `EPP_CREATE_QUEUE_WAIT` ([§ Create queue](POLICY_REFERENCE.md#create-queue)). Usually a drop: expected for minutes, not hours. If it persists, the database is slow (`epp_command_duration_seconds{command="domain:create"}`), or `EPP_MAX_CREATES_IN_FLIGHT` is too low for the pool.

### Commands are slow

`EPPCheckLatencyHigh`: p99 `<domain:check>` over 250ms for 10 minutes. A check is two lookups against the database however many names it carries, so this is the database or the node's pool: look at the database's load and slow queries, and at whether the node's connections are all in use (creates and checks share `EPP_DB_MAX_OPEN_CONNS`).

---

### TMCH data is stale

`TMCHDataStale`, `TMCHDataNeverFetched`, `TMCHStatusUnreadable`: the stored Trademark Clearinghouse data (ADR 0024 §4) is not current. `TMCHDataStale` means the stored SMD revocation list or DNL list was generated over 36 hours ago; the Clearinghouse publishes both at least daily and the `refresh-tmch` schedule fetches every `TMCH_REFRESH_INTERVAL` (6h), so a day without a newer generation means the feed has been failing or the Clearinghouse has stopped publishing. `TMCHDataNeverFetched` means a feed is configured but a set has never loaded. `TMCHStatusUnreadable` means the admin API cannot read the status table at all, which is the database, not the feed.

A stale SMDRL may accept a revoked signed mark in a sunrise; a stale DNL list may answer a claims check wrongly. Neither stops registrations at once, so this is a same-day fix, but it has a deadline: once the SMD revocation list is 72 hours old (36 hours after this alert), every sunrise create answers 2400 until a newer list is stored.

1. `GET $API/tmch` shows each set's generation and fetch time; a fetch time that keeps moving with a generation that does not means the Clearinghouse is publishing the same list, which is their incident, not ours.
2. Look at the last `refresh-tmch` runs in the Temporal UI (schedule `refresh-tmch`). A failed run's failure message names each set that failed and why: a 401 is the registry's TMDB credentials (`TMCH_USERNAME`, `TMCH_PASSWORD`), a 404 the URL (`TMCH_*_URL`; the pilot and production Clearinghouses differ), a parse error a format change to report to the Clearinghouse.
3. Once the cause is fixed, `POST $API/tmch/refresh` (needs `registry:policy:admin`) fetches at once rather than waiting for the schedule.
4. On an installation that runs no sunrise or claims phase, the feed may stay unconfigured; the alerts do not fire while `tmch_feed_configured` is 0.

**Sunrise creates answer 2400.** A `<domain:create>` in a sunrise is verified against this stored data, and a registry that cannot verify admits nothing. The EPP server's log has the cause on the `EPP command failed` line: `TMCH data has not been fetched yet` (a set was never fetched: configure its URL and refresh by hand, below), `every certificate in the TMCH CA bundle has expired`, `the TMCH certificate revocation list is outside its validity` or `the SMD revocation list is too old to verify against` (generated over 72 hours ago; for each of these refresh by hand, and if the refresh fails, the sections below). `this registry process is not set up to take sunrise registrations` is not the data but the deployment: the EPP server was started without its signed mark reader, Clearinghouse data or trademark record store. A 2306 on a sunrise create is the registrar's mark, not this: the message names the step it failed ([policy reference](POLICY_REFERENCE.md)).

### The TMCH CA bundle is expiring

`TMCHCertificateExpiresIn30Days`: the last certificate of the stored TMCH CA bundle expires within 30 days. ICANN publishes a new bundle well before the old one expires, so either the refresh has not run (see above) or the new bundle is not at `TMCH_CA_URL`. Check [ICANN's TMCH pages](https://www.icann.org/resources/pages/tmch-2012-02-25-en) for the current bundle URL and `POST $API/tmch/refresh` once it is right. A signed mark verified against an expired bundle is refused in a sunrise, so this becomes critical at expiry.

### The TMCH certificate revocation list is expiring

`TMCHRevocationListExpiresIn14Days`, `TMCHRevocationListExpired`: the stored certificate revocation list of the TMCH CA (ADR 0026) is within 14 days of its `nextUpdate`, or past it. The list says which validator certificates no longer count, and a signed mark is checked against it. ICANN issues it for months at a time and replaces it before that date; the `refresh-tmch` schedule fetches it every `TMCH_REFRESH_INTERVAL` and keeps it only if a certificate of the stored CA bundle signed it.

Past `nextUpdate` the list can no longer say a certificate is not revoked, so **every signed mark is refused** and a sunrise accepts nothing. `TMCHRevocationListExpired` is critical for that reason whenever a sunrise is running or about to.

1. `GET $API/tmch` shows the list under `crl`: `generatedAt` is its `thisUpdate`, `expiresAt` its `nextUpdate`, `fetchedAt` the last fetch. A fetch time that keeps moving with an `expiresAt` that does not means ICANN still publishes the same list at `TMCH_CRL_URL`.
2. Look at the last `refresh-tmch` runs in the Temporal UI. The failure message names the set `crl` and why: a 404 is the URL (the pilot and production Clearinghouses publish different lists), "not signed by the TMCH CA" means the list and the bundle at `TMCH_CA_URL` do not belong together (a pilot list beside the production bundle, or the other way round), "outside its validity" means ICANN's published list has itself expired, which is theirs to fix: tell ICANN's TMCH support.
3. Once the cause is fixed, `POST $API/tmch/refresh` (needs `registry:policy:admin`) fetches at once.

When ICANN rolls the TMCH CA over, the new CA's list replaces the stored one as soon as the stored bundle holds the new CA, whatever the two lists' dates. From the same CA only a later list replaces the stored one. Neither alert fires while `tmch_feed_configured` is 0.

### Auto-renew is held for a registrar

`RegistrarAutoRenewHeld`, `RegistrarUnconnectedStateUnreadable`, and the event `registrar.auto_renew_held`: a registrar that is not connected (`provisioned` or `onboarding`, ADR 0028) has passed a bound on auto-renewal, so the expiry loop leaves its domains alone. They are neither renewed nor expired: they keep resolving and stay past their expiry date until the hold ends. Nothing is lost while it stands, and nothing ends it by itself.

The bounds are platform-wide: `autoRenewDays` since the registrar was created on the platform (default 90) and `autoRenewLimit` auto-renewals while not connected (default 500). They limit what a registrar with nobody behind it can run up in renewal charges.

1. `GET $API/unconnected-registrar-rules/standing` lists each held registrar with when, why and how many of its domains are past their expiry date and waiting (also the metric `registrar_auto_renew_held_domains`); `GET $API/domains/expiring?held=only&clid=<clid>` lists those domains. `GET $API/unconnected-registrar-rules` shows the bounds. The event's message carries the same reason.
2. Decide what the registrar is. If it is being onboarded, finish the onboarding: once it is `connected` the hold no longer applies and the next expiry run renews or expires its domains under the ordinary rules. Its renewals to date are in the lifecycle events (`domain.auto_renewed`, with the quote); how they are settled is agreed with the registrar at onboarding.
3. If it will not connect soon and the domains should keep renewing, raise the bounds: `PUT $API/unconnected-registrar-rules` with all three values (needs `registry:policy:admin`). This releases every hold; the next run decides each registrar again, and one still past a bound is held again with a new event.
4. If the registrar is never going to connect, its domains need a sponsor: that is a transfer decision for the registry, not something the hold resolves. Setting `autorenew` off on the registrar and raising the bounds lets its domains expire through the ordinary lifecycle.

`RegistrarUnconnectedStateUnreadable` means the admin API cannot read this state at all, so neither alert here can fire: look at the database and the admin API's log, not at a registrar.

### An unconnected registrar's poll queue is deep

`RegistrarPollQueueDeep`, and the event `registrar.poll_queue_warning` (raised by the daily `reconcile-registrars` run, once a day while it holds): a registrar that is not connected has at least `pollQueueWarning` poll messages waiting (default 1000). Messages are queued from the day a registrar is provisioned and read when it connects; nothing caps the queue, so this warning is the only brake.

1. `GET $API/unconnected-registrar-rules/standing` lists the queues, deepest first.
2. A deep queue usually means many of the registrar's domains are changing hands or state without it: transfers away that were auto-approved (a registrar that is not connected cannot answer a transfer request, so each is approved when its pending period ends), auto-renewals, or deletions. Check which with `GET $API/events/search?subject=<clid>` and the registrar's domains.
3. If the registrar is being onboarded, tell it what is waiting: it reads the queue with `<poll>` once connected, oldest first.
4. If the depth is expected (a large portfolio migrated in under a registrar still onboarding), raise `pollQueueWarning` with `PUT $API/unconnected-registrar-rules`. Note that this also releases every auto-renew hold.

## Tasks

### Mark a registrar as TMCH tested

A registration under claims from a registrar that has not completed integration testing with the Trademark Clearinghouse is refused (TMCH Requirements §1.4). The registry records that it has, per registrar, platform-wide; both calls need `registry:policy:admin`.

- **Tested.** `PUT $API/registrars/$CLID/tmch-tested` records it as of now; `{"testedAt": "2026-11-03T00:00:00Z"}` records the date the Clearinghouse confirmed. A date still to come is refused.
- **Not tested.** `DELETE $API/registrars/$CLID/tmch-tested` removes the date.

`GET $API/registrars/$CLID` shows it as `TMCHTestedAt`. A profile update (`PUT $API/registrars/$CLID`) never changes it. Every change is recorded as an outbox event.

### Rotate a registrar's credentials

All under `$API/registrars/$CLID/epp` (`epp:credentials:admin`); the rules are in [§ Credentials](POLICY_REFERENCE.md#credentials-admin-api).

- **Password.** `POST …/logins/$LOGIN/passwords` with no body generates one and returns it once. Two passwords are usable at a time, so the registrar can switch over; then retire the old one with `{"kind": "normal"}`. A registrar can also change its password itself with `<newPW>` at login.
- **Certificate.** Pin the new one (`POST …/certificate-pins`), let the registrar switch, retire the old pin.
- **Allowed network.** Add the new one (`POST …/allowed-networks`), then retire the old.
- **Compromise.** Retire the credential with `{"kind": "compromise"}`: it stops working at once, and every session that used it ends within `EPP_CREDENTIAL_REFRESH_INTERVAL`.

Every change is recorded as an outbox event.

### End sessions

`epp:sessions:admin`. `GET $API/epp/sessions?clid=$CLID` lists live sessions across every node. `DELETE $API/epp/sessions/{id}` ends one; `DELETE $API/epp/sessions?clid=$CLID` (or `login`, `client_ip`, `credential_id`) ends every one that matches. Both answer 202: the node holding a session closes it within moments. See [§ Sessions](POLICY_REFERENCE.md#sessions).

### Change a registrar's limits

`epp:policy:admin`. A registrar's limits are its policy's ([§ Policies](POLICY_REFERENCE.md#policies)); there are no per-registrar overrides.

1. `GET $API/registrars/$CLID/epp/policy` shows what applies: its policy, and its family's. A family with no policy only groups and limits nothing; `PUT $API/registrar-families/{name}/epp/policy` `{"policy": "{name}"}` limits it, `{"policy": ""}` stops.
2. Create or change a policy: `PUT $API/epp/policies/{name}` with every limit.
3. Assign it: `PUT $API/registrars/$CLID/epp/policy` `{"policy": "{name}"}`; `"default"` removes the assignment.

Every node applies the change within `EPP_CREDENTIAL_REFRESH_INTERVAL`, to the next command and the next login. Open sessions stay open under a lowered session cap.

### Lift a suspension or a lockout

- **Suspension** (failed creates; `epp:policy:admin`): `DELETE $API/registrars/$CLID/epp/logins/$LOGIN/suspension`. It ends at once on every node and clears the strikes that caused it; if the registrar is still over budget, escalation starts again from the first strike.
- **Lockout** (failed passwords; `epp:credentials:admin`): `DELETE $API/registrars/$CLID/epp/logins/$LOGIN/lockouts` clears the login's lockouts from every source.

Both are recorded first as outbox events with you as actor. A suspension or lockout a node made on its own while Redis was down is not reached, and ends on its own.

### Drain a node

Send it SIGTERM (a rolling deploy does). `/readyz` answers 503 at once, so the load balancer stops sending it sessions; idle sessions close, in-flight commands get `EPP_DRAIN_TIMEOUT` (30s) to finish, and what is still open then is closed. Registrars reconnect to the other nodes. Their sessions leave the session registry as they close, so session caps free up straight away.

### Load and drop tests

`cmd/tools/eppload` drives an EPP server with many sessions, to measure it or to rehearse a drop. Run it against a test environment, never production: `create` and `drop` register domains. It logs in as one login, whose client certificate must be pinned and whose source network allowed ([§ Credentials](POLICY_REFERENCE.md#credentials-admin-api)); the password is read from `EPP_PASSWORD`.

```bash
EPP_PASSWORD=... go run ./cmd/tools/eppload -addr epp.test.example:700 -cert client.pem -key client-key.pem -login registrar1 -scenario check -sessions 8 -duration 1m
```

| Scenario | What every session does | What to read |
|---|---|---|
| `check` | `<domain:check>`s of `-check-names` (50) generated names | Checks per second and p99 latency (the target is 250ms), and `rate-limit` refusals once the registrar's check rate is reached |
| `create` | Creates new names under `-tld`, with `-registrant`, `-contacts admin=…,tech=…` and `-authinfo` | Creates per second, `create-queue` refusals (2400) when the node's slots are taken, the create quota (2308) |
| `drop` | Races, from `-at`, to create the names in `-names` (one per line), round robin, as a dropcatcher does | Who won each name and when after the start, the 2302s before the release, and the failed-create escalation: holds, `failed-creates` closes (2502) and the 2501 of a suspended login |

The report (`-json` for JSON) has each command's count, rate, result codes and p50, p95, p99 and maximum latency, the refusals by `<extValue>` reason, and how often the server ended a session. With `-reconnect` (the default) a session the server ends logs in again, as a client would, so a drop run shows the whole escalation. Watch the *EPP server* dashboard while it runs.

A drop rehearsal: delete a set of test domains, let their redemption and pending delete periods run out (set them short on the test TLD's phase), and start `drop` before the purge loop's next scheduled run. The names are released at a random offset within its 45-minute window and in a random order ([§ Release of deleted names](POLICY_REFERENCE.md#release-of-deleted-names)), so no session can aim for the moment.

### Refresh the TMCH data by hand

`POST $API/tmch/refresh` (needs `registry:policy:admin`) fetches the Clearinghouse's CA bundle, its certificate revocation list, the SMD revocation list and the DNL list and stores each set the Clearinghouse has regenerated, as the `refresh-tmch` schedule does. The answer says what each set did (`refreshed`, `unchanged`, `failed`); 409 means the installation has no feed (`TMCH_USERNAME`, `TMCH_PASSWORD`), 502 that at least one set could not be fetched or stored: that set keeps its previous copy, the sets that succeeded in the same run are stored. `GET $API/tmch` shows what is stored.

### Fuzz the frame decoder

`make fuzz-epp` (`FUZZTIME=1m` each by default) fuzzes the frame scanner (`FuzzScanFrame`), the whole command pipeline of a logged-in session (`FuzzDispatch`: every frame is answered and none panics the server), and the schema models against xmllint (`FuzzModelsAgreeWithXmllint`). The seeds are the schema corpus; a failing input is saved under `internal/interface/epp/testdata/fuzz` and replayed by `go test` until fixed.

