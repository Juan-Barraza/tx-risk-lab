variable "aws_region" {
  description = "Región principal de AWS"
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Nombre base del proyecto para nombrar recursos"
  type        = string
  default     = "tx-risk-lab"
}

variable "environment" {
  description = "Entorno de despliegue (staging, prod)"
  type        = string
  default     = "prod"
}


variable "bucket_name" {
  description = "Nombre del bucket donde estara el state"
  type        = string
}

variable "key_backend" {
  description = "Key de backend"
  type        = string
}

variable "vpc_cidr" {
  description = "Bloque CIDR de la VPC"
  type        = string
  default     = "10.0.0.0/16"
}

variable "single_nat_gateway" {
  description = "false = 2 NAT Gateways (alta disponibilidad real en 2 AZs); true = 1 NAT para ahorrar costos en dev"
  type        = bool
  default     = false
}

variable "enable_custom_domain" {
  description = "Activar Route 53 + ACM cuando tengas dominio propio"
  type        = bool
  default     = false
}

variable "domain_name" {
  description = "Dominio personalizado opcional (ej. api.tudominio.com)"
  type        = string
  default     = ""
}
