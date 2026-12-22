# Terraform provider for Vozora

Manages a Vozora account from Terraform or OpenTofu: servers, SSH keys, firewalls, private networks,
volumes, DNS and object storage. It is a client of the [Vozora API](https://www.vozora.io/docs/api);
every resource is one or two of that API's endpoints.

Not yet published to the Terraform Registry. Until it is, build it and point Terraform at the binary
(see "Building and trying it").

## Using it

Make an API key in the Vozora console under **Settings → API keys**, with the permissions for what
you will manage, and give it to the provider in the environment, so it is never in a file:

```sh
export VOZORA_API_KEY="voz_..."
```

```hcl
terraform {
  required_providers {
    vozora = { source = "vozora-io/vozora" }
  }
}

provider "vozora" {}

resource "vozora_ssh_key" "laptop" {
  name       = "laptop"
  public_key = file("~/.ssh/id_ed25519.pub")
}

resource "vozora_firewall" "web" {
  name = "web"
}

resource "vozora_firewall_rule" "https" {
  firewall = vozora_firewall.web.name
  protocol = "tcp"
  ports    = "443"
  cidr     = "0.0.0.0/0"
}

resource "vozora_server" "web" {
  name                     = "web1"
  plan                     = "nano-g2"
  image                    = "ubuntu-24.04"
  ssh_key                  = vozora_ssh_key.laptop.name
  firewalls                = [vozora_firewall.web.name]
  waive_cancellation_right = true
}

output "address" {
  value = vozora_server.web.ipv4
}

output "ssh" {
  value = "ssh ${vozora_server.web.login_user}@${vozora_server.web.ipv4}"
}
```

Everything is paid from the account's prepaid credit. Terraform cannot add credit or buy a monthly
server: those need a card payment in the console. Anything paid from credit (a server, a volume, a
network, a bucket) needs credit for 24 hours of everything the account holds, the new one included,
before it can be created.

`waive_cancellation_right = true` is required on a server. An hourly server starts at once, so, as in
the console, you give up the 14-day right to cancel it for a refund. You can destroy it at any time
and stop paying.

## Resources

| Resource | What it is | Changes without replacing |
| --- | --- | --- |
| `vozora_ssh_key` | A saved SSH public key | none |
| `vozora_firewall` | A named set of inbound rules | none |
| `vozora_firewall_rule` | One rule in a firewall (`firewall = "default"` for the account's own) | none |
| `vozora_server` | An hourly server | `plan` (larger only) and `firewalls`, each by stopping and starting it; `daily_backups` |
| `vozora_volume` | An extra disk: empty (`size_gb`), or a snapshot's contents (`snapshot_id`), optionally restored onto a server (`server_id`) | none |
| `vozora_volume_attachment` | A volume on a server | none |
| `vozora_network` | A private network | none |
| `vozora_network_attachment` | A server on a private network | none |
| `vozora_dns_zone` | A domain on Vozora DNS | none |
| `vozora_dns_record` | Every value of one name and type | `ttl`, `values` |
| `vozora_bucket` | An S3 bucket | `limit_gb`, `versioning`, `public` |

Data sources: `vozora_plans`, `vozora_images`, `vozora_storage_key` (the S3 endpoint and key; the
secret ends up in Terraform's state).

Not covered, because they are actions and not things to describe: taking backups and snapshots,
restoring a server from its backup, reinstalling a server, reverse DNS, and replacing the S3 key. Use
the console or the API. (A new volume from a snapshot is a `vozora_volume` with `snapshot_id`.)

Things to know:

- Write names in lowercase, and DNS values as the API returns them (host names in MX, CNAME, NS and
  SRV values end with a dot: `"10 mail.example.net."`), or every plan shows a change.
- A server's `image` and `ssh_key` are not read back, so changing them outside Terraform (a
  reinstall) is not noticed.
- Destroying a `vozora_bucket` deletes every object in it.
- A server's `network_limited_mbps` is read-only: it is set only when Vozora lowers that server's network
  limit under the Acceptable Use Policy (every server is otherwise limited to 200 Mbps each way). While it
  is set, the server cannot be resized.
- A suspended account gets `403 account_suspended` for anything that creates, starts or changes: see the
  email Vozora sent, or write to support@vozora.io.
- Object storage has a £5 standing charge, taken from credit and covering 30 days however many buckets
  the account has. Creating a `vozora_bucket` when it is not paid takes it, so an apply that creates
  the first bucket can spend £5; destroying and recreating buckets within the 30 days takes nothing.
- A backup (`daily_backups`) of a running server, and a snapshot of a volume attached to one, is
  crash-consistent, like pulling the power cord: files synced before it are intact, and a database
  mid-transaction recovers as after a power cut. For a clean copy, stop the server first, or for a
  database use its own dump. A `vozora_volume` made from such a snapshot holds that copy.
- To use a snapshot's contents on a server, restore it onto that server rather than attaching it
  afterwards. Vozora's disks are local to the machine a server runs on, and a volume that holds data
  stays where it was made:

  ```hcl
  resource "vozora_volume" "restored" {
    name        = "restored"
    snapshot_id = "…"
    server_id   = vozora_server.web.id # made attached here; no vozora_volume_attachment for it
  }
  ```
- Where object storage is not available yet, creating or reading a `vozora_bucket` fails with the
  API's message, "Object storage is not available yet."

## Building and trying it

```sh
go build -o terraform-provider-vozora .
cat > ~/.terraformrc <<'RC'
provider_installation {
  dev_overrides { "vozora-io/vozora" = "/path/to/this/directory" }
  direct {}
}
RC
```

With `dev_overrides`, skip `terraform init` and run `terraform plan` directly. Set `VOZORA_ENDPOINT`
to use an API other than `https://www.vozora.io`.

## Changing it

`docs/` is generated. After changing a resource, run this with `terraform` on the path:

```sh
go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@latest generate --provider-name vozora --rendered-provider-name Vozora
```
