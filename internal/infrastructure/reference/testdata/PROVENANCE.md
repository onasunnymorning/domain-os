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

## tlds-alpha-by-domain.txt

Fourteen names of IANA's list of delegated TLDs, fetched from `https://data.iana.org/TLD/tlds-alpha-by-domain.txt` on 2026-12-20. The version line and the names are IANA's, unchanged and in IANA's order; the other 1,421 names were left out.

| Name | Why |
|---|---|
| `COM`, `NET`, `AMSTERDAM`, `BRUSSELS`, `VLAANDEREN`, `GOOGLE`, `YOUTUBE`, `MUSEUM`, `XN--3DS443G` | gTLDs that are also in the `gtlds.json` fixture, one of them an IDN |
| `BE`, `KG`, `UK` | ccTLDs: two letters, in no ICANN list |
| `XN--P1AI` | an IDN ccTLD (`.рф`), which the length of the name takes for a gTLD |
| `ARPA` | in the root with no Registry Agreement and not a ccTLD: no type is suggested |

## rdap-dns.json

Six services of IANA's RDAP bootstrap file for domains (RFC 9224), fetched from `https://data.iana.org/rdap/dns.json` on 2026-12-20. `description`, `publication`, `version` and the kept services are IANA's, unchanged; the other 588 services were left out.

| Service | Why |
|---|---|
| `amsterdam`, `com`, `uk`, `xn--3ds443g` | one TLD, one https URL |
| `kg` | a base URL that is still http |
| `google` and the 45 TLDs that share its service | one service serving many TLDs |

`be` and `xn--p1ai` are in the list fixture and have no service here, as in IANA's file.

## rdap-domain-*.json

IANA's RDAP records of three TLDs, fetched whole and unchanged from `https://rdap.iana.org/domain/<tld>` on 2026-12-20. The contacts in them are the role contacts IANA publishes for each TLD.

| Record | Why |
|---|---|
| `amsterdam` | a gTLD whose contacts are its back-end provider's (SIDN), not its manager's (Gemeente Amsterdam); an RDAP server link beside the registry's site |
| `be` | a ccTLD; a contact with a voice and a fax number |
| `xn--p1ai` | an IDN ccTLD, with `unicodeName`; a technical contact with no organisation |
