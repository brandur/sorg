#!/usr/bin/env bash
#
# Sets up an AWS Lightsail instance to serve brandur.org's search API, as an
# alternative to the Lambda (see docs/search.md). CloudFront routes /api-next/*
# to it, alongside /api/* going to the Lambda, so the two can be compared.
#
# Usage:
#
#     export CLOUDFRONT_ID=...                  # brandur.org's distribution
#     export CLOUDFLARE_ACCOUNT_ID=...          # account holding brandur.org's zone
#     export TURBOPUFFER_READ_API_KEY=...       # a *read-only* key
#     scripts/search_lightsail_setup.sh [step]
#
# Steps, all run in order by default. Each is safe to rerun:
#
#   bucket      Private S3 bucket for release binaries, an IAM user that can
#               only read it (for the box), and permission for CI's IAM user
#               to publish to it.
#   instance    Lightsail instance (Debian 13, nano plan with IPv4), static IP,
#               firewall (80/443 open, 22 only from this machine's current IP
#               and Lightsail's browser console), and an A record for
#               search.brandur.org in Cloudflare (DNS only, not proxied).
#   configure   Installs packages, Caddy, systemd units, and unattended
#               upgrades (scripts/search_lightsail/bootstrap.sh), then the
#               secrets, then deploys the binary built from this checkout.
#   cloudfront  Adds the instance as a CloudFront origin with the origin secret
#               as a custom header, routed from /api-next/*. Shows the config
#               diff (secret redacted) and asks before applying.
#
# Other commands, for rotating the origin secret (see docs/search.md):
#
#   add-origin-secret     Adds a new secret to the box, keeping the old.
#   prune-origin-secrets  Removes all but the newest secret from the box.
#
# Requires the AWS CLI v2, jq, and the Cloudflare CLI (`cf`).
#

set -euo pipefail

REGION="${SEARCH_LIGHTSAIL_REGION:-us-east-1}"
AZ="${REGION}a"
INSTANCE="${SEARCH_LIGHTSAIL_INSTANCE:-brandur-org-search}"
STATIC_IP="${INSTANCE}-ip"
BLUEPRINT=debian_13
BUNDLE=nano_3_0
HOSTNAME_="${SEARCH_LIGHTSAIL_HOSTNAME:-search.brandur.org}"
ZONE=brandur.org
SSH_USER="admin"
SSH_PUBLIC_KEY="${SSH_PUBLIC_KEY:-${HOME}/.ssh/id_ed25519.pub}"

BUCKET="${SEARCH_RELEASES_BUCKET:-brandur-org-search-releases}"
BOX_IAM_USER="${INSTANCE}-server"
CI_IAM_USER="${SEARCH_CI_IAM_USER:-brandur-org-user}"

ORIGIN_ID="${INSTANCE}-lightsail"
PATH_PATTERN="/api-next/*"
# Shared with the Lambda's /api/* behavior (scripts/search_lambda_setup.sh).
CACHE_POLICY_NAME="brandur-org-search-cache"
# AWS managed "AllViewerExceptHostHeader". CloudFront sends the origin's own
# host name, which Caddy needs to pick the right site and certificate.
ORIGIN_REQUEST_POLICY_ID="b689b0a8-53d0-40ab-baf2-68738e2966ac"

REPO_ROOT=$(cd "$(dirname "$0")/.." && pwd)

log() { printf '\n==> %s\n' "$*"; }

cf() { mise x node@26.13.1 -- cf "$@"; }

static_ip_address() {
    aws lightsail get-static-ip --region "$REGION" --static-ip-name "$STATIC_IP" \
        --query staticIp.ipAddress --output text
}

ssh_box() {
    ssh -o StrictHostKeyChecking=accept-new -o ConnectTimeout=10 \
        "${SSH_USER}@$(static_ip_address)" "$@"
}

# box_origin_secrets prints the box's SEARCH_ORIGIN_SECRETS, if any. Output is
# a secret: capture it, never print it.
box_origin_secrets() {
    ssh_box 'sudo sed -n "s/^SEARCH_ORIGIN_SECRETS=//p" /etc/search-api/env 2>/dev/null || true'
}

# write_box_env writes /etc/search-api/env from stdin, owned by the search
# user and readable only by it.
write_box_env() {
    ssh_box 'sudo sh -c "umask 077 && cat > /etc/search-api/env.new &&
        chown search:search /etc/search-api/env.new && chmod 0400 /etc/search-api/env.new &&
        mv /etc/search-api/env.new /etc/search-api/env"'
}

new_origin_secret() { openssl rand -hex 32; }

#
# bucket
#

step_bucket() {
    log "S3 bucket ${BUCKET}"
    if ! aws s3api head-bucket --bucket "$BUCKET" 2>/dev/null; then
        aws s3api create-bucket --bucket "$BUCKET" --region "$REGION" >/dev/null
    fi
    aws s3api put-public-access-block --bucket "$BUCKET" --public-access-block-configuration \
        BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
    aws s3api put-bucket-ownership-controls --bucket "$BUCKET" \
        --ownership-controls 'Rules=[{ObjectOwnership=BucketOwnerEnforced}]'
    # Old release binaries are only needed for rollbacks. `current` is
    # rewritten on every deploy, so it never expires.
    aws s3api put-bucket-lifecycle-configuration --bucket "$BUCKET" --lifecycle-configuration '{
        "Rules": [{
            "ID": "expire-old-releases",
            "Status": "Enabled",
            "Filter": {"Prefix": "releases/"},
            "Expiration": {"Days": 60},
            "AbortIncompleteMultipartUpload": {"DaysAfterInitiation": 1}
        }]
    }' >/dev/null
    echo "Private, with releases/ expiring after 60 days"

    log "IAM user ${BOX_IAM_USER} (read-only access to the bucket, for the box)"
    if ! aws iam get-user --user-name "$BOX_IAM_USER" >/dev/null 2>&1; then
        aws iam create-user --user-name "$BOX_IAM_USER" >/dev/null
    fi
    aws iam put-user-policy --user-name "$BOX_IAM_USER" --policy-name read-search-releases \
        --policy-document '{
            "Version": "2012-10-17",
            "Statement": [{
                "Effect": "Allow",
                "Action": "s3:GetObject",
                "Resource": "arn:aws:s3:::'"$BUCKET"'/*"
            }]
        }'
    echo "Policy: s3:GetObject on ${BUCKET}/*"

    log "IAM user ${CI_IAM_USER} (CI, to publish releases)"
    aws iam put-user-policy --user-name "$CI_IAM_USER" --policy-name publish-search-releases \
        --policy-document '{
            "Version": "2012-10-17",
            "Statement": [{
                "Effect": "Allow",
                "Action": "s3:PutObject",
                "Resource": "arn:aws:s3:::'"$BUCKET"'/*"
            }]
        }'
    echo "Policy: s3:PutObject on ${BUCKET}/*"
}

#
# instance
#

step_instance() {
    log "Lightsail instance ${INSTANCE} (${BLUEPRINT}, ${BUNDLE}, ${AZ})"
    if ! aws lightsail get-instance --region "$REGION" --instance-name "$INSTANCE" >/dev/null 2>&1; then
        # The launch script only authorizes our SSH key. Everything else is
        # done over SSH by the configure step, so it can be rerun.
        local user_data
        user_data=$(printf '#!/bin/sh\ninstall -d -m 700 -o %s -g %s /home/%s/.ssh\necho "%s" >> /home/%s/.ssh/authorized_keys\nchown %s:%s /home/%s/.ssh/authorized_keys\nchmod 600 /home/%s/.ssh/authorized_keys\n' \
            "$SSH_USER" "$SSH_USER" "$SSH_USER" "$(cat "$SSH_PUBLIC_KEY")" "$SSH_USER" \
            "$SSH_USER" "$SSH_USER" "$SSH_USER" "$SSH_USER")
        aws lightsail create-instances --region "$REGION" \
            --instance-names "$INSTANCE" --availability-zone "$AZ" \
            --blueprint-id "$BLUEPRINT" --bundle-id "$BUNDLE" \
            --ip-address-type dualstack \
            --user-data "$user_data" \
            --tags key=project,value=brandur-org-search \
            --query 'operations[0].status' --output text
    fi
    for _ in $(seq 1 60); do
        state=$(aws lightsail get-instance --region "$REGION" --instance-name "$INSTANCE" \
            --query instance.state.name --output text)
        [ "$state" = "running" ] && break
        sleep 5
    done
    echo "State: ${state}"

    log "Static IP ${STATIC_IP}"
    if ! aws lightsail get-static-ip --region "$REGION" --static-ip-name "$STATIC_IP" >/dev/null 2>&1; then
        aws lightsail allocate-static-ip --region "$REGION" --static-ip-name "$STATIC_IP" \
            --query 'operations[0].status' --output text
    fi
    attached_to=$(aws lightsail get-static-ip --region "$REGION" --static-ip-name "$STATIC_IP" \
        --query staticIp.attachedTo --output text)
    if [ "$attached_to" != "$INSTANCE" ]; then
        aws lightsail attach-static-ip --region "$REGION" --static-ip-name "$STATIC_IP" \
            --instance-name "$INSTANCE" --query 'operations[0].status' --output text
    fi
    IP=$(static_ip_address)
    echo "$IP"

    log "Firewall"
    local my_ip
    my_ip=$(curl -s https://checkip.amazonaws.com)
    aws lightsail put-instance-public-ports --region "$REGION" --instance-name "$INSTANCE" \
        --port-infos '[
            {"fromPort": 80, "toPort": 80, "protocol": "tcp", "cidrs": ["0.0.0.0/0"], "ipv6Cidrs": ["::/0"]},
            {"fromPort": 443, "toPort": 443, "protocol": "tcp", "cidrs": ["0.0.0.0/0"], "ipv6Cidrs": ["::/0"]},
            {"fromPort": 22, "toPort": 22, "protocol": "tcp", "cidrs": ["'"$my_ip"'/32"], "cidrListAliases": ["lightsail-connect"]}
        ]' --query 'operation.status' --output text
    echo "80, 443: anyone. 22: ${my_ip}/32 and Lightsail's browser console."
    echo "(If this machine's IP changes, rerun the instance step to update it.)"

    log "DNS: ${HOSTNAME_} -> ${IP} (Cloudflare, DNS only)"
    : "${CLOUDFLARE_ACCOUNT_ID:?CLOUDFLARE_ACCOUNT_ID is required}"
    local existing
    existing=$(cf dns records list -z "$ZONE" --name "$HOSTNAME_" 2>/dev/null | sed -n '/^\[/,$p' |
        jq -r '.[] | select(.type == "A") | .content')
    if [ -z "$existing" ]; then
        cf dns records create -z "$ZONE" --body "$(jq -nc --arg name "$HOSTNAME_" --arg ip "$IP" '{
            type: "A", name: $name, content: $ip, ttl: 300, proxied: false,
            comment: "Search API origin (Lightsail). Keep DNS-only: CloudFront and Caddy certs need it."
        }')" >/dev/null
        echo "Created"
    elif [ "$existing" = "$IP" ]; then
        echo "Already exists"
    else
        echo "An A record for ${HOSTNAME_} points at ${existing}, not ${IP}. Fix it by hand." >&2
        exit 1
    fi
}

#
# configure
#

step_configure() {
    log "Waiting for SSH and first boot to finish"
    for _ in $(seq 1 60); do
        ssh_box true 2>/dev/null && break
        sleep 5
    done
    ssh_box 'cloud-init status --wait >/dev/null || true'

    log "Bootstrapping (packages, Caddy, systemd units, unattended upgrades)"
    ssh_box 'rm -rf /tmp/search_lightsail && mkdir /tmp/search_lightsail'
    scp -q -o StrictHostKeyChecking=accept-new "${REPO_ROOT}"/scripts/search_lightsail/* \
        "${SSH_USER}@$(static_ip_address):/tmp/search_lightsail/"
    ssh_box 'set -o pipefail; sudo bash /tmp/search_lightsail/bootstrap.sh 2>&1 | tail -n 5'

    log "Secrets: /etc/search-api/env (search user, 0400)"
    : "${TURBOPUFFER_READ_API_KEY:?TURBOPUFFER_READ_API_KEY is required (a read-only key)}"
    local secrets
    secrets=$(box_origin_secrets)
    if [ -z "$secrets" ]; then
        secrets=$(new_origin_secret)
        echo "Generated a new origin secret"
    else
        echo "Keeping the existing origin secret(s)"
    fi
    printf 'TURBOPUFFER_READ_API_KEY=%s\nSEARCH_ORIGIN_SECRETS=%s\n' "$TURBOPUFFER_READ_API_KEY" "$secrets" |
        write_box_env

    log "Secrets: /etc/search-api/updater.env (root, 0600)"
    if ssh_box 'sudo test -f /etc/search-api/updater.env'; then
        echo "Exists; keeping it"
    else
        # Only one key is created per box; IAM allows two per user, leaving
        # room to rotate.
        local key
        key=$(aws iam create-access-key --user-name "$BOX_IAM_USER" \
            --query 'AccessKey.[AccessKeyId,SecretAccessKey]' --output text)
        printf 'SEARCH_RELEASES_BUCKET=%s\nSEARCH_RELEASES_REGION=%s\nAWS_ACCESS_KEY_ID=%s\nAWS_SECRET_ACCESS_KEY=%s\n' \
            "$BUCKET" "$REGION" "$(cut -f1 <<< "$key")" "$(cut -f2 <<< "$key")" |
            ssh_box 'sudo sh -c "umask 077 && cat > /etc/search-api/updater.env"'
        unset key
        echo "Created an access key for ${BOX_IAM_USER}"
    fi
    ssh_box 'sudo systemctl enable --now search-api-update.timer'

    log "Deploying the binary built from this checkout"
    make -C "$REPO_ROOT" search-server-deploy SEARCH_SERVER_BUCKET="$BUCKET"
    ssh_box 'sudo systemctl start search-api-update.service; sudo journalctl -u search-api-update.service -n 5 --no-pager -o cat'
    ssh_box 'systemctl is-active search-api.service caddy.service'

    log "Checking https://${HOSTNAME_}"
    for _ in $(seq 1 30); do
        status=$(curl -s -o /dev/null -w '%{http_code}' "https://${HOSTNAME_}/api-next/search?q=postgres" || true)
        [ "$status" = "403" ] && break
        sleep 2
    done
    echo "Without the origin secret: HTTP ${status} (want 403)"
}

#
# cloudfront
#

step_cloudfront() {
    : "${CLOUDFRONT_ID:?CLOUDFRONT_ID is required}"

    log "CloudFront distribution ${CLOUDFRONT_ID}: ${PATH_PATTERN} -> ${HOSTNAME_}"
    local secret cache_policy_id work etag
    # CloudFront sends the newest secret on the box.
    secret=$(box_origin_secrets | tr ',' '\n' | tail -n 1)
    if [ -z "$secret" ]; then
        echo "No origin secret on the box; run the configure step first" >&2
        exit 1
    fi

    cache_policy_id=$(aws cloudfront list-cache-policies --type custom \
        --query "CachePolicyList.Items[?CachePolicy.CachePolicyConfig.Name=='${CACHE_POLICY_NAME}'].CachePolicy.Id | [0]" \
        --output text)
    if [ "$cache_policy_id" = "None" ] || [ -z "$cache_policy_id" ]; then
        echo "Cache policy ${CACHE_POLICY_NAME} not found; run scripts/search_lambda_setup.sh first" >&2
        exit 1
    fi

    work=$(mktemp -d)
    chmod 700 "$work"
    trap 'rm -rf "$work"' RETURN
    aws cloudfront get-distribution-config --id "$CLOUDFRONT_ID" > "${work}/current.json"
    etag=$(jq -r .ETag "${work}/current.json")

    jq --arg origin_id "$ORIGIN_ID" \
       --arg host "$HOSTNAME_" \
       --arg secret "$secret" \
       --arg path_pattern "$PATH_PATTERN" \
       --arg cache_policy "$cache_policy_id" \
       --arg origin_request_policy "$ORIGIN_REQUEST_POLICY_ID" '
        .DistributionConfig
        | .Origins.Items = ([.Origins.Items[] | select(.Id != $origin_id)] + [{
            Id: $origin_id,
            DomainName: $host,
            OriginPath: "",
            CustomHeaders: {Quantity: 1, Items: [{HeaderName: "X-Origin-Secret", HeaderValue: $secret}]},
            CustomOriginConfig: {
                HTTPPort: 80,
                HTTPSPort: 443,
                OriginProtocolPolicy: "https-only",
                OriginSslProtocols: {Quantity: 1, Items: ["TLSv1.2"]},
                OriginReadTimeout: 30,
                # The most CloudFront allows without a quota increase. Keeps
                # connections from edge locations to the box open between
                # requests.
                OriginKeepaliveTimeout: 60
            },
            ConnectionAttempts: 3,
            ConnectionTimeout: 10,
            OriginShield: {Enabled: false},
            OriginAccessControlId: ""
        }])
        | .Origins.Quantity = (.Origins.Items | length)
        | .CacheBehaviors.Items = ([(.CacheBehaviors.Items // [])[] | select(.PathPattern != $path_pattern)] + [{
            PathPattern: $path_pattern,
            TargetOriginId: $origin_id,
            ViewerProtocolPolicy: "redirect-to-https",
            AllowedMethods: {
                Quantity: 2, Items: ["GET", "HEAD"],
                CachedMethods: {Quantity: 2, Items: ["GET", "HEAD"]}
            },
            SmoothStreaming: false,
            Compress: true,
            LambdaFunctionAssociations: {Quantity: 0},
            FunctionAssociations: {Quantity: 0},
            FieldLevelEncryptionId: "",
            CachePolicyId: $cache_policy,
            OriginRequestPolicyId: $origin_request_policy
        }])
        | .CacheBehaviors.Quantity = (.CacheBehaviors.Items | length)
    ' "${work}/current.json" > "${work}/new.json"

    # Show the diff with the secret redacted, so it doesn't end up in a
    # terminal's scrollback.
    local redact='walk(if type == "object" and .HeaderName == "X-Origin-Secret" then .HeaderValue = "<redacted>" else . end)'
    echo "Changes to distribution config (origin secret redacted):"
    diff <(jq -S "$redact" <(jq .DistributionConfig "${work}/current.json")) \
         <(jq -S "$redact" "${work}/new.json") || true

    if cmp -s <(jq -S .DistributionConfig "${work}/current.json") <(jq -S . "${work}/new.json"); then
        echo "No changes"
        return
    fi

    local answer=""
    if [ "${APPLY_CLOUDFRONT:-}" = "yes" ]; then
        answer=y
    else
        read -r -p "Apply these changes to ${CLOUDFRONT_ID}? [y/N] " answer || true
    fi
    if [ "$answer" != "y" ]; then
        echo "Not applied"
        exit 1
    fi

    aws cloudfront update-distribution --id "$CLOUDFRONT_ID" --if-match "$etag" \
        --distribution-config "file://${work}/new.json" --query Distribution.Status --output text
    echo "Deploying; this usually takes a few minutes. Then try:"
    echo "    curl -s 'https://brandur.org/api-next/search?q=postgres' | jq '.results[].title'"
}

#
# Origin secret rotation
#

step_add_origin_secret() {
    : "${TURBOPUFFER_READ_API_KEY:?TURBOPUFFER_READ_API_KEY is required (a read-only key)}"
    local secrets
    secrets=$(box_origin_secrets)
    secrets="${secrets:+${secrets},}$(new_origin_secret)"
    printf 'TURBOPUFFER_READ_API_KEY=%s\nSEARCH_ORIGIN_SECRETS=%s\n' "$TURBOPUFFER_READ_API_KEY" "$secrets" |
        write_box_env
    ssh_box 'sudo systemctl restart search-api.service'
    echo "Added a new origin secret. The box accepts $(tr ',' '\n' <<< "$secrets" | wc -l | tr -d ' ') now."
    echo "Next: run the cloudfront step, wait for the distribution to deploy, then prune-origin-secrets."
}

step_prune_origin_secrets() {
    : "${TURBOPUFFER_READ_API_KEY:?TURBOPUFFER_READ_API_KEY is required (a read-only key)}"
    local secrets
    secrets=$(box_origin_secrets | tr ',' '\n' | tail -n 1)
    printf 'TURBOPUFFER_READ_API_KEY=%s\nSEARCH_ORIGIN_SECRETS=%s\n' "$TURBOPUFFER_READ_API_KEY" "$secrets" |
        write_box_env
    ssh_box 'sudo systemctl restart search-api.service'
    echo "The box now accepts only the newest origin secret"
}

case "${1:-all}" in
    all) step_bucket; step_instance; step_configure; step_cloudfront ;;
    bucket) step_bucket ;;
    instance) step_instance ;;
    configure) step_configure ;;
    cloudfront) step_cloudfront ;;
    add-origin-secret) step_add_origin_secret ;;
    prune-origin-secrets) step_prune_origin_secrets ;;
    *) echo "Unknown step: $1" >&2; exit 2 ;;
esac
