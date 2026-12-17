variable "name_prefix" {
  type = string
}

variable "alb_arn_suffix" {
  type = string
}

variable "target_group_arn_suffix" {
  type = string
}

variable "ecs_cluster_name" {
  type = string
}

variable "ecs_service_name" {
  type = string
}

variable "ecs_log_group_name" {
  type = string
}

variable "rds_instance_id" {
  type = string
}

variable "redis_replication_group_id" {
  type = string
}

variable "enable_dashboard" {
  type    = bool
  default = true
}

variable "enable_alarms" {
  type    = bool
  default = true
}

variable "enable_extended_alarms" {
  description = "false en staging (6 alarmas core dentro del Free Tier); true en production (cobertura completa)"
  type        = bool
  default     = false
}

variable "enable_log_metric_filters" {
  description = "Extrae metricas custom de logs ERROR y circuit breaker abierto del outbox"
  type        = bool
  default     = true
}

variable "alert_email" {
  description = "Email opcional para recibir notificaciones SNS (vacio = solo crea el topic sin suscripcion)"
  type        = string
  default     = ""
}

variable "alb_5xx_threshold" {
  type    = number
  default = 5
}

variable "alb_p95_latency_seconds" {
  type    = number
  default = 0.5
}

variable "ecs_cpu_threshold" {
  type    = number
  default = 80
}

variable "ecs_memory_threshold" {
  type    = number
  default = 80
}

variable "rds_cpu_threshold" {
  type    = number
  default = 80
}

variable "rds_connections_threshold" {
  type        = number
  default     = 60
}

variable "rds_low_storage_bytes" {
  description = "Umbral minimo de disco libre en bytes (por defecto 3 GiB)"
  type        = number
  default     = 3221225472
}

variable "redis_cpu_threshold" {
  type    = number
  default = 75
}

variable "sqs_queue_name" {
  type    = string
  default = ""
}

variable "sqs_dlq_name" {
  type    = string
  default = ""
}

variable "sqs_dlq_visible_threshold" {
  type    = number
  default = 1
}

variable "sqs_oldest_message_age_seconds" {
  description = "Edad maxima en segundos antes de alertar estancamiento en la cola principal (solo prod/extendidas)"
  type        = number
  default     = 900
}