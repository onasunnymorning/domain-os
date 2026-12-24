# Lookup Registrar Reference Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `reference`, `registrar`, `rdap`, `whois` |
| **Trigger** | `On request` (one registrar) |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `None` |

## Overview

The Lookup Registrar Reference Workflow asks three public services about **one registrar** and stores what they say ([ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md), "What is asked about one registrar"). ICANN's list of accredited registrars has a registrar's country, website and public contact; it has neither its abuse contact nor its address. This workflow gets those, so the form that onboards a registrar can suggest them.

It is the one reference workflow that is **not on a schedule**. There are about 3,300 accredited registrars and an installation onboards a few, so a registrar is looked up when an administrator asks, and not before. It runs under the workflow ID `lookup-registrar-{gurid}` (`LookupRegistrarReferenceWorkflowID`), so a second request for a registrar whose lookup is running joins that run.

What it stores **suggests and never decides**: nothing is applied to a registrar without an administrator accepting it, and no protocol path reads it.

## Flow Diagram

```mermaid
flowchart TD
    A[Start: gurId, force] --> B[LookupRegistrar activity]
    B --> C{Stored lookup due?}
    C -->|No| S[skipped, with when it is due]
    C -->|Yes| D[Registry RDAP: the registrar's own domain]
    D --> E[Registrar's own RDAP: the same domain]
    E --> F[Registry WHOIS: registrar by name]
    F --> G[Store one answer per service]
    G --> H[refreshed]
```

## Input

```go
func LookupRegistrarReference(ctx workflow.Context, params LookupRegistrarReferenceParams) (LookupRegistrarReferenceResult, error)

type LookupRegistrarReferenceParams struct {
    GurID int  `json:"gurId"` // the registrar's IANA ID
    Force bool `json:"force"` // ask for a lookup that is not due; one registrar is still not looked up twice within an hour
}
```

## Output

```go
type LookupRegistrarReferenceResult struct {
    StartedAt   time.Time                        `json:"startedAt"`
    CompletedAt time.Time                        `json:"completedAt"`
    GurID       int                              `json:"gurId"`
    Outcome     string                           `json:"outcome"` // refreshed | skipped | disabled | failed
    DueAt       *time.Time                       `json:"dueAt,omitempty"` // for skipped
    Answers     []LookupRegistrarReferenceAnswer `json:"answers"` // source, outcome (answered|not-found|other-registrar|failed|not-asked), verified, detail
    Notes       []string                         `json:"notes"`
}
```

The result says what each service did. What each service **said** is in `reference_registrar_lookups` and is read with `GET /reference/registrars/{gurid}`; it is not written into workflow history.

## Query Handler

The workflow exposes a `progress` query handler returning the current `LookupRegistrarReferenceResult`.

## Steps

### 1. Look the registrar up

The one activity, `LookupRegistrar`. It reads the stored lookup first: one with no failed service stands for `REGISTRAR_LOOKUP_INTERVAL` (a week by default), one a service failed for an hour, and a request before that makes no outbound request. Otherwise it asks, in order and a second apart:

1. **`registry-rdap`**: the RDAP service IANA's bootstrap file names for the TLD of the registrar's own domain, for that domain's record. The domain is read from the website ICANN lists for the registrar (the host without `www.`, then the name above it, two names at most). The record names the sponsoring registrar with its IANA ID and abuse contact.
2. **`registrar-rdap`**: the registrar's own RDAP service, as IANA's registrar list names it, for the same domain. Not asked when the registry said another registrar sponsors the domain.
3. **`registry-whois`**: `registrar <name>` at `REGISTRAR_LOOKUP_WHOIS_SERVER`, for the registrar's address, phone, fax, email, WHOIS server and URL.

An RDAP answer that names the registrar by the IANA ID asked for is **verified**; one that names another ID is about another registrar and nothing it said is kept; a WHOIS answer is found by name and is never verified. No person's name is read from either.

## Failure Modes

| Failure | What happens |
|---------|--------------|
| A service does not answer, or answers something unusable | Its answer is `failed` with the reason. The lookup is stored and the run succeeds. If that service had answered before, the earlier answer stands with the time it was given. The registrar is due again in an hour. |
| A service has nothing (`404`, no match, two registrars of that name) | Its answer is `not-found`. Not a failure; nothing is retried. |
| The registrar's domain is sponsored by another registrar | `registry-rdap` is `other-registrar`, `registrar-rdap` is `not-asked`. |
| An RDAP address is not one the worker may ask (not `https`, an IP address, a private name, or it resolves to a private address) | That answer is `not-asked` with the reason. |
| The registrar is not on ICANN's list, or the list gives it no website | Only WHOIS is asked. |
| IANA's list has no registrar with that ID, or the ID is not one | The activity fails with a non-retryable error and the run fails. |
| The database fails, or the worker stops mid-lookup | The activity is retried, three attempts in all. Nothing was stored, so the retry asks again. |
| Both services are off | Outcome `disabled`; nothing is asked. |

## Schedule

None. The workflow is started for one registrar on request: `POST /reference/registrars/{gurid}/lookup` (`registry:policy:admin`) starts it by its type name on the `scheduled` queue under the ID `lookup-registrar-{gurid}`, with a ten-minute execution timeout. A request made while a run is under way joins that run.

## Related

- [ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md), "What is asked about one registrar"
- [Refresh Reference Data](refreshReferenceData.doc.md), which fetches ICANN's list of accredited registrars and IANA's bootstrap file that this workflow reads
- Settings: `REGISTRAR_LOOKUP_RDAP`, `REGISTRAR_LOOKUP_WHOIS_SERVER`, `REGISTRAR_LOOKUP_INTERVAL`
