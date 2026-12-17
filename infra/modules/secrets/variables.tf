variable "name_prefix" {
  type = string
}

variable "db_username" {
  type = string
}

variable "db_name" {
  type = string
}

variable "recovery_window_in_days" {
  description = "0 para laboratorios (borrado inmediato en destroy); 7-30 dias en producción real"
  type        = number
  default     = 0
}

variable "app_config" {
  description = "Parámetros no sensibles de la API almacenados en SSM Parameter Store"
  type        = map(string)
  default     = {}
}