variable "aws_region" {
  description = "Región de AWS donde vivirá el estado remoto"
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Prefijo del proyecto"
  type        = string
  default     = "tx-risk-lab"
}

variable "bucket_name" {
  description = "Nombre globalmente único para el bucket S3 de Terraform state"
  type        = string
}