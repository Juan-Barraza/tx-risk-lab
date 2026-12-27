variable "name_prefix" {
  type = string
}

variable "enable_cicd" {
  description = "true en el entorno compartido (staging); false en production para no duplicar Jenkins/SonarQube"
  type        = bool
  default     = false
}

variable "vpc_id" {
  type = string
}

variable "private_subnet_ids" {
  type = list(string)
}

variable "instance_type" {
  description = "t3.medium (4 GiB RAM) recomendado si Jenkins y SonarQube corren juntos"
  type        = string
  default     = "t3.medium"
}

variable "ami_architecture" {
  description = "x86_64 para t3/t3a; arm64 para t4g"
  type        = string
  default     = "x86_64"
}

variable "root_volume_size_gb" {
  type    = number
  default = 40
}

variable "jenkins_port" {
  type    = number
  default = 8080
}

variable "sonarqube_port" {
  type    = number
  default = 9000
}

variable "enable_sonarqube" {
  type    = bool
  default = true
}

variable "enable_webhook_proxy" {
  description = "API Gateway HTTP API + Lambda proxy en VPC para webhooks de GitHub por HTTPS"
  type        = bool
  default     = true
}

variable "secret_recovery_window_days" {
  type    = number
  default = 0
}

variable "log_retention_days" {
  type    = number
  default = 7
}

variable "lambda_runtime" {
  type    = string
  default = "python3.12"
}

variable "ecr_repository_arn" {
  description = "ARN del repositorio ECR compartido donde Jenkins hace push"
  type        = string
}

variable "ecs_service_arns" {
  description = "ARNs de los servicios ECS que Jenkins puede actualizar"
  type        = list(string)
}

variable "ecs_pass_role_arns" {
  description = "ARNs de execution_role y task_role que Jenkins puede pasar a ECS"
  type        = list(string)
}

variable "enable_rds_migrations_access" {
  description = "true si Jenkins ejecuta migraciones SQL directamente contra RDS desde la red privada"
  type        = bool
  default     = false
}

variable "rds_security_group_id" {
  type    = string
  default = ""
}

variable "rds_port" {
  type    = number
  default = 5432
}

variable "migration_secret_arns" {
  description = "ARNs opcionales de secretos que Jenkins puede leer si corre migraciones"
  type        = list(string)
  default     = []
}

variable "jenkins_image" {
  description = "Imagen Docker de Jenkins con su tag"
  type        = string
  default     = "jenkins/jenkins:lts-jdk21"
}


variable "ecr_repository_name" {
  description = "Nombre del repositorio ECR compartido (ej. tx-risk-api)"
  type        = string
}

variable "ecs_container_name" {
  description = "Nombre del contenedor dentro de la Task Definition de ECS"
  type        = string
  default     = "api"
}

variable "ecs_staging_cluster_name" {
  type = string
}

variable "ecs_staging_service_name" {
  type = string
}

variable "ecs_staging_task_family" {
  type = string
}

variable "ecs_prod_cluster_name" {
  description = "Nombre del cluster ECS de produccion (vacio hasta desplegar prod)"
  type        = string
  default     = ""
}

variable "ecs_prod_service_name" {
  type    = string
  default = ""
}

variable "ecs_prod_task_family" {
  type    = string
  default = ""
}

variable "aws_region" {
  type = string
  default = "us-east-1"
}