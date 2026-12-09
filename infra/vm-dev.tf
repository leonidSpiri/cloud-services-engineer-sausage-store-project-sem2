resource "yandex_compute_instance" "vm_dev" {
  name        = "vm-dev"
  platform_id = "standard-v3"

  resources {
    cores         = 2
    memory        = 2
    core_fraction = 20
  }

  boot_disk {
    initialize_params {
      image_id = data.yandex_compute_image.ubuntu.id
      type     = "network-hdd"
      size     = 10
    }
  }

  network_interface {
    subnet_id          = yandex_vpc_subnet.sausage_store.id
    security_group_ids = [yandex_vpc_security_group.dev.id]
    nat                = true
  }

  labels = {
    project     = "sausage-store"
    environment = "dev"
  }

  metadata = local.ssh_metadata

  lifecycle {
    ignore_changes = [boot_disk[0].initialize_params[0].image_id]
  }
}
