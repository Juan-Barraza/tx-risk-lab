output "db_instance_id" {
  value = aws_db_instance.db_instance.id
}

output "db_address" {
  description = "Hostname de RDS (sin puerto) para DB_HOST"
  value       = aws_db_instance.db_instance.address
}

output "db_port" {
  value = aws_db_instance.db_instance.port
}

output "db_name" {
  value = aws_db_instance.db_instance.db_name
}

output "security_group_id" {
  value = aws_security_group.db_security_group.id
}