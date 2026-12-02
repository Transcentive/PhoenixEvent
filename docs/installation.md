# PhoenixEvent: installation on the droplet

First deployment notes, written with Phase 1 on October 11, 2026. **These
steps have not yet been run on the droplet.** They become the tested
installation guide of specification section 14 once they have been.

They follow specification 2A.3 and 2A.4: testing runs on the droplet that
already serves The Mighty Queue and tomsherlock.space, as a third service on
port 8082 with its own database in the PostgreSQL 16 already there. Nothing
here installs a package or changes what is already running.

## What the droplet ends up with

| Piece | Where |
| --- | --- |
| The API | `/srv/phoenixevent/app/backend/phoenixevent-server`, run by the `phoenixevent` systemd unit as the `phoenixevent` user, listening on `127.0.0.1:8082` |
| Its settings | `/srv/phoenixevent/app/backend/.env`, readable by the service user only |
| Migrations | `/srv/phoenixevent/app/backend/migrations/`, applied by the API each time it starts |
| The web client | `/srv/phoenixevent/app/frontend/dist/`, served by nginx |
| Stored files | `/srv/phoenixevent/data/files/` |
| The database | `phoenixevent`, owned by the role `phoenixevent`, in the existing PostgreSQL 16 |
| nginx | One site file per address in `/etc/nginx/sites-available/`, and two snippets in `/etc/nginx/snippets/` |
| Database dumps | `/root/pe-backups/pre-deploy-<date and time>/`, one before every deploy |

## Before the first deploy

### 1. DNS (the owner, at DigitalOcean)

Two A records on `tomsherlock.space`, both pointing to the droplet
(specification 4A.5, ruled December 1, 2026): `phoenixevent` and the wildcard
`*.phoenixevent`. The wildcard covers every organization's address, so a new
organization needs no record.

### 2. Provision the droplet (once)

From the Mac, copy the two files over, then run the script on the droplet:

```sh
scp scripts/setup-droplet-shared.sh deploy/phoenixevent.service root@droplet:/root/
ssh root@droplet 'cd /root && ./setup-droplet-shared.sh'
```

It adds the PostgreSQL role and database, the service user, the directories,
the environment file and the systemd unit. It is safe to run again.

### 3. Email (when the Rackspace account exists)

Edit `/srv/phoenixevent/app/backend/.env` on the droplet and fill in
`SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD` and `EMAIL_FROM`.
Until then the API writes each message to its log in place of sending it.

## Deploy

From the Mac, on a clean working tree:

```sh
./scripts/deploy.sh root@droplet
```

The script builds the API and the web client on the Mac, dumps the database on
the droplet, ships the build, restarts the service, installs the nginx
snippets, and finishes only when the health check on the droplet answers `ok`
with the build it just shipped.

## The wildcard certificate and the nginx site (once)

After the first deploy, so the snippets exist.

1. **A DigitalOcean API token (the owner).** In DigitalOcean, API, Generate
   New Token, with write access limited to Domains if offered. The owner puts
   it on the droplet himself, never in a conversation or the repository:

   ```sh
   read -s T && ssh droplet "umask 077; printf 'dns_digitalocean_token = %s\n' '$T' > /root/.secrets/certbot-digitalocean.ini" && unset T
   ```

   (`/root/.secrets` is created first, mode 700.)

2. **The plugin and the certificate.** On the droplet:

   ```sh
   apt-get install -y python3-certbot-dns-digitalocean
   certbot certonly --dns-digitalocean \
     --dns-digitalocean-credentials /root/.secrets/certbot-digitalocean.ini \
     --dns-digitalocean-propagation-seconds 60 \
     --cert-name phoenixevent.tomsherlock.space \
     -d phoenixevent.tomsherlock.space -d '*.phoenixevent.tomsherlock.space'
   ```

   certbot renews it on its own, by the same DNS check.

3. **The nginx site,** from `deploy/nginx/phoenixevent.conf`:

   ```sh
   cp phoenixevent.conf /etc/nginx/sites-available/phoenixevent.tomsherlock.space.conf
   ln -sf /etc/nginx/sites-available/phoenixevent.tomsherlock.space.conf /etc/nginx/sites-enabled/
   nginx -t && systemctl reload nginx
   ```

## Checking it

```sh
ssh root@droplet 'systemctl is-active phoenixevent; curl -s http://127.0.0.1:8082/api/v1/health'
curl -s https://lincolnpta.phoenixevent.tomsherlock.space/api/v1/health
```

Both health checks answer `{"build":"…","database":"ok","status":"ok"}`.

## Going back

- **The code:** check out the earlier commit on the Mac and deploy it.
- **The database:** each deploy's dump is in `/root/pe-backups/`. Restoring one
  replaces the database's contents, so it is done only on the owner's word:
  `sudo -u postgres pg_restore --clean --if-exists -d phoenixevent <file>`.
