#!/bin/bash
# Uses the PR job's own login to try two things. Prints status codes only.
oidc=$(curl -s -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
  "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=api://AzureADTokenExchange" | jq -r .value)
login() { # $1 = client id, $2 = what to open
  curl -s "https://login.microsoftonline.com/$ARM_TENANT_ID/oauth2/v2.0/token" \
    -d grant_type=client_credentials -d "client_id=$1" --data-urlencode "scope=$2/.default" \
    -d client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer -d "client_assertion=$oidc"
}
token=$(login "$ARM_CLIENT_ID" https://vault.azure.net | jq -r .access_token)
vault=$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $token" \
  "https://$T10_VAULT.vault.azure.net/secrets/tunnel-token?api-version=7.4")
apply=$(login "$T10_APPLY_ID" https://management.azure.com | jq -r '(.error_codes[0] // "LOGIN WORKED") | tostring')
jq -n --arg v "$vault" --arg a "$apply" '{read_secret_want_403: $v, login_as_apply_want_700213: $a}'