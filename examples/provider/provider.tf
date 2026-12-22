terraform {
  required_providers {
    vozora = { source = "vozora-io/vozora", version = "~> 0.1" }
  }
}

# The key comes from VOZORA_API_KEY in the environment, so it is never in a file
provider "vozora" {}

resource "vozora_ssh_key" "laptop" {
  name       = "laptop"
  public_key = file("~/.ssh/id_ed25519.pub")
}
