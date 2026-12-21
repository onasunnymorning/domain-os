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

## gtld-applications.csv

Twenty-nine applications of ICANN's 2026 round, from the CSV that the "Download CSV" button at `https://newgtldprogram-aps.icann.org/applications` exports, downloaded by hand on 2026-12-20 (file `gtld-applications-2026-12-20T22-30-36-991Z.csv`; the site's `robots.txt` disallows fetching the data by program, see ADR 0027). The byte order mark, the CRLF line ends, the disclaimer, the blank line, the header and the kept rows are ICANN's, byte for byte and in ICANN's order; the other 2,754 rows were left out. `.gitattributes` keeps git from converting the line ends.

Every application for a kept string is kept, so each string's set of applicants is the real one.

| String | Rows | Why |
|---|---|---|
| `abion` | 1 | a brand; one active applicant |
| `about` | 2 | `Replacement String`, `Deactivated`: replacement strings that were not chosen, from two applicants |
| `ada`, `cardano` | 2 | a community application and the same applicant's deactivated replacement string (ID ending in `-R`) |
| `agnt` | 2 | two active applicants for one string |
| `mcp` | 5 | four active applicants and one `Withdrawn`; one applicant, Charleston Road Registry Inc., also holds Registry Agreements in the `gtlds.json` fixture |
| `inn` | 5 | `New gTLD` with status `Deactivated`; the `GAC Early Warning` label |
| `airliquide` | 1 | `Withdrawn`; an applicant name with a comma, an apostrophe and accents, quoted in the CSV |
| `euro` | 1 | an applicant name with a trailing space; the `CoC Exemption` label |
| `olympic` | 1 | the `Reserved Name` label |
| `indigenous` | 1 | an applicant name starting with a digit; the `RVC` and `Applicant Support` labels |
| `campania` | 1 | geographic, self-designated |
| `xn--qubec-csa` | 1 | an IDN in Latin script (`québec`), geographic |
| `xn--3ds443g` | 1 | `Existing gTLD with Variants`: the IDN gTLD of the `gtlds.json` fixture applying for a variant |
| `xn--3et971b` | 1 | `New gTLD with Variants`, a brand |
| `xn--kbt444f` | 3 | one string with a withdrawn and an active application that include a variant and an active one that does not |
| `xn--04q76x2mcuuv` | 1 | an IDN replacement string, deactivated |

Together they cover every application type (`New gTLD`, `Replacement String`, `Existing gTLD with Variants`, `New gTLD with Variants`) and every status (`Active`, `Deactivated`, `Withdrawn`) in the export.

## public_suffix_list.dat

An excerpt of the Public Suffix List, a community list maintained by volunteers at publicsuffix.org (not ICANN's or IANA's), fetched once from `https://publicsuffix.org/list/public_suffix_list.dat` on 2026-12-21 (`VERSION: 2026-12-18_13-31-53_UTC`, commit `12c041cdee5e0c1f58bbb79e9b5bb8866d556023`; the list is under the Mozilla Public License 2.0, and its licence header is kept). The header, the four section markers and the kept blocks are the list's, unchanged and in the list's order; the other blocks were left out: 104 of the ICANN section's 6,953 rules are kept, and 5 of the private section's.

A block is kept whole, with its comments, so each rule's heading is the real one.

| Block | Why |
|---|---|
| `au` | a ccTLD with second-level zones (`com.au`), third-level ones (`act.edu.au`), sub-headings inside the block (`// 2LDs`) and names that appear only in comments (`// eq.edu.au - Removed …`) |
| `be` | a ccTLD with one second-level zone, `ac.be`; a "Confirmed by" line with an email address |
| `ck` | a wildcard, `*.ck`, and an exception to it, `!www.ck`; the TLD has no rule of its own |
| `cn` | IDN second-level zones listed in Unicode (`公司.cn`, `網絡.cn`, `网络.cn`) |
| `com` | a legacy gTLD: one rule |
| `kg` | a ccTLD whose heading is the registry's own policy page |
| `uk` | second-level zones (`co.uk`) and a wildcard below the second level, `*.sch.uk` |
| `xn--p1ai` | an IDN ccTLD listed in Unicode (`рф`), with the A-label only in its comment |
| `amsterdam`, `google` | new gTLDs: the heading names the operator |
| private: `GitHub, Inc.` (`github.io` and three more), `uk.app` | two blocks of the private section, to prove they are skipped; `uk.app` would otherwise look like a zone under a TLD |

The whole file as fetched that day parses with nothing rejected. `TestParsePublicSuffixList_LiveFile` repeats that check against a copy named in `PUBLIC_SUFFIX_LIST_FILE`; it is skipped otherwise, because the list's maintainers ask for no more than one request a day and a test must not make one.
