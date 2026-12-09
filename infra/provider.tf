terraform {
  required_version = "~> 1.13.0"

  required_providers {
    yandex = {
      source  = "yandex-cloud/yandex"
      version = "0.244.0"
    }
  }

  backend "http" {}
}

provider "yandex" {
  zone = var.zone
}

data "yandex_compute_image" "ubuntu" {
  family = "ubuntu-2404-lts"
}

locals {
  ssh_metadata = {
    ssh-keys           = "ubuntu:${trimspace(var.ssh_public_key)}"
    serial-port-enable = "0"
  }
  prod_security_group_name = "sausage-store-prod"
}
