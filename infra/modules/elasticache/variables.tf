variable "name_prefix" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "private_subnet_ids" {
  type = list(string)
}

variable "engine_version" {
  type    = string
  default = "7.1"
}

variable "node_type" {
  type    = string
  default = "cache.t4g.micro"
}

variable "num_cache_clusters" {
  description = "1 para lab económico; 2 para Multi-AZ con failover automático"
  type        = number
  default     = 1
}

variable "transit_encryption_enabled" {
  type    = bool
  default = false
}

variable "auth_token" {
  type      = string
  default   = null
  sensitive = true
}