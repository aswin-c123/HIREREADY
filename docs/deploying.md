# Deploying to production

Everything runs on one Linux server with Docker: Caddy (HTTPS) → web → API → Postgres, plus the
code runner, which starts sandbox containers on the server's Docker. Only ports 80 and 443 are open
to the internet.

Without a domain, the site lives at `https://<ip-with-dashes>.sslip.io`, for example
`https://152-67-10-20.sslip.io`. sslip.io maps that name to the IP, and Caddy gets a real
certificate for it.

## 1. Create the server (Oracle Cloud free tier)

1. Sign up at cloud.oracle.com. Pick a home region close to your users: it cannot be changed later,
   and free servers only exist there.
2. Compute → Instances → Create instance:
   - Image: **Canonical Ubuntu 24.04**
   - Shape: **Ampere (VM.Standard.A1.Flex)**, 2 OCPU and 12 GB memory is plenty (up to 4 / 24 is free)
   - Networking: keep the defaults and make sure **Assign a public IPv4 address** is on
   - SSH keys: **Generate a key pair for me** and download the private key
     (or paste your own public key)
3. If creation fails with "Out of capacity", try another availability domain, or try again later.
4. Open the ports in Oracle's firewall: instance page → the subnet → its **Default Security List** →
   Add Ingress Rules:
   - Source CIDR `0.0.0.0/0`, TCP, destination port `80`
   - Source CIDR `0.0.0.0/0`, TCP, destination port `443`
5. Note the instance's **public IP**. The login user is `ubuntu`.

## 2. Deploy

From Git Bash on your PC, in the repo:

```bash
export HR_SSH_KEY=~/Downloads/ssh-key-2026-12-06.key   # the private key you downloaded
chmod 600 "$HR_SSH_KEY"
deploy/deploy.sh ubuntu@<public-ip>
```

The first run installs Docker, opens ports 80/443 in the server's own firewall, generates the
secrets in `~/hireready/.env` on the server, builds everything, and imports the DSA, Aptitude and Core CS content. Expect
15 to 25 minutes. Later deploys take a few minutes.

It deploys the last commit, not uncommitted changes.

## Later deploys

```bash
deploy/deploy.sh ubuntu@<public-ip>          # code changes
deploy/deploy.sh ubuntu@<public-ip> --seed   # also re-import content after editing content/dsa
```

Aptitude and Core CS content are re-imported on every deploy (`seed-aptitude`, once per folder), so editing `content/aptitude` or `content/corecs` needs no flag.
Re-importing content keeps every user's submissions and progress.

## On the server

```bash
cd ~/hireready/app
c() { docker compose -f deploy/docker-compose.prod.yml --env-file ../.env "$@"; }
c ps                 # what is running
c logs -f api        # follow a service's logs (api, web, runner, caddy, postgres, backup)
c restart web
ls ~/hireready/backups   # nightly database dumps, last 14 days
```

Restore a backup (replaces all data with the backup's):

```bash
c stop web api
gunzip -c ~/hireready/backups/hireready-2026-12-06.sql.gz | c exec -T postgres psql -v ON_ERROR_STOP=1 -q -U hireready -d hireready
c start api web
```

## Moving to a real domain later

Point the domain's A record at the server IP, set `SITE_ADDRESS=your.domain` in `~/hireready/.env`
on the server, and run `deploy/deploy.sh` again.

## Limits worth knowing

- Run and Submit share a budget of 15 per minute per user.
- The runner executes 3 solutions at a time (`RUNNER_WORKERS` in `.env`). Up to 24 more wait their turn (`RUNNER_QUEUE`); beyond
  that the API answers 503 "runner_busy" at once and the page asks the student to try again in a few seconds. Measured speed on
  a laptop: about 2 solutions a second with 2 workers (`docs/performance.md`).
- Oracle may stop an Always Free instance it considers idle. Idle means that over 7 days its
  95th-percentile CPU, network and (on Ampere) memory use all stay under 20%. A site used by a few
  people easily looks idle. A stopped instance can be started again from the console, and its disk
  and data are kept. Oracle words this rule as applying to Always Free (not upgraded) accounts.
  Upgrading to Pay As You Go keeps the free resources free; check Oracle's current terms first.
