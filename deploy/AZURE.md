# Deploying on an Azure for Students virtual machine

## 1. Create the VM (Azure portal, "Virtual machines" > "Create")

| Setting | Value |
|---|---|
| Image | Ubuntu Server 24.04 LTS |
| Size | B1s (or the smallest size marked as eligible for free services) |
| Authentication | SSH public key; download the key when offered |
| Inbound ports | HTTP (80), HTTPS (443), SSH (22) |

Check the estimated monthly price on the review page before creating.

After creation:

- Under the VM's public IP, set a **DNS name label**. The full name looks like `name.region.cloudapp.azure.com`.
- Under **Networking**, limit the SSH rule's source to **My IP address**.
- Under **Cost Management**, add a budget alert.

## 2. Install and start (on the VM)

Use the VM's **Connect** page to open a terminal, then:

```bash
git clone -b azure-deploy https://github.com/saketsanjaytiwari/devsecops-eservice-.git
cd devsecops-eservice-
sudo bash deploy/setup.sh name.region.cloudapp.azure.com
```

Save the password that the script prints. Then open `https://name.region.cloudapp.azure.com`.

## 3. Check

| Check | Expected |
|---|---|
| `/health` | `{"status":"ok"}` without a login |
| `/` | Login prompt, then the upload page |
| `curl -i https://<name>/upload-status?uploadId=abcdefgh` | `401 Unauthorized` |
| Upload and download a file | Downloaded file matches the original |

Logs: `sudo docker compose -f deploy/docker-compose.yml logs -f`

## 4. Cost

Use **Stop** in the portal when not testing and confirm the state is **Stopped (deallocated)**.
Disks and a static public IP can still cost a little while the VM is stopped.

## Limits of this deployment

One VM, one shared login, files on the VM's disk, rate limiting on API requests only (not on login attempts), malware scanning or backups.
