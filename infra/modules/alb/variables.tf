variable "name_prefix" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "public_subnet_ids" {
  type = list(string)
}

variable "target_port" {
  description = "Puerto en el que escucha el contenedor Go"
  type        = number
  default     = 8080
}

variable "health_check_path" {
  type    = string
  default = "/health/ready"
}

variable "origin_verify_value" {
  description = "Valor secreto esperado en el header X-Origin-Verify desde CloudFront"
  type        = string
  sensitive   = true
}

variable "alb_certificate_arn" {
  description = "ARN de certificado ACM en la región del ALB (vacío = HTTP interno detrás de CloudFront)"
  type        = string
  default     = ""
}

variable "restrict_to_cloudfront_prefix_list" {
  description = "true = solo permite tráfico TCP desde IPs oficiales de CloudFront"
  type        = bool
  default     = true
}

variable "enable_deletion_protection" {
  description = "false en staging para permitir destroy; true en production"
  type        = bool
  default     = false
}