# Escrow Import Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `heavy-batch` |
| **Category** | `data-pipeline` |
| **Tags** | `data`, `escrow`, `import` |
| **Trigger** | `API` |
| **Human-in-the-Loop** | `Yes` — signals: `ProvideRegistrarOverrides`, `SkipRegistrarOverrides`, `AcknowledgeRegistrarReadiness`, `ConfirmEscrowImport` |
| **Launchpad Card** | `Yes` |

## Overview

The **Escrow Import** workflow is a unified data pipeline that prepares and validates a TLD's registry escrow deposit data, pauses for human operator validation, and then ingests the verified records into the production environment. By combining staging and ingestion into a single, cohesive workflow, it prevents staging-only data orphans, ensures automated quality gates cannot be bypassed, and simplifies operational control.

## Flow Diagram

```mermaid
flowchart TD
    START(["📥 Launch Escrow Import (API)"])

    subgraph staging ["1. Staging & QA Phase"]
        direction TB
        S0["🔍 <b>Validate Escrow Source</b>\nConfirm file exists in S3/MinIO"]
        S1["📄 <b>Parse & Extract Assets</b>\nStream escrow file into CSVs"]
        S1b["📋 <b>Copy Source to Run Folder</b>\nServer-side S3 copy (best-effort)"]
        S2["🗃️ <b>Build Staging DB</b>\nCollate CSVs into Ryde.db"]
        S2b["🧹 <b>Clean Orphaned Contacts</b>\nRemove contacts from dead registrars\n(best-effort, non-fatal)"]
        S3["🔗 <b>Resolve Registrars</b>\nMatch registrar codes from escrow"]
        S3Q{"Unmapped registrars\nwith domains?"}
        S3b["⏸️ <b>Await Registrar Overrides</b>\nUser provides mappings or skips"]
        S3c["🔗 <b>Re-resolve Registrars</b>\nWith overrides merged"]
        S4["✅ <b>Apply Registrar Mappings</b>\nSwap codes with system IDs in staged.db"]
        S5["🧪 <b>QA Staged DB</b>\nRun the automated check queries"]
        S5Q{"QA checks\npassed?"}

        S0 --> S1 --> S1b --> S2 --> S2b --> S3 --> S3Q
        S3Q -- "Yes" --> S3b
        S3Q -- "No" --> S4
        S3b -- "ProvideRegistrarOverrides" --> S3c --> S4
        S3b -- "SkipRegistrarOverrides" --> S4
        S4 --> S5 --> S5Q
    end

    subgraph hitl ["2. Human-In-The-Loop Approval"]
        PAUSE["⏸️ <b>Pause & Wait for Signal</b>\nExpose staged.db download\n& QA Report Viewer in UI"]
        SIG{"ConfirmEscrowImport\nSignal Value?"}
        
        ACKQ{"Registrars provisioned\nor not connected?"}
        ACK["⏸️ <b>Await Registrar Readiness Acknowledgement</b>\nAcknowledgeRegistrarReadiness"]

        S5Q -- "Yes" --> ACKQ
        ACKQ -- "No" --> PAUSE
        ACKQ -- "Yes" --> ACK
        ACK -- "true" --> PAUSE
        PAUSE --> SIG
    end

    subgraph ingest ["3. Ingestion Phase"]
        direction TB
        I0["👤 <b>Ingest Contacts</b>"]
        I0b["🔐 <b>Validate Contact Refs</b>\nFK gate — non-retryable"]
        I1["🖥️ <b>Ingest Hosts</b>"]
        I2["🌐 <b>Ingest Domains</b>"]
        I3["🚫 <b>Ingest NNDNs</b>"]
        I4["🔗 <b>Link Domain Hosts</b>"]
        I5["🏢 <b>Accredit Registrars</b>"]
        I6["📊 <b>Persist Import Summary</b>"]
        I7["🔎 <b>Verify Ingestion</b>\nReconcile staged vs live via API"]
        
        I0 --> I0b --> I1 --> I2 --> I3 --> I4 --> I5 --> I6 --> I7
    end

    QAFAIL["⚠️ <b>QA Blocked</b>\nCompletes with QAPassed=false.\nQA Report key returned."]
    ABORT["🛑 <b>Stops & Aborts</b>\nImport cancelled."]
    DONE(["🟢 <b>Completed</b>\nReturns ingestion counts\n& verification report"])

    S5Q -- "No" --> QAFAIL
    SIG -- "false" --> ABORT
    SIG -- "true" --> I0
    I7 --> DONE
```

## Input

```go
type EscrowImportParams struct {
	TLD       string                 `json:"tld"`
	ObjectKey string                 `json:"objectKey"`
	Options   map[string]interface{} `json:"options"`
}
```

**Example JSON:**
```json
{
  "tld": "best",
  "objectKey": "uploads/best/1750896751/best-escrow-2026-06-25.xml",
  "options": {
    "registrarOverrides": {
      "raw_registrar_code_1": "system-resolved-id-99"
    }
  }
}
```

## Output

```go
type EscrowImportResult struct {
	TLD                    string                        `json:"tld"`
	ObjectKey              string                        `json:"objectKey"`
	RunPrefix              string                        `json:"runPrefix"`
	DBKey                  string                        `json:"dbKey,omitempty"`
	StagedDBKey            string                        `json:"stagedDbKey"`
	QAPassed               bool                          `json:"qaPassed"`
	QAReportKey            string                        `json:"qaReportKey"`
	Confirmed              bool                          `json:"confirmed"`
	IngestedCounts         map[string]int64              `json:"ingestedCounts,omitempty"`
	TotalRegistrars        int                           `json:"totalRegistrars,omitempty"`
	MappedRegistrars       int                           `json:"mappedRegistrars,omitempty"`
	UnmappedRegistrars     []activities.UnmappedRegistrar `json:"unmappedRegistrars,omitempty"`
	OverridesProvided      map[string]string             `json:"overridesProvided,omitempty"`
	VerificationPassed     bool                          `json:"verificationPassed"`
	VerificationReportKey  string                        `json:"verificationReportKey,omitempty"`
}
```

## Steps

### 1. Validate Escrow Source
- **Activity**: `ValidateEscrowSource`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Verifies that the input S3 object key exists in the configured bucket and that the target TLD matches system expectations.

### 2. Parse & Extract Assets
- **Activity**: `ParseAndExtractAssets`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Streams the XML/CSV escrow file and splits it into individual CSV entity tables (`domains.csv`, `contacts.csv`, etc.) uploaded under the run folder (`<workflowID>/`). If the parser detects structural issues (`HasIssues=true`), the workflow returns early with analysis errors — ingestion is blocked.

### 2b. Copy Source to Run Folder
- **Activity**: `CopySourceToRunFolder`
- **Timeout**: Start-to-close 5m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Best-effort**: Failure does **not** fail the workflow (result is discarded).
- **Description**: Copies the original uploaded source file from the ephemeral `uploads/` prefix into the run folder using a server-side S3 copy (no download/upload roundtrip). This keeps the source file collocated with all derived artifacts for auditability. Runs immediately after ParseAndExtractAssets.

### 3. Build Staging Database
- **Activity**: `BuildStagingDatabase`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Combines all the individual CSV assets into a single SQLite file named `ryde.db` under the run prefix. The deposit's transfer blocks (`<rdeDomain:trnData>`, written to `<base>-domainTransfers.csv`) are staged in `domain_transfers`, one row per domain that has one, with the columns named as the deposit's elements are: `re_rr` is the registrar that requested the transfer (the gaining one), `ac_rr` the registrar that has to act on it (the domain's sponsor). The table is created only when the CSV is there, so a staging database built before transfers were staged can be told apart from a deposit with no transfer.

### 3b. Clean Orphaned Contacts
- **Activity**: `CleanOrphanedContacts`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Best-effort**: Failure does **not** fail the workflow — logged as a warning and the workflow continues with the uncleaned DB.
- **Phase**: `cleaning_orphans`
- **Description**: Scans the staging database for registrars that own zero domains and zero hosts. Contacts belonging exclusively to these "dead" registrars are either deleted or reassigned. This reduces noise in the registrar resolution step and avoids importing orphaned data. The statuses and the postal info of a deleted contact are deleted with it. The activity returns counts of deleted contacts, reassigned contacts, deleted status and postal info rows, and the list of cleaned registrars.

### 4. Resolve Registrars
- **Activity**: `ResolveRegistrars`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Inspects registrar codes in `ryde.db` and attempts to match them with system registrars using a 4-tier strategy: (1) manual overrides, (2) auto-map by GurID, (2b) provision from the directory of IANA registrars, (3) auto-map by name. One exception sits between tiers 1 and 2: a deposit registrar with IANA ID 9998 or 9999 (the registry operator acting as registrar) is the account of the TLD being imported, `9998-<tld>` or `9999-<tld>` (`entities.OperatorRegistrarClID`), and nothing else. Every TLD has an account under each of those IDs, so a lookup by ID would return another TLD's. When the TLD has no such account the registrar is left unmapped with a `provisionNote`, and is not looked up, provisioned or matched by name. Tier 2b ([ADR 0028](../../../docs/adr/0028-registrar-directory-and-connection.md)): when the deposit names an IANA ID that no registrar here has, and the registrar holds a domain, host or contact, the activity calls `POST /registrars/provision` with the email and address the deposit holds for it. A deposit that puts several addresses in the one email field (`tld-adm@example.com, info@example.com`) has the first of them that is an address sent, since a registrar here holds one. If the directory lists the ID, the registrar is created `provisioned` (a sponsor of record, no users, no credentials) and reported in `provisionedRegistrars`. If the ID is not in the directory, is reserved, or the deposit's details are missing or refused, the registrar stays unmapped with a `provisionNote` saying why. A registrar that holds nothing and has requested a transfer still pending counts as holding something: it is about to sponsor a domain, so it is mapped, or provisioned from the directory, like a sponsor. Manual mappings can be provided via `registrarOverrides` in workflow params or via the `ProvideRegistrarOverrides` signal. A registrar that is still unmapped after all of this, sponsors no domain and has requested no pending transfer has its contacts placed by the activity itself (`refileContactsOfUnmappedRegistrars`): a contact that is the registrant of domains of one registrar is filed under that registrar, and a contact no domain names is deleted with its statuses and postal info. Each is recorded in `staged_contact_refilings`, and QA reports the filings for somebody to accept (`contacts_refiled_to_sponsor`, step 6b). Once none of its contacts is left the registrar is no longer listed as unmapped; its hosts are not staged, since hosts are made per registrar. A contact that is the registrant of domains of more than one registrar is left where it is, because the deposit has no single answer, and its registrar stays unmapped. An override wins: a registrar mapped by one is not touched, and neither is one whose override was refused (`rejectedOverrides`), since somebody said where it belongs. An account of the registry operator (IANA ID 9998 or 9999) is not settled this way either. Both stay unmapped for the override step.

### 4b. Await Registrar Overrides (Conditional HITL)
- **Signal**: `ProvideRegistrarOverrides` (payload: `map[string]interface{}`) or `SkipRegistrarOverrides` (payload: `bool`)
- **Phase**: `pending_registrar_overrides`
- **Condition**: Only activates when an unmapped registrar holds something QA would refuse: domains (`domainCount > 0`), a pending transfer it requested (`pendingTransfers > 0`) or contacts (`contactCount > 0`). The contacts that get here are those `ResolveRegistrars` could not place by itself (step 4). Auto-skipped when every unmapped registrar holds only hosts, which are not staged. Contacts count since 2026-12-27 (workflow version `override-gate-on-contacts`); before that such an import ran on to a QA failure, which ends the run.
- **Description**: Pauses workflow execution and exposes the list of unmapped registrars in the workflow state. The UI shows an interactive override form where operators can either map each unmapped registrar to an existing system registrar (via search), create a new registrar on the fly, or skip. On `ProvideRegistrarOverrides`, the signal payload is merged with any initial overrides and `ResolveRegistrars` is re-run without re-parsing the escrow data. On `SkipRegistrarOverrides`, the workflow continues with the current (potentially incomplete) mappings.

### 5. Apply Registrar Mappings
- **Activity**: `ApplyRegistrarMappings`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Produces the `staged.db` SQLite file by replacing all raw registrar codes with system IDs in all records, including both registrars of every staged transfer. A registrar that is not mapped keeps the deposit's code, which QA then names. Every later step reads `staged.db` only, so each table of the base database (`ryde.db`) that an ingest step or a QA check reads is copied into it: the tables that name a registrar with the IDs replaced, the others as they are (`stagedAuxTables`), the DS records (`domain_ds_records`) and the contacts' postal info (`contact_postal_info`) among them. No table is left behind. A table the base database lacks is skipped, so the DS records and transfers tables, which exist only when their CSV was staged, stay absent. A `staged.db` already in storage is reused as it is: one built before a table was staged does not gain it until it is built again.
- **Hosts per registrar**: hosts are per registrar here ([ADR 0006](../../../docs/adr/0006-tenancy-model.md), amendment of 2026-12-24): a registrar has its own host object for a name, and a domain's nameservers are its sponsor's. A deposit from a registry that keeps one host object per name, whoever uses it, is made to fit while `staged.db` is built (`conformStagedHosts`), set-based and in one transaction:
  - **A host a domain uses**: every registrar with a domain that uses the name gets its own host of that name, copied from the deposit's where it had none (same dates and statuses).
  - **A host no domain of its own registrar uses** is not staged, whatever the deposit says of its status. In a deposit with one host a name, that is the deposit's own object wherever its sponsor has no domain that uses it: the registrars that do use the name have their copies.
  - **A registrar's host under another registrar's domain** (the name is that domain of the deposit, or below it) is imported without addresses, and is named in the `staged_hosts_without_addresses` table of `staged.db`, which `IngestHosts` reads. Addresses are staged by host name; the host of the domain's own registrar keeps them and is the only one the zone takes glue from.
  - **A host under the TLD with no superordinate domain in the deposit** is staged like any other. QA refuses it when it has addresses.

  What was done is recorded in the `staged_host_conformance` table of `staged.db`. Run on its own result the step changes nothing. A `staged.db` built before this step existed is reused as it is and has no such table: QA then closes the gate on it (below) and says to build it again, which means deleting `staged-<base>.db` from the run folder.

### 6. QA Staged Database
- **Activity**: `QAStagedDatabase`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Description**: Runs the automated database check queries, and reads from the admin API which sponsoring registrars are connected. Creates the `qa-report.json` report. If any check with `error` severity fails, ingestion is blocked and the workflow completes with `QAPassed=false` (phase `qa_failed`). This is an application-level outcome, not a workflow error — the result contains the QA Report key and Staged DB key so operators can inspect and fix the data.
- **Pending transfers**: the report's summary counts the domains with the `pendingTransfer` status (`domains_pending_transfer`), the transfer blocks in the deposit (`transfers`, `transfers_pending` and one `transfers_status_<status>` per status) and the transfers the import will load (`transfers_imported`). Two checks follow, because a domain imported as `pendingTransfer` with no transfer record never leaves that state and the import therefore never loads the status alone:
  - `pending_transfer_registrars_mapped` (severity `error`): a pending transfer names a requesting or acting registrar that is not in `registrar_mapping`. Same defect and same remedy as an unmapped sponsor: map the registrar and run the import again.
  - `pending_transfers_imported` (severity `warning`): `pendingTransfer` domains that will be imported **without** the status, because the deposit has no importable pending transfer for them (no pending block, or a block whose acting registrar is not the domain's sponsor), and pending blocks for domains that do not have the status, which are not imported. Up to 50 domains are sampled, those with no block first; the importer report lists every one. It is a warning because the deposit cannot be made to say more and the import leaves the domain with its sponsor. It becomes an `error` when the staging database has no `domain_transfers` table at all: it was built before transfers were staged, and has to be built again.
- **The deposit's own figures**: QA reads the deposit's header counts and watermark from the analysis file in the run folder (`<base>-analysis.json`, passed as `AnalysisKey`), because every other check reads `staged.db` only and a staging step that lost objects would leave it consistent. Two checks use them:
  - `deposit_header_counts` (severity `warning`): what is staged against what the header declares, for domains, contacts, hosts and NNDNs (summary `deposit_domains`, `deposit_contacts`, `deposit_hosts`, `deposit_nndns`). Domains and NNDNs must be equal. Contacts must be equal once the contacts `CleanOrphanedContacts` deleted (read from `cleanup-report.json`) and those `ResolveRegistrars` left out with an unmapped registrar (`staged_contact_refilings`) are added back. Hosts are compared as they were before they were made per registrar (`hosts_in_deposit`), and only fewer fails the check: more passes, and the message and the detail (`hosts_more_than_declared`) say how many more, since a host of a registrar that sponsors no domain is copied to every registrar whose domains use it. A kind the header does not count is named as not compared. When the analysis file cannot be read the check does **not** pass and says the counts were compared with nothing. A deposit that declares no contacts passes and the message says so.
  - `expiry_date_in_past` (severity `info`, never fails): domains whose expiry date is before now (`domains_expired`), split by the watermark into those that had expired when the deposit was made (`domains_expired_at_deposit`) and those that expired since (`domains_expired_since_deposit`), with the deposit's age (`deposit_age_days`). The first group is in the deposit as its registry had it; the second is an effect of importing an old deposit. The detail counts them by month and the 50 that expired first are sampled. Without a watermark only the total is given and the message says so.
- **Contact postal info** (`contact_postal_info_staged`, severity `warning`): the summary counts the postal info records in `staged.db` (`contact_postal_info`) and the contacts that have none (`contacts_without_postal_info`). `IngestContacts` imports postal info only when `staged.db` has its table; without it every contact is imported without a name or an address and the postal info already stored is left as it is. The check fails, without closing the gate, when the table is missing, which means `staged.db` was built before postal info was staged: build it again to import it.
- **Blank postal fields** (`contact_postal_info_complete`, severity `warning`): the summary counts the postal info records that lack a name, a city or a country code (`contact_postal_info_incomplete`, and `contact_postal_info_without_name`, `_without_city`, `_without_country`). They are imported with those fields blank, so the check fails without closing the gate and its message gives the counts; up to 50 contact IDs are sampled, never a name or an address. It runs only when `staged.db` has the postal info table.
- **DS records** (`ds_records_staged`, severity `warning`): the summary counts the DS records in `staged.db` (`ds_records`) and the domains that have one (`domains_signed`). `IngestDomains` imports DS records only when `staged.db` has their table; without it every domain is imported without DS records and the ones already stored are left as they are. The check fails, without closing the gate, when the table is missing, which means `staged.db` was built before DS records were staged: `staged.db` cannot say whether the deposit has signed domains, so the report says to build it again if it does.
- **Hosts per registrar**: QA classifies the staged hosts again and counts what it finds, so it does not take the staging step's word. The summary has `hosts_in_deposit`, `hosts_after_fanout` (hosts staged), `hosts_created` (hosts created for registrars that had none of a name their domains use), `hosts_dropped_unused` (hosts of the deposit left out), `hosts_without_addresses`, `hosts_internal` (host names under a domain of the deposit), and the counts the checks are made of:
  - `hosts_per_registrar` (severity `error`, `host_links_cross_sponsor`): links that join a domain to a host of another registrar. Must be zero.
  - `hosts_unused` (severity `error`, same summary key): staged hosts that no domain of their own registrar uses. Must be zero.
  - `hosts_copies_with_addresses` (severity `error`, same summary key): hosts under another registrar's domain that would be imported with addresses. Must be zero.
  - `hosts_no_superordinate_with_addresses` (severity `error`, same summary key): host names under the TLD, under no domain of the deposit, that have addresses. Must be zero: nothing delegates to such a host, and its addresses would be records in the zone that no domain accounts for. Up to 50 are listed.
  - `hosts_internal_copies` (severity `info`, same summary key): hosts that are a registrar's own host under another registrar's domain. Expected. Such a host is a nameserver only of its own registrar's domains, so it yields no glue.
  - `hosts_internal_no_superordinate` (severity `warning`, same summary key): host names under the TLD, under no domain of the deposit, without addresses. Imported as they are.
  - `hosts_glue_missing` (severity `warning`, same summary key): domains that use a nameserver directly under themselves that has no addresses. Imported as they are; they get no glue.

  The first three fail on a `staged.db` built before hosts were made per registrar, and their message then says to build it again.

### 6b. Await Registrar Readiness Acknowledgement (Conditional HITL)
- **Signal**: `AcknowledgeRegistrarReadiness` (payload: `bool`)
- **Phase**: `pending_acknowledgement`
- **Condition**: Only when QA passed and one of its six `acknowledge`-severity checks found something: `registrars_provisioned_by_import` (registrars this import created from the directory, each with the name the deposit gives it beside the name the directory gave it; those whose names differ are listed first, so a wrong IANA ID in a deposit shows. The count can be higher than the number of sponsors, because a registrar that holds only hosts or contacts, or has asked for a transfer still pending, is provisioned too, and the message says how many) or `sponsors_not_connected` (registrars that sponsor domains in the import and are not `connected`, read from the admin API when QA runs; those that were on the platform before the import are listed first, and accounts of the registry operator acting as registrar, IANA IDs 9998 and 9999, are counted apart) or `operator_account_of_another_tld` (domains, hosts or contacts filed under a registry-operator account, IANA ID 9998 or 9999, that is not the account of the TLD being imported. The import maps a deposit's registrar with one of those IDs only to `9998-<tld>` or `9999-<tld>`, and leaves it for an override when the TLD has no such account, so this shows an override or a staging database from before that rule) or `host_names_refused` (staged host names that are not valid names, which the importer skips together with every link that ends at them, so their domains arrive with fewer nameservers. It counts the hosts, links and domains affected. A name refused only for an invisible character in it, such as a zero-width space, is listed with the name it would be without it, from `entities.NameWithoutInvisibleCharacters`; on a staging database built since names are repaired that leaves only names that are not valid for another reason) or `host_names_repaired` (host names staged under another name than the deposit gives them: `ApplyRegistrarMappings` renames a host whose name is not valid only for invisible characters in it to the name without them, in the hosts, the links, the addresses and the statuses, before hosts are made per registrar, and moves the links to the deposit's own host of that name where it has one. Only a label that is plain ASCII once the characters are gone is repaired, since in another script a joiner can be part of the word. Every rename is recorded in `staged_host_name_repairs` and listed in the report without the cap other checks put on their samples; up to 200 travel with the finding in the workflow state, and the acknowledgement screen shows them as the deposit's name beside the staged one, so nobody confirms the import without having been shown them; whoever does not accept one stops the import. A host merged away this way is added back when `deposit_header_counts` compares hosts with the header) or `contacts_refiled_to_sponsor` (contacts of a registrar the import could not map and that sponsors no domain, filed under the registrar that sponsors the domains they are the registrant of, as step 4 describes. Every one is listed with the deposit's registrar, the registrar it is staged under and how many domains name it, without the sample cap; up to 200 travel with the finding and the acknowledgement screen lists them. Whoever wants them elsewhere declines and runs the import again with `registrarOverrides`. Contacts that were only left out are counted in the message and need no acceptance).
- **Description**: Importing under a registrar that cannot log in over EPP is allowed, as a decision. The findings are in the workflow state (`acknowledgements`) and the QA report. `true` moves on to the confirmation and is recorded as `acknowledged`; `false` ends the import with nothing ingested (phase `aborted`). `ConfirmEscrowImport` does not stand in for it.

### 7. Await Confirmation (HITL)
- **Signal**: `ConfirmEscrowImport`
- **Description**: Pauses workflow execution. During this pause, the UI displays the interactive QA Report and provides S3 download links for the staged database. If approved (`true`), ingestion starts. If rejected (`false`), the workflow aborts.

### 8. Ingest Contacts
- **Activity**: `IngestContacts`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Upserts contact records from `staged.db` to the live database, preserving original creation times and identifiers. Returns `Skipped` count for contacts excluded due to unmapped CLIDs — this count is surfaced in workflow state as `contacts_skipped`. Each contact is imported with its postal info (`contact_postal_info`: the `int` form, the `loc` form or both) and its statuses (`contact_statuses`), read a batch of contacts at a time. A row becomes postal info the way it does on the per-object import path (`RDEContactPostalInfo.ToEntity`): an `int` form that is not ASCII is stored as the `loc` form. A name, city or country code the deposit left blank is stored blank (`RDEContactPostalInfo.ToDepositEntity`): nothing is made up for it, the rest of the form is kept, and the form is listed in `run-report-contacts.json` under `contact_postal_info_blank_fields` with the fields it lacks and counted as `contact_postal_info_blank_fields`. The list holds the first 1,000 (`MaxReportedBlankPostalInfo`); `contact_postal_info_blank_fields_total` in the report and the count in the workflow state cover all of them, and the QA gate gives the count by field. Such a form is not valid postal info. It is kept beside the contact's postal info as an incomplete form (`IncompletePostalInfo`, with the fields it lacks): an update of the contact that does not touch it stores it again as imported. The admin API shows it under `IncompletePostalInfo`. EPP cannot carry it, so `<contact:info>` leaves it out, and refuses with 2308 a contact that has no complete postal address at all, naming the missing fields; RDAP shows the fields it has, each under the TLD's publication policy, and the blank ones as absent. Its registrar completes it with a `<contact:update>` that sends what is missing (the name, or a whole address for the city or country code; the rest is kept), and an administrator by sending a whole form of that type. See *Incomplete postal addresses* in [`docs/epp/POLICY_REFERENCE.md`](../../../docs/epp/POLICY_REFERENCE.md). The per-object path refuses the contact instead. A contact with no prohibition and nothing pending is `ok`. A contact the deposit has as `pendingTransfer` is imported without that status: this registry has no contact transfers, so nothing could answer the request and the contact would stay pending for good. It is listed in `run-report-contacts.json` under `dropped_contact_pending_transfers` and counted as `contact_pending_transfers_dropped`; the other pending statuses are imported as they are. Importing again makes both what the deposit has: replaced, and cleared where the deposit has none. When `staged.db` lacks one of the two tables (built before it was staged), what is stored for it is left as it is. A row that does not make valid postal info, a second form of the same type and a status RFC 5733 does not have are left out without failing the batch: the contact is imported without them, and they are listed by contact ID, with the reason and never the name or address, in `run-report-contacts.json` under `skipped_contact_postal_info` and `skipped_contact_statuses`, and counted in the workflow state as `contact_postal_info_skipped` and `contact_statuses_skipped`. The deposit's `disclose` element is not imported on either path: a contact is stored with nothing disclosed.

### 8b. Validate Contact References (FK gate)
- **Activity**: `ValidateRegistrantRefs`
- **Timeout**: Start-to-close 2h, Schedule-to-close 3h, Heartbeat 5m
- **Retry**: **MaximumAttempts: 1 (non-retryable)**
- **Description**: Cross-checks every domain contact reference (registrant, admin, tech, billing) in `staged.db` against the live Postgres `contacts` table. Runs **after** `IngestContacts` and **before** `IngestDomains`. Any contact ID referenced by a domain that is missing from Postgres would produce a foreign key violation at domain ingest time — this activity catches those cases and fails fast with a clear diagnostic message listing missing IDs and sample domains.
- **Failure behavior**: If any references are missing, returns a `NonRetryableApplicationError` of type `MissingContactRefs` with a count breakdown by role (registrant/admin/tech/billing) and up to 50 sampled violations. The workflow phase is set to `failed` and `IngestDomains` is **not attempted**.
- **Recovery**: Investigate why `IngestContacts` skipped those contacts (check `contacts_skipped` count, registrar CLID mappings and overrides). Fix the mapping and re-run the import.

### 9. Ingest Hosts
- **Activity**: `IngestHosts`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Upserts host nameserver records from `staged.db` to the live registry.

### 10. Ingest Domains
- **Activity**: `IngestDomains`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Upserts domain registration records, and with them the deposit's transfers in progress, in the same transaction as their domains:
  - A `pendingTransfer` domain with a pending transfer block gets a `pending` row in `domain_transfers`: requesting and acting registrar, request and action dates, and the block's expiry date, with the period read from it (the whole number of years from the domain's expiry). The losing registrar answers it, or the `TransferApprovalLoop` approves it at its action date, the normal way. **The import approves nothing**, even when the action date has passed, and queues no poll message for the request.
  - A `pendingTransfer` domain with no importable transfer is imported **without** the status, and listed in the importer report (`dropped_pending_transfers`, with the reason). The gaining registrar cannot be known.
  - A pending block for a domain that is not `pendingTransfer` is not imported (`skipped_transfers`).
  - Only pending blocks are imported. A block for a transfer already answered (`clientApproved`, `serverApproved`, …) stays in the staging database: the deposit says neither its period nor who sponsored the domain before it.
  - Importing again adds no second transfer: the domain's pending row is brought to the deposit's values. A pending row of a domain the deposit no longer has in transfer is ended as `serverCancelled` (`cancelled_transfers`), since the upsert has just cleared that domain's `pendingTransfer`.
  - Counts reach the workflow state as `transfers_imported`, `pending_transfers_dropped`, `transfers_skipped` and `transfers_cancelled`.

### 11. Ingest NNDNs
- **Activity**: `IngestNNDNs`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Ingests Non-Existent Domain Name reservations.

### 12. Link Domain Hosts
- **Activity**: `LinkDomainHosts`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Links every domain to its nameservers' host objects. A name can have several host objects, one per registrar, so the host is chosen. First the one `staged.db` decides on: the host of the domain's own sponsor, which step 5 stages for every nameserver a registrar's domains use, else the host `staged.db` holds under that name. Failing that, the host of the domain's own sponsor, and then the oldest host of that name. The links of the TLD's domains are deleted before the first batch, so linking again after an earlier import moves each domain to the right host. Hosts an earlier import left under another registrar are not deleted: they stay as that registrar's unused hosts. When the links are in, every host a domain of the TLD uses is marked linked, and in-bailiwick when it has addresses and is a nameserver of the domain one label above it (`ReconcileHostFlags`), as the domain repository marks a host when a domain's nameservers change. The zone's glue does not read the flag: it is decided by name and sponsor (`GetActiveDomainGlue`).

### 13. Accredit Registrars
- **Activity**: `AccreditRegistrars`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Description**: Grants accreditations to registrars mapping to the imported TLD.

### 14. Persist Import Summary
- **Activity**: `PersistImportSummary`
- **Timeout**: Start-to-close 10h, Schedule-to-close 20h, Heartbeat 10m
- **Retry**: Max 3 attempts, backoff coefficient 2.0
- **Best-effort**: Failure does **not** fail the workflow — logged as a warning.
- **Description**: Serializes ingestion counts and metadata to a JSON summary in S3 (`import-summary.json`).

### 15. Verify Ingestion
- **Activity**: `VerifyIngestion`
- **Timeout**: Start-to-close 2h, Schedule-to-close 4h, Heartbeat 5m
- **Retry**: Max 5 attempts, backoff coefficient 2.0
- **Best-effort**: Verification failures are informational — they do **not** fail the workflow.
- **Description**: Post-ingestion verification. Downloads the staged DB and compares it against the live system via admin API. Runs domain count reconciliation and a 20-domain random sample spot-check. It also compares the TLD's hosts as staged with what the database holds, read from the database directly (`VerifyHostImport`): `host_links` (every staged link is stored; a link is a domain and a nameserver, so staged rows that repeat one are counted once and the message says how many there were, which is the difference from `domain_hosts` in the staging report, where `domain_hosts_repeated` counts them and `referential_hosts` names them), `host_links_cross_sponsor` (no domain is linked to another registrar's host), `hosts_linked` (every staged host is stored and used by a domain of the TLD), `host_addresses_under_anothers_domain` (no host under another registrar's domain holds addresses), all severity `error`, and `host_addresses` (every staged address is stored and no other), a `warning` that names each address that differs, up to 50, in its message and `sampledItems`: an address the importer cannot parse is left out, and a host that another TLD uses keeps the addresses stored for it, since an import adds addresses and removes none. Hosts are per registrar, so the import stages more hosts than the deposit holds; these checks say the database came out as staged. Before comparing, the activity has Postgres analyse the tables the import wrote (`RefreshStatistics`): autovacuum does not after a small TLD, and the planner then expects one domain of the TLD and the counts do not finish. If the comparison still cannot be made, one `host_import` check of severity `error` says the hosts were not compared; it is not a difference found. Results are uploaded as `verification-report.json`. The result's `Passed` boolean and `ReportKey` are included in the final workflow output.

## Signals

| Signal Name | Payload Type | Phase | Description |
|-------------|-------------|-------|-------------|
| `ProvideRegistrarOverrides` | `map[string]interface{}` | `pending_registrar_overrides` | Operator provides registrar code → system ID mappings. Merged with existing overrides and triggers a re-run of `ResolveRegistrars`. |
| `SkipRegistrarOverrides` | `bool` | `pending_registrar_overrides` | Operator skips the override step. The workflow continues with the current (potentially incomplete) mappings. |
| `AcknowledgeRegistrarReadiness` | `bool` | `pending_acknowledgement` | Accepts (`true`) or declines (`false`) importing under registrars the import provisioned or that are not connected. Only asked for when QA found any. |
| `ConfirmEscrowImport` | `bool` | `pending_confirmation` | Sent by the user to approve (`true`) or cancel (`false`) the import execution. |

## Query Handlers

| Query Name | Return Type | Description |
|------------|------------|-------------|
| `state` | `EscrowImportState` | Returns the real-time workflow state including current phase, QA status, registrar mapping summary, ingestion counts, and verification results. |

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---------|-------|-------------------|-----------------| 
| Escrow source missing | Object key doesn't exist in S3 | Workflow **fails** at `ValidateEscrowSource`. | Verify the file was uploaded correctly and the object key matches. |
| Parse structural issues | Escrow file has invalid layout/encoding | Workflow **returns early** from `ParseAndExtractAssets` with `HasIssues=true` and analysis errors. | Fix the source file and re-run. |
| QA Check Blocked | Staged data contains missing/null CLIDs, contacts, or hosts | Workflow **completes** with `QAPassed=false` (phase `qa_failed`). Ingestion is not started. Result contains QA Report and Staged DB keys. | Review the interactive QA Report, fix mappings or source file, re-run import. |
| Pending transfer names an unmapped registrar | The gaining or losing registrar of a pending transfer is not in `registrar_mapping` | Workflow **completes** with `QAPassed=false` (phase `qa_failed`): check `pending_transfer_registrars_mapped`. | Map the registrar (override, or create it) and re-run the import. |
| Contact postal info left out | A postal info row of the deposit is not valid (no such country code, a type that is not `int` or `loc`), or is a second one of its type | The contact is imported without that form and listed in `run-report-contacts.json` under `skipped_contact_postal_info`; counted as `contact_postal_info_skipped`. | Review the list. Correct the contact through its registrar, or fix the deposit and import again. |
| Contact in transfer | The deposit has a contact as `pendingTransfer` | The contact is imported without the status and listed in `run-report-contacts.json` under `dropped_contact_pending_transfers`; counted as `contact_pending_transfers_dropped`. | None now. The gaining registrar asks again once the registry has contact transfers. |
| Pending transfers dropped | The deposit has a `pendingTransfer` domain and no importable pending transfer for it | Warning in the QA report (`pending_transfers_imported`); the domain is imported without the status and listed in `run-report-domains.json` under `dropped_pending_transfers`. | Review the list. The transfer has to be requested again by the gaining registrar. |
| Contact Reference Validation Failed | Contacts skipped during `IngestContacts` (unmapped CLIDs) leave dangling domain references | Workflow **fails** at `ValidateRegistrantRefs` with a `MissingContactRefs` error. `IngestDomains` is **never attempted** — no partial data written. | Check `contacts_skipped` in workflow state. Investigate registrar CLID override mismatches. Fix mappings and re-run import. |
| Ingestion Activity Timeout | Large TLD database size | Retries activity up to 3 times. | If retries exhaust, check DB load and restart workflow using the same staged DB if possible, or run a new import. |

## Artifacts

All artifacts are saved under a flat run folder at the bucket root: `<workflowID>/` (e.g. `escrow-import-best-20260625-001231/`). The workflow ID already encodes the TLD and date, so no additional nesting is needed.

Uploaded source files land in an ephemeral prefix `uploads/<tld>/<timestamp>/<filename>` and are copied into the run folder after parsing.

| Artifact | S3 Key Example | Purpose |
|----------|---------------|---------|
| Source file (copy) | `<workflowID>/best-escrow-2026-06-25.xml` | Original escrow deposit, copied into run folder for auditability |
| `*-domains.csv` (and others) | `<workflowID>/best-domains.csv` | Extracted asset files |
| `ryde.db` | `<workflowID>/ryde.db` | SQLite database of raw imported records |
| `staged.db` | `<workflowID>/staged.db` | Final staged SQLite database with resolved registrar mappings |
| `qa-report.json` | `<workflowID>/qa-report.json` | Automated QA check results |
| `import-summary.json` | `<workflowID>/import-summary.json` | Serialized ingestion counts and metadata |
| `verification-report.json` | `<workflowID>/verification-report.json` | Post-ingestion reconciliation report (staged vs live) |

## Operational Notes

### Bucket Layout
Each workflow run produces a single top-level folder named after the workflow ID:
```
escrow-import-best-20260625-001231/
  best-escrow-2026-06-25.xml     ← source copy
  best-domains.csv
  best-contacts.csv
  ryde.db
  staged.db
  qa-report.json
  import-summary.json
  verification-report.json
```

### ListImports Backward Compatibility
The `ListImports` endpoint scans bucket root prefixes to discover runs. It supports both the current flat layout (e.g. `escrow-import-best-20260625-001231/`) and legacy nested keys (`escrow/<tld>/<date>/<workflowID>/`) from older runs.

### Monitoring
Monitor progress via the **Launchpad UI**. While paused, the operator should inspect the interactive QA Report inline and download the `staged.db` artifact for manual SQL queries if needed.

### Manual Intervention
If an import needs to be cancelled while paused, click "Reject" in the Launchpad drawer to abort the workflow safely.

---

> **Last updated**: 2026-12-24
