# Deploy

humi runs as a systemd service on a Linux server (amd64 or arm64) behind nginx,
which terminates TLS. The service listens on `127.0.0.1:9820` and trusts the
client address in `X-Real-IP` only from loopback (or `listen.trusted_proxies`).

Examples below use `humi.example.com`; replace it with your own domain in
`deploy/humi.nginx`, `deploy/config.yml` and the node's `secrets.h`.

## Files

- `deploy/config.yml` — example production config, installed as
  `/opt/humi/config.yml` on the first install only
- `deploy/humi.service` — systemd unit, runs as the `humi` user
- `deploy/humi.nginx` — nginx site: http→https redirect, TLS, proxy to the
  service, an nginx-level rate limit on ingest
- `deploy/install.sh` — installs or upgrades from an unpacked bundle
- `deploy/receive.sh` — forced command for the CI deploy key (see below)

## Manual install

```sh
make bundle                                   # bin/humi-bundle.tgz, amd64 + arm64
scp bin/humi-bundle.tgz root@<server>:/tmp/
# on the server:
cd /tmp && tar xzf humi-bundle.tgz && cd bundle && sudo sh install.sh
```

`install.sh` puts binaries in `/opt/humi/bin`, the UI in `/opt/humi/web`, logs
in `/var/log/humi`, and restarts the service. It upgrades in place and never
touches an existing `config.yml` or database. To seed a new server with an
existing database, copy `humi.db` into the unpacked `bundle/` directory before
running `install.sh`.

First install only:

1. Edit `/opt/humi/config.yml`: `web.base_url` is the public origin, used for
   invite links. Keep the file `chmod 600`; it will hold the Telegram key.
2. Get a certificate: `certbot certonly --nginx -d <domain>`.
3. Copy `humi.nginx` to `/etc/nginx/sites-available/humi`, set the domain,
   symlink it into `sites-enabled`, `nginx -t && nginx -s reload`.
4. Create the first admin and open the printed link:

```sh
sudo -u humi /opt/humi/bin/userctl -conf /opt/humi/config.yml -invite admin
sudo -u humi /opt/humi/bin/userctl -conf /opt/humi/config.yml -reset <username>   # locked out
```

Nodes are then added from Settings in the dashboard, or with
`/opt/humi/bin/nodectl` on the server.

## Deploy from GitHub Actions

`.github/workflows/deploy.yml` tests every push to `main` (firmware and docs
excepted), builds the bundle and pipes it over ssh to `deploy/receive.sh` on the
server. That script backs up the database (last 5 in `/var/backups/humi`), runs
`install.sh` and fails the run unless `/api/v1/health` answers.

The deploy key can do nothing but that: its `authorized_keys` line has a forced
command. If the restriction is missing, the workflow refuses to send the bundle.

One-time setup:

```sh
# 1. a key only CI uses
ssh-keygen -t ed25519 -N '' -C humi-deploy -f humi-deploy

# 2. on the server, after one manual install of this version (it installs
#    /usr/local/sbin/humi-receive), append to /root/.ssh/authorized_keys:
command="/usr/local/sbin/humi-receive",restrict ssh-ed25519 AAAA... humi-deploy

# 3. the host key, checked against the server's own fingerprint
ssh-keyscan -t ed25519 <server>
```

On GitHub, Settings → Environments → `production`:

| Kind | Name | Value |
|---|---|---|
| secret | `DEPLOY_SSH_KEY` | contents of `humi-deploy` |
| secret | `DEPLOY_KNOWN_HOSTS` | the `ssh-keyscan` line |
| variable | `DEPLOY_HOST` | the server's hostname |
| variable | `DEPLOY_PORT` | optional, 22 by default |

Until `DEPLOY_HOST` exists the deploy job is skipped, not failed. Delete the
local private key once it is stored.

## After a deploy

```sh
curl https://<domain>/api/v1/health
journalctl -u humi -n 50 --no-pager
```
