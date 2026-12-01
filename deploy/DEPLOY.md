# Deploying JobRadar (free tier)

One Oracle Cloud Always Free VM runs the whole stack. Cloudflare (free plan) puts two sites in front of it:

| Address | Serves | Who can open it |
|---|---|---|
| `jobradar.agnivesh.dev` | the `public` service: job postings only, read-only | anyone, no login |
| `jobradar-admin.agnivesh.dev` | the `api` service: the full app (settings, resume, tracker, companies, live) | only your email, through Cloudflare Access |

The VM opens **no inbound port** except SSH. Cloudflare Tunnel (`cloudflared`) connects out from the VM, so neither site can be reached by IP.

Why `jobradar-admin.agnivesh.dev` and not `admin.jobradar.agnivesh.dev`: Cloudflare's free certificate covers one level of subdomain (`*.agnivesh.dev`) only.

---

## 1. Oracle Cloud VM

1. Sign up at cloud.oracle.com. The **home region** cannot be changed later: pick Hyderabad (ap-hyderabad-1) or Mumbai (ap-mumbai-1).
2. Compute → Instances → Create:
   - Image: Canonical Ubuntu 24.04
   - Shape: **VM.Standard.A1.Flex** (Ampere, Always Free), **4 OCPU, 24 GB**
   - Boot volume: 100 GB (the Always Free total is 200 GB)
   - Add your SSH public key
3. "Out of capacity" is common for A1 in Indian regions. Retry at another time, or upgrade the account to Pay As You Go: Always Free resources stay free, and it also stops Oracle reclaiming an instance it sees as idle.
4. The security list can stay as created (SSH, port 22, only). Do not open 8080, 8081, 5432 or 4222.

## 2. Docker and the code

```bash
ssh ubuntu@<vm-ip>
sudo apt-get update && sudo apt-get install -y git
curl -fsSL https://get.docker.com | sudo sh      # Docker's official install script
sudo usermod -aG docker ubuntu && exit           # log in again so the group applies
ssh ubuntu@<vm-ip>
git clone https://github.com/agnivesh13/JobRadar.git && cd JobRadar
cp deploy/.env.example deploy/.env && nano deploy/.env    # set CRAWLER_CONTACT; keep the rest as on your PC
```

## 3. Cloudflare Tunnel

The domain must use Cloudflare's nameservers (free plan).

1. Cloudflare dashboard → Zero Trust → Networks → Tunnels → Create a tunnel → Cloudflared → name it `jobradar`.
2. Copy the token from the install command (the long string after `--token`). On the VM, put it in the repo-root `.env` (ignored by git):
   ```bash
   echo 'TUNNEL_TOKEN=<token>' > ~/JobRadar/.env && chmod 600 ~/JobRadar/.env
   ```
3. In the tunnel, add two public hostnames:
   - `jobradar.agnivesh.dev` → service `HTTP`, URL `public:8080`
   - `jobradar-admin.agnivesh.dev` → service `HTTP`, URL `api:8080`

## 4. Lock the admin site (do this before step 6)

Zero Trust → Access → Applications → Add an application → Self-hosted:
- Domain: `jobradar-admin.agnivesh.dev`
- Policy: action **Allow**, include **Emails** → your email address only
- Login method: One-time PIN (the default)

Open `https://jobradar-admin.agnivesh.dev` in a private window afterwards: it must ask for an email code before showing anything.

## 5. Move your database

On your PC (the local stack running):
```bash
docker compose exec -T postgres pg_dump -U jobradar -Fc jobradar > jobradar.dump
scp jobradar.dump ubuntu@<vm-ip>:~
```
On the VM:
```bash
cd ~/JobRadar && bash scripts/restore.sh ~/jobradar.dump && rm ~/jobradar.dump
```
Delete `jobradar.dump` on your PC too: it holds your resume.

Then **stop the local crawler** (`docker compose stop` on the PC). Two copies crawling the same sites would break the one-request-per-second-per-domain rule.

## 6. Start

```bash
bash scripts/deploy.sh
```
Check `https://jobradar.agnivesh.dev` (job list, no Settings) and `https://jobradar-admin.agnivesh.dev` (asks for the email code first).

## 7. Deploy on every push (optional)

On your PC, make a key used only for deploys and allow it on the VM:
```bash
ssh-keygen -t ed25519 -f jobradar_deploy -N "" -C "github deploy"
ssh-copy-id -i jobradar_deploy.pub ubuntu@<vm-ip>
ssh-keyscan <vm-ip>          # output = DEPLOY_KNOWN_HOSTS
```
GitHub → the repo → Settings → Secrets and variables → Actions:
- Variables: `DEPLOY_HOST` = VM IP, `DEPLOY_USER` = `ubuntu`
- Secrets: `DEPLOY_SSH_KEY` = contents of `jobradar_deploy`, `DEPLOY_KNOWN_HOSTS` = the `ssh-keyscan` output

From then on, each push to `main` runs the tests and then `scripts/deploy.sh` on the VM. Pull requests (including from forks) only run the tests and never see the secrets.

## 8. Backups

```bash
crontab -e
30 2 * * * /home/ubuntu/JobRadar/scripts/backup.sh >> /home/ubuntu/jobradar-backups/backup.log 2>&1
```
Keeps 7 daily dumps in `~/jobradar-backups` (owner-only). To recover: `bash scripts/restore.sh <file>`.

## Notes

- From a datacenter IP, a few sites may block the crawler where they allowed a home connection. They become `manual` as usual.
- The repository is public. `.env` files and dumps are ignored by git; keep it that way.
- Before sharing the link widely, check with the placement cell that a student-run listing is fine to circulate.
