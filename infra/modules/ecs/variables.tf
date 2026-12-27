variable "name_prefix" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "private_subnet_ids" {
  type = list(string)
}

variable "alb_security_group_id" {
  type = string
}

variable "alb_arn_suffix" {
  type = string
}

variable "target_group_arn" {
  type = string
}

variable "target_group_arn_suffix" {
  type = string
}

variable "rds_security_group_id" {
  type = string
}

variable "rds_host" {
  type = string
}

variable "rds_port" {
  type    = number
  default = 5432
}

variable "redis_security_group_id" {
  type = string
}

variable "redis_host" {
  type = string
}

variable "redis_port" {
  type    = number
  default = 6379
}

variable "enable_redis_tls" {
  type    = bool
  default = false
}

variable "db_credentials_secret_arn" {
  type = string
}

variable "redis_auth_secret_arn" {
  type = string
}

variable "ssm_parameter_arns" {
  description = "Mapa clave => ARN de parámetros SSM no sensibles inyectados como env vars en mayúsculas"
  type        = map(string)
  default     = {}
}

variable "ecr_repository_url" {
  type = string
}

variable "image_tag" {
  type    = string
  default = "latest"
}

variable "container_name" {
  type    = string
  default = "tx-risk-api"
}

variable "container_port" {
  type    = number
  default = 8080
}

variable "task_cpu" {
  type    = number
  default = 256
}

variable "task_memory" {
  type    = number
  default = 512
}

variable "desired_count" {
  type    = number
  default = 1
}

variable "min_capacity" {
  type    = number
  default = 1
}

variable "max_capacity" {
  type    = number
  default = 4
}

variable "cpu_scaling_target" {
  type    = number
  default = 70
}

variable "enable_request_count_scaling" {
  type    = bool
  default = true
}

variable "requests_per_target" {
  type    = number
  default = 250
}

variable "enable_container_insights" {
  description = "false en staging (ahorra métricas custom); true en production"
  type        = bool
  default     = false
}

variable "enable_execute_command" {
  description = "Habilita ECS Exec vía SSM Session Manager directo al contenedor"
  type        = bool
  default     = true
}

variable "log_retention_days" {
  type    = number
  default = 7
}

variable "extra_environment" {
  description = "Variables de entorno adicionales no sensibles para ajustar nombres exactos de config.go"
  type        = map(string)
  default     = {}
}

variable "app_env" {
  description = "Entorno de aplicacion para APP_ENV (staging, prod)"
  type        = string
}

variable "outbox_webhook_url" {
  description = "URL de destino del outbox worker (permite cadena vacia)"
  type        = string
  default     = ""
}

variable "outbox_publisher" {
  description = "Selector del publisher: sqs, webhook, log o vacio (autodetecta)"
  type        = string
  default     = ""
}

variable "outbox_sqs_queue_url" {
  type    = string
  default = ""
}

variable "outbox_sqs_queue_arn" {
  description = "ARN de la cola SQS para otorgar permiso sqs:SendMessage al task role"
  type        = string
  default     = ""
}

variable "enable_outbox_sqs" {
  description = "Habilita el permiso IAM sqs:SendMessage en el Task Role de ECS"
  type        = bool
  default     = false
}