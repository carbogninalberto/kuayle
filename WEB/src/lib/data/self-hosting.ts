/**
 * Content registry for self-hosting guide pages.
 * Each entry maps to /self-hosting/[slug].
 *
 * Content is aligned with docs/self-hosting.md and selfhosting/ configs.
 */
import type { ContentRegistry } from './routes';

export const selfHosting: ContentRegistry = {
	'docker-compose': {
		slug: 'docker-compose',
		title: 'Docker Compose Setup — Self-Hosting Kuayle',
		description:
			'Deploy Kuayle with the reference Docker Compose stack: Caddy, PostgreSQL 17, Redis 7, the Go API, and the SvelteKit frontend.',
		heading: 'Docker Compose Setup',
		intro:
			'The `selfhosting/` directory contains Kuayle’s reference deployment. It runs five services behind Caddy and supports automatic TLS when DNS and network access are configured correctly.',
		sections: [
			{
				heading: 'Architecture overview',
				body: 'The Compose file defines Caddy, PostgreSQL 17, Redis 7, the Go API and the SvelteKit frontend. Caddy terminates HTTPS and sends application and API requests to the appropriate container.',
				list: [
					"Caddy — reverse proxy with automatic Let's Encrypt TLS",
					'PostgreSQL 17 — primary data store',
					'Redis 7 — required configuration value, reserved for future cache and job use',
					'Backend — Go API server on port 8080',
					'Frontend — SvelteKit static app served behind Caddy'
				]
			},
			{
				heading: 'Quick start',
				body: 'Clone the repository, copy the example environment file and replace the placeholder credentials before starting the stack. The launch command builds the local backend and frontend images.',
				list: [
					'git clone https://github.com/carbogninalberto/kuayle.git',
					'cd kuayle/selfhosting',
					'cp .env.example .env',
					'# Edit .env: set DOMAIN, POSTGRES_PASSWORD, JWT_SECRET',
					'docker compose up --build -d'
				]
			},
			{
				heading: 'Initialize the database',
				body: 'After the containers start, apply the database migrations and run the seed command from the `selfhosting` directory.',
				list: ['docker compose exec backend /app/server migrate up', 'docker compose exec backend /app/server seed']
			},
			{
				heading: 'Volumes and data persistence',
				body: 'Named volumes persist PostgreSQL data, local uploads, backup archives and Caddy state across container recreation. A volume alone is not a backup: schedule the built-in backups in Settings → Backups, copy them off the host and test a restore before relying on the deployment.',
				list: [
					'pgdata — PostgreSQL data directory',
					'uploads — user-uploaded files and assets',
					'backups — archives written by the built-in backup scheduler',
					'caddy_data / caddy_config — TLS certificates and Caddy state'
				]
			}
		]
	},

	requirements: {
		slug: 'requirements',
		title: 'Requirements — Self-Hosting Kuayle',
		description:
			'Server prerequisites for running Kuayle: a host with Docker and Docker Compose, a domain name, and HTTPS connectivity.',
		heading: 'Requirements',
		intro:
			'Kuayle’s documented deployment uses Docker Compose. Review the host, DNS, network and storage requirements before exposing an instance.',
		sections: [
			{
				heading: 'Server prerequisites',
				body: 'You need a host that can run Docker Engine and the Docker Compose v2 plugin. A Linux server is the conventional production target. Point a domain at the host if you want Caddy to provision public TLS certificates.',
				list: [
					'A host capable of running the current Docker Engine',
					'Docker Compose v2 plugin',
					'A domain name pointing to your server (for HTTPS)'
				]
			},
			{
				heading: 'Capacity planning',
				body: 'Capacity depends on concurrent users, issue volume, uploads, integrations, and backup retention. Start with enough headroom for PostgreSQL, Redis, image builds, and the application containers, then monitor CPU, memory, and disk use before scaling.',
				list: [
					'Allow temporary CPU and disk headroom for container builds and updates',
					'Monitor PostgreSQL, Redis, and application memory after launch',
					'Allocate storage for uploads, database growth, and backups'
				]
			},
			{
				heading: 'Network requirements',
				body: 'For a public HTTPS deployment, point the domain to the host and allow inbound traffic on ports 80 and 443. Private deployments can use a different TLS and routing design, but must adapt the supplied Caddy configuration.',
				list: [
					"Port 80 open — HTTP challenge for Let's Encrypt",
					'Port 443 open — HTTPS traffic',
					'Outbound access — image builds, certificate issuance and optional GitHub API calls'
				]
			}
		]
	},

	configuration: {
		slug: 'configuration',
		title: 'Configuration — Self-Hosting Kuayle',
		description:
			'Configure Kuayle via environment variables and the in-app Instance configuration page: domain, secrets, storage, backups, Web Push, GitHub App and sysadmin settings.',
		heading: 'Configuration',
		intro:
			'Kuayle reads deployment settings from `selfhosting/.env`. Start from `.env.example`; the groups below cover the values that must be reviewed before a public deployment.',
		sections: [
			{
				heading: 'Production values',
				body: 'JWT_SECRET is required by the backend. DOMAIN and POSTGRES_PASSWORD have development-oriented defaults in the Compose file and must be replaced for a public deployment.',
				list: [
					'DOMAIN — your public domain (e.g. kuayle.yourcompany.com)',
					'POSTGRES_PASSWORD — strong random password for the database',
					'JWT_SECRET — random string, at least 32 characters, for signing auth tokens'
				]
			},
			{
				heading: 'Database and cache',
				body: 'The Compose service names are used by the default connection settings. Change these values only when you also change the corresponding database or Redis deployment.',
				list: [
					'POSTGRES_USER — database user (default: kuayle)',
					'POSTGRES_DB — database name (default: kuayle)',
					'REDIS_URL — Redis connection string (default: redis://redis:6379)'
				]
			},
			{
				heading: 'Backend settings',
				body: 'FRONTEND_URL must be the exact public browser origin, including scheme and any non-default port; it controls public callbacks, allowed origins, GitHub webhook URLs and pull-request comment links. SYSADMINS accepts user UUIDs that may access the system update controls.',
				list: [
					'ENVIRONMENT — production or development (default: production)',
					'FRONTEND_URL — the exact public origin of your instance',
					'SYSADMINS — comma-separated user IDs allowed to trigger updates',
					'DISABLE_REGISTRATION=true — require a valid invite link to sign up (default: open registration)',
					'PASSKEYS_ENABLED=false — turn passkey sign-in off (default: on over HTTPS, with FRONTEND_URL as the relying party)'
				]
			},
			{
				heading: 'Instance-wide OIDC sign-in',
				body: 'To let people sign in once across their existing workspaces, register /api/auth/instance-sso/callback on your public Kuayle origin with your provider. Set the following options in the deployment environment and recreate the backend container.',
				list: [
					'Set SSO_OIDC_SCOPE=instance, SSO_OIDC_ISSUER and SSO_OIDC_CLIENT_ID. Provide the client secret if the provider requires one.',
					'Leave SSO_OIDC_WORKSPACE_SLUG unset and SSO_OIDC_REQUIRE_SSO off. Kuayle rejects conflicting settings at startup.',
					'For shared providers, set SSO_OIDC_ALLOWED_DOMAINS. Kuayle checks the verified email domain at each sign-in.',
					'The default scope is workspace. Before switching from a pinned workspace, review its stored provider and Require SSO settings.'
				],
				links: [
					{ label: 'How account linking works', href: '/features/sso-and-scim' },
					{ label: 'Operator setup guide', href: 'https://github.com/carbogninalberto/kuayle/blob/main/docs/sso.md#instance-wide-account-sign-in' }
				]
			},
			{
				heading: 'Optional: shared GitHub App',
				body: 'By default each workspace creates its own GitHub App through the manifest flow. Deployments that prefer one preconfigured App can set the GITHUB_APP_* variables; workspaces then only install that App on their account or organization.',
				list: [
					'GITHUB_APP_ID and GITHUB_APP_SLUG',
					'GITHUB_APP_PRIVATE_KEY — base64-encoded PEM',
					'GITHUB_APP_CLIENT_ID and GITHUB_APP_CLIENT_SECRET — required; enable “Request user authorization (OAuth) during installation” so Kuayle can verify each installation',
					'GITHUB_APP_WEBHOOK_SECRET'
				]
			},
			{
				heading: 'Instance configuration',
				body: 'Sysadmins (the user IDs in SYSADMINS) see every variable the API reads in Settings → Instance configuration, grouped and searchable, with its effective value and its source: .env, the built-in default, or a change made on that page. Secrets such as passwords, keys and tokens show only whether they are set, and a URL that carries credentials is hidden.',
				list: [
					'Live overrides — WORKFLOW_PIPELINES_ENABLED, DISABLE_REGISTRATION and BACKUP_TIMEOUT (5 minutes to 72 hours) change without a restart. A value saved on the page wins over .env until you reset it; other API replicas pick it up within five seconds',
					'Startup settings — ISSUE_DELETE_GRACE_PERIOD, PASSKEYS_ENABLED, PASSKEY_RP_DISPLAY_NAME, SSO_OIDC_DEFAULT_ROLE, S3_PUBLIC, S3_CDN_BASE_URL, SMTP_HOST, SMTP_PORT, SMTP_FROM and FORGE_WEBHOOK_BASE_URL are marked “Needs restart”',
					'Dry run — Check changes validates type, range, choice, URL and whole-configuration rules and stores nothing',
					'Apply and restart — the values are stored in the database and merged over .env each time the API starts; .env is never rewritten. The API has 90 seconds to report healthy, otherwise the previous values are restored automatically',
					'Supervisor required — the API exits and a supervisor starts it again, such as the restart: unless-stopped policy of the reference Compose file. Set RESTART_SUPERVISED=true on the backend only where that is so (the reference Compose file does); otherwise the button stays off',
					'Read-only on the page — secrets, tokens and keys, the database and Redis URLs, JWT_SECRET, SYSADMINS, ENVIRONMENT, private-network switches and allow or deny lists, internal service addresses, and every variable another service also reads (FRONTEND_URL, PUBLIC_DEMO_MODE and all DEV_MACHINE_*). Set those in selfhosting/.env and recreate the containers',
					'Every change and reset is written to the backend’s audit log'
				]
			},
			{
				heading: 'Optional: backups',
				body: 'Scheduled backups run inside the backend and are configured by sysadmins in Settings → Backups, so most deployments need no extra variables. Three operator settings apply to the backend service.',
				list: [
					'BACKUP_DIR — where archives are written (default: ./backups; /app/backups on the backups volume in Compose)',
					'BACKUP_TIMEOUT — maximum duration of one run, upload included (default: 2h)',
					'BACKUP_S3_ALLOW_PRIVATE_NETWORK=true — allow a private or loopback S3 endpoint such as MinIO on the same host (default: false)'
				],
				links: [{ label: 'Scheduled backups guide', href: '/self-hosting/backups' }]
			},
			{
				heading: 'Optional: system updater',
				body: 'The optional updater sidecar exposes the repository’s update script to authorized sysadmins through Settings → Version. It mounts the Docker socket and repository, so review that trust boundary before enabling it.',
				list: [
					'SYSTEM_UPDATER_URL — internal updater endpoint (default: http://updater:8081)',
					'SYSTEM_UPDATER_TOKEN — strong random token for updater auth',
					'The updater runs the same selfhosting/update.sh script'
				]
			},
			{
				heading: 'Optional: Web Push',
				body: 'Sysadmins can generate a VAPID key pair and enable Web Push in Settings → Push notifications, with no environment changes. The app-managed key pair is stored encrypted with a key derived from JWT_SECRET, so keep JWT_SECRET with your recovery secrets: a restored database needs it to decrypt the pair. To manage the pair through the environment instead, set all three variables; they take precedence and make the in-app configuration read-only.',
				list: [
					'VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY — from selfhosting/, run umask 077 and then docker compose run --rm --no-deps --entrypoint /app/server backend vapid-keys >> .env to append a generated pair to your existing .env',
					'VAPID_SUBJECT — operator contact such as mailto:admin@example.com or an HTTPS URL',
					'Keep the private key with your other deployment secrets and share the pair across backend instances',
					'Recreate the backend after changing the variables; clearing all three returns to the in-app settings'
				],
				links: [{ label: 'Push notifications and the installable app', href: '/features/real-time-sync' }]
			},
			{
				heading: 'Optional: voice transcription',
				body: 'Members can dictate assistant messages and send Telegram voice notes. Speech is transcribed on your server by the internal voice container (faster-whisper int8 or Vosk, CPU only), which stays disabled until you start its Compose profile.',
				list: [
					'VOICE_INTERNAL_TOKEN — random value of at least 32 characters (openssl rand -hex 32)',
					'VOICE_URL — internal address, default http://voice:8000',
					'docker compose --profile voice up -d voice backend',
					'The workspace owner then picks and downloads a model in Settings → Voice',
					'The service is not published; it needs outbound HTTPS only to download models into the voice_models volume',
					'update.sh does not rebuild optional profiles: run docker compose --profile voice up -d --build voice after updating'
				]
			},
			{
				heading: 'Interface languages',
				body: 'Kuayle’s interface ships in 33 languages: 4 fully supported (English, Italian, Simplified Chinese, Traditional Chinese) and 29 community languages that are machine-assisted and not yet reviewed by native speakers. Each member picks one in Settings → Preferences → Language. The marketing site and emails are English only.'
			}
		]
	},

	updating: {
		slug: 'updating',
		title: 'Updating Kuayle — Self-Hosting',
		description:
			'Update a self-hosted Kuayle instance with the repository script, the optional updater sidecar or the published-release updater with digest-pinned GHCR images and database migrations.',
		heading: 'Updating Kuayle',
		intro:
			'The repository update script fetches the current branch, rebuilds the application images, stops the backend while pending migrations run, then starts only the new version. Make sure a recent backup exists (Settings → Backups schedules one) and review the release notes before running it.',
		sections: [
			{
				heading: 'Manual update via script',
				body: 'Run the script from a clean repository checkout. It uses `git pull --ff-only`, serves an upgrade page, rebuilds the backend and frontend, stops the backend, applies migrations and then starts the new containers.',
				list: [
					'cd kuayle',
					'bash selfhosting/update.sh',
					'The script: pulls latest code → rebuilds images → stops the backend → runs migrations → starts the new version'
				]
			},
			{
				heading: 'One-click update from the UI',
				body: 'Authorized sysadmins can invoke the same script from Settings → Version after the updater sidecar and token are configured. This grants the sidecar access to the Docker socket and repository checkout.',
				list: [
					'Add your user ID to SYSADMINS in selfhosting/.env',
					'Set SYSTEM_UPDATER_TOKEN to a strong random string',
					'Start the updater sidecar with the updater profile',
					'Use the Update button in Settings → Version'
				]
			},
			{
				heading: 'What happens during an update',
				body: 'Application requests receive an upgrade page while the update runs. No old backend writes to the database during migrations. If a migration fails, the script leaves the backend stopped behind the upgrade page instead of restarting an older version against a partially migrated schema; failures before that point restore the previous containers. A running Dev Machines control plane is rebuilt, paused during migrations and restarted.',
				list: [
					'Upgrade page served during the update',
					'Backend stopped before migrations, so mixed old/new writers cannot run',
					'Failed migrations keep the backend stopped and preserve logs for inspection',
					'PostgreSQL and Redis are not recreated by the script',
					'Disabled optional profiles stay disabled'
				]
			},
			{
				heading: 'Published-release updater (opt-in)',
				body: 'For a deployment pinned to published release images or a detached Git checkout, use the release updater instead of update.sh. It targets an explicit production Compose project, never pulls into, switches or resets your checkout, and preserves your Compose configuration, secret references, networks and custom policies. It is documented in selfhosting/RELEASE_UPDATER.md in the repository.',
				list: [
					'Setup — point UPDATE_SCRIPT at selfhosting/release-update.sh and set REPO_ROOT, RELEASE_COMPOSE_FILE and RELEASE_COMPOSE_PROJECT on the updater service, then rebuild the updater image so it includes Python. The existing SYSADMINS, SYSTEM_UPDATER_TOKEN and Settings → Version button apply unchanged',
					'Digest-pinned images — it reads GitHub’s latest published stable release, pulls the kuayle-api and kuayle-web images from GHCR and records their immutable digests. With Dev Machines active it also pulls the gateway, manager and runtime images; one that cannot be pulled is built locally from the release source',
					'Pre-downtime preparation — Compose validation and image pulls finish before anything stops, so the pull time is not downtime',
					'Backup and migrate — it backs up configuration and .env, enables maintenance, stops the writers, dumps PostgreSQL in custom format, migrates with the new backend and starts the new containers. After the migrations the dump appears in Settings → Backups, in the same history as scheduled backups',
					'Health checks — maintenance mode is removed only after the new application and control plane report healthy; repeating an already successful update verifies health and returns without restarting services',
					'Cleanup — images of releases older than the previous one are removed; the installed and previous releases stay for rollback',
					'Failure — before migrations the previous containers restart unchanged. After a migration has been attempted, maintenance stays on and the writers stay stopped, because older binaries must never run against a possibly newer schema; fix the cause and retry'
				]
			},
			{
				heading: 'Version notices and changelog',
				body: 'The application reads the published release manifest to show a multi-release changelog and the latest version in Settings → Version. Release notes list required migrations and upgrade steps; read them before updating, especially for releases that change authorization or privacy rules.',
				list: [
					'In-app changelog rendered from the release manifest',
					'Settings → Version shows the update command or the Update button',
					'Upgrade notes call out migrations and configuration changes'
				]
			}
		]
	},

	storage: {
		slug: 'storage',
		title: 'Storage — Self-Hosting Kuayle',
		description:
			'Configure Kuayle storage: local filesystem (default) or S3-compatible backends including AWS S3, Cloudflare R2, MinIO, and SeaweedFS.',
		heading: 'Storage Configuration',
		intro:
			'Kuayle stores uploads either in a local Docker volume or through an S3-compatible API. Choose based on your backup, access-control and deployment requirements.',
		sections: [
			{
				heading: 'Local filesystem (default)',
				body: 'By default, the backend writes uploads to `/app/uploads`, persisted by the `uploads` Docker volume. Include that volume in backup and restore procedures.',
				list: [
					'STORAGE_TYPE=local (default)',
					'Files stored in /app/uploads inside the backend container',
					'Persisted via the uploads Docker volume',
					'Simple — no external services needed'
				]
			},
			{
				heading: 'S3-compatible storage',
				body: 'The S3 backend uses the AWS SDK with a configurable endpoint and path-style requests. It is intended for AWS S3 and compatible services, but provider behavior should be tested with your chosen endpoint.',
				list: [
					'STORAGE_TYPE=s3',
					'S3_ENDPOINT — your storage endpoint URL',
					'S3_BUCKET — bucket name for uploads',
					'S3_REGION — e.g. us-east-1',
					'S3_ACCESS_KEY and S3_SECRET_KEY — credentials',
					'S3_PUBLIC=true — generate public URLs for images',
					'S3_CDN_BASE_URL — optional CDN base for public files'
				]
			},
			{
				heading: 'SeaweedFS template',
				body: 'The Compose file includes a commented SeaweedFS service as a starting point. Enabling it also requires bucket, credentials, persistence and backup configuration; the commented block is not a complete production storage setup.',
				list: [
					'SeaweedFS service included in docker-compose.yml (commented out)',
					'Set STORAGE_TYPE=s3 and S3_ENDPOINT=http://seaweedfs:8333',
					'Configure and test the bucket before enabling uploads'
				]
			}
		]
	},

	backups: {
		slug: 'backups',
		title: 'Scheduled Encrypted Backups — Self-Hosting Kuayle',
		description:
			'Schedule Kuayle backups from Settings → Backups: daily, weekly or cron, retention by count or days, optional S3 upload, passphrase encryption, run history, verification and restore.',
		heading: 'Scheduled Backups',
		intro:
			'Instance sysadmins schedule backups from Settings → Backups. Each backup is one archive with a PostgreSQL dump and the uploaded files, written to a local backup directory and optionally copied to an S3-compatible bucket. The release updater’s pre-upgrade dump appears in the same history. Copy backups off the host and test a restore: this guide covers the procedure.',
		sections: [
			{
				heading: 'Who can use it',
				body: 'A backup contains every workspace, so the page and its API are limited to instance sysadmins: the user IDs listed in SYSADMINS. Workspace owners and admins who are not sysadmins see neither the page nor the data. Personal access tokens cannot reach these routes, and neither can a session signed in through a workspace’s SSO.'
			},
			{
				heading: 'Configure the schedule',
				body: 'Turn on Enabled to run scheduled backups. Back up now works whether or not the schedule is enabled.',
				list: [
					'Schedule — daily or weekly at HH:MM UTC, or a 5-field cron expression in UTC (minute hour day month weekday; *, numbers, a-b ranges, lists and */n or a-b/n steps; weekday 0–6 with Sunday as 0)',
					'Retention — keep the last N successful backups, or the ones from the last N days (1–1000)',
					'Encryption — optional client-side encryption with a passphrase of at least 12 characters. Without the passphrase a backup cannot be restored, so keep it outside the instance',
					'Secrets — S3 keys and the passphrase are encrypted at rest with a key derived from JWT_SECRET and are write-only: the page only says whether one is stored. Leave a field blank to keep it, or use Clear to remove it'
				]
			},
			{
				heading: 'Optional S3 upload',
				body: 'A copy of each archive and its checksum can go to an S3-compatible bucket: AWS S3 or any compatible service. Test connection writes and deletes a small object under the prefix. The endpoint dials public addresses only and does not follow redirects, unless you set BACKUP_S3_ALLOW_PRIVATE_NETWORK=true for a private or loopback endpoint such as MinIO on the same host.',
				list: [
					'Endpoint (empty for AWS), bucket, region, prefix, access key and secret key',
					'Failed uploads are retried 4 times with exponential backoff; a failed upload keeps the local backup and the run shows “upload failed”',
					'Archives up to 64 MiB use one PutObject; larger ones use a multipart upload that is aborted on failure so no parts are left behind',
					'Each run records the endpoint and bucket its copy went to'
				]
			},
			{
				heading: 'Operator settings',
				body: 'These variables belong to the backend service and are optional; the schedule itself lives in the app. BACKUP_TIMEOUT can also be changed without a restart in Settings → Instance configuration.',
				list: [
					'BACKUP_DIR — where archives are written (default: ./backups; /app/backups on the backups volume in Compose)',
					'BACKUP_TIMEOUT — maximum duration of one run, upload included (default: 2h)',
					'BACKUP_S3_ALLOW_PRIVATE_NETWORK — allow a private or loopback S3 endpoint (default: false)',
					'The backend image includes pg_dump (PostgreSQL 17 client); the database password reaches it in PGPASSWORD, never on its command line'
				]
			},
			{
				heading: 'How a run works',
				body: 'Runs are safe with several backend replicas and leave a complete record in the history. Errors, logs and history never contain secrets or the database password.',
				list: [
					'One at a time — a run takes a database lease, so only one replica backs up at once. Back up now returns 409 while another run is active, and a scheduled slot that finds the lease taken is skipped',
					'Scheduling — every replica checks once a minute and the due slot is claimed with a compare-and-set, so it runs once',
					'Archive — written to a .partial file, synced and renamed. Its SHA-256 is stored in the history and in a .sha256 sidecar usable with sha256sum -c; files are owner-only',
					'Retention — after a successful run, backups outside the policy are deleted locally and from the bucket. It never deletes the newest successful backup, a backup still running or uploading, or the updater’s pre-upgrade dumps',
					'Failure notifications — when a scheduled run or its upload fails, every sysadmin gets a backup_failed inbox notification. Manual runs report in the history only'
				]
			},
			{
				heading: 'Archive contents',
				body: 'The archive is named with a UTC timestamp and run ID: .tar.gz, or .tar.gz.enc when encrypted. It is a gzip tar holding the database dump, the uploads and a manifest.',
				list: [
					'database.dump — pg_dump --format=custom --no-owner of the whole database',
					'uploads/ — the uploaded files when STORAGE_TYPE=local; symbolic links are skipped',
					'uploads-manifest.json — with STORAGE_TYPE=s3, the list of upload objects (key, size, etag). The objects stay in the upload bucket: back that bucket up with your provider’s tools',
					'manifest.json — format version, creation time, app version, and the size and SHA-256 of the dump'
				]
			},
			{
				heading: 'Passphrase encryption',
				body: 'An encrypted archive is encrypted as a stream with AES-256-GCM in 64 KiB chunks. The key is derived from the passphrase with scrypt and a random salt, and the header is authenticated, so a reordered, truncated or extended file fails to decrypt. Decrypt it with the backend image; the passphrase is read from KUAYLE_BACKUP_PASSPHRASE or standard input, never from the command line, and the command needs no database or configuration.',
				list: ['server backup decrypt <in> <out>']
			},
			{
				heading: 'Run history and verify',
				body: 'The history lists every run with its kind (scheduled, manual or the updater’s pre_upgrade dump), result, size, SHA-256 and copies. Verify re-reads a backup (the local file, or the bucket copy when the local file is gone) and checks it end to end. It does not run pg_restore, so also list the dump’s contents as part of a restore.',
				list: [
					'The SHA-256 matches the recorded one',
					'The archive decrypts and decompresses completely',
					'manifest.json is present and database.dump starts with the pg_dump custom-format signature and matches the manifest’s size and SHA-256',
					'The number of uploaded files matches',
					'An encrypted backup is verified with the passphrase stored now, so changing the passphrase makes older backups fail to verify'
				]
			},
			{
				heading: 'Restore',
				body: 'There is no one-click restore. Restore on the same Kuayle version that made the backup (app_version in manifest.json) with the same JWT_SECRET, so stored credentials stay readable. Run the commands from selfhosting/ and delete the restore directory afterwards: it contains the whole database.',
				list: [
					'Stop the writers: docker compose stop backend frontend (and machine-manager and machine-gateway when Dev Machines are enabled)',
					'Copy the archive and its .sha256 out of the volume with docker compose cp, then check them with sha256sum -c',
					'Decrypt an encrypted backup with server backup decrypt',
					'Extract the archive and list the dump with pg_restore --list',
					'Restore the database with pg_restore --clean --if-exists --no-owner',
					'Copy uploads/ back into the uploads volume, or restore the upload bucket from your provider’s backup',
					'Start the services again with docker compose up -d'
				],
				links: [{ label: 'Updating Kuayle', href: '/self-hosting/updating' }]
			}
		],
		footnotes:
			'Source: docs/backups.md in the repository documents every step, command and the archive format in full.'
	},

	'github-app': {
		slug: 'github-app',
		title: 'GitHub App Setup — Self-Hosting Kuayle',
		description:
			'Configure Kuayle’s GitHub App manifest flow, repository access, webhook delivery, issue linking, and status-transition rules.',
		heading: 'GitHub App Setup',
		intro:
			'Kuayle uses a GitHub App for repository access and webhook delivery. Public instances can use the generated webhook URL; private instances need a relay or tunnel.',
		sections: [
			{
				heading: 'Publicly reachable instance',
				body: 'Settings → GitHub starts GitHub’s App Manifest flow with callback, permission and webhook values generated from your instance URL. After GitHub returns the manifest code, Kuayle stores the App credentials encrypted.',
				list: [
					'Go to Settings → GitHub in your workspace',
					'Click "Set up GitHub App"',
					'Authorize on GitHub — pre-filled manifest',
					'Webhook URL generated from the configured instance URL',
					'Click "Install on GitHub" to grant repo access'
				]
			},
			{
				heading: 'Private network support',
				body: 'GitHub must reach `/api/github/webhook` to deliver branch, push and pull-request events. For private instances, run a smee.io relay or expose the webhook endpoint through a controlled tunnel such as cloudflared or ngrok.',
				list: [
					'smee.io — third-party webhook relay',
					'cloudflared or ngrok — public tunnel to the webhook endpoint',
					'Without webhook delivery, GitHub events and status transitions are not processed'
				]
			},
			{
				heading: 'What the integration does',
				body: 'Kuayle scans branch names, pull-request titles and bodies, and commit messages for issue identifiers. Supported webhook events can record activity and move matched issues according to enabled automation rules.',
				list: [
					'Auto-links PRs, branches, and commits via issue key matching',
					'Configurable auto-transitions based on GitHub events',
					'Webhook signature verification before processing',
					'Linked activity displayed in the issue detail view'
				]
			},
			{
				heading: 'Pull-request bot comments',
				body: 'On pull_request.opened, the App comments with a link to the matching public-team issue. The App needs Pull requests: Read and write and the Pull request webhook subscription, and the repository must be linked and active. Set FRONTEND_URL to the externally reachable Kuayle URL so links resolve. GitHub does not redeliver failed webhooks automatically: after fixing a permission or API failure, redeliver the failed opened event from the App’s webhook delivery page.',
				list: [
					'Permissions: Pull requests read/write, Contents read/write, Metadata read, Issues read',
					'Events: Pull request, Push, Create',
					'No historical backfill; edits and reopens do not add comments',
					'Private-team issues are never linked'
				]
			}
		]
	},

	'dev-machines': {
		slug: 'dev-machines',
		title: 'Dev Machines Setup — Self-Hosting Kuayle',
		description:
			'Enable the opt-in Dev Machines subsystem: a separate wildcard domain, wildcard TLS, encrypted secrets, runtime images, and the gateway/manager control plane.',
		heading: 'Dev Machines Setup',
		intro: `Dev Machines are an opt-in subsystem, included in releases since v0.1.13, and remain disabled in the default five-service deployment. Enabling them adds a machine gateway, a Docker manager and per-machine container runtimes. Read TECHNICAL.md in the repository before enabling the subsystem.`,
		sections: [
			{
				heading: 'Prerequisites',
				body: 'Machine workloads run on a separate registrable domain — not a sibling subdomain of the main application — with wildcard DNS pointing to the host. Production wildcard TLS requires a custom Caddy build with a DNS-01 module or an operator-provided wildcard certificate; stock Caddy cannot issue wildcard certificates over HTTP-01. The Docker data root must use XFS project quotas.',
				list: [
					'DEV_MACHINE_DOMAIN on a separate registrable domain',
					'Wildcard DNS for *.DEV_MACHINE_DOMAIN',
					'Wildcard TLS via DNS-01 Caddy build or an imported certificate',
					'Docker data root on XFS mounted with pquota or prjquota',
					'A GitHub App with scoped write permissions for agent push/PR workflows'
				]
			},
			{
				heading: 'Required configuration',
				body: 'When DEV_MACHINES_ENABLED=true, the backend validates the machine domain, frontend URL, encryption key and related runtime settings. The Compose provisioning prerequisite separately requires the gateway database password. FRONTEND_URL must be the exact public Kuayle origin; the gateway requires the native terminal WebSocket Origin header to match it exactly.',
				list: [
					'DEV_MACHINES_ENABLED=true',
					'DEV_MACHINE_ENCRYPTION_KEY — independent random value, at least 32 characters',
					'DEV_MACHINE_GATEWAY_DB_PASSWORD — independent credential for the restricted gateway role',
					'FRONTEND_URL — exact public origin, scheme included'
				]
			},
			{
				heading: 'Build and start',
				body: 'Runtime images are built locally, migrations applied, and the optional control plane started through Compose profiles.',
				list: [
					'docker compose --profile dev-machine-images build',
					'docker compose exec backend /app/server migrate up',
					'docker compose --profile dev-machines run --rm machine-gateway-db-provision',
					'docker compose --profile dev-machines up -d'
				]
			},
			{
				heading: 'Security model',
				body: 'The Machine Manager is the only Dev Machines runtime component with Docker socket access; the gateway is unprivileged. The separately optional system updater also mounts the socket when enabled. Machine services publish no host ports and run on isolated per-machine networks with an egress policy proxy. Docker hardening reduces risk but is not hostile multi-tenant isolation — the subsystem targets trusted self-hosted workspaces.',
				list: [
					'One-time launch tickets and host-restricted machine sessions',
					'AES-256-GCM encrypted secrets delivered through tmpfs',
					'Egress proxy blocks private address ranges; optional domain allowlists',
					'Workspace policies control concurrency, runtime, providers and repositories'
				]
			},
			{
				heading: 'Private teams',
				body: 'Dev Machines are disabled in workspaces that use private teams, and the restriction remains if those teams are later made public or deleted. Remove existing development machines, environments and development defaults before enabling team privacy.',
				list: [
					'Tear down machines and environments before enabling private teams',
					'The restriction is workspace-wide and persistent'
				]
			}
		]
	},

	'workspace-transfer': {
		slug: 'workspace-transfer',
		title: 'Workspace Transfer — Self-Hosting Kuayle',
		description:
			'Export a Kuayle workspace as a portable .kuayle.zip archive and import it into another instance, with ID remapping, asset copies and explicit secret exclusions.',
		heading: 'Workspace Transfer',
		intro:
			'Workspace owners and admins can export one workspace as a versioned `.kuayle.zip` archive and import it on another Kuayle instance. Import always creates a separate workspace and never overwrites an existing one. Transfer is not a substitute for operator backups.',
		sections: [
			{
				heading: 'Export',
				body: 'Download the archive from Settings → General → Workspace transfer. It contains a logical manifest, the workspace data and the uploaded asset bytes. Workspace export is disabled in workspaces that use private teams, and imports reject archives containing private teams.',
				list: [
					'Teams, statuses, labels, projects, cycles and issues with relationships and history',
					'Templates, views, favorites, shared links and workspace notifications',
					'Integration metadata, AI prompts and safe Dev Machine policy settings',
					'Uploaded files and images'
				]
			},
			{
				heading: 'Import',
				body: 'A signed-in user without a workspace can choose Import workspace during setup; an owner or admin can also start an import from the transfer settings. Database and asset IDs are regenerated, and references, including protected asset URLs, are remapped.',
				list: [
					'Users are matched to existing accounts by normalized email',
					'The importing user becomes the owner of the new workspace',
					'Other referenced users must register on the target instance first',
					'The preview lists missing emails without creating partial data'
				]
			},
			{
				heading: 'What is never exported',
				body: 'Credentials and runtime state stay on the source instance. Imported webhooks, shared links, GitHub repositories and automation, and Dev Machine policy are disabled or rotated where appropriate, so integrations must be reconfigured on the target.',
				list: [
					'Password hashes, passkeys, refresh tokens and personal preferences',
					'Webhook secrets, GitHub App credentials and access tokens, AI API keys',
					'Dev Machine credentials, active machines, volumes, networks and environment images',
					'Logs, sessions and runtime artifacts'
				]
			},
			{
				heading: 'Transfer is not a backup',
				body: 'The archive moves one logical workspace. Disaster recovery and whole-instance migration still require PostgreSQL backups, object-storage or upload-volume backups, deployment configuration and secrets, and any required Docker volumes.',
				list: [
					'Schedule PostgreSQL and uploads backups in Settings → Backups',
					'Store deployment secrets separately',
					'Test restores, not only exports'
				]
			}
		]
	}
};
