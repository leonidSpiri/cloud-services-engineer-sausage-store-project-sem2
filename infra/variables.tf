variable "zone" {
  description = "Зона размещения подсети и виртуальных машин."
  type        = string
}

variable "subnet_cidr" {
  description = "Диапазон адресов подсети Sausage Store."
  type        = string

  validation {
    condition     = can(cidrnetmask(var.subnet_cidr))
    error_message = "Укажи подсеть в формате IPv4 CIDR."
  }
}

variable "ssh_public_key" {
  description = "Публичный SSH-ключ пользователя ubuntu. Передаётся через TF_VAR_ssh_public_key."
  type        = string

  validation {
    condition     = can(regex("^(ssh-(ed25519|rsa)|ecdsa-sha2-nistp(256|384|521)) +[A-Za-z0-9+/=]+( +[^\n\r]+)?$", trimspace(var.ssh_public_key)))
    error_message = "Укажи публичный SSH-ключ OpenSSH одной строкой."
  }
}

variable "ssh_ingress_cidrs" {
  description = "IPv4-диапазоны, из которых разрешён SSH, включая адрес учебного раннера."
  type        = list(string)
  default     = ["0.0.0.0/0"]

  validation {
    condition     = length(var.ssh_ingress_cidrs) > 0 && alltrue([for cidr in var.ssh_ingress_cidrs : can(cidrnetmask(cidr))])
    error_message = "Укажи хотя бы один IPv4-диапазон в формате CIDR."
  }
}

variable "vault_ingress_cidrs" {
  description = "IPv4-диапазоны, из которых доступен Vault на vm-dev."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for cidr in var.vault_ingress_cidrs : can(cidrnetmask(cidr))])
    error_message = "Укажи диапазоны доступа к Vault в формате IPv4 CIDR."
  }
}
