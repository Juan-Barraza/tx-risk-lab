variable "name_prefix" {
  type = string
}

variable "enable_sqs" {
  description = "Habilita o deshabilita la creacion de la cola SQS y su DLQ"
  type        = bool
  default     = true
}

variable "fifo_queue" {
  description = "false = Standard (maximo throughput para k6); true = FIFO (orden por TenantID + deduplicacion por EventID)"
  type        = bool
  default     = false
}

variable "fifo_high_throughput" {
  description = "Solo aplica cuando fifo_queue = true (habilita perMessageGroupId para superar 300 TPS)"
  type        = bool
  default     = true
}

variable "visibility_timeout_seconds" {
  type    = number
  default = 60
}

variable "message_retention_seconds" {
  description = "Retencion de la cola principal en segundos (345600 = 4 dias, max 1209600 = 14 dias)"
  type        = number
  default     = 345600
}

variable "dlq_message_retention_seconds" {
  description = "Retencion de la DLQ en segundos (1209600 = 14 dias)"
  type        = number
  default     = 1209600
}

variable "max_receive_count" {
  description = "Reintentos de un futuro consumidor antes de mover el mensaje a la DLQ"
  type        = number
  default     = 5
}