variable "name_prefix" {
  type = string
}

variable "alb_dns_name" {
  type = string
}

variable "origin_verify_value" {
  type      = string
  sensitive = true
}

variable "origin_protocol_policy" {
  description = "http-only si ALB no tiene ACM; https-only si ALB usa certificado"
  type        = string
  default     = "http-only"
}

variable "price_class" {
  type    = string
  default = "PriceClass_100"
}

variable "enable_custom_domain" {
  description = "false en staging (usa *.cloudfront.net); true en prod cuando exista dominio en Route 53"
  type        = bool
  default     = false
}

variable "domain_name" {
  type    = string
  default = ""
}

variable "route53_zone_name" {
  description = "Nombre de la zona hospedada en Route 53 (ej. tudominio.com)"
  type        = string
  default     = ""
}