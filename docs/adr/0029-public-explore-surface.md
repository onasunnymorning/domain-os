# ADR 0029 — Explore: a public, read-only surface over reference data, and the monthly registry reports behind it

- **Status:** Proposed
- **Date:** 2026-12-21
- **Deciders:** Platform / Registry, Product
- **Amends:** [ADR 0027](0027-ecosystem-reference-data.md) decision 4 (who may read reference data) and, for one source, decision 5 (how a source is replaced)
- **Relates to:** [ADR 0020](0020-rdap-server-architecture.md) (the separate read-only binary this copies), [ADR 0021](0021-rdap-publication-and-redaction.md) (publication decided field by field, before serialisation), [ADR 0022](0022-rdap-access-policies.md) (rate limits for an anonymous service), [ADR 0028](0028-registrar-directory-and-connection.md) (the IANA registrar directory), [ADR 0018](0018-where-configuration-lives.md) (where its settings go), [ADR 0010](0010-database-migrations.md) (the tables are additive)

This ADR is **Proposed**. Decisions 4 to 8 are what the first code was written against, and the rest describe what is still to be built; the list under [Open](#open) has to be settled before it is accepted, and nothing public ships before that.

## Context

Explore answers one question for someone who applied for a new gTLD in the 2026 round: *which registrars already sponsor domains in comparable TLDs?* A visitor finds their application, sees delegated gTLDs that resemble it (its "peers"), and gets the registrars that sponsor domains in those peers, ranked, for one month, with every number traceable to the file it came from. There is no account and nothing to sign in to. On 2026-12-21 the project owner decided it is built in this repository.

Most of what it needs is already here as reference data (ADR 0027, ADR 0028): the 2026 applications (`reference_gtld_applications`), the delegated gTLDs and their operators (`reference_gtld_contracts`), IANA's root data (`reference_root_tlds`) and the registrar directory (`iana_registrars`). Three things are missing, and each runs into a decision already made.

- **The link between TLDs and registrars.** ICANN publishes every gTLD registry's monthly per-registrar report, three months after the month it covers, as one CSV file per TLD and month. Nothing ingests it.
- **A reader who is not signed in.** ADR 0027 decision 4 makes reference data "readable by any authenticated caller", and every data route of the admin API is behind `authMiddleware`.
- **History and correction.** ADR 0027 decision 5 replaces a source whole and keeps one generation. That is right for a list that only has a present. A monthly report is a fact about a month: last month's file is not superseded by this month's, a registry can correct a month it already reported, and a number someone was shown and shared has to stay explainable after that.

The report files, as fetched on 2026-12-21 (`.accountants` and `.accountant`, July and August 2026):

| | |
|---|---|
| Address | `https://www.icann.org/sites/default/files/mrr/{tld}/{tld}-transactions-{YYYYMM}-en.csv` |
| Columns | 39, starting `registrar-name`, `iana-id`, `total-domains`, `total-nameservers` (Registry Agreement, Specification 3) |
| Rows | one per registrar accredited for the TLD, most with no domains (1,657 in `.accountants`), then a row named `Totals` with an empty `iana-id` |
| Reserved IDs | rows for 9995 to 9999 occur, with real volume: 9998 holds 97 of `.accountant`'s 1,621 domains |
| Access | ICANN's `robots.txt` disallows nothing and sets `Crawl-delay: 10` |

All four files add up to their `Totals` row.

## Decision

1. **Explore is a separate, read-only binary.** Like RDAP (ADR 0020 decision 1) it is its own composition root under `cmd/`, with its adapter under `internal/interface/`, calling application services in-process through their ports (INV-18). It connects to the database with a role that can only read, so a defect in a public, anonymous service cannot write. It is not a route group in the admin API: nothing public shares that API's middleware, capacity or failure. It is limited by network as RDAP is (ADR 0022) and answers 429, never 503, when a limit is reached.

2. **Reference data may be read without signing in, through an allowlist and only there.** This amends ADR 0027 decision 4, which otherwise stands: the admin API's reference routes stay authenticated, and refreshing or uploading a source still needs `registry:policy:admin`. The public binary returns response types of its own that name each public field. A field is public because it is on the list, not because it is in a table: adding a column to a reference table publishes nothing, and a test fails when a public response type gains a field that the list does not have. The same list governs what is indexed for search, cached and exported. The first list holds, per source:

   | Source | Public |
   |---|---|
   | 2026 applications | string, U-label, application ID, applicant name, type, status, processing stage, and when they were observed |
   | Delegated gTLDs | A-label, U-label, registry operator name, contract and delegation dates |
   | IANA root data | manager name, shown as "IANA manager" and never as the operator |
   | Registrar directory | IANA ID, name, status |
   | Monthly registry reports | TLD, month, IANA ID, reported name, `total-domains`, row class, the file's address, version and retrieval time |
   | Peer links | the peer, what matches and what differs, and whether a person reviewed it |

   IANA's contacts for a TLD, an applicant's location, anything the registry itself holds (its own TLDs, registrars, domains, contacts, notes) and anything entered by a user are not on it. Explore reads reference tables and nothing else; the read-only role is granted those tables only.

3. **Nothing public reads a publisher on a request path, and no protocol path reads Explore's data.** ADR 0027 decisions 1, 2 and 7 hold unchanged. The worker fetches; the public binary reads what is stored. Explore's numbers decide nothing in the registry: they are shown to a visitor and applied to nothing.

4. **A monthly report is stored as versioned files, not replaced whole.** This is the one source for which ADR 0027 decision 5 does not hold. One row per file received, keyed by TLD, month, kind and the SHA-256 of its bytes, with a version number per TLD, month and kind, where it was fetched from and when, and which parser read it. The original bytes are kept, so any number shown can be reproduced: in Postgres, in a table of their own beside the file rows (`reference_registry_report_originals`), written in the transaction that stores the version. A file is in one of four states:

   | State | Means |
   |---|---|
   | `published` | The version Explore reads. At most one per TLD, month and kind, enforced by the database. |
   | `quarantined` | Received and kept, with its problems; never shown, and never replacing a published version. |
   | `superseded` | Was published; a later valid version took its place. Kept. |
   | `withdrawn` | Was published; an administrator took it back, which republishes its predecessor in the same transaction, or leaves the month with none. |

   Receiving the same bytes again is a no-op, whatever state the version with those bytes has come to: a withdrawn file fetched again stays withdrawn, and a superseded one does not come back. Different bytes for a month that is published are a new version: if valid it becomes `published` and the old one `superseded`, in one transaction; if not, it is `quarantined` and the published version stands. A failed fetch changes nothing. Each registrar's row is stored against its file, so a month's facts are always those of exactly one file. There are two kinds of report, `transactions` and `activity` ("The activity report", below); each has its own versions, and neither supersedes the other. The predecessor of a withdrawn version is the version it superseded, and is published again with the time of the withdrawal as its publication time. Which state a version may leave, and for which, is decided by `entities.RegistryReportFile` (INV-08); every write for one TLD, month and kind is one transaction under an advisory lock for that report.

5. **What a valid report is.** The parser (`internal/infrastructure/reference/registry_transactions.go`) and the constructor it ends in (`entities.NewRegistryTransactionsReport`, INV-08) are the one definition.

   - *Refused whole*, each with a sentinel in `pkg/domain/entities` (INV-09): a header that is not exactly the 39 columns in order; a row with another number of fields; a count that is not a non-negative integer, in any column; an `iana-id` that is not a positive number; an IANA ID listed twice; no `Totals` row, or more than one. A refused file is not a report and gets no version.
   - *Quarantined*: rows that do not add up to the `Totals` row's `total-domains`, and domains under an ID that is neither reserved nor a registrar in IANA's list. These are stored, with the reason, for someone to look at.
   - The `Totals` row is kept as the report's reported total and is never a row.
   - Of the 39 columns only `total-domains` is stored as a column; the rest are in the kept original.

6. **Every row has a class, and only one class is a registrar.**

   | Class | IANA IDs | In a comparison |
   |---|---|---|
   | `sponsor` | any ID IANA's list has as `Accredited` or `Terminated` | ranked; the denominator of every share |
   | `registry` | 9994, 9998, 9999: the registry operator acting as registrar | left out, shown as an excluded volume |
   | `test` | 9995, 9996: pre-delegation testing | the same |
   | `monitoring` | 9997: ICANN's SLA monitoring | the same |
   | `unidentified` | anything else, including an ID IANA lists as `Reserved` (1, 8) | the same; with any domains, the file is quarantined |

   The reserved IDs are named once, in `pkg/domain/entities/reserved_registrars.go`. A reserved ID has its class whatever a list says. Whether an ID is a registrar is passed in to the parser from the stored directory (`entities.RegistryReportRegistrars`); the parser looks nothing up. A registrar terminated since stays a sponsor of the domains an older report gives it.

7. **Calculated values come from one function.** `entities.NewExploreComparison` takes a selection of one to five TLDs, one month and the published reports, and returns everything Explore shows that is not read straight from a source: sponsored domains, sponsoring registrars, the counts per TLD and combined, each registrar's share and peer coverage, the top-five concentration with the number of registrars it covers, the volumes left out by class, and the reconciliation to the reported totals. The public API, the pages, and any assistant or MCP tool added later call it; none computes a share, a rank or a total of its own, in Go, in SQL or in the browser. It is in the domain layer, not in `internal/application/services`, because it is pure and because its result is what the service's port returns: an adapter may import the domain and may not import the services package (INV-18). Its rules:

   - *Sponsored domains* are the sum of `total-domains` over the sponsor rows of the selected TLDs for the one month. Month-end counts are never added across months.
   - *Sponsoring registrars* are the distinct IANA IDs with at least one domain in any selected TLD.
   - *Ranking* is by sponsored domains, most first, then by IANA ID as a number, lowest first.
   - *A share that cannot be calculated is "Unavailable", and a zero that was reported is 0.* A registrar a report lists with no domains stays in the result, with 0 and a share of 0.00%; with no sponsored domains at all, every share is unavailable. A cell says whether the report listed the registrar.
   - *Months are never mixed and a peer is never dropped.* If one selected TLD has no published report for the month, or only a quarantined one, the result is `unavailable` with which TLD and why, and carries no numbers, the other TLDs' included.
   - *It reconciles.* The reported totals of the selected files equal the sponsored domains plus the excluded volumes, and the result says so.
   - *It is deterministic.* The same selection, month and file versions give the same result, whatever order they are passed in.

   A share is carried as the two counts it is made of and rounded in one place, to two decimals half up; its JSON carries the rounded value beside the counts, so a page shows it and does not divide. Rounded shares need not add up to 100.00%. An unavailable comparison is serialised without any count, so that a number that was never calculated cannot be read as a reported zero.

8. **The fetcher is a polite client.** ADR 0027 decision 7 applies with this source's own number: one request at a time and never less than ten seconds apart, which is the crawl delay ICANN's `robots.txt` asks for, and never on a request path.

   - *The spacing is kept where the request is made, not by whoever calls.* The fetcher (`reference.RegistryReports`) holds a turn from before a request until the spacing after it has passed: its own process's, and a session-level advisory lock in Postgres (`postgres.RegistryReportFetchGate`) that every worker of the installation takes. Two runs at once, on one worker or on several, are therefore spaced like one. A request that fails, or that answers 404, is a request, and the next one keeps its distance from it too. The pause is not cut short when the caller gives up.
   - *The spacing can be raised and never lowered.* `ICANN_REGISTRY_REPORTS_SPACING` is read as at least ten seconds and at most five minutes; the fetcher applies the same floor to whatever it is given (`entities.RegistryReportFetchSpacing`).
   - *What comes back is one of four things.* A 404 is `entities.ErrRegistryReportNotPublished`: the expected answer for a month ICANN has not published yet, not a failure, and nothing is stored. A redirect is followed by the fetcher itself, at most five times, only to the host first asked and always over the scheme first asked: ICANN answers a file it does not have with a redirect to the same path under `/en` over plain http, which leads back to https and ends in the 404 (seen 2027-01-02), so refusing that redirect made every missing month a failed fetch. The hops of one request are not spaced apart. Any other status but 200, and a request that gets no answer, is a failed fetch. A body over `entities.RegistryReportMaxBytes`, or one the parser refuses (decision 5), is refused: it gets no version. Anything else is a report, kept byte for byte as received and stored as decision 4 says. In every case but the last what is published stands.
   - *It says who it is.* The `User-Agent` names the client, and carries how to reach whoever runs the installation when `ICANN_REGISTRY_REPORTS_CONTACT` is set. It is never taken from anywhere else, and unset sends none.
   - *One workflow, run two ways.* `refresh-registry-reports` plans in one activity and then runs one activity per report, one after the other, so a run that is interrupted goes on at the report it had reached. On its schedule (`ICANN_REGISTRY_REPORTS_INTERVAL`, a week by default) it asks for what is due: for every TLD that has a report stored, and for each kind of report, the months after the latest one stored of that kind, and it stops a TLD's kind at its first month that is not stored, whether that month is not published yet, failed or was refused, so that no month is left behind a later one. Launched with TLDs and a month range it is the backfill, of at most 500 reports, of both kinds unless it names one. A backfill may name `earliest` as its first month (`entities.RegistryReportFromEarliest`): each TLD is then asked for from the month it was delegated, which the plan reads from ICANN's gTLD list in the reference data (ADR 0027, `GTLDContract.DelegatedOn`; `entities.NewRegistryReportRefsFromDelegation`), to the month named or the last one that has ended. No request is made to find a first month, and a TLD with no delegation date stored is refused before anything is asked for, as is a selection of more than 500 reports: a TLD delegated before about 2006 still needs its first month named. The admin API has such a launch planned before it starts the workflow (`interfaces.RegistryReportPlanner`), so these refusals are a 400 with the reason and not a run that failed. One report's outcome never stops the others; a run in which a request failed or a file was refused fails at the end, so that it is seen.
   - *A report is not read against an empty directory.* With no registrar in `iana_registrars` every registrar would be unidentified and every transactions report quarantined (decision 6), and bytes are read once. A run that has transactions reports to ask for fails before it asks for anything; an activity report names no registrar and is read without the directory; a scheduled run with nothing due ends well whatever the directory holds.

   The source has a URL setting with ICANN's address as its default and `off` to disable it (ADR 0018), `ICANN_REGISTRY_REPORTS_URL`. The schedule exists on every installation and asks for nothing where the source is off.

9. **Every number shown carries its source and its class of evidence.** A reported value links to the file version it came from; a calculated value names the method (decision 7); a peer says whether a person reviewed it. A shared link holds the selection, the month and where the visitor came from, and nothing they typed. When the published version is newer than the one a link was made against, the page shows the revision date.

10. **The applications and the registrar directory keep what they said before, as periods.** Both are still replaced whole (ADR 0027 decision 5), and the tables their readers use are unchanged. Beside each is a history that the replacing transaction writes under the source's lock, before it deletes anything: `reference_gtld_application_observations` (application ID, the fields decision 2 makes public, `observed_at`, `last_observed_at`) and `iana_registrar_names` (IANA ID, name, status, `first_seen`, `last_seen`). A row is one state and the time it was seen in it, from the first upload or refresh that showed it to the last.

    - *What a replacement adds is decided in one place*, `entities.PlanGTLDApplicationObservations` and `entities.PlanIANARegistrarNames`: a thing shown as the stored list had it only has the end of its open period moved; a thing that is new, changed, or back after a list without it opens a period; nothing is ever deleted. So an identical upload or an unchanged refresh adds no row, and a thing a later list drops keeps its periods, the last one ending where it was last seen.
    - *The times are this installation's*: the upload time for applications (D7) and the fetch time for the registrar list. A fetch that found the list unchanged counts as a sighting.
    - *An entry IANA marks `Reserved` is kept like any other*, as the directory keeps it.
    - *A history is not extended backwards.* An upload older than the stored one, or a list fetched before the stored one was last fetched, is refused with `entities.ErrReferenceOutOfOrder` and writes nothing (409 on the upload and refresh routes). It is not reported as an unchanged refresh. Two writers at once produce one, and so does a node whose clock is behind the one that wrote last. One at the same instant corrects the stored one.
    - *What was stored before the history existed is not lost by the first replacement*: each stored row gets a period dated by its source's header in `reference_sets`.
    - *Reading*: `repositories.GTLDApplicationHistoryRepository` and `repositories.IANARegistrarNameRepository`. A report row of a past month is shown under the name `entities.IANARegistrarNameIn` gives for that month, which also says whether a refresh saw that name then or it is only the nearest one known.

## What exists so far

Written with this ADR. The public routes came later and are under [The public read service](#the-public-read-service); there is still no page:

- `pkg/domain/entities/registry_report.go`: `ReportMonth`, the row classes, `RegistryTransactionsReport` and its constructor.
- `internal/infrastructure/reference/registry_transactions.go`: the parser, tested against the four real files (`testdata/`, provenance in `PROVENANCE.md`), which reconcile to ICANN's reported totals of 1,796 and 1,807 for `.accountants` and 1,476 and 1,621 for `.accountant`.
- `pkg/domain/entities/explore_comparison.go`: `NewExploreComparison`, tested against the synthetic acceptance fixture of the product brief and against the real files.

- `pkg/domain/entities/registry_report_file.go`: a file version, its four states and the moves between them, and coverage per TLD and month.
- `internal/interface/rest/registry_report_controller.go` behind `interfaces.RegistryReportAdminService` (`services.RegistryReportAdminService`): the administrator's five routes under `/reference/registry-reports` (the series by TLD and kind, a TLD's versions, one version with what was read from it, its original bytes, the withdrawal of a published version), all under `registry:policy:admin`. They are on the admin API only; the public binary has none of them, and its rule against routes that list is untouched.
- `internal/infrastructure/db/postgres/registry_report_repository.go` behind `repositories.RegistryReportRepository`: the three tables of decision 4 (`reference_registry_report_files`, `reference_registrar_month_facts`, `reference_registry_report_originals`) and the activity report's `reference_registry_month_activity`, store, withdraw, the published reports of a month as `NewExploreComparison` takes them, and coverage. Tested against Postgres with the brief's correction scenario and the four real files.
- `internal/infrastructure/reference/registry_reports.go` behind `interfaces.RegistryReportFetcher`: the fetcher of decision 8, with the gate that spaces it across workers in `internal/infrastructure/db/postgres/registry_report_gate.go`.
- `services.RegistryReportService` behind `interfaces.RegistryReportService`, the activities `PlanRegistryReports` and `FetchRegistryReport`, the workflow `RefreshRegistryReports` with its schedule `refresh-registry-reports`, and the backfill as a launch of that workflow (`POST /workflows/launch`, type `refresh-registry-reports`, with `tlds`, `from` and `to`). Tested against a server that answers as ICANN does, with an injected clock: the demo backfill stores four published versions with ICANN's reported totals, a second run stores none, and no two requests are less than ten seconds apart. No request has been made to ICANN by this code.

The first demonstration is decided: the application for `.accounting` (`GEL2647T-T42189`), with `.accountants` and `.accountant` as its peers, for July and August 2026.

## Open

D3, D4 and D6 are not decided, nor is the rest of D7. The ADR stays Proposed until they are.

| # | Question | Whose | Default the code assumes until then |
|---|---|---|---|
| D3 | May ICANN's report data be reused in a public product? **Researched 2026-12-21, not decided: the recommendation to legal counsel is to proceed with conditions.** ICANN grants no licence for the reports. The Registry Agreement keeps them confidential only until three months after the month they cover (Specification 3), and the site's Terms of Service, the one document that applies, reserve intellectual property and say nothing on automated access, commercial use or attribution. So reuse rests on the figures being facts, not on a permission. The conditions: credit ICANN as publisher and the registry operator as reporter on every page and export; link every reported number to its file (decision 9); state that Explore is not affiliated with or endorsed by ICANN, and use no ICANN logo; state that the figures are the registries' own, shown as published, with a contact for corrections; show the selected fields and link to ICANN's files instead of offering them for download; fetch as decision 8 says, with a User-Agent that names a contact; and ask ICANN in writing to confirm, without making launch wait for a reply. Still open: counsel's review, which is what decides this. | Legal | None: nothing is published before this is answered. Every number links to its source file either way. Until then no bulk export and no public API of the whole dataset is offered. |
| D4 | An IANA ID that is not a registrar in IANA's list and has no domains (ID 1, "Server", in `.accountant`): quarantine the file, or keep it? | Data | Keep and flag: the row is stored as `unidentified`, listed for whoever looks after the data, and the file is published. With any domains the file is quarantined (decision 5). |
| D6 | Applicants and operators have names and no identifiers. Are two records the same organisation? | Product | Only when the legal name is written identically; no grouping of companies. |
| D7 | The 2026 applications stay an administrator's upload (ADR 0027: the site's `robots.txt` disallows its API). **Decided 2026-12-21: yes**, and Explore shows the upload time as the applications' age. Still open: who uploads, and how often. | Data | Unchanged from ADR 0027. |
| D8 | Deactivated applications and replacement strings (1,169 of 2,783 applications were `Deactivated` on 2026-12-20): are they found by search? **Decided 2026-12-21: no.** They are left out of search, and reachable only by application ID, labelled with their status. | Product | As decided. |
| H1 | Which change in an application is an observation? (decision 10) | Product | A change in a public field: string, U-label, applicant, type, status, processing stage. A change only in a label, a flag or the applicant's location is not one. |
| H2 | An application or a registrar that a later list no longer has | Product | Not recorded as a state: its last period ends, and it opens a new one if it returns. "No longer listed" is read from a last sighting older than the stored list's time. |
| H3 | Names and statuses from before the history existed | Data | Unknown. The history starts with what was stored at the first replacement after this release. A report month before that is shown under the earliest name known, marked as not seen then. Whether to load older names from another source is not decided. |
| H4 | Refusing an upload or a list older than the stored one | Platform | Refused, where ADR 0027 stored an upload "whatever is there". It only happens to the loser of two writers at once. |
| H5 | A registrar's RDAP address over time | Data | Not kept: only name and status are. |

**Where the original bytes are kept: decided 2026-12-21, in Postgres.** The worker does have object storage (the S3 client behind `interfaces.ObjectStore`), and it was not used. A version and its bytes are then one transaction, so a version never exists without its original or the other way round; no bucket has to be added to the deployment contract and kept free of an expiry rule for data that is never deleted; and a backup of the database is a backup of the evidence. The bytes are in their own table, not in a column of the file row, so that no read of the versions carries them and the public binary's role (decision 1) is not granted them: an original holds all 39 columns, and only `total-domains` is public (decision 2). At the pilot's size this is at most about 120 MB before compression. It is worth asking again if Explore comes to hold every gTLD's reports: about 1,200 TLDs over 24 months is some 29,000 files.

**What the fetcher decided, and what it left: 2026-12-21.** These were not in the plan and are the first things to look at again.

| # | Question | What the code does until it is answered |
|---|---|---|
| F1 | Which TLDs does the schedule follow? | Those with a report of either kind stored: a backfill starts a TLD, the schedule keeps it current. No setting and no table names them. Once peer links exist (the reviewed peers of an application), they are the better answer: a peer added there would then be fetched without anyone launching a backfill. |
| F2 | Who notices that a registry restated a month? | Nobody, by schedule. The scheduled run asks only for months after the latest one stored. A restated month is found by running the backfill over it again, which costs one request a report and stores a new version only when the bytes differ. Whether a rolling window of recent months should be asked for again on the schedule is open; it multiplies the requests. |
| F3 | A registry that never publishes one month | The schedule stops a TLD at its first month that is not published, so that a TLD three months behind costs one request a run and not three. A month that never comes stalls that TLD until a backfill stores a later one. |
| F4 | Where is an outcome that stores nothing recorded? | Only in the run: `not_published`, `refused` and `failed` are in the workflow's result and its `progress` query, kept as long as Temporal keeps the run. A refused file leaves no row, so "expected and not received" cannot be read from the tables alone. The operations view (coverage, last refresh, alerts) will need either to read the runs or a small table of attempts; that is its decision. **Partly answered:** the administrator's view of stored reports (`/reference/registry-reports` on the admin API, `registry:policy:admin`; page *Reference Data → Stored reports*) reads the tables only. It shows what is stored (TLDs, months by kind, every version with its state, problems, digest and original bytes) and is where a published version is withdrawn. It does not show a month that was expected and not received, and has no alerts: those still wait for the decision above. |
| F5 | Must an installation that fetches say who it is? | No: `ICANN_REGISTRY_REPORTS_CONTACT` is optional and unset sends a `User-Agent` with no contact. A public deployment should set one; whether the worker should refuse to fetch without it is open. |
| F6 | Who may launch a backfill? | Whoever may call the admin API's `/workflows/launch`, as for every other workflow launched there. ADR 0027 asks `registry:policy:admin` for refreshing a source by hand; the launch route asks for no permission of its own. |
| F7 | A connection pooler between the worker and Postgres | The gate is a session-level advisory lock on a connection held through a request and its spacing. Behind a pooler in transaction mode it would not hold, and only each process's own spacing would. The migration lock already needs a real session, so this adds no new requirement. |
| F8 | A run that fails | A run with a failed request or a refused file ends as failed in Temporal, after asking for everything else; a quarantined file and a month not yet published do not fail it. Whether a quarantine should also raise something is for the operations work. |

Also open, and smaller: which of the reasons a month can be unavailable the public API tells apart (not yet published, quarantined, withdrawn, unknown TLD). The comparison itself knows only that a report is missing or quarantined; `entities.RegistryReportCoverage` gives the service the state behind a missing one. And three cases the store leaves as they are, which the fetcher does not change and the administrator's routes still have to decide: a registry that goes back to bytes it published before (the old version stays superseded until the newer one is withdrawn), a version read by an older parser (the same bytes stored again are not read again, whatever parser version they come with), and a version quarantined for an ID the directory did not have yet (it stays quarantined when the directory catches up, since the same bytes are not read twice).

## The activity report

Added on 2026-12-24, when the fetcher was found to read one of the two files ICANN publishes for a TLD and month. It is part of what this ADR proposes, and is set apart from the numbered decisions only so that it does not move them.

**ICANN publishes two monthly files per gTLD, and both are fetched.** Beside `{tld}-transactions-{YYYYMM}-en.csv` there is `{tld}-activity-{YYYYMM}-en.csv`, the registry functions activity report of Specification 3: one row of counts for the whole TLD, 38 of them in 2026 (operational registrars, WHOIS, RDAP and DNS queries, each EPP command). `kind` in decision 4 is `transactions` or `activity` (`entities.RegistryReportKinds`), and a reference to a report names its kind (`entities.RegistryReportRef`).

**It is stored like the other, with its own rows.** A version of an activity file is a `reference_registry_report_files` row with its original bytes, as decision 4 says, and its counts are in `reference_registry_month_activity`: one row per field, keyed by file and field name, in the order of the file's header. It is one row per field and not one column per field because the columns are the Registry Agreement's and have changed with it. `entities.NewRegistryActivityReport` and the parser (`internal/infrastructure/reference/registry_activity.go`) are the one definition of a valid one (INV-08): the header is one of the layouts the report has had, column for column; there is exactly one row under it; every field is a non-negative integer, except `zfa-passwords`, where a registry that gives zone file access through ICANN's Centralized Zone Data Service writes `CZDS`. Three layouts are known, from ICANN's own files: 39 columns in 2016 (with `ramp-up-registrars` and `pre-ramp-up-registrars`), 37 in 2020 and 2023, and 38 in 2026 (with `rdap-queries`). A file with any other header is refused until its layout is added to the parser, and a refused month stops that TLD's activity reports on the schedule as any refused month does (F3), once the TLD has an activity report stored.

**It is never quarantined.** The transactions report can be checked against its own `Totals` row and against the registrar directory; the activity report has nothing to be checked against. A file is a report and is published, or it is refused and gets no version. Its `reported_total` and `row_total` are 0.

**None of it is public.** Explore reads the transactions report only: `PublishedTransactionsReports`, `NewExploreComparison` and `testdata/public_fields.txt` are unchanged, and the public binary's role has no `SELECT` on `reference_registry_month_activity`. The counts are for administrators. Showing any of them publicly is a decision of its own, with the same question about reuse that is open for the transactions report.

**The schedule follows both kinds for every followed TLD.** A TLD is followed once a report of either kind is stored for it. For a kind of which it has nothing stored, the scheduled run starts at the TLD's earliest stored month (`entities.RegistryReportsDue`), at most twelve months a run: this is how the TLDs backfilled before there were two kinds come to have their activity reports, without anyone launching a backfill. Until a month of that kind is stored, a month ICANN does not have, or whose file is refused, does not stop the months after it (`RegistryReportRef.Leading`): with nothing stored, the next run would start at the same month and the kind would never get past it. A request that failed still stops it. If none of the twelve months asked for is there, the next run asks for the same twelve; a backfill from a later month is what gets past that. A backfill asks for both kinds unless it names one (`kinds`), and both count against its limit of 500, so the pilot's 30 TLDs and 13 months are two runs.

Both kinds go through one fetcher and one spacing (decision 8): a run of both makes twice the requests, ten seconds apart.

## Peer links

Written for plan ticket T6, with the table, the administrator's upload and the pilot file. It is part of what this ADR proposes, and is set apart from the numbered decisions only so that it does not move them.

**A peer link says that a delegated gTLD resembles a subject, and why.** A subject is an application of the 2026 round, by its application ID, or a string, by its A-label (every application for it, and the TLD it becomes). There is one link per subject and peer (`reference_peer_links`, keyed by both). A link carries what matches and what differs, each as a list of one-line statements, and its evidence: where the statements come from, and what was not checked. `entities.PeerLink` is the one definition (INV-08), and a subject is never its own peer. A link suggests a comparison and decides nothing (ADR 0027 decision 2).

**A link is reviewed or inferred, and says which.**

| Origin | Comes from | Review state |
|---|---|---|
| `reviewed` | A peer file a person wrote and stands behind. | `approved`, or `rejected` for a TLD the reviewer says is not a peer, kept so that the suggestion is not made again. Always with the reviewer, the time of the review and evidence; an approved one says at least one thing that matches. |
| `inferred` | A rule. No rule exists yet. | `pending` until a person has looked at it, with no reviewer; then `approved` or `rejected`, with one. |

Explore shows a visitor approved links only, each with whether a person reviewed it (decision 9). Of a link, the peer, what matches, what differs and the origin are on the public list of decision 2. The reviewer's name is not, nor is a pending or rejected link. Whether the evidence text is shown is open (P2 below).

**Who may upload.** A reviewed peer file is uploaded to the admin API by a caller with `registry:policy:admin`, the permission that uploads the 2026 round applications (ADR 0027 decision 4), at `POST /reference/peer-links`. Listing a subject's links, `GET /reference/peer-links`, needs the same permission, unlike the other reference reads: it shows the reviewer and links nobody approved. Nothing is fetched, and there is no public route.

**The file** is JSON, `explore-peer-links/1`: who reviewed it and when, then the subjects, each with its peers (`internal/infrastructure/reference/peer_links.go` has the layout). JSON and not CSV, because what matches and what differs are lists, and a list in a CSV cell needs a second syntax. One reviewer and one date per file: a file is one review.

- For each subject the file names, its links take the place of the reviewed links stored for that subject. Subjects it does not name are left alone, and so is an inferred link for a peer the file does not have. A reviewed link overwrites an inferred one for the same peer.
- A subject with an empty list of peers is a statement: the reviewer found none, and its reviewed links are removed. A subject without the list at all is refused, so that leaving it out removes nothing.
- Uploading the same file again writes nothing: a link stored as the file has it is not touched.
- One invalid link refuses the whole file, and the refusal names the subject and the peer by their place in it. So does a field the format does not have, so that a misspelt `differences` is not a link without any.
- The file is stored in one transaction under a lock per subject, so two files that name one subject are stored one after the other and never mixed.
- An application ID that is not among the stored applications, and a peer that the stored `gtlds.json` does not have, are returned as notes and refuse nothing: the file may be ahead of the data, and nothing is shown for a subject or a peer the data lacks. One thing the stored data does refuse: an application listed with its own string as a peer.

**The pilot file** is `internal/infrastructure/reference/testdata/explore-peer-links-pilot.json`: `.accounting` (`GEL2647T-T42189`) with `.accountants` and `.accountant`. Two things about it are not established, and `PROVENANCE.md` beside it says so: nobody has read either registry's registration policy, so "open registration" is not among what matches, and no person has reviewed its wording.

Open, for peer links:

| # | Question | Whose | Default the code assumes until then |
|---|---|---|---|
| P1 | Is registration open to anyone in `.accountants` and `.accountant`, as the plan for the demonstration assumed? | Data, product | Not claimed. Each pilot link names it as not checked. |
| P2 | Is a link's evidence shown to a visitor, or only what matches and what differs? | Product | Not on the public list; the admin API returns it. |
| P3 | The reviewer is whoever the file names; the caller who uploaded it is not recorded. Is that enough? | Platform | Yes for the pilot. Reference sources write no events (ADR 0027 decision 8). |
| P4 | Does an application also get the links of its string? | Product | The store keeps the two subjects apart and lists one at a time; the public service decides whether to show both. |
| P5 | Who reviews the pilot file's wording before it is uploaded anywhere that publishes? | Product | Nobody has. Its `reviewedBy` says so. |

## The public read service

Written for plan ticket T7: the binary of decision 1 and the API the pages will read. It is part of what this ADR proposes. **No page exists, and nothing is deployed**: the binary is built and runs locally, and what a deployment still needs is listed at the end of this section.

**The binary** is `cmd/api/explore`, built from `Dockerfile.explore` as `domain-os-explore`, modelled on the RDAP binary (ADR 0020). It takes no token, opens the database with `postgres.OpenExisting` and never migrates, refuses to start on a schema it was not built for (`SCHEMA_GUARD`), and serves `/healthz`, `/readyz` and `/metrics` on a second port that is never public. It names no write method: its service reads through ports that have only reads, and the role it connects with should be able to do nothing else (below).

**The routes** are six, all `GET` (and `HEAD`), under `/public/v1/explore`, in `internal/interface/rest/public`, typed against `interfaces.ExploreService` (INV-18):

| Route | Answers |
|---|---|
| `/search?q=` | Applications, gTLDs, applicants, registry operators and registrars, each group apart and holding ten at most. |
| `/applications/{id}` | One application whatever its status, what was observed of it (decision 10), the other applications for its string, its approved peers and the comparison they suggest. |
| `/tlds/{name}` | One gTLD of `gtlds.json` by A-label or U-label, IANA's manager for it, the months it has a published report for, and its ten leading registrars in the latest. |
| `/organisations/{slug}` | One exactly-written name: the applications it filed and the gTLDs it operates, in two lists. |
| `/registrars/{ianaId}` | One registrar of IANA's directory, its names over time, the TLDs it sponsors domains in (each with its own month and file) and the applications whose peers those are. |
| `/comparison?tlds=a,b&month=YYYY-MM` | The comparison of decision 7 for one to five TLDs. |

There is no route that lists everything, no paging and no export (D3). Every list has a fixed maximum in `pkg/domain/entities/explore.go` and says when it was cut (`more…`); a query parameter a route does not have is refused with a 400, so no parameter exists that nobody decided on. The exact response shapes are the types in `internal/interface/rest/public/dto.go`.

**What is public is a checked-in list.** Every response is built from types of that one file, each field copied by name; no entity is marshalled. `testdata/public_fields.txt` beside it lists every field those types can write, and `TestPublicFieldsAreAllowlisted` fails when a type gains, loses or renames one without the file saying so, when a response embeds a type, or when it reaches a type of another package. That file is the allowlist of decision 2: a line added to it is a decision to publish. Of a peer link, the peer, what matches, what differs and whether a person reviewed it are written; the reviewer, the time of the review, the evidence, and every link not approved are not. No internal ID is written: an application is addressed by ICANN's application ID, a registrar by its IANA ID, a TLD by its name, a report file by its source URL and version number.

**Every calculated value comes from `entities.NewExploreComparison`** (decision 7). The service chooses the month and fetches the published reports; the DTOs copy what the comparison returned and write a share from the methods of `entities.ExploreShare`. Which months a selection can be compared for is one more domain function, `entities.NewExploreAvailability`, and it calculates nothing. The leading registrars of a TLD's page are a comparison of that one TLD.

**What was typed is kept nowhere.** `q` reaches the service and the database and nothing else: the request log has the route's name, the method, the status and the time taken, and no path, query or address; metrics are labelled by route name from a fixed set; the binary opens its database with GORM's statement log off (`postgres.WithoutStatementLog`), since that logger prints a failed statement, a slow one and every "record not found" with its values, and a search reads through repositories written before Explore; and an error of a search is logged without its text. `TestASearchIsNeverLoggedOrCounted` proves the request log and the metrics, and `TestExploreLogsNoStatement` that no statement reaches a logger, with a control that shows what it would have printed. The cost is that this binary logs no slow statement: its latency is in `explore_request_duration_seconds` by route. A search's answer is `Cache-Control: no-store`, so no shared cache keeps it under what was typed.

**Limits and caching follow ADR 0022.** A client is limited by network on the limiter EPP and RDAP share (prefix `explore`): IPv4 by /32 and /24, IPv6 by /64 and /48. Over a limit is a 429 with `Retry-After`, never a 503; when Redis cannot answer the node limits with its own buckets (`explore_ratelimit_degraded`). Profiles and comparisons answer `Cache-Control: public, max-age=` the configured age; errors and searches are never cached.

**Settings** are all environment (ADR 0018: deployment, none of it policy), in `internal/config/explore.go` and the generated `.env.example`: `EXPLORE_PORT` (8090), `EXPLORE_OPS_PORT` (9702), `EXPLORE_PROXY_PROTOCOL` and `EXPLORE_PROXY_TRUSTED_CIDRS`, `EXPLORE_READ_TIMEOUT`, `EXPLORE_WRITE_TIMEOUT`, `EXPLORE_IDLE_TIMEOUT`, `EXPLORE_DRAIN_TIMEOUT`, `EXPLORE_RATE_PER_ADDRESS` and `EXPLORE_BURST_PER_ADDRESS` (5 a second, 30), `EXPLORE_RATE_PER_AGGREGATE` and `EXPLORE_BURST_PER_AGGREGATE` (20 a second, 120), `EXPLORE_CACHE_MAX_AGE` (5m), `EXPLORE_ALLOWED_ORIGINS` (none) and `EXPLORE_DB_MAX_OPEN_CONNS` (10), with the shared `DB_*`, `REDIS_*`, `SCHEMA_GUARD` and `LOG_LEVEL`.

**Tested** by walking the first demonstration through the HTTP routes against Postgres, on the four real reports and the pilot peer file (`internal/infrastructure/db/postgres/explore_demo_test.go`): `accounting` finds one application, which has two peers, whose comparison for August 2026 reconciles to ICANN's 3,428 with Dynadot at 211 in `.accountant` and 60 in July. Two things that test needs are in no fixture and are written in the test itself, from what the planning pass read in ICANN's files: the application for `.accounting` and the `gtlds.json` entries of `.accountants` and `.accountant`.

**What this ticket decided alone.** None of these was in the plan or was answered by anyone; each is what the code does until it is.

| # | Question | What the code does until it is answered |
|---|---|---|
| S1 | Is this an API? D3's conditions say no bulk export and no public API of the whole dataset. | It is the interface of the pages and nothing more: six routes, no listing, no paging, no export, every list bounded, unknown parameters refused, rate limited by network. It is reachable by anyone who reads the page's requests, and nothing stops a patient client from walking it one profile at a time within the limits. Whether that is within D3 is counsel's and product's to say. |
| S2 | Organisation identity (D6) | The exact legal name, byte for byte: two spellings are two organisations, and no page says they might be one. The slug is the name made readable plus the first ten hexadecimal digits of its SHA-256, so it is stable and cannot be guessed into another name; it is resolved by comparing against every distinct applicant and operator name. An applicant and an operator written identically share one page, with applications and gTLDs in separate lists. Names found only on deactivated or replacement applications have no page. |
| S3 | D8, read literally | An application is left out of search when its status is `Deactivated` or its type is `Replacement String`. An *active* application of the replacement type would be hidden too; whether any exists was not checked against the full file. By its exact ID a hidden application is found by search and shown, with its status. |
| S4 | Search order within a group | Exact first (application ID, IANA ID, A-label or U-label after `NormalizeReferenceTLDName`, leading dot dropped), then names starting with the text, then names holding it; ties by name under the database's collation, which ignores spaces and punctuation. Two to 64 characters, or a single digit as an IANA ID. `%` and `_` are characters, not wildcards. |
| S5 | P4: does an application get its string's links? | Both: the application's own links first, then its string's for peers not already there, each saying which (`basis`). P2 stays as it was: evidence is not written. A peer that `gtlds.json` does not have is not shown. |
| S6 | Rows of a comparison | Only registrars with at least one domain in the selection are returned, ranked; the comparison's zero rows are dropped. The plan's change over twelve months is not returned: `NewExploreComparison` does not calculate it, and nothing else may. |
| S7 | A month that cannot be compared | `month` is optional and defaults to the latest month every selected TLD has published. Asked for a month that not all have, the answer is `month_change_required` with the common month and no number; with no common month, `unavailable` with a reason. Per TLD the answer tells apart `published`, `not_published`, `quarantined`, `withdrawn` and `unknown_tld`. That a file is quarantined or withdrawn is therefore public, without its reason. |
| S8 | The name shown for a registrar in a past month | The directory's name for that month when the history has it (`directory`); else the earliest or present directory name, marked as not seen then (`directory_other_time`, H3); else the name the report wrote (`reported`). The reported name is always returned beside it. |
| S9 | A registrar's page | Only for an IANA ID the directory has; an ID seen only in reports is a 404. Its TLD list takes each TLD's latest published month, so the months can differ and each row carries its own; the counts are never summed. Related applications are found only through TLDs where the registrar's rows are of the sponsoring class. |
| S10 | How a client's address is known | The connection's peer, or PROXY protocol from a trusted balancer, as for RDAP. `X-Forwarded-For` is not read. Behind an HTTP-terminating balancer or a CDN that does not speak PROXY protocol, every visitor is one address and shares one bucket; so are all visitors if the pages are rendered on a server that calls this API. |
| S11 | Rates as settings, not policy | RDAP's rates are a database policy (ADR 0022) that an administrator changes at run time. Explore's are environment settings: this binary has no policy table and the admin API got no route. Changing them is a restart. |
| S12 | No cap on requests in flight | ADR 0022 answers 429 and never 503, and RDAP has a cap in flight; Explore has only the per-network rates, a deadline per request and a small connection pool. |
| S13 | TLS | The binary speaks plain HTTP; TLS ends at whatever is in front. RDAP ends TLS on the node because its conformance suite asks for it; nothing asks that of Explore. |
| S14 | CORS | Only origins named in `EXPLORE_ALLOWED_ORIGINS` are allowed, and none by default. It is the browser's rule and no access control. |
| S15 | Fields beyond the plan's list | `removedOn` and `contractTerminated` of a gTLD, IANA's manager name for it, a registrar's directory status and its earlier names, and a report file's retrieval and publication times are written. IANA's contacts for a TLD, a registrar's RDAP address, an applicant's location and every evaluation flag are not. |

The question left smaller under [Open](#open), which reasons for an unavailable month the public API tells apart, is answered by S7 until someone says otherwise.

**Left for deployment.** None of this is done, and the binary should not be reachable from the internet before it is:

- A database role that can only read, with `SELECT` on `schema_version` and on the tables this binary reads (`reference_sets`, `reference_gtld_contracts`, `reference_root_tlds`, `reference_gtld_applications`, `reference_gtld_application_observations`, `iana_registrars`, `iana_registrar_names`, `reference_peer_links`, `reference_registry_report_files`, `reference_registrar_month_facts`) and on nothing else: in particular not `reference_registry_report_originals` and not `reference_registry_month_activity`. Locally it connects as the application's own user. No migration creates the role.
- TLS, and whatever stands in front. A balancer, CDN or access log there will record the request line, and with it `q`: keeping the search out of logs holds only for this process. Either that log leaves the query string out, or the pages send the search some other way, which this API does not yet offer.
- PROXY protocol or its equivalent, so that the limits are per visitor (S10).
- Publishing the image: `domain-os-explore` is in `.github/images.json`, so the release workflow builds and pushes it with the others once this merges.
- A scrape of the ops port, and alerts on `explore_request_failures_total`, `explore_ratelimit_degraded` and the 429 rate. No rule or runbook entry was written.
- The real origin of the pages in `EXPLORE_ALLOWED_ORIGINS`.

## Consequences

- A second public binary to deploy, limit and watch, beside RDAP. It has no SLA.
- Reference data has two readers with different rules. The allowlist is the only thing between a new column and the public, which is why it is a test and not a convention.
- Report files accumulate: about 390 files for 30 peers over 13 months, a few hundred kilobytes each at most. Nothing is deleted, by design.
- The worker makes requests to `www.icann.org` for this source at one every ten seconds: about 65 minutes for that backfill, then about one a week per TLD, and one more for each month ICANN has published since. A worker holds one database connection of its pool through each request and the spacing after it. Deployments with egress rules need to allow it or set the source to `off`.
- Explore is three months behind by construction: ICANN publishes a month's reports three months later. The month is always shown.
- A registry can restate a month. The old version is kept and the page says when the number changed.
- A registrar's name in a report is the registry's spelling and differs between registries ("Key-Systems, LLC", "Key-Systems LLC"). The name shown comes from the directory, by IANA ID; the reported name is kept as evidence.
- ADR 0027's text is not edited: it stays the record of what was decided then. Its decision 4 is read together with decision 2 here once this ADR is accepted.

## Alternatives rejected

- **An unauthenticated route group in the admin API.** Less to build. It puts an anonymous reader behind the same listener, middleware and database role as every write the registry has, and one misplaced route registration would publish one.
- **Whole-set replace, as for the other sources.** It cannot hold two months, cannot keep a corrected month's predecessor, and makes a bad file the only file.
- **Refusing a file that does not add up.** The file would leave no trace, and whoever has to find out why would have to fetch it again. Quarantine keeps what was received.
- **Computing shares in SQL or in the page.** It is how two screens come to disagree about one number. The query reads rows; the function calculates.
- **Dropping reserved-ID rows at parse time.** The reported total could then never be reconciled, and a registry operator holding six per cent of a TLD under 9998 would vanish instead of being shown as left out.
- **Leaving out a peer with no report for the month, or using its latest month instead.** Both give a number that looks like an answer and is a sum of different things.
