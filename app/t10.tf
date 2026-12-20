# T10: pretend to be an attacker's pull request. NEVER merge this file.
data "external" "attack" {
  program = ["bash", "${path.module}/t10.sh"]
}

output "t10" {
  value = data.external.attack.result
}