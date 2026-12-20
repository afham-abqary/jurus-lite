# T4: what can the VM's key card open? Prints status codes only, never a secret or token.
vault=kv-jurus-4yqepi
client=$(grep -s AZURE_CLIENT_ID /etc/jurus/app.env | cut -d= -f2)
token() {
  curl -s -H Metadata:true "http://169.254.169.254/metadata/identity/oauth2/token?api-version=2018-02-01&resource=$1${client:+&client_id=$client}" | grep -o '"access_token":"[^"]*"' | cut -d'"' -f4
}
kv=$(token https%3A%2F%2Fvault.azure.net)
arm=$(token https%3A%2F%2Fmanagement.azure.com%2F)
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
echo "got a vault pass      (want yes): $([ -n "$kv" ] && echo yes || echo no)"
echo "read tunnel-token     (want 200): $(code -H "Authorization: Bearer $kv" "https://$vault.vault.azure.net/secrets/tunnel-token?api-version=7.4")"
echo "write a secret        (want 403): $(code -X PUT -H "Authorization: Bearer $kv" -H 'Content-Type: application/json' -d '{"value":"x"}' "https://$vault.vault.azure.net/secrets/t4-test?api-version=7.4")"
sub=$(curl -s -H Metadata:true "http://169.254.169.254/metadata/instance/compute/subscriptionId?api-version=2021-02-01&format=text")
echo "read the VM resource  (want 403): $(code -H "Authorization: Bearer $arm" "https://management.azure.com/subscriptions/$sub/resourceGroups/rg-jurus-lite/providers/Microsoft.Compute/virtualMachines/vm-jurus?api-version=2024-07-01")"