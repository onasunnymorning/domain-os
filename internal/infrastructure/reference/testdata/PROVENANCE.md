# Test data

## gtlds.json

Eleven entries of ICANN's `gtlds.json` (version 2), fetched from `https://www.icann.org/resources/registries/gtlds/v2/gtlds.json` on 2026-12-20. The entries, `updatedOn` and `version` are ICANN's, unchanged; the other 1,265 entries were left out.

The entries were chosen to cover what the parser has to handle:

| Entry | Why |
|---|---|
| `com`, `net` | legacy gTLDs: no application ID, one operator holding two TLDs |
| `amsterdam`, `brussels`, `vlaanderen` | 2012 round, with an application ID |
| `google`, `youtube` | Specification 13 (brand), one operator holding two TLDs |
| `xn--3ds443g` | an IDN, with its U-label |
| `museum` | third-level registrations |
| `abarth` | a terminated agreement: no operator, no contract date, a removal date, null flags |
| `hotel` | contracted and not yet delegated |
