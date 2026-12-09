resource "yandex_vpc_network" "sausage_store" {
  name = "sausage-store"
}

resource "yandex_vpc_subnet" "sausage_store" {
  name           = "sausage-store-${var.zone}"
  zone           = var.zone
  network_id     = yandex_vpc_network.sausage_store.id
  v4_cidr_blocks = [var.subnet_cidr]
}

resource "yandex_vpc_security_group" "dev" {
  name       = "sausage-store-dev"
  network_id = yandex_vpc_network.sausage_store.id

  ingress {
    protocol       = "TCP"
    port           = 22
    v4_cidr_blocks = var.ssh_ingress_cidrs
  }

  dynamic "ingress" {
    for_each = length(var.vault_ingress_cidrs) > 0 ? [var.vault_ingress_cidrs] : []

    content {
      protocol       = "TCP"
      port           = 8200
      v4_cidr_blocks = ingress.value
    }
  }

  egress {
    protocol       = "ANY"
    v4_cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "yandex_vpc_security_group" "prod" {
  name       = local.prod_security_group_name
  network_id = yandex_vpc_network.sausage_store.id

  ingress {
    protocol       = "TCP"
    port           = 22
    v4_cidr_blocks = var.ssh_ingress_cidrs
  }

  ingress {
    protocol       = "TCP"
    port           = 8200
    v4_cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    protocol       = "ANY"
    v4_cidr_blocks = ["0.0.0.0/0"]
  }
}
