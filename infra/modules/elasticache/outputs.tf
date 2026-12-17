output "replication_group_id" {
  value = aws_elasticache_replication_group.replication_group.id
}

output "redis_host" {
  description = "Endpoint primario de Redis (sin puerto) para REDIS_HOST"
  value       = aws_elasticache_replication_group.replication_group.primary_endpoint_address
}

output "redis_port" {
  value = aws_elasticache_replication_group.replication_group.port
}

output "security_group_id" {
  value = aws_security_group.elasticache_security_group.id
}