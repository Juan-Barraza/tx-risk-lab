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


variable "db_name" {
  description = "Nombre de la base de datos PostgreSQL"
  type        = string
  default     = "tx_risk_db"
}

variable "db_username" {
  description = "Usuario maestro de RDS PostgreSQL"
  type        = string
  default     = "risk_admin"
}

variable "db_instance_class" {
  type    = string
  default = "db.t4g.micro"
}

variable "db_multi_az" {
  description = "Activar Multi-AZ en RDS"
  type        = bool
  default     = false
}

variable "redis_node_type" {
  type    = string
  default = "cache.t4g.micro"
}

variable "redis_num_cache_clusters" {
  description = "1 nodo para lab; 2 nodos para Multi-AZ con failover automático"
  type        = number
  default     = 1
}

variable "enable_redis_tls" {
  description = "Activar cifrado en tránsito + auth_token en ElastiCache"
  type        = bool
  default     = false
}

variable "rate_limit_requests" {
  type    = number
  default = 60
}

variable "rate_limit_window" {
  type    = string
  default = "1m"
}

variable "rate_limit_fail_open" {
  type    = bool
  default = true
}

variable "velocity_failure_policy" {
  type    = string
  default = "degrade_review"
}



// extra variables
variable "secret_recovery_window_days" {
  description = "Días de recuperación al borrar secretos (0 en lab, 7-30 en prod)"
  type        = number
  default     = 7
}

variable "db_backup_retention_period" {
  description = "Días de retención de backups automáticos en RDS"
  type        = number
  default     = 7
}

variable "db_skip_final_snapshot" {
  description = "Omitir snapshot final al destruir RDS"
  type        = bool
  default     = false
}

variable "db_deletion_protection" {
  description = "Bloquear borrado accidental de RDS"
  type        = bool
  default     = true
}