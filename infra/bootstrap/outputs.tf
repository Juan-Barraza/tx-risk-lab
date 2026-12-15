output "state_bucket_name" {
  description = "Nombre del bucket S3 para configurar en backend.tf"
  value       = aws_s3_bucket.tf_state.bucket
}

output "state_bucket_arn" {
  value = aws_s3_bucket.tf_state.arn
}