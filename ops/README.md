# Giveaway production release contract

The public CI runs Go race tests, vet, a build, and offline deployment tests. It has no production credentials. `auto-deploy.yml` can run only after an exact successful **main push** CI attempt. It independently rechecks every job and current main before submitting; OVH repeats that check against GitHub.

The `giveaway-auto-production` environment permits main only. Its only SSH secret belongs to a **Giveaway-only forced-command account**, with a pinned OVH host key and no shell/forwarding access over SSH. GitHub OIDC binds the repository ID, owner, visibility, exact workflow, commit, environment, first release attempt, package checksum and CI run. Both `GIVEAWAY_AUTO_DEPLOY_MODE=deploy` and the root-owned `/etc/giveaway-auto-deploy-enabled` marker must admit deployment. Missing configuration fails closed. Mode `check` verifies identity without uploading or deploying.

Install reviewed helpers as root in `/usr/local/libexec` (no group/other write). Do not automatically promote receiver changes from the app package: operational helper changes need a separate administrative review. The package contains only the Linux amd64 executable and `release.json`; credentials, SQLite, uploads and source files are excluded.

## SQLite and writers

`/etc/giveaway/production.env` is root-readable only. Configure `GIVEAWAY_WRITER_LOCK=/srv/giveaway-production/shared/publication.lock`; pre-create that single-link regular file as giveaway:giveaway 0600. Never replace it. Every HTTP route that can initialize a database-backed session acquires a shared lock around the entire middleware stack, including the session save. Only bare health, embedded CSS and release-identity GET/HEAD routes bypass it. Missing/unsafe locks and maintenance holds return 503. The receiver validates the loaded service, running executable hash and lock configuration and holds the same exclusive lock across backup, migrations, switching and failure recovery. This also briefly pauses signed-in requests during release; the health endpoint stays available.

SQLite stays at `shared/database.sqlite`. No seed command or database restore is part of deployment. Fresh backup failure stops before migration. A schema change uses maintenance and drains existing gateway requests before stopping the backend. A failed migration leaves maintenance in place and requires operator review; it never restores a database automatically. Existing recorded/in-flight/failed deployments are never replayed.

The first installation must explicitly commission a writer-aware release while the legacy web service is drained and stopped. Never grant a legacy binary a writer-protocol claim or disable the receiver's coordination check to bootstrap it.

## Offsite backups

`giveaway-backup.py` uses SQLite's backup API as the database owner, validates integrity and foreign keys, encrypts with AES-256-GCM, writes a unique object to the **private** `ditrois-giveaway-backups` bucket, downloads it, decrypts into an isolated restore-check directory, and verifies bytes, integrity and counts. Only then is `backups/latest.json` replaced. Each release requires a receipt newer than its backup-service start. The encryption key and bucket-scoped R2 credentials live in `/etc/giveaway/backup.json` (root 0600), never GitHub. Preserve a separate protected copy of the recovery key. Dependencies: Ubuntu `python3-boto3`, `python3-cryptography`. The backup service permits IPv4 and Unix sockets only so R2 traffic uses the OVH IPv4 address admitted by the bucket credential.

Install the backup service/timer and release-retention service from this directory. Backup retention is deliberately separate: these helpers never delete database snapshots or offsite backups.

## Traffic and retention

The receiver changes only Giveaway's two upstream directives in `/srv/property-preview/giveaway-production.conf`. It verifies warm port 18133, exact compiled commit/protocol, and embedded CSS bytes before graceful nginx switching, draining, and moving canonical port 18093. Team access controls, HTTPS, other virtual hosts and shared storage remain unchanged. Schema migrations and coordinated writer pauses mean this is not a zero-downtime guarantee.

Successful activation triggers retention under the activation lock. Keep current plus the two newest successful verified releases; protect unknown, unsuccessful, active and draining releases. Only verified old release code and successful upload packages are removed. Symlink-safe deletion never traverses shared storage. If fewer than three successful releases exist, all are kept.

Read-only inspection:

```sh
sudo /usr/local/libexec/giveaway-deploy.py 'status COMMIT'
sudo /usr/local/libexec/giveaway-release-retention.py
systemctl status giveaway.service giveaway-backup.timer
```

Check the actual running `/proc/PID/exe` checksum against the release manifest as well as the receipt. Test external `/up`, gated login, each member's catalogue/settings, and GumChord after rollout. Never mark real tasks complete during verification.
