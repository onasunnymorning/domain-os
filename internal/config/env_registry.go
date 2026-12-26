// Package config provides centralized configuration and environment variable management.
//
// The env var registry serves as the canonical source of truth for all environment
// variables used across the system. Each entry documents which services need it,
// whether it's required, and its default value.
//
// The accompanying test (env_registry_test.go) uses go/ast to scan the codebase for
// os.Getenv() calls and validates them against this registry, catching drift in CI.
package config

// Service identifies which component(s) use an env var.
type Service string

const (
	ServiceAPI      Service = "api"
	ServiceWorker   Service = "worker"
	ServiceFrontend Service = "frontend"
	ServiceEPP      Service = "epp"
	ServiceMCP      Service = "mcp"
	ServiceWhois    Service = "whois"
	ServiceRDAP     Service = "rdap"
	// ServiceExplore is Explore's public, read-only API (cmd/api/explore).
	ServiceExplore Service = "explore"
	ServiceCLI     Service = "cli"
	// ServiceMigrate is the one-off `ryAdminAPI migrate` job (contract "jobs"),
	// not a long-running service. It reads only the database connection vars.
	ServiceMigrate Service = "migrate"
)

// EnvVar documents a single environment variable.
type EnvVar struct {
	Name     string    // Variable name (e.g. "DATABASE_URL")
	Services []Service // Which services use this var
	Required bool      // If true, must be explicitly set (no sensible default)
	Default  string    // Default value when not required (empty = no default)

	// Secret marks the value as credential material. Deployment tooling uses it
	// to decide between a secret-store reference and a plaintext env var, so it
	// is declared explicitly per variable rather than inferred from the name.
	// A name heuristic fails silently and in the unsafe direction: "DB_PASS" does
	// not contain "PASSWORD", and "DATABASE_URL" embeds a password but matches
	// nothing at all. TestSecretsAreExplicit guards against the next such miss.
	Secret bool

	// RequiredWhen expresses a conditional requirement that Required cannot,
	// in the form "OTHER_VAR=value" (e.g. "STORAGE_AUTH_MODE=static"). It is
	// advisory: the contract emits it so consumers can validate their own config.
	RequiredWhen string

	Description string // Human-readable description
}

// Registry is the canonical list of all environment variables used by domain-os.
// When adding a new env var, add it here first. The drift test will fail if a
// variable is used in code but missing from this registry.
var Registry = []EnvVar{
	// ═══════════════════════════════════════════
	// DATABASE
	// ═══════════════════════════════════════════
	// DATABASE_URL is only understood by admin-api and unified-worker. whois and
	// mcp-server construct their DSN from the individual DB_* vars — see
	// cmd/whois/whois.go and cmd/mcp/main.go — so they must be given those.
	//
	// DATABASE_URL and the DB_* set are alternatives: every service that accepts
	// DATABASE_URL falls back to DB_* when it is unset, so neither is Required on
	// its own. The DB_* set is the production credential path on AWS ECS — a
	// secret-store password injected as DB_PASS never has to survive URL parsing.
	{Name: "DATABASE_URL", Services: []Service{ServiceAPI, ServiceWorker, ServiceMigrate}, Secret: true, Description: "PostgreSQL connection URL. Embeds the password, so it is credential material. Alternative to the DB_* set — configure one of the two; on AWS prefer DB_* so the managed password never passes through a URL."},
	{Name: "DB_USER", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "postgres", Description: "PostgreSQL user. The DB_* set is the production credential path on AWS ECS; used whenever DATABASE_URL is unset"},
	{Name: "DB_PASS", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "postgres", Secret: true, Description: "PostgreSQL password. The DB_* set is the production credential path on AWS ECS (inject from the secret store); used whenever DATABASE_URL is unset"},
	{Name: "DB_HOST", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "localhost", Description: "PostgreSQL host; used whenever DATABASE_URL is unset"},
	{Name: "DB_PORT", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "5432", Description: "PostgreSQL port; used whenever DATABASE_URL is unset"},
	{Name: "DB_NAME", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "domain_os", Description: "PostgreSQL database name; used whenever DATABASE_URL is unset"},
	{Name: "DB_SSLMODE", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "disable", Description: "PostgreSQL SSL mode"},
	{Name: "DB_MAX_OPEN_CONNS", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceWhois, ServiceCLI, ServiceMigrate, ServiceEPP, ServiceRDAP}, Default: "20", Description: "Database connections one process may open, at least 2 (a migration holds one for its lock while the schema changes run on another); a quarter of them are kept idle, each is recycled after 30 minutes and closed after 5 idle minutes. The worker needs at least 3: it gives a quarter of it (at least 1, at most 5) to the one pool its escrow importers share and the rest to the pool every other activity shares, never more than the budget in all. Size it so every process together stays under the database's connection limit. The EPP and RDAP nodes use EPP_DB_MAX_OPEN_CONNS and RDAP_DB_MAX_OPEN_CONNS instead"},
	{Name: "AUTO_MIGRATE", Services: []Service{ServiceAPI}, Default: "false", Description: "Migrate the schema on startup (local development). Deployed environments leave this false and run the `migrate` job before rolling services - see docs/adr/0010-database-migrations.md"},
	{Name: "SCHEMA_GUARD", Services: []Service{ServiceAPI, ServiceWorker, ServiceMCP, ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "enforce", Description: "Startup check that schema_version is at least this build's version: enforce (refuse to start), warn (log and continue) or off. Emergency escape hatch only - leave unset (enforce) in deployed environments"},

	// ═══════════════════════════════════════════
	// AUTH0
	// ═══════════════════════════════════════════
	{Name: "AUTH0_ENABLED", Services: []Service{ServiceAPI, ServiceWorker}, Default: "false", Description: "Enable Auth0 JWT validation"},
	{Name: "AUTH0_DOMAIN", Services: []Service{ServiceAPI, ServiceWorker}, Description: "Auth0 tenant domain (e.g. dev-xxx.us.auth0.com)"},
	{Name: "AUTH0_AUDIENCE", Services: []Service{ServiceAPI, ServiceWorker}, Description: "Auth0 API identifier (e.g. https://api.alpaca-test)"},
	{Name: "AUTH0_WORKER_CLIENT_ID", Services: []Service{ServiceWorker}, Description: "Auth0 M2M client ID for worker (preferred over AUTH0_CLIENT_ID)"},
	{Name: "AUTH0_WORKER_CLIENT_SECRET", Services: []Service{ServiceWorker}, Required: true, Secret: true, Description: "Auth0 M2M client secret for worker"},
	{Name: "AUTH0_CLIENT_ID", Services: []Service{ServiceWorker}, Description: "Auth0 client ID fallback (if WORKER variant not set)"},
	{Name: "AUTH0_CLIENT_SECRET", Services: []Service{ServiceWorker}, Secret: true, Description: "Auth0 client secret fallback (if WORKER variant not set)"},
	{Name: "ADMIN_TOKEN", Services: []Service{ServiceAPI, ServiceWorker, ServiceCLI}, Secret: true, Description: "Legacy bearer token (fallback when Auth0 disabled)"},

	// ═══════════════════════════════════════════
	// REGISTRY IDENTITY
	// ═══════════════════════════════════════════
	// Every process that mints or shows ROIDs reads it, and refuses to start
	// without it, or with one other than the installation recorded on its
	// first start (ADR 0017).
	{Name: "ROID_REPOSITORY_ID", Services: []Service{ServiceAPI, ServiceWorker, ServiceEPP, ServiceMCP, ServiceWhois, ServiceCLI, ServiceRDAP}, Required: true, Description: "The registry's EPP repository ID, registered with IANA (https://www.iana.org/assignments/epp-repository-ids): 1 to 8 letters or digits. Every ROID ends in it (e.g. 123_DOM-XYZ): only the number is stored, and the ID is appended when a ROID is read. Set it once, before the first start: the database records it then, and a process configured with a different one refuses to start. Any value will do for local development"},
	{Name: "SNOWFLAKE_NODE_ID", Services: []Service{ServiceAPI, ServiceWorker, ServiceEPP, ServiceCLI}, Description: "The snowflake node this process mints ROIDs on, 0 to 1023; every ROID carries it. One range for every process that writes the same database: two processes on one node can mint the same ROID in the same millisecond, and the second create then fails. Give each service a block and each replica its offset in it: api 0-99, worker 100-199, epp 200-299, cli and importers 900-999, so api-0 is 0, worker-0 is 100, epp-2 is 202. Unset, the node is derived from the host, which is fine for one process and a gamble for a fleet"},

	// ═══════════════════════════════════════════
	// API SERVER
	// ═══════════════════════════════════════════
	{Name: "API_URL", Services: []Service{ServiceWorker}, Description: "Full API URL (e.g. https://api.example.com). Preferred over API_HOST+API_PORT."},
	{Name: "API_HOST", Services: []Service{ServiceAPI, ServiceWorker}, Default: "localhost", Description: "API bind host / target host for worker calls"},
	{Name: "API_PORT", Services: []Service{ServiceAPI, ServiceWorker}, Default: "8080", Description: "API bind port / target port for worker calls"},
	{Name: "API_NAME", Services: []Service{ServiceAPI}, Default: "Domain OS Admin API", Description: "API name for Swagger docs"},
	{Name: "API_VERSION", Services: []Service{ServiceAPI}, Default: "0.0.0", Description: "API version for Swagger docs"},
	{Name: "GIN_MODE", Services: []Service{ServiceAPI}, Default: "debug", Description: "Gin framework mode (debug/release)"},
	{Name: "CORS_ALLOWED_ORIGINS", Services: []Service{ServiceAPI}, Default: "http://localhost:3000", Description: "Comma-separated allowed origins for CORS"},

	// ═══════════════════════════════════════════
	// TEMPORAL
	// ═══════════════════════════════════════════
	{Name: "TEMPORAL_HOST_PORT", Services: []Service{ServiceAPI, ServiceWorker}, Default: "localhost:7233", Description: "Temporal server address"},
	{Name: "TEMPORAL_NAMESPACE", Services: []Service{ServiceAPI, ServiceWorker}, Default: "default", Description: "Temporal namespace"},
	{Name: "TEMPORAL_API_KEY", Services: []Service{ServiceAPI, ServiceWorker}, Secret: true, Description: "Temporal Cloud API key (replaces mTLS certs)"},
	{Name: "TEMPORAL_CLIENT_KEY", Services: []Service{ServiceAPI, ServiceWorker}, Secret: true, Description: "Temporal mTLS client key PEM (legacy, use API key instead)"},
	{Name: "TEMPORAL_CLIENT_CERT", Services: []Service{ServiceAPI, ServiceWorker}, Secret: true, Description: "Temporal mTLS client cert PEM (legacy, use API key instead)"},
	{Name: "TEMPORAL_UI_URL", Services: []Service{ServiceAPI}, Default: "http://localhost:8233", Description: "Temporal UI URL for workflow links"},

	// ═══════════════════════════════════════════
	// STORAGE (S3 / MinIO / R2)
	// ═══════════════════════════════════════════
	// The MINIO_* names these replaced are still honoured as a deprecated
	// fallback for one release (see internal/infrastructure/storage/env.go).
	// They are deliberately absent from this registry so they stay out of the
	// generated deployment contract.
	// Required in every auth mode, including iam. The S3 client is minio-go, not
	// the AWS SDK: minio.New rejects an empty endpoint and never derives one from
	// the region. For AWS S3 use the regional hostname, e.g. s3.us-east-1.amazonaws.com.
	{Name: "STORAGE_ENDPOINT", Services: []Service{ServiceAPI, ServiceWorker}, Required: true, Description: "S3-compatible endpoint, hostname only, no scheme. AWS S3: s3.<region>.amazonaws.com. Required even when STORAGE_AUTH_MODE=iam — the client is minio-go and does not resolve an endpoint from the region. Falls back to deprecated MINIO_ENDPOINT"},
	{Name: "STORAGE_AUTH_MODE", Services: []Service{ServiceAPI, ServiceWorker}, Default: "static", Description: "How to obtain S3 credentials: \"static\" (access key + secret; MinIO, R2, S3) or \"iam\" (short-lived credentials from EKS IRSA, ECS task role, or EC2 IMDS; AWS S3 only)"},
	{Name: "STORAGE_ACCESS_KEY", Services: []Service{ServiceAPI, ServiceWorker}, Secret: true, RequiredWhen: "STORAGE_AUTH_MODE=static", Description: "S3 access key ID. Required when STORAGE_AUTH_MODE=static; must be unset for iam. Falls back to deprecated MINIO_ACCESS_KEY"},
	{Name: "STORAGE_SECRET_KEY", Services: []Service{ServiceAPI, ServiceWorker}, Secret: true, RequiredWhen: "STORAGE_AUTH_MODE=static", Description: "S3 secret access key. Required when STORAGE_AUTH_MODE=static; must be unset for iam. Falls back to deprecated MINIO_SECRET_KEY"},
	{Name: "STORAGE_USE_SSL", Services: []Service{ServiceAPI, ServiceWorker}, Default: "false", Description: "Use TLS for S3 connections. Falls back to deprecated MINIO_USE_SSL"},
	{Name: "STORAGE_REGION", Services: []Service{ServiceAPI, ServiceWorker}, Description: "S3 region for SigV4 signing. Set to the bucket's region for AWS S3, \"auto\" for R2. Empty lets the client resolve it via a bucket-location lookup"},
	{Name: "STORAGE_PUBLIC_ENDPOINT", Services: []Service{ServiceAPI}, Description: "Public S3 endpoint for presigned URLs (if different from STORAGE_ENDPOINT). Falls back to deprecated MINIO_PUBLIC_ENDPOINT"},
	{Name: "STORAGE_ESCROW_BUCKET", Services: []Service{ServiceAPI, ServiceWorker}, Default: "escrow", Description: "S3 bucket name for RDE/BRDA escrow deposits (contains PII — kept isolated per bucket-storage-strategy)"},
	{Name: "STORAGE_EVENT_LOGS_BUCKET", Services: []Service{ServiceAPI, ServiceWorker}, Default: "event-logs", Description: "S3 bucket name for gzip JSONL event archive files (warm-tier event search + audit trail)"},
	{Name: "STORAGE_REPORTS_BUCKET", Services: []Service{ServiceAPI, ServiceWorker}, Default: "reports", Description: "S3 bucket name for Spec 5 compliance sweep CSVs and other generated reports. API needs it too for the generic workflow artifact download endpoint"},
	{Name: "STORAGE_TEMP_BUCKET", Services: []Service{ServiceAPI, ServiceWorker}, Default: "temp-artifacts", Description: "S3 bucket name for workflow-scoped staging artifacts (snapshots, backups, cleanup manifests, verification reports). API needs it too for the generic workflow artifact download endpoint"},
	{Name: "STORAGE_TLS_SKIP_VERIFY", Services: []Service{ServiceAPI, ServiceWorker}, Default: "false", Description: "Disable TLS certificate verification for S3 connections. Local development against self-signed MinIO only — never enable against R2/S3"},
	{Name: "STORAGE_AUTO_CREATE_BUCKETS", Services: []Service{ServiceAPI, ServiceWorker}, Default: "false", Description: "Create missing storage buckets on startup. Local development only — production buckets are provisioned out-of-band"},
	{Name: "ESCROW_UPLOAD_DIR", Services: []Service{ServiceAPI}, Default: "/tmp/escrow-uploads", Description: "Local temp dir for escrow file uploads before S3 transfer"},

	// ═══════════════════════════════════════════
	// OBSERVABILITY
	// ═══════════════════════════════════════════
	{Name: "NEW_RELIC_ENABLED", Services: []Service{ServiceAPI}, Default: "false", Description: "Enable New Relic APM"},
	{Name: "NEW_RELIC_LICENSE_KEY", Services: []Service{ServiceAPI}, Secret: true, Description: "New Relic license key"},
	{Name: "PROMETHEUS_ENABLED", Services: []Service{ServiceAPI}, Default: "false", Description: "Enable Prometheus metrics endpoint"},
	{Name: "LOG_DOMAIN_EVENTS", Services: []Service{ServiceAPI}, Default: "true", Description: "Log domain lifecycle events"},
	{Name: "LOG_LEVEL", Services: []Service{ServiceEPP, ServiceRDAP, ServiceExplore}, Default: "info", Description: "Log level (debug/info/warn/error)"},

	// ═══════════════════════════════════════════
	// EPP / REDIS
	// ═══════════════════════════════════════════
	// Every EPP_* setting is documented, with how and when to change it, in
	// docs/epp/POLICY_REFERENCE.md. Parsing and cross-checks: internal/config/epp.go.
	{Name: "EPP_PORT", Services: []Service{ServiceEPP}, Default: "700", Description: "EPP server TCP listen port"},
	{Name: "EPP_OPS_PORT", Services: []Service{ServiceEPP}, Default: "9700", Description: "Plain-HTTP port serving /healthz, /readyz and /metrics. Never expose it publicly"},
	{Name: "EPP_TLS_CERT_PATH", Services: []Service{ServiceEPP}, RequiredWhen: "EPP_TLS_SELF_SIGNED=false", Description: "Path to the PEM server certificate (with chain) presented to registrars. Hot-reloaded when the file changes. The certificate itself is public; mount it with its key"},
	{Name: "EPP_TLS_KEY_PATH", Services: []Service{ServiceEPP}, RequiredWhen: "EPP_TLS_SELF_SIGNED=false", Description: "Path to the PEM private key for EPP_TLS_CERT_PATH. The path is not secret; the key file it names is, so mount it from the secret store"},
	{Name: "EPP_TLS_SELF_SIGNED", Services: []Service{ServiceEPP}, Default: "false", Description: "Present a generated self-signed certificate instead of EPP_TLS_CERT_PATH. Local development only"},
	{Name: "EPP_SERVER_NAME", Services: []Service{ServiceEPP}, Description: "Hostname registrars connect to (RST's epp.hostName). When set, a server certificate that does not cover it is refused at start and on reload. Set it in every deployment"},
	{Name: "EPP_TLS_RELOAD_INTERVAL", Services: []Service{ServiceEPP}, Default: "1m", Description: "How often the certificate files are checked for a renewal"},
	{Name: "EPP_PROXY_PROTOCOL", Services: []Service{ServiceEPP}, Default: "false", Description: "Require a PROXY protocol header on every connection. Must be true behind a load balancer, or per-IP limits see only the balancer"},
	{Name: "EPP_PROXY_TRUSTED_CIDRS", Services: []Service{ServiceEPP}, RequiredWhen: "EPP_PROXY_PROTOCOL=true", Description: "Comma-separated CIDRs or IPs of the load balancers allowed to send PROXY headers. Connections from anywhere else are dropped"},
	{Name: "EPP_REQUIRE_ALLOWLIST", Services: []Service{ServiceEPP}, Default: "true", Description: "Drop connections from outside every registrar's allowed networks before TLS, and refuse a login from outside its own registrar's. Set false only for local development"},
	{Name: "EPP_CREDENTIAL_REFRESH_INTERVAL", Services: []Service{ServiceEPP}, Default: "30s", Description: "How often a node reloads the allowed networks and ends sessions whose credentials were retired as compromised"},
	{Name: "EPP_MAX_CONCURRENT_LOGINS", Services: []Service{ServiceEPP}, Default: "8", Description: "Password verifications in progress on one node; each Argon2id verification holds 19 MiB. More wait their turn"},
	{Name: "EPP_MAX_LOGIN_ATTEMPTS", Services: []Service{ServiceEPP}, Default: "3", Description: "Failed logins one session may make before it is answered 2501 and closed"},
	{Name: "EPP_NODE_ID", Services: []Service{ServiceEPP}, Description: "Name of this node in the session registry, shown when listing sessions. Defaults to the hostname"},
	{Name: "EPP_SESSION_LEASE", Services: []Service{ServiceEPP}, Default: "90s", Description: "How long a session stays in the shared registry without a renewal; a crashed node's sessions disappear after this"},
	{Name: "EPP_SESSION_HEARTBEAT", Services: []Service{ServiceEPP}, Default: "30s", Description: "How often a node renews its sessions in the registry. At most half of EPP_SESSION_LEASE"},
	{Name: "EPP_MAX_SESSIONS_PER_SOURCE_IP", Services: []Service{ServiceEPP}, Default: "20", Description: "Live sessions from one source address, across every node. Over it, the connection is closed before the greeting"},
	{Name: "EPP_MAX_CREATES_IN_FLIGHT", Services: []Service{ServiceEPP}, Default: "10", Description: "<domain:create>s one EPP node runs at once; waiting creates are let in one registrar or family at a time, in turn. Below EPP_DB_MAX_OPEN_CONNS"},
	{Name: "EPP_CREATE_QUEUE_WAIT", Services: []Service{ServiceEPP}, Default: "5s", Description: "Longest a <domain:create> waits for a slot before it is refused with 2400"},
	{Name: "EPP_AUDIT_RETENTION", Services: []Service{ServiceEPP}, Default: "8760h", Description: "How long the EPP audit log keeps each command and response; older rows are deleted hourly"},
	{Name: "EPP_AUDIT_QUERY_RESPONSES", Services: []Service{ServiceEPP}, Default: "false", Description: "Also keep the response frames of queries (check, info, poll req) in the audit log. Transforms always keep both frames"},
	{Name: "EPP_AUDIT_BUFFER", Services: []Service{ServiceEPP}, Default: "10000", Description: "Query records one node may hold before writing them in a batch. When full, records are written one by one; none is dropped"},
	{Name: "EPP_DB_MAX_OPEN_CONNS", Services: []Service{ServiceEPP}, Default: "20", Description: "Database connections one EPP node may open"},
	{Name: "EPP_MAX_CONNECTIONS", Services: []Service{ServiceEPP}, Default: "2000", Description: "Open connections allowed on one node"},
	{Name: "EPP_MAX_HANDSHAKES", Services: []Service{ServiceEPP}, Default: "200", Description: "TLS handshakes allowed in progress on one node"},
	{Name: "EPP_MAX_FRAME_BYTES", Services: []Service{ServiceEPP}, Default: "65536", Description: "Largest EPP frame accepted, including its 4-byte header. A larger frame closes the session"},
	{Name: "EPP_XML_MAX_DEPTH", Services: []Service{ServiceEPP}, Default: "32", Description: "Deepest element nesting accepted in a frame"},
	{Name: "EPP_XML_MAX_ELEMENTS", Services: []Service{ServiceEPP}, Default: "2000", Description: "Most elements accepted in a frame"},
	{Name: "EPP_HANDSHAKE_TIMEOUT", Services: []Service{ServiceEPP}, Default: "10s", Description: "Time from TCP accept (including any PROXY header) to a completed TLS handshake"},
	{Name: "EPP_LOGIN_TIMEOUT", Services: []Service{ServiceEPP}, Default: "30s", Description: "Time from greeting to a successful <login>"},
	{Name: "EPP_IDLE_TIMEOUT", Services: []Service{ServiceEPP}, Default: "10m", Description: "Time a session may wait between commands"},
	{Name: "EPP_READ_TIMEOUT", Services: []Service{ServiceEPP}, Default: "30s", Description: "Time to read one frame once it has started"},
	{Name: "EPP_WRITE_TIMEOUT", Services: []Service{ServiceEPP}, Default: "60s", Description: "Time to write one response"},
	{Name: "EPP_MAX_SESSION_DURATION", Services: []Service{ServiceEPP}, Default: "24h", Description: "Longest a session may stay open"},
	{Name: "EPP_DRAIN_TIMEOUT", Services: []Service{ServiceEPP}, Default: "30s", Description: "On SIGTERM, time allowed for sessions to finish before their connections are closed"},
	{Name: "EPP_USERNAME", Services: []Service{ServiceEPP, ServiceCLI}, Description: "EPP client login (clID) used by the epp-client API and the epp CLI. Was hardcoded to a CentralNic OTE account until #411"},
	{Name: "EPP_PASSWORD", Services: []Service{ServiceEPP, ServiceCLI}, Secret: true, Description: "EPP client password. Was hardcoded alongside EPP_USERNAME until #411; that credential is in git history and should be rotated"},
	{Name: "REDIS_HOST", Services: []Service{ServiceEPP, ServiceAPI, ServiceRDAP, ServiceExplore}, Default: "localhost", Description: "Redis holding the EPP session registry, lockouts and command rates, and the RDAP and Explore request rates. The admin API reads it to list and end EPP sessions"},
	{Name: "REDIS_PORT", Services: []Service{ServiceEPP, ServiceAPI, ServiceRDAP, ServiceExplore}, Default: "6379", Description: "Redis port"},
	{Name: "REDIS_PASSWORD", Services: []Service{ServiceEPP, ServiceAPI, ServiceRDAP, ServiceExplore}, Secret: true, Description: "Redis password (empty = no auth)"},

	// ═══════════════════════════════════════════
	// RDAP
	// ═══════════════════════════════════════════
	// Every RDAP_* setting is documented, with how and when to change it, in
	// docs/rdap/POLICY_REFERENCE.md. Parsing and cross-checks: internal/config/rdap.go.
	{Name: "RDAP_PORT", Services: []Service{ServiceRDAP}, Default: "443", Description: "RDAP HTTPS listen port. RST requires base URLs on 443"},
	{Name: "RDAP_OPS_PORT", Services: []Service{ServiceRDAP}, Default: "9701", Description: "Plain-HTTP port serving /healthz, /readyz and /metrics. Never expose it publicly"},
	{Name: "RDAP_SERVER_NAME", Services: []Service{ServiceRDAP}, Description: "The RDAP hostname. When set, a server certificate that does not cover it is refused at start and on reload (rdap-91), and RDAP_BASE_URL defaults to https://<it>/. Set it in every deployment"},
	{Name: "RDAP_BASE_URL", Services: []Service{ServiceRDAP}, Description: "Public base URL every TLD is served under, as https://host/path/; a TLD's base URL (RST's rdap.baseURLs) is this plus the TLD and a slash. Defaults to https://RDAP_SERVER_NAME/"},
	{Name: "RDAP_TLS_CERT_PATH", Services: []Service{ServiceRDAP}, RequiredWhen: "RDAP_TLS_SELF_SIGNED=false", Description: "Path to the PEM server certificate (with chain). Hot-reloaded when the file changes"},
	{Name: "RDAP_TLS_KEY_PATH", Services: []Service{ServiceRDAP}, RequiredWhen: "RDAP_TLS_SELF_SIGNED=false", Description: "Path to the PEM private key for RDAP_TLS_CERT_PATH. The path is not secret; the key file it names is, so mount it from the secret store"},
	{Name: "RDAP_TLS_SELF_SIGNED", Services: []Service{ServiceRDAP}, Default: "false", Description: "Present a generated self-signed certificate instead of RDAP_TLS_CERT_PATH. Local development only"},
	{Name: "RDAP_TLS_RELOAD_INTERVAL", Services: []Service{ServiceRDAP}, Default: "1m", Description: "How often the certificate files are checked for a renewal"},
	{Name: "RDAP_PROXY_PROTOCOL", Services: []Service{ServiceRDAP}, Default: "false", Description: "Require a PROXY protocol header on every connection. Must be true behind a load balancer, or per-address rate limits see only the balancer"},
	{Name: "RDAP_PROXY_TRUSTED_CIDRS", Services: []Service{ServiceRDAP}, RequiredWhen: "RDAP_PROXY_PROTOCOL=true", Description: "Comma-separated CIDRs or IPs of the load balancers allowed to send PROXY headers. Connections from anywhere else are dropped"},
	{Name: "RDAP_READ_TIMEOUT", Services: []Service{ServiceRDAP}, Default: "5s", Description: "Time to read a request, including any PROXY header"},
	{Name: "RDAP_WRITE_TIMEOUT", Services: []Service{ServiceRDAP}, Default: "10s", Description: "Time to write one response"},
	{Name: "RDAP_IDLE_TIMEOUT", Services: []Service{ServiceRDAP}, Default: "60s", Description: "Time a keep-alive connection may wait for its next request"},
	{Name: "RDAP_DRAIN_TIMEOUT", Services: []Service{ServiceRDAP}, Default: "20s", Description: "On SIGTERM, time allowed for requests in flight after readiness turns 503"},
	{Name: "RDAP_TERMS_OF_SERVICE_URL", Services: []Service{ServiceRDAP}, Description: "The RDAP service's terms of use, linked from the gTLD profile's Terms of Use notice in every response. Unset leaves that notice out, which a gTLD may not do"},
	{Name: "RDAP_MAX_IN_FLIGHT", Services: []Service{ServiceRDAP}, Default: "200", Description: "Requests one RDAP node serves at once. More are answered 503 at once, to protect the node; alerted on"},
	{Name: "RDAP_MAX_CONNECTIONS", Services: []Service{ServiceRDAP}, Default: "5000", Description: "Connections one RDAP node holds open. More are closed at accept"},
	{Name: "RDAP_POLICY_REFRESH_INTERVAL", Services: []Service{ServiceRDAP}, Default: "30s", Description: "How often an RDAP node reloads the publication and access policies. A failed reload keeps the set last loaded"},
	{Name: "RDAP_DB_MAX_OPEN_CONNS", Services: []Service{ServiceRDAP}, Default: "20", Description: "Database connections one RDAP node may open"},

	// ═══════════════════════════════════════════
	// EXPLORE (public read-only API)
	// ═══════════════════════════════════════════
	// All of it is deployment (ADR 0018, ADR 0029): the process cannot
	// write the database, so none of it is a stored policy. Parsing and
	// cross-checks: internal/config/explore.go.
	{Name: "EXPLORE_PORT", Services: []Service{ServiceExplore}, Default: "8090", Description: "Explore's public API listen port, plain HTTP: TLS ends at the load balancer or CDN in front of it"},
	{Name: "EXPLORE_OPS_PORT", Services: []Service{ServiceExplore}, Default: "9702", Description: "Plain-HTTP port serving /healthz, /readyz and /metrics. Never expose it publicly"},
	{Name: "EXPLORE_PROXY_PROTOCOL", Services: []Service{ServiceExplore}, Default: "false", Description: "Require a PROXY protocol header on every connection. Must be true behind a load balancer that speaks it, or per-network rate limits see only the balancer"},
	{Name: "EXPLORE_PROXY_TRUSTED_CIDRS", Services: []Service{ServiceExplore}, RequiredWhen: "EXPLORE_PROXY_PROTOCOL=true", Description: "Comma-separated CIDRs or IPs of the load balancers allowed to send PROXY headers. Connections from anywhere else are dropped"},
	{Name: "EXPLORE_READ_TIMEOUT", Services: []Service{ServiceExplore}, Default: "5s", Description: "Time to read a request, including any PROXY header"},
	{Name: "EXPLORE_WRITE_TIMEOUT", Services: []Service{ServiceExplore}, Default: "10s", Description: "Time to write one response; a request's reads get three quarters of it"},
	{Name: "EXPLORE_IDLE_TIMEOUT", Services: []Service{ServiceExplore}, Default: "60s", Description: "Time a keep-alive connection may wait for its next request"},
	{Name: "EXPLORE_DRAIN_TIMEOUT", Services: []Service{ServiceExplore}, Default: "20s", Description: "On SIGTERM, time allowed for requests in flight after readiness turns 503"},
	{Name: "EXPLORE_RATE_PER_ADDRESS", Services: []Service{ServiceExplore}, Default: "5", Description: "Requests a second one client address may make (IPv4 /32, IPv6 /64), across every node. More are answered 429 with Retry-After"},
	{Name: "EXPLORE_BURST_PER_ADDRESS", Services: []Service{ServiceExplore}, Default: "30", Description: "Requests one client address may make at once before EXPLORE_RATE_PER_ADDRESS applies; at least that rate"},
	{Name: "EXPLORE_RATE_PER_AGGREGATE", Services: []Service{ServiceExplore}, Default: "20", Description: "Requests a second one network may make (IPv4 /24, IPv6 /48), across every node"},
	{Name: "EXPLORE_BURST_PER_AGGREGATE", Services: []Service{ServiceExplore}, Default: "120", Description: "Requests one network may make at once before EXPLORE_RATE_PER_AGGREGATE applies; at least that rate"},
	{Name: "EXPLORE_CACHE_MAX_AGE", Services: []Service{ServiceExplore}, Default: "5m", Description: "How long a browser or shared cache may keep a profile or a comparison (Cache-Control max-age). A search is never cached"},
	{Name: "EXPLORE_ALLOWED_ORIGINS", Services: []Service{ServiceExplore}, Description: "Comma-separated web origins (https://host) whose pages may read the API from a browser. Unset sends no CORS header: same-origin and server-side readers only"},
	{Name: "EXPLORE_DB_MAX_OPEN_CONNS", Services: []Service{ServiceExplore}, Default: "10", Description: "Database connections one Explore node may open"},

	// ═══════════════════════════════════════════
	// MCP SERVER
	// ═══════════════════════════════════════════
	{Name: "MCP_TRANSPORT", Services: []Service{ServiceMCP}, Default: "stdio", Description: "MCP transport mode: 'stdio' for local IDE, 'http' for container deployment"},
	{Name: "MCP_PORT", Services: []Service{ServiceMCP}, Default: "3001", Description: "HTTP listen port when MCP_TRANSPORT=http"},

	// ═══════════════════════════════════════════
	// EXTERNAL APIs
	// ═══════════════════════════════════════════
	{Name: "ANTHROPIC_API_KEY", Services: []Service{ServiceAPI, ServiceCLI}, Secret: true, Description: "Anthropic API key for AI agent (Agent Alpaca)"},
	{Name: "ANTHROPIC_BASE_URL", Services: []Service{ServiceAPI, ServiceCLI}, Description: "Anthropic API base URL override"},
	{Name: "LLM_MODEL", Services: []Service{ServiceAPI, ServiceCLI}, Default: "claude-sonnet-5", Description: "LLM model name for the AI agent (e.g. claude-sonnet-5)"},
	{Name: "KNOWLEDGE_BASE_DIR", Services: []Service{ServiceAPI, ServiceCLI}, Description: "Root directory for knowledge base docs (docs/index.yaml). Falls back to working directory."},

	// ═══════════════════════════════════════════
	// ESCROW VALIDATION (EVE) — issue #412, ADR-0007
	//
	// Keys are not configuration: they are managed in the escrow key registry
	// and held in the key store (ESCROW_CUSTODY_*, issue #429, ADR-0009).
	// Limits are configuration, not constants (design constraint 7).
	// ═══════════════════════════════════════════
	{Name: "ESCROW_VALIDATION_DEA_NAME", Services: []Service{ServiceWorker}, Default: "domain-os EVE", Description: "Data Escrow Agent name written into rdeNotification:deaName (1-255 characters)"},
	{Name: "ESCROW_VALIDATION_MAX_COMPRESSED_BYTES", Services: []Service{ServiceWorker}, Default: "10737418240", Description: "Largest .ryde artifact accepted for validation, in bytes (default 10 GiB)"},
	{Name: "ESCROW_VALIDATION_MAX_UNPACKED_BYTES", Services: []Service{ServiceWorker}, Default: "53687091200", Description: "Cumulative plaintext budget across every decompression layer of one deposit, in bytes (default 50 GiB); stops archive bombs"},
	{Name: "ESCROW_VALIDATION_MAX_FILES", Services: []Service{ServiceWorker}, Default: "8", Description: "Maximum tar entries inside a deposit archive"},
	{Name: "ESCROW_VALIDATION_MAX_NESTING", Services: []Service{ServiceWorker}, Default: "2", Description: "Maximum decompression layers (gzip inside gzip, gzip inside tar) inside a deposit"},
	{Name: "ESCROW_VALIDATION_TIMEOUT", Services: []Service{ServiceWorker}, Default: "2h", Description: "Wall-clock bound for validating one deposit (Go duration)"},
	{Name: "ESCROW_VALIDATION_MAX_CROSS_REFERENCE_OBJECTS", Services: []Service{ServiceWorker}, Default: "20000000", Description: "How many identifiers the contact/host referential check may hold for one deposit. It is the only check that cannot work in constant space, and each entry costs about 30 bytes, so the default is roughly 580 MB held and 670 MB at the peak — size it to the worker's memory limit. Past it the deposit is still validated and the check reports RDE_CROSS_REFERENCE_SKIPPED"},
	{Name: "ESCROW_VALIDATION_MAX_CROSS_REFERENCE_NAMES", Services: []Service{ServiceWorker}, Default: "1000000", Description: "How many of those identifiers are also kept verbatim so a finding can name the object rather than only its ordinal. About 60 bytes each, so it is deliberately smaller than the bound above; past it findings carry an ordinal and a byte offset instead of a name"},

	// ─── Escrow sFTP intake (alpaca-infra docs/sftp-intake.md) ───
	// Deposits arrive over sFTP into <prefix>inbox/<RyID>/<tld>/ in the escrow
	// bucket. The prefix is a contract with the infrastructure that writes it.
	{Name: "ESCROW_INTAKE_SFTP_ENABLED", Services: []Service{ServiceWorker}, Default: "false", Description: "Validate escrow deposits that arrive over sFTP: the escrow-intake-sweep schedule always runs, and finds nothing to do while this is false"},
	{Name: "ESCROW_INTAKE_SFTP_ALLOW_PLAINTEXT", Services: []Service{ServiceWorker}, Default: "false", Description: "Also accept a lone unsigned <name>.xml or <name>.xml.gz uploaded over sFTP as a deposit, validated with the plaintext profile. Unsigned deposits are registry data in the clear at rest, so keep this off outside test and simulation environments; while off they are left in the inbox and counted in the sweep result"},
	{Name: "ESCROW_INTAKE_SFTP_PREFIX", Services: []Service{ServiceWorker}, Default: "sftp/", Description: "Escrow bucket prefix the sFTP server writes under; deposits are read from <prefix>inbox/<RyID>/<tld>/ and moved to <prefix>claimed/ and <prefix>rejected/. Must not overlap escrow-validation/ or uploads/"},
	// ─── Trademark Clearinghouse feed (ADR 0024 §4, roadmap 9a) ───
	// The four data sets are platform data refreshed by the refresh-tmch
	// schedule; the lists are published behind the registry's TMDB credentials.
	{Name: "TMCH_CA_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://ca.icann.org/tmch.crt", Description: "Where the TMCH CA certificate bundle (PEM) is published; the pilot Clearinghouse publishes its own"},
	{Name: "TMCH_CRL_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "http://crl.icann.org/tmch.crl", Description: "Where the TMCH CA's certificate revocation list is published (PEM or DER, public); the pilot Clearinghouse publishes its own. Plain HTTP is fine: the list is stored only if the CA bundle's signature on it verifies"},
	{Name: "TMCH_SMDRL_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://ry.marksdb.org/smdrl/smdrl-latest.csv", Description: "Where the SMD revocation list is published (CSV, needs TMCH_USERNAME/TMCH_PASSWORD)"},
	{Name: "TMCH_DNL_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://ry.marksdb.org/dnl/dnl-latest.csv", Description: "Where the DNL (claims) list is published (CSV, needs TMCH_USERNAME/TMCH_PASSWORD)"},
	{Name: "TMCH_USERNAME", Services: []Service{ServiceWorker, ServiceAPI}, Description: "The registry's TMDB username for the SMDRL and DNL downloads. Unset: the TMCH feed is not configured and refresh-tmch does nothing"},
	{Name: "TMCH_PASSWORD", Services: []Service{ServiceWorker, ServiceAPI}, Secret: true, Description: "The registry's TMDB password for the SMDRL and DNL downloads"},
	{Name: "TMCH_REFRESH_INTERVAL", Services: []Service{ServiceWorker}, Default: "6h", Description: "How often refresh-tmch fetches the TMCH data sets (Go duration, at least 1h). Applied to the schedule when the worker starts"},

	// ─── Ecosystem reference data (ADR 0027) ───
	// What ICANN and IANA publish about TLDs and operators, refreshed by the
	// refresh-reference-data schedule and used only for suggestions.
	{Name: "ICANN_GTLDS_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://www.icann.org/resources/registries/gtlds/v2/gtlds.json", Description: "Where ICANN publishes gtlds.json, the list of contracted gTLDs and their operators (public). Set to off to disable the source: the installation then makes no request to ICANN and offers no suggestions from it"},
	{Name: "IANA_TLDS_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", Description: "Where IANA publishes tlds-alpha-by-domain.txt, the list of every TLD delegated in the root zone, ccTLDs included (public). Set to off to disable the source"},
	{Name: "IANA_RDAP_BOOTSTRAP_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://data.iana.org/rdap/dns.json", Description: "Where IANA publishes the RDAP bootstrap file for domains, which names each TLD's RDAP service (public). Set to off to disable the source"},
	{Name: "IANA_RDAP_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://rdap.iana.org", Description: "IANA's RDAP service for the root zone, without the /domain/<tld> a request adds: each TLD's manager, contacts, name servers and DS records (public). The worker asks it for one TLD at a time, at most one request a second. Set to off to disable the source"},
	{Name: "IANA_RDAP_INTERVAL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "168h", Description: "How old a TLD's record from IANA's RDAP service may get before refresh-reference-data fetches it again (Go duration, at least 24h). Set to off to disable the source, as IANA_RDAP_URL=off does. The API reads it only to report whether the source is on, so set it the same for both"},
	{Name: "PUBLIC_SUFFIX_LIST_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://publicsuffix.org/list/public_suffix_list.dat", Description: "Where the Public Suffix List is published: a community list, maintained by volunteers at publicsuffix.org and not by ICANN or IANA, of the names under which the public can register, second-level zones such as co.uk included (public). Its maintainers ask that it be fetched from this address only, so change it only for a mirror of your own. It is asked at most once a day whatever REFERENCE_REFRESH_INTERVAL says. Set to off to disable the source"},
	{Name: "IANA_REGISTRARS_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://www.iana.org/assignments/registrar-ids/registrar-ids.xml", Description: "Where IANA publishes registrar-ids.xml, the registry of registrar IDs and their accreditation status (public). The reconcile-registrars job on the worker and POST /reference/refresh on the API fetch it. Set to off to disable the source: the stored directory is then used as it is"},
	{Name: "ICANN_REGISTRARS_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://www.icann.org/en/contracted-parties/accredited-registrars/list-of-accredited-registrars/csvdownload", Description: "Where ICANN's site exports its list of accredited registrars as CSV: each registrar's country, public contact and website (public). It only suggests what to fill in when a registrar is onboarded. It is asked at most once a day whatever REFERENCE_REFRESH_INTERVAL says. Set to off to disable the source: onboarding then offers nothing from it"},
	// What a registrar lookup may ask (ADR 0027): asked by the worker for
	// one registrar at a time, when an administrator asks.
	{Name: "REGISTRAR_LOOKUP_RDAP", Services: []Service{ServiceWorker}, Default: "on", Description: "Whether a registrar lookup may ask RDAP services for a registrar's own domain: the registry's, as IANA's bootstrap file names it, and the registrar's own, as IANA's registrar list names it (public). These addresses are IANA's and not configured here; the worker asks them over https, directly and never through a proxy, and connects only to public addresses. Set to off to ask neither; a value that is neither on nor off is taken as off"},
	{Name: "REGISTRAR_LOOKUP_WHOIS_SERVER", Services: []Service{ServiceWorker}, Default: "whois.verisign-grs.com:43", Description: "The registry WHOIS service a registrar lookup asks for a registrar's record by name, as host or host:port (public). The default is Verisign's for .com and .net, which gives a registrar's address; an answer found by name is never treated as verified. Set to off to disable it"},
	{Name: "REGISTRAR_LOOKUP_INTERVAL", Services: []Service{ServiceWorker}, Default: "168h", Description: "How old a registrar's stored lookup may get before it is asked for again (Go duration, at least 24h). A lookup is made only when an administrator asks for one; whatever this says, one registrar is not looked up twice within an hour"},
	{Name: "ICANN_SPEC5_URL", Services: []Service{ServiceWorker, ServiceAPI}, Default: "https://www.icann.org/sites/default/files/packages/reserved-names/ReservedNames.xml", Description: "Where ICANN publishes ReservedNames.xml, the reserved names of Specification 5 of the Registry Agreement (public). The sync-spec5 job on the worker and POST /reference/refresh on the API fetch it. Set to off to disable the source: the stored labels are then used as they are"},
	{Name: "REFERENCE_REFRESH_INTERVAL", Services: []Service{ServiceWorker}, Default: "24h", Description: "How often refresh-reference-data fetches the reference sources (Go duration, at least 8h, the cache lifetime ICANN sets on gtlds.json). Applied to the schedule when the worker starts"},
	// Monthly registry reports (ADR 0029): fetched by the
	// refresh-registry-reports schedule, one request at a time.
	{Name: "ICANN_REGISTRY_REPORTS_URL", Services: []Service{ServiceWorker}, Default: "https://www.icann.org/sites/default/files/mrr", Description: "Where ICANN publishes each gTLD registry's monthly per-registrar reports, without the /{tld}/{tld}-transactions-{YYYYMM}-en.csv a request adds (public). The worker asks for one file at a time. Set to off to disable the source: nothing is fetched and what is stored stands"},
	{Name: "ICANN_REGISTRY_REPORTS_CONTACT", Services: []Service{ServiceWorker}, Description: "How ICANN can reach whoever runs this installation about its requests for registry reports: an email address or a URL, sent in the User-Agent. No spaces or parentheses. Unset sends no contact"},
	{Name: "ICANN_REGISTRY_REPORTS_SPACING", Services: []Service{ServiceWorker}, Default: "10s", Description: "The time left between two requests for a registry report (Go duration, 10s to 5m). 10s is the Crawl-delay of ICANN's robots.txt: the setting can raise the spacing and never lower it. Kept across the installation's workers through the database"},
	{Name: "ICANN_REGISTRY_REPORTS_INTERVAL", Services: []Service{ServiceWorker}, Default: "168h", Description: "How often refresh-registry-reports asks for the monthly reports that are due, for the TLDs that already have one stored (Go duration, at least 24h). Applied to the schedule when the worker starts"},

	// List exports (ADR 0031): small ones are answered by the API, large
	// ones written by the worker.
	{Name: "EXPORT_DIRECT_ROWS", Services: []Service{ServiceAPI}, Default: "10000", Description: "The most rows of a list (domains, registrars) the admin API exports in the request itself (1 to 50000). An export that matches more is handed to the worker and fetched when it has completed. A value out of range is ignored and the default used"},

	{Name: "ESCROW_INTAKE_SWEEP_INTERVAL", Services: []Service{ServiceWorker}, Default: "2m", Description: "How often the sFTP intake sweep looks for new deposits (Go duration, at least 30s). Applied to the schedule when the worker starts"},

	// ─── Escrow key store (EVE key registry, issue #429, ADR-0009) ───
	// The key registry (parties, versions, arrangements) is application data;
	// private and symmetric material lives in the key store. Credentials come
	// from the AWS default chain (IRSA / task role), never from these variables.
	// The API identity may create and delete secrets but not read them; worker
	// identities may only read.
	{Name: "ESCROW_CUSTODY_BACKEND", Services: []Service{ServiceAPI, ServiceWorker}, Default: "none", Description: "Escrow key store: none or aws-secrets-manager. With none, public keys and unsigned deposits still work, and importing or probing a private key reports KEY_STORE_NOT_CONFIGURED"},
	{Name: "ESCROW_CUSTODY_AWS_REGION", Services: []Service{ServiceAPI, ServiceWorker}, RequiredWhen: "ESCROW_CUSTODY_BACKEND=aws-secrets-manager", Description: "AWS region of the Secrets Manager holding escrow key material"},
	{Name: "ESCROW_CUSTODY_NAME_PREFIX", Services: []Service{ServiceAPI, ServiceWorker}, Default: "domain-os", Description: "Prefix of every escrow key secret name (<prefix>/escrow-keys/...). IAM policies are written against it; a stored reference keeps its full name, so changing the prefix does not orphan existing keys"},
	{Name: "ESCROW_CUSTODY_KMS_ID", Services: []Service{ServiceAPI}, Description: "Optional customer-managed KMS key (id, ARN or alias) that encrypts new escrow key secrets; empty uses the account's aws/secretsmanager key"},
	{Name: "ESCROW_CUSTODY_ENDPOINT", Services: []Service{ServiceAPI, ServiceWorker}, Description: "Secrets Manager endpoint override for development (LocalStack, e.g. http://localstack:4566). Leave empty in AWS"},
	{Name: "ESCROW_CUSTODY_RECOVERY_WINDOW_DAYS", Services: []Service{ServiceAPI}, Default: "30", Description: "Days a destroyed escrow key secret can still be recovered (7-30) before Secrets Manager deletes it"},

	// ─── Escrow derivative sanitization (EVE, issue #415) ───
	// The derivative is a separate processing purpose from escrow custody: it
	// is labelled sanitized-pseudonymized, it never replaces the deposit, and
	// it is produced by a workflow that cannot write registry data.
	{Name: "ESCROW_SANITIZE_SUFFIX", Services: []Service{ServiceWorker}, Default: "artful-dodger", Description: "Synthetic registry suffix every in-bailiwick FQDN in a derivative is rewritten to, e.g. domain.suffix becomes domain.artful-dodger. Overridable per launch; must differ from the source TLD"},
	{Name: "ESCROW_SANITIZE_MAX_XML_DEPTH", Services: []Service{ServiceWorker}, Default: "32", Description: "Maximum XML nesting depth accepted from a deposit being sanitized"},
	{Name: "ESCROW_SANITIZE_MAX_ELEMENTS", Services: []Service{ServiceWorker}, Default: "1000000000", Description: "Maximum number of XML elements accepted from a deposit being sanitized. Generous by design: a large TLD legitimately produces hundreds of millions"},
	{Name: "ESCROW_SANITIZE_MAX_FIELD_BYTES", Services: []Service{ServiceWorker}, Default: "65536", Description: "Maximum length of a single XML field value accepted from a deposit being sanitized"},
	{Name: "ESCROW_SANITIZE_TIMEOUT", Services: []Service{ServiceWorker}, Default: "4h", Description: "Wall-clock budget for producing and verifying one derivative"},

	// ═══════════════════════════════════════════
	// FRONTEND (NEXT_PUBLIC_*)
	//
	// These are read at container start by next-runtime-env, not baked into the
	// JS bundle. Infra must set them on the running frontend container, not as
	// docker build args. See docs/adr/0001-runtime-env-configuration.md
	// ═══════════════════════════════════════════
	{Name: "NEXT_PUBLIC_API_URL", Services: []Service{ServiceFrontend}, Required: true, Description: "Backend API URL (read at container start)"},
	{Name: "NEXT_PUBLIC_API_TOKEN", Services: []Service{ServiceFrontend}, Description: "Static API token fallback when Auth0 is disabled. Publicly readable in the browser — never a real secret"},
	{Name: "NEXT_PUBLIC_AUTH0_ENABLED", Services: []Service{ServiceFrontend}, Default: "false", Description: "Enable Auth0 login flow"},
	{Name: "NEXT_PUBLIC_AUTH0_DOMAIN", Services: []Service{ServiceFrontend}, Description: "Auth0 tenant domain for SPA login"},
	{Name: "NEXT_PUBLIC_AUTH0_CLIENT_ID", Services: []Service{ServiceFrontend}, Description: "Auth0 SPA application client ID"},
	{Name: "NEXT_PUBLIC_AUTH0_AUDIENCE", Services: []Service{ServiceFrontend}, Description: "Auth0 API identifier for token audience"},
	{Name: "NEXT_PUBLIC_TEMPORAL_UI_URL", Services: []Service{ServiceFrontend}, Description: "Temporal Cloud UI URL for workflow links"},
	{Name: "NEXT_PUBLIC_TEMPORAL_NAMESPACE", Services: []Service{ServiceFrontend}, Default: "default", Description: "Temporal namespace used to build schedule deep-links"},
	{Name: "NEXT_PUBLIC_STORAGE_UI_URL", Services: []Service{ServiceFrontend}, Description: "S3 storage browser URL"},
	{Name: "NEXT_PUBLIC_EXPLORE_API_URL", Services: []Service{ServiceFrontend}, Description: "Where a visitor's browser reaches Explore's public API (the explore binary, EXPLORE_PORT), for the pages under /explore. Its origin must be in that binary's EXPLORE_ALLOWED_ORIGINS. Unset: the pages say Explore is not set up"},
	{Name: "NEXT_PUBLIC_POSTHOG_PROJECT_TOKEN", Services: []Service{ServiceFrontend}, Description: "PostHog project token. Publicly readable in the browser — never a real secret"},
	{Name: "NEXT_PUBLIC_POSTHOG_HOST", Services: []Service{ServiceFrontend}, Default: "https://us.i.posthog.com", Description: "PostHog ingestion host"},

	// ═══════════════════════════════════════════
	// RUNTIME DETECTION (read-only, set by platform)
	// ═══════════════════════════════════════════
	{Name: "LAMBDA_TASK_ROOT", Services: []Service{ServiceAPI}, Description: "Set by AWS Lambda runtime — used to detect Lambda environment"},
	{Name: "KUBERNETES_SERVICE_HOST", Services: []Service{ServiceAPI}, Description: "Set by K8s — used to detect Kubernetes environment"},
}

// RegistryMap returns the registry as a map keyed by variable name for O(1) lookups.
func RegistryMap() map[string]EnvVar {
	m := make(map[string]EnvVar, len(Registry))
	for _, e := range Registry {
		m[e.Name] = e
	}
	return m
}
