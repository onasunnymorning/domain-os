# ADR 0029 — Explore: a public, read-only surface over reference data, and the monthly registry reports behind it

- **Status:** Proposed
- **Date:** 2026-12-21
- **Deciders:** Platform / Registry, Product
- **Amends:** [ADR 0027](0027-ecosystem-reference-data.md) decision 4 (who may read reference data) and, for one source, decision 5 (how a source is replaced)
- **Relates to:** [ADR 0020](0020-rdap-server-architecture.md) (the separate read-only binary this copies), [ADR 0021](0021-rdap-publication-and-redaction.md) (publication decided field by field, before serialisation), [ADR 0022](0022-rdap-access-policies.md) (rate limits for an anonymous service), [ADR 0028](0028-registrar-directory-and-connection.md) (the IANA registrar directory), [ADR 0018](0018-where-configuration-lives.md) (where its settings go), [ADR 0010](0010-database-migrations.md) (the tables are additive)

This ADR is **Proposed**. Decisions 4 to 7 are what the first code was written against, and the rest describe what is still to be built; the list under [Open](#open) has to be settled before it is accepted, and nothing public ships before that.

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

4. **A monthly report is stored as versioned files, not replaced whole.** This is the one source for which ADR 0027 decision 5 does not hold. One row per file received, keyed by TLD, month, kind and the SHA-256 of its bytes, with a version number per TLD, month and kind, where it was fetched from and when, and which parser read it. The original bytes are kept, so any number shown can be reproduced. A file is in one of four states:

   | State | Means |
   |---|---|
   | `published` | The version Explore reads. At most one per TLD, month and kind, enforced by the database. |
   | `quarantined` | Received and kept, with its problems; never shown, and never replacing a published version. |
   | `superseded` | Was published; a later valid version took its place. Kept. |
   | `withdrawn` | Was published; an administrator took it back, which republishes its predecessor in the same transaction, or leaves the month with none. |

   Receiving the same bytes again is a no-op. Different bytes for a month that is published are a new version: if valid it becomes `published` and the old one `superseded`, in one transaction; if not, it is `quarantined` and the published version stands. A failed fetch changes nothing. Each registrar's row is stored against its file, so a month's facts are always those of exactly one file.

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

8. **The fetcher is a polite client.** ADR 0027 decision 7 applies with this source's own number: one request at a time and never less than ten seconds apart, which is the crawl delay ICANN's `robots.txt` asks for, in a worker activity that heartbeats and resumes. A 404 for a month that is not yet published is an expected answer, not a failure. The source gets a URL setting with ICANN's address as its default and `off` to disable it (ADR 0018).

9. **Every number shown carries its source and its class of evidence.** A reported value links to the file version it came from; a calculated value names the method (decision 7); a peer says whether a person reviewed it. A shared link holds the selection, the month and where the visitor came from, and nothing they typed. When the published version is newer than the one a link was made against, the page shows the revision date.

10. **The applications and the registrar directory keep what they said before, as periods.** Both are still replaced whole (ADR 0027 decision 5), and the tables their readers use are unchanged. Beside each is a history that the replacing transaction writes under the source's lock, before it deletes anything: `reference_gtld_application_observations` (application ID, the fields decision 2 makes public, `observed_at`, `last_observed_at`) and `iana_registrar_names` (IANA ID, name, status, `first_seen`, `last_seen`). A row is one state and the time it was seen in it, from the first upload or refresh that showed it to the last.

    - *What a replacement adds is decided in one place*, `entities.PlanGTLDApplicationObservations` and `entities.PlanIANARegistrarNames`: a thing shown as the stored list had it only has the end of its open period moved; a thing that is new, changed, or back after a list without it opens a period; nothing is ever deleted. So an identical upload or an unchanged refresh adds no row, and a thing a later list drops keeps its periods, the last one ending where it was last seen.
    - *The times are this installation's*: the upload time for applications (D7) and the fetch time for the registrar list. A fetch that found the list unchanged counts as a sighting.
    - *An entry IANA marks `Reserved` is kept like any other*, as the directory keeps it.
    - *A history is not extended backwards.* An upload older than the stored one, or a list fetched before the stored one was last fetched, is refused with `entities.ErrReferenceOutOfOrder` and writes nothing (409 on the upload and refresh routes). It is not reported as an unchanged refresh. Two writers at once produce one, and so does a node whose clock is behind the one that wrote last. One at the same instant corrects the stored one.
    - *What was stored before the history existed is not lost by the first replacement*: each stored row gets a period dated by its source's header in `reference_sets`.
    - *Reading*: `repositories.GTLDApplicationHistoryRepository` and `repositories.IANARegistrarNameRepository`. A report row of a past month is shown under the name `entities.IANARegistrarNameIn` gives for that month, which also says whether a refresh saw that name then or it is only the nearest one known.

## What exists so far

Written with this ADR, with no table, route, fetcher or page:

- `pkg/domain/entities/registry_report.go`: `ReportMonth`, the row classes, `RegistryTransactionsReport` and its constructor.
- `internal/infrastructure/reference/registry_transactions.go`: the parser, tested against the four real files (`testdata/`, provenance in `PROVENANCE.md`), which reconcile to ICANN's reported totals of 1,796 and 1,807 for `.accountants` and 1,476 and 1,621 for `.accountant`.
- `pkg/domain/entities/explore_comparison.go`: `NewExploreComparison`, tested against the synthetic acceptance fixture of the product brief and against the real files.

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

Also open, and smaller: where the original bytes are kept (object storage, or a column beside the file row); and which of the reasons a month can be unavailable the public API tells apart (not yet published, quarantined, withdrawn, unknown TLD). The comparison itself knows only that a report is missing or quarantined.

## Consequences

- A second public binary to deploy, limit and watch, beside RDAP. It has no SLA.
- Reference data has two readers with different rules. The allowlist is the only thing between a new column and the public, which is why it is a test and not a convention.
- Report files accumulate: about 390 files for 30 peers over 13 months, a few hundred kilobytes each at most. Nothing is deleted, by design.
- The worker makes requests to `www.icann.org` for this source at one every ten seconds: about 65 minutes for that backfill, then a handful a month per TLD. Deployments with egress rules need to allow it or set the source to `off`.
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
