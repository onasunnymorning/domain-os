# ADR 0031 — A list is exported by the API when it is small and by the worker when it is not

- **Status:** Accepted
- **Date:** 2026-12-26
- **Deciders:** Platform / Registry
- **Relates to:** [ADR 0018](0018-where-configuration-lives.md) (where the cutoff setting goes), [ADR 0010](0010-database-migrations.md) (the two new tables), [ADR 0006](0006-tenancy-model.md) (who may read a list), [INV-11](../INVARIANTS.md) (lists page by cursor)

## Context

The admin lists (domains, registrars) had an "Export CSV" button that asked the list endpoint for one page of 10,000 rows and built the file in the browser. The list endpoints refuse a page over 1,000 rows, so the export never worked against the real API. Had it worked, it would still have stopped at 10,000 rows without saying so.

Search and export of domains is a main tool for an administrator, and the same need exists for every other list. Two things pull in different directions:

- **Most exports are small.** A filtered list of a few hundred or a few thousand rows should come back in the request that asked for it. Starting a workflow, polling it and fetching a file for 300 rows is slower for the person and more moving parts for the same result.
- **Some exports are the whole registry.** Millions of rows cannot be read inside one HTTP request: it would hold an API node and a database connection for minutes, die with the node, and leave nothing to resume.

## Decision

1. **One export, two ways to run it.** `POST /{list}/exports` takes the same filter parameters as `GET /{list}`. The API reads the list a page at a time. If it reaches the end within the cutoff, it answers `200` with the CSV. If it does not, it throws away what it read, records the export, hands it to the worker and answers `202` with the record. The caller does not choose; the size does.

2. **The cutoff is 10,000 rows**, set by `EXPORT_DIRECT_ROWS` (ADR 0018: a deployment setting) and never more than 50,000. At 1,000 rows a page that is ten reads and a file of a few megabytes, held in memory once. No count is run to decide: the direct attempt *is* the export when it fits, and costs ten page reads when it does not.

3. **A background export is a row and a workflow.** `exports` holds who asked, for which list, with which filter, its state (`pending`, `running`, `completed`, `failed`), how many rows and bytes it has written and where the next page starts. The `ExportList` workflow runs one activity that pages through the list and stores the file in parts (`export_parts`, one gzip-compressed part per page). A part and the export's progress are written in one transaction, so a retry or a restarted worker carries on from the last page written instead of starting again.

4. **The file is kept in Postgres, for seven days.** The API has no object store of its own today, and a compressed part per page keeps rows small. `GET /exports/{id}/file` streams the parts in order, with the file's length declared, so a download that breaks off is seen as broken and not taken for a short file. Parts of expired exports are deleted when the next export runs. An export stops at 5,000,000 rows and says so. If exports outgrow this, the parts move behind the `ObjectStore` port; the record, the workflow and the API stay as they are.

5. **A list becomes exportable by adding a source.** `interfaces.ExportSource` is the whole contract: a kind, a header, and "give me the page after this cursor for this filter" as rows of text. The filter is the list's own filter type, carried as JSON, and the page is read through the same repository method the list endpoint uses, so an export cannot disagree with the screen. Domains and registrars are the first two sources; contacts is the third (ADR 0033) and hosts the fourth (ADR 0034). Nothing else in the framework knows what is being exported.

6. **Whoever may read a list may export it; only the person who asked may fetch it.** An export returns what the list returns, so it needs no new permission, and is scoped as the list is. The record names the requester (`appcontext.UserID`), and reading the record or the file is refused to anyone else with `404`. Callers on the legacy shared token are one identity and share their exports. A background export's record is its audit trail; a direct one appears in the request log, like the list reads it replaces.

7. **Cells are text.** A cell that starts with `=`, `+`, `-`, `@`, a tab or a carriage return is written with a leading apostrophe (`entities.ExportCell`), so a spreadsheet does not run a registrar's name as a formula.

8. **A person can list their own background exports.** `GET /exports` answers the caller's exports, newest first, a page at a time by cursor (INV-11). It is scoped as reading one export is: only the requester's rows, so it needs no permission of its own. The Export button on every exportable list carries the list beside it ("Exports"), which shows each one's state, rows written and, while the file is kept, a download. That is where a background export is picked up after leaving the page that asked for it. Added 2026-12-26.

9. **An export says what it was made with.** A list's filter type describes itself in words, a phrase per criterion and one for a chosen order (`Describe()`, which `interfaces.ExportFilter` requires: "TLD co", "Status clientHold", "Sorted by expiry, descending"). The description is taken when the export is asked for, kept on the record (`Export.Criteria`, column `exports.criteria`, added per ADR 0010) and shown in the Exports list. It is also the first line of every file, direct or background, behind a `#` (`entities.ExportNote`): the list, when it was asked for, and the filters, or that there were none. The line is a comment, not a row; a reader that does not skip comments sees it before the header. Text that came from the caller has its line breaks, commas and semicolons removed, and the line has none of its own, so it can start neither a row nor a spreadsheet cell. An export recorded before this decision has no description (NULL, `null` in the API): the list and the file then say nothing about filters, which is not the same as saying there were none. Added 2026-12-26 ([#652](https://github.com/onasunnymorning/domain-os/issues/652)).

## Consequences

- An export is not a snapshot. It pages by the list's cursor over a live table, so a row created while a long export runs may or may not be in it. That is what the list itself does.
- A file's first line is a comment, so it is no longer strict RFC 4180. Spreadsheets show it as a first row above the header; a script reading the file skips lines that start with `#`.
- The direct path buffers up to the cutoff in memory. That is the reason for the 50,000 ceiling.
- Page reads go through the list's repository method, which for domains loads whole rows. A source may later get a slimmer reader without changing its contract.
- The file columns are decided by the API, not by the page that asked. A page no longer builds CSV.
- A direct export leaves no record: it was answered in the request that asked for it. Only background exports are listed (decision 8).

## What a new list needs

1. A type that implements `interfaces.ExportSource`, next to the two in `internal/application/services/export_sources.go`.
2. Its kind in `entities.ExportKinds`.
3. A `POST /{list}/exports` route that parses the list's filter and calls `ExportService.Request`. The filter type has a `Describe()` (decision 9).
4. The source in the two places that build the service: the admin API and the worker.
