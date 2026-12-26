# ExportList

Writes one background list export (ADR 0031).

## When it runs

The admin API starts it when an export matches more rows than it answers in the request itself (`EXPORT_DIRECT_ROWS`, 10,000 by default). No schedule runs it. Its workflow ID is `export-<export ID>`, on the `scheduled` queue.

## Steps

1. `RunExport` pages through the list the export names, with the filter it recorded, 1,000 rows at a time, and stores each page as one compressed part of the file. A part and the export's progress are written in one transaction. It heartbeats with the rows written so far.
2. If `RunExport` fails for good, `FailExport` marks the export failed with the reason.

## Retries

`RunExport` is retried up to five times. A retry reads the export's progress and carries on from the page after the last part stored. An export that does not exist, is already failed, names a list with no source or matches more than 5,000,000 rows is not retried.

## Result

`exportId`, `outcome` (`completed` or `failed`), `rows`, and notes. The file is fetched from `GET /exports/{id}/file` by whoever asked for the export, for seven days.
