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

variable "route53_zone_name" {
  description = "Zona hospedada de Route 53 (solo cuando enable_custom_domain = true)"
  type        = string
  default     = ""
}

variable "alb_certificate_arn" {
  description = "Certificado ACM regional opcional para HTTPS entre CloudFront y ALB"
  type        = string
  default     = ""
}

variable "restrict_to_cloudfront_prefix_list" {
  type    = bool
  default = true
}

variable "alb_enable_deletion_protection" {
  type    = bool
  default = false
}

variable "api_container_port" {
  type    = number
  default = 8080
}

variable "api_image_tag" {
  type    = string
  default = "latest"
}

variable "ecs_task_cpu" {
  type    = number
  default = 256
}

variable "ecs_task_memory" {
  type    = number
  default = 512
}

variable "ecs_desired_count" {
  type    = number
  default = 1
}

variable "ecs_min_capacity" {
  type    = number
  default = 1
}

variable "ecs_max_capacity" {
  type    = number
  default = 4
}

variable "ecs_enable_container_insights" {
  type    = bool
  default = false
}

variable "ecs_enable_execute_command" {
  type    = bool
  default = true
}

variable "ecs_enable_request_count_scaling" {
  type    = bool
  default = true
}

variable "ecs_log_retention_days" {
  type    = number
  default = 7
}

variable "cloudfront_price_class" {
  type    = string
  default = "PriceClass_100"
}

variable "db_sslmode" {
  type    = string
  default = "require"
}

variable "velocity_window_minutes" {
  type    = number
  default = 5
}

variable "velocity_max_tx" {
  type    = number
  default = 5
}

variable "outbox_webhook_url" {
  type    = string
  default = ""
}

variable "outbox_poll_interval" {
  type    = string
  default = "5s"
}

variable "outbox_batch_size" {
  type    = number
  default = 50
}

variable "outbox_base_backoff" {
  type    = string
  default = "2s"
}

variable "outbox_max_backoff" {
  type    = string
  default = "60s"
}

variable "outbox_circuit_open_delay" {
  type    = string
  default = "30s"
}

variable "outbox_publish_timeout" {
  type    = string
  default = "5s"
}

variable "outbox_cb_failure_threshold" {
  type    = number
  default = 5
}

variable "outbox_cb_reset_timeout" {
  type    = string
  default = "30s"
}

variable "enable_observability_dashboard" {
  type    = bool
  default = true
}

variable "enable_observability_alarms" {
  type    = bool
  default = true
}

variable "enable_extended_alarms" {
  description = "false en staging (6 alarmas core); true en production (10 alarmas)"
  type        = bool
  default     = false
}

variable "enable_log_metric_filters" {
  type    = bool
  default = true
}

variable "alert_email" {
  description = "Email opcional para alertas de CloudWatch via SNS"
  type        = string
  default     = ""
}

variable "rds_connections_alarm_threshold" {
  type    = number
  default = 60
}

variable "enable_cicd" {
  type    = bool
  default = false
}

variable "cicd_instance_type" {
  type    = string
  default = "t3.medium"
}

variable "cicd_ami_architecture" {
  type    = string
  default = "x86_64"
}

variable "cicd_root_volume_size_gb" {
  type    = number
  default = 40
}

variable "cicd_enable_sonarqube" {
  type    = bool
  default = true
}

variable "cicd_enable_webhook_proxy" {
  type    = bool
  default = true
}

variable "cicd_enable_rds_migrations_access" {
  type    = bool
  default = false
}

variable "cicd_jenkins_image" {
  description = "Imagen Docker de Jenkins con su tag"
  type        = string
  default     = "jenkins/jenkins:lts-jdk21"
}

variable "enable_sqs" {
  description = "Habilita la cola SQS principal y su DLQ para el Outbox Worker"
  type        = bool
  default     = true
}

variable "sqs_fifo_queue" {
  description = "false = Standard (throughput libre para k6); true = FIFO (orden por TenantID y deduplicacion por EventID)"
  type        = bool
  default     = false
}

variable "sqs_message_retention_seconds" {
  description = "Retencion de mensajes en la cola principal en segundos (345600 = 4 dias, 1209600 = 14 dias)"
  type        = number
  default     = 345600
}

variable "outbox_publisher" {
  description = "Modo del publisher del Outbox: sqs, webhook, log o vacio para autodetectar"
  type        = string
  default     = "sqs"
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
