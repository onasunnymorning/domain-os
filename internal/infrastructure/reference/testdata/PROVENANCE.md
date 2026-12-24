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

## *-transactions-*-en.csv

Four of ICANN's monthly registry reports, the per-registrar transactions report of `.accountants` and `.accountant` for July and August 2026, fetched whole and unchanged from `https://www.icann.org/sites/default/files/mrr/<tld>/<tld>-transactions-<YYYYMM>-en.csv` on 2026-12-21, eleven seconds apart (ICANN's `robots.txt` asks for a crawl delay of ten). They are the peers and months of Explore's first demonstration (ADR 0029). `.gitattributes` keeps git from converting the line ends.

| File | Bytes | SHA-256 | Registrars | Totals row, `total-domains` |
|---|---:|---|---:|---:|
| `accountants-transactions-202607-en.csv` | 299,283 | `15d1819918bde4d5286961b363461180b35e050f86612341ae635f37b3721c89` | 1,652 | 1,796 |
| `accountants-transactions-202608-en.csv` | 300,183 | `6a5b978a896b02c22fb4ecc33a21c936e49b0c1e9118fab617d03148370cd116` | 1,657 | 1,807 |
| `accountant-transactions-202607-en.csv` | 21,757 | `0ac19d0ee12f6843d27a93cf42ac5325d6b282ca7089809813c00b76d9c110dc` | 199 | 1,476 |
| `accountant-transactions-202608-en.csv` | 21,961 | `7c65bfd0dd126362efed34f9187834b42cba8984a378f10d1c43fcf1e7a0e977` | 201 | 1,621 |

They are kept whole because the parser's first promise is that a file's rows add up to its Totals row, which an excerpt cannot show. What they cover:

| In the files | Why it matters |
|---|---|
| two registries (Binky Moon, LLC and dot Accountant Limited) | two ways of writing the same 39 columns: every field quoted, or only the names |
| a last row `Totals` with an empty `iana-id`, and no line end after it | the reported total, never a row |
| `9998` and `9999`, with 97 and 1 of `.accountant`'s 1,621 domains | the registry operator as registrar: a real volume that is left out of a comparison of registrars |
| `9997` with 1 domain in each file; `9995` and `9996` with none in `.accountants` | ICANN's SLA monitoring and pre-delegation testing |
| `1` ("Server") with no domains in `.accountant` | an ID that IANA lists as `Reserved`: unidentified, kept and flagged |
| `10007` (Domain The Net Technologies Ltd.) | an accredited registrar whose ID is above the reserved block |
| most rows with no domains | every registrar accredited for the TLD is listed |

Every IANA ID in the four files was checked against IANA's registrar list (`https://www.iana.org/assignments/registrar-ids/registrar-ids-1.csv`, fetched once on 2026-12-21): all are in it, as `Accredited` or `Terminated` except the reserved IDs above. That list is not kept here; the tests stand in for it with a function that says so.

## *-activity-*-en.csv

Four more of ICANN's monthly registry reports: the registry functions activity report of `.accountants` and `.accountant` for July and August 2026, the same TLDs and months as the transactions reports above. Fetched whole and unchanged from `https://www.icann.org/sites/default/files/mrr/<tld>/<tld>-activity-<YYYYMM>-en.csv` on 2026-12-24, ten seconds apart after each answer. `.gitattributes` keeps git from converting the line ends.

| File | Bytes | SHA-256 | operational-registrars |
|---|---|---|---|
| `accountant-activity-202607-en.csv` | 942 | `47dd137b500a0e10576f770bde88f4f8891eaa5a010623ad5677c479bcc0f21b` | 199 |
| `accountant-activity-202608-en.csv` | 943 | `9e4a59799a7e524a564971815c2591f7fafe2a0b4bb065c08a4ef0a48a838cc0` | 201 |
| `accountants-activity-202607-en.csv` | 1,067 | `51c36fcb9c92270597d64963e6d2e22606e829c26cf59542f3a38554e3b614ba` | 1,652 |
| `accountants-activity-202608-en.csv` | 1,068 | `0678d843636fd29ac638495f8c242d5a3f3399c7fa4905a6afe69004a630fdde` | 1,657 |

What they show about the format, which the parser's tests rely on:

| Seen | In |
|---|---|
| a header of 38 columns and one row of counts, nothing else | all four of 2026 |
| every field quoted | `.accountants` |
| no field quoted | `.accountant` |
| the header ends with CRLF, the row has no line end | all four |
| `zfa-passwords` is `CZDS`, not a count | all four |
| `operational-registrars` equals the number of registrar rows of the same month's transactions report | all four |

Two earlier months of `.accountant` were fetched the same day, ten seconds apart, to see whether the layout was always this one. It was not, and both are kept, whole and unchanged:

| File | Bytes | SHA-256 | Columns | Differs from 2026 |
|---|---|---|---|---|
| `accountant-activity-201601-en.csv` | 946 | `c445935cb5ccd937081daed7231a989533d7326be0b67321953527efba63f84c` | 39 | `ramp-up-registrars` and `pre-ramp-up-registrars` after `operational-registrars`; no `rdap-queries`; `zfa-passwords` is a number (0) |
| `accountant-activity-202001-en.csv` | 925 | `155992e65b91dc11784cb3fc3e582f8eb9bad338f1c6a4172dbd881101e5bbc5` | 37 | no `rdap-queries` |

`accountant-activity-202306-en.csv` was fetched too and has the 37 columns of 2020; it is not kept. When each layout began and ended was not looked for: the parser knows the three by their headers and refuses any other.

## explore-peer-links-pilot.json

The reviewed peer file of Explore's first demonstration (ADR 0029, "Peer links"), in the format `ParsePeerLinkFile` reads: the application for `.accounting` (`GEL2647T-T42189`) with `.accountants` and `.accountant` as its peers. It was written by hand for this repository on 2026-12-21; no publisher has it. It is the file to upload to `POST /reference/peer-links` for the demonstration, once the two things below are done.

Where each statement comes from:

| Statement | Source | Checked against this repository |
|---|---|---|
| The peers themselves | Product decision D2 of 2026-12-21 (the demonstration case) | — |
| Operators (Binky Moon, LLC; dot Accountant Limited) and delegation dates (2014-05-07; 2015-03-25) | ICANN's `gtlds.json`, read in the planning pass on 2026-12-20 | No: `gtlds.json` in this directory is an excerpt without these TLDs, and the report files do not name the operator (the row under 9998 in `.accountant` is written "Global Registry Services Limited") |
| Applicant (Glass Emotion, LLC), application ID, status `Active`, the only application for the string | ICANN's applications export, read in the planning pass on 2026-12-19 | Not in `gtld-applications.csv` here, which is an excerpt of 29 rows without this application |
| Reported domains (1,796 and 1,807; 1,476 and 1,621) and the 97 under IANA ID 9998 | The four report files above | Yes: the parser's tests reconcile them |
| "Names the same profession", "built on the same stem" | A reading of the three strings | — |

Two things are **not** established, and the file says so itself:

- **Nobody has read either registry's registration policy.** The plan for the demonstration gave "open registration in both" as a reason these are peers, and marked it as an assumption. It is therefore in neither link's `matching` list; each link's `evidence` names it as not checked. It must be checked, and then added or left out for good, before any "why this peer" text is published.
- **No person has reviewed the wording.** `reviewedBy` names the product decision that chose the peers and says the statements are a draft. A reviewer's name goes there before the file is uploaded anywhere that publishes.

## accredited-registrars.csv

Twelve rows of ICANN's list of accredited registrars, as the CSV exported by "Download CSV" on `https://www.icann.org/en/contracted-parties/accredited-registrars/list-of-accredited-registrars` on 2026-12-24. The byte order mark, the header and the kept rows are ICANN's, unchanged and in ICANN's order; the other 3,318 rows were left out.

Only rows whose public contact is a role ("Customer Service", "Legal Department") were kept: most rows of the export name a person, and a test needs none of them.

| Row (IANA ID) | Why |
|---|---|
| `146`, `2`, `9`, `48` | the plain shape: a name, `+CC number`, an email; `2` and `9` share a contact |
| `4549` | ICANN's long spelling of the United Kingdom; a contact name of several words with a full stop in it |
| `1716` | "Hong Kong, China"; a contact that is `null null null`, with a website |
| `9995` | a reserved ID that is on the list: no country, no contact, no website |
| `1730` | a phone with spaces in it |
| `10007` | a phone that repeats its country code |
| `1291` | a contact with a name and an email and `null` for the phone |
| `3837` | "Viet Nam"; a contact name in capitals |
| `1534` | "Türkiye"; a registrar name with letters outside ASCII; an `https` website with a path |

## registrar-lookup-*.json, registrar-lookup-whois.txt

What three public services said about one registrar (Gandi SAS, IANA ID 81) on 2026-12-24, each asked once, cut down to what a registrar lookup reads and what it must not.

| File | Asked | What was changed |
|---|---|---|
| `registrar-lookup-registry-rdap.json` | `https://rdap.verisign.com/net/v1/domain/gandi.net` | the domain's status, events, name servers, notices and links were left out; the `entities` are Verisign's, unchanged: the registrar with its IANA ID and the abuse entity inside it |
| `registrar-lookup-registrar-rdap.json` | `https://rdap.gandi.net/domain/gandi.net` | only the registrar entity (with its abuse entity) is Gandi's; the registrant was replaced by a redacted one with an invented address under `contact.example`, kept so a test can show it is not read, and every other contact was left out |
| `registrar-lookup-whois.txt` | `registrar GANDI SAS` at `whois.verisign-grs.com` | the registrar's own block (name, address, phone, fax, email, WHOIS server, URL) is Verisign's, unchanged, wrong country code in the phone included. The record goes on to name the registrar's administrative and technical contacts, who are people: they were replaced by two invented ones, and the legal notice was cut to three lines with a `Registrar:` in it that is not a record |

The abuse address differs between the two RDAP services (`abuse@support.gandi.net` at the registry, `abuse@gandi.net` at the registrar). That is how it was published, and why a lookup keeps each service's answer apart.
