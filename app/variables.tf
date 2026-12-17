# Inputs: none of these are secrets
variable "alert_email" {
  description = "Where the error alert is sent. Passed as TF_VAR_alert_email, never written in a file."
  type        = string
  sensitive   = true
}