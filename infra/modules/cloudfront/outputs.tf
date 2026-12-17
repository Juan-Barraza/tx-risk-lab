output "distribution_id" {
  value = aws_cloudfront_distribution.api_cdn.id
}

output "distribution_arn" {
  value = aws_cloudfront_distribution.api_cdn.arn
}

output "distribution_domain_name" {
  value = aws_cloudfront_distribution.api_cdn.domain_name
}

output "api_url" {
  value = var.enable_custom_domain ? "https://${var.domain_name}" : "https://${aws_cloudfront_distribution.api_cdn.domain_name}"
}