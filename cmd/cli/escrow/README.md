# Escrow CLI Tool

The Escrow CLI tool provides comprehensive functionality for analyzing and converting Registry Data Escrow (RDE) deposit files in XML format.

## Features

- **XML Analysis**: Parse and analyze RDE escrow deposit files in a single streaming pass, with the parser the import workflow uses (large files, 8GB+, included)
- **CSV Export**: Export analyzed data to CSV files for further processing
- **SQLite Database**: Convert CSV files to optimized SQLite database for fast queries
- **Checks**: object counts against the deposit header, and contacts that domains refer to but the deposit lacks

## Commands

### Analyze Command

Analyze an RDE escrow deposit file and export data to CSV files.

```bash
escrow analyze <escrow-file.xml>
```

The deposit is read once, as a stream, by the same parser the import workflow uses. There is no other mode: the older analysis that read the deposit once per object type has been removed. `--streaming` is still accepted and has no effect.

What the command checks:
- the file has a deposit tag and a header; without either it fails;
- the number of domains, contacts, hosts, registrars and NNDNs read against the counts in the header (a mismatch is logged as a warning, and so is an object that cannot be decoded; neither fails the command);
- every contact a domain refers to is in the deposit (missing ones are listed in `-analysis.json`).

It does not check that each object could be imported. The analysis it replaced built a create command for every object and recorded those that failed in `-analysis.json`; it also left unlinked contacts out of `-contacts.csv` and wrote `-create*Commands.json` files. None of that happens now: every contact in the deposit is written, and no command files are. To have a deposit validated, use the escrow validation or import workflow.

**Example:**
```bash
escrow analyze co_2025-09-29_full_S1_R0.xml
```

**Generated CSV Files:**
- `{base}-domains.csv` - Domain records
- `{base}-domainStatuses.csv` - Domain status information
- `{base}-domainNameservers.csv` - Domain nameserver relationships
- `{base}-domainTransfers.csv` - Domain transfer data
- `{base}-DomainDnssec.csv` - DNSSEC information
- `{base}-domainRgpStatus.csv` - RGP (Redemption Grace Period) statuses
- `{base}-contacts.csv` - Contact records
- `{base}-contactStatuses.csv` - Contact status information
- `{base}-contactPostalInfo.csv` - Contact postal addresses
- `{base}-hosts.csv` - Host records
- `{base}-hostStatuses.csv` - Host status information
- `{base}-hostAddresses.csv` - Host IP addresses
- `{base}-registrars.csv` - Registrar information
- `{base}-registrarPostalInfo.csv` - Registrar postal addresses
- `{base}-nndns.csv` - NN DN records
- `{base}-uniqueDomainContactIDs.csv` - Contact IDs the domains refer to
- `{base}-analysis.json` - What the analysis found

### CSV-to-SQLite Command

Convert escrow CSV files to an optimized SQLite database for fast queries.

```bash
escrow csv-to-sqlite [options] <base-filename>
```

**Options:**
- `--output, -o`: Output SQLite database file (default: `[base-filename].db`)

**Example:**
```bash
escrow csv-to-sqlite co_2025-09-29_full_S1_R0
```

This will read all CSV files with the base name `co_2025-09-29_full_S1_R0` and create `co_2025-09-29_full_S1_R0.db`.

**Database Schema:**
- `domains` - Core domain data
- `domain_nameservers` - Domain-to-nameserver relationships
- `domain_statuses` - Domain status information
- `domain_rgp_statuses` - RGP status information
- `hosts` - Host records
- `host_addresses` - Host IP addresses
- `host_statuses` - Host status information
- `contacts` - Contact records
- `contact_statuses` - Contact status information
- `contact_postal_info` - Contact postal addresses
- `registrars` - Registrar information
- `registrar_postal_info` - Registrar postal addresses

**Indexes:** Optimized indexes are created for fast lookups on common query patterns.

### Generate Command

Export all relevant data from the database and create an XML escrow deposit file.

```bash
escrow generate [options]
```

### Version Command

Print the version of the escrow tool.

```bash
escrow version
```

## Usage Examples

### Complete Workflow

```bash
# 1. Analyze the escrow file
escrow analyze co_2025-09-29_full_S1_R0.xml

# 2. Convert CSV files to SQLite database for fast queries
escrow csv-to-sqlite co_2025-09-29_full_S1_R0

# 3. Query the database (example using sqlite3 CLI)
sqlite3 co_2025-09-29_full_S1_R0.db "SELECT name, registrant FROM domains WHERE name LIKE '%.com' LIMIT 10;"
```

### Database Queries

Once converted to SQLite, you can perform fast queries:

```sql
-- Find domains by registrar
SELECT d.name, r.name as registrar_name
FROM domains d
JOIN registrars r ON d.clid = r.id
WHERE r.name LIKE '%example%';

-- Count domains by status
SELECT status, COUNT(*) as count
FROM domain_statuses
GROUP BY status
ORDER BY count DESC;

-- Find hosts with multiple IP addresses
SELECT h.name, COUNT(ha.ip_address) as ip_count
FROM hosts h
JOIN host_addresses ha ON h.name = ha.host_name
GROUP BY h.name
HAVING ip_count > 1;
```

## Dependencies

- Uses `modernc.org/sqlite` - Pure Go SQLite driver (no CGO required)
- Compatible with standard SQLite features
- Cross-platform support (Linux, macOS, Windows)

## Importing a deposit

This tool does not import deposits. Imports run through the `EscrowImportWorkflow` (launch it from the admin UI or `POST /escrow/imports`), which stages the deposit into SQLite and ingests it directly into the database. See `internal/application/workflows/escrowImport.doc.md`.

## Error Handling

- CSV line counts are checked against what was written
- The SQLite conversion runs in transactions
- The deposit is streamed, never held in memory
- Problems are logged as they are found
