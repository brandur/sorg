#!/usr/bin/env bash
#
# One-time setup for the search API Lambda behind brandur.org's CloudFront
# distribution. After this has run once, CI deploys new code with
# `make search-lambda-deploy`.
#
# What it does:
#
#   1. Creates an IAM role for the function (basic CloudWatch logging only).
#   2. Builds and creates the Lambda function (Go, provided.al2023, arm64).
#   3. Creates a function URL with AWS_IAM auth, so it can't be called
#      directly from the internet, only by CloudFront.
#   4. Creates a CloudFront origin access control (OAC) for Lambda and grants
#      the distribution permission to invoke the function URL.
#   5. Creates a cache policy keyed on the search query string.
#   6. Adds the function URL as an origin on the distribution, routed from
#      /api/*. The new distribution config is shown before it's applied.
#
# Usage:
#
#     export AWS_ACCESS_KEY_ID=... AWS_SECRET_ACCESS_KEY=...
#     export CLOUDFRONT_ID=...                 # brandur.org's distribution
#     export TURBOPUFFER_READ_API_KEY=...      # a *read-only* key
#     scripts/search_lambda_setup.sh
#
# Steps are idempotent-ish: resources that already exist are reused. Requires
# the AWS CLI v2 and jq.
#

set -euo pipefail

: "${CLOUDFRONT_ID:?CLOUDFRONT_ID is required}"
: "${TURBOPUFFER_READ_API_KEY:?TURBOPUFFER_READ_API_KEY is required (a read-only key)}"

REGION="${SEARCH_LAMBDA_REGION:-us-east-1}"
FUNCTION="${SEARCH_LAMBDA_FUNCTION:-brandur-org-search}"
ROLE="${FUNCTION}-lambda"
OAC_NAME="${FUNCTION}-oac"
CACHE_POLICY_NAME="${FUNCTION}-cache"
ORIGIN_ID="${FUNCTION}-lambda"

# Caps how many concurrent searches can run, which bounds the cost of anyone
# hammering the API (embedding and reranking are billed per query).
RESERVED_CONCURRENCY="${SEARCH_LAMBDA_CONCURRENCY:-10}"

# AWS managed origin request policy "AllViewerExceptHostHeader". Function URLs
# reject requests whose Host header isn't their own.
ORIGIN_REQUEST_POLICY_ID="b689b0a8-53d0-40ab-baf2-68738e2966ac"

ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text)
DISTRIBUTION_ARN="arn:aws:cloudfront::${ACCOUNT_ID}:distribution/${CLOUDFRONT_ID}"

log() { printf '\n==> %s\n' "$*"; }

#
# 1. IAM role
#

log "IAM role ${ROLE}"
if ! ROLE_ARN=$(aws iam get-role --role-name "$ROLE" --query Role.Arn --output text 2>/dev/null); then
    ROLE_ARN=$(aws iam create-role --role-name "$ROLE" \
        --assume-role-policy-document '{
            "Version": "2012-10-17",
            "Statement": [{"Effect": "Allow", "Principal": {"Service": "lambda.amazonaws.com"}, "Action": "sts:AssumeRole"}]
        }' \
        --query Role.Arn --output text)
    aws iam attach-role-policy --role-name "$ROLE" \
        --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole
    echo "Created ${ROLE_ARN}; waiting for IAM propagation"
    sleep 10
fi

#
# 2. Lambda function
#

log "Lambda function ${FUNCTION}"
make search-lambda-build
ZIP=tmp/search-lambda/search-lambda.zip

if aws lambda get-function --region "$REGION" --function-name "$FUNCTION" >/dev/null 2>&1; then
    echo "Exists; updating code and configuration"
    aws lambda update-function-code --region "$REGION" --function-name "$FUNCTION" \
        --zip-file "fileb://${ZIP}" --output text --query LastUpdateStatus
    aws lambda wait function-updated-v2 --region "$REGION" --function-name "$FUNCTION"
    aws lambda update-function-configuration --region "$REGION" --function-name "$FUNCTION" \
        --environment "Variables={TURBOPUFFER_READ_API_KEY=${TURBOPUFFER_READ_API_KEY}}" \
        --output text --query LastUpdateStatus
    aws lambda wait function-updated-v2 --region "$REGION" --function-name "$FUNCTION"
else
    aws lambda create-function --region "$REGION" --function-name "$FUNCTION" \
        --runtime provided.al2023 --architectures arm64 --handler bootstrap \
        --role "$ROLE_ARN" --zip-file "fileb://${ZIP}" \
        --memory-size 256 --timeout 15 \
        --environment "Variables={TURBOPUFFER_READ_API_KEY=${TURBOPUFFER_READ_API_KEY}}" \
        --output text --query FunctionArn
    aws lambda wait function-active-v2 --region "$REGION" --function-name "$FUNCTION"
fi

aws lambda put-function-concurrency --region "$REGION" --function-name "$FUNCTION" \
    --reserved-concurrent-executions "$RESERVED_CONCURRENCY" >/dev/null

#
# 3. Function URL
#

log "Function URL"
if ! FUNCTION_URL=$(aws lambda get-function-url-config --region "$REGION" --function-name "$FUNCTION" \
    --query FunctionUrl --output text 2>/dev/null); then
    FUNCTION_URL=$(aws lambda create-function-url-config --region "$REGION" --function-name "$FUNCTION" \
        --auth-type AWS_IAM --query FunctionUrl --output text)
fi
FUNCTION_HOST=$(echo "$FUNCTION_URL" | sed -E 's|https://([^/]+)/?|\1|')
echo "$FUNCTION_URL"

#
# 4. Origin access control + invoke permission
#

log "Origin access control ${OAC_NAME}"
OAC_ID=$(aws cloudfront list-origin-access-controls \
    --query "OriginAccessControlList.Items[?Name=='${OAC_NAME}'].Id | [0]" --output text)
if [ "$OAC_ID" = "None" ] || [ -z "$OAC_ID" ]; then
    OAC_ID=$(aws cloudfront create-origin-access-control --origin-access-control-config \
        "Name=${OAC_NAME},SigningProtocol=sigv4,SigningBehavior=always,OriginAccessControlOriginType=lambda" \
        --query OriginAccessControl.Id --output text)
fi
echo "$OAC_ID"

# Function URLs called through CloudFront OAC need both permissions. Statement
# IDs include the distribution so that running this for a second distribution
# (e.g. dev) grants it access too.
for action in lambda:InvokeFunctionUrl lambda:InvokeFunction; do
    statement_id="cloudfront-${CLOUDFRONT_ID}-$(echo "$action" | cut -d: -f2)"
    extra=()
    if [ "$action" = "lambda:InvokeFunctionUrl" ]; then
        extra=(--function-url-auth-type AWS_IAM)
    fi
    aws lambda add-permission --region "$REGION" --function-name "$FUNCTION" \
        --statement-id "$statement_id" --action "$action" \
        --principal cloudfront.amazonaws.com --source-arn "$DISTRIBUTION_ARN" \
        "${extra[@]}" >/dev/null 2>&1 || echo "Permission ${statement_id} already exists"
done

#
# 5. Cache policy
#

log "Cache policy ${CACHE_POLICY_NAME}"
CACHE_POLICY_ID=$(aws cloudfront list-cache-policies --type custom \
    --query "CachePolicyList.Items[?CachePolicy.CachePolicyConfig.Name=='${CACHE_POLICY_NAME}'].CachePolicy.Id | [0]" \
    --output text)
if [ "$CACHE_POLICY_ID" = "None" ] || [ -z "$CACHE_POLICY_ID" ]; then
    CACHE_POLICY_ID=$(aws cloudfront create-cache-policy --cache-policy-config '{
        "Name": "'"$CACHE_POLICY_NAME"'",
        "Comment": "Search API: cache by query string, honoring origin Cache-Control",
        "DefaultTTL": 0,
        "MinTTL": 0,
        "MaxTTL": 3600,
        "ParametersInCacheKeyAndForwardedToOrigin": {
            "EnableAcceptEncodingGzip": true,
            "EnableAcceptEncodingBrotli": true,
            "HeadersConfig": {"HeaderBehavior": "none"},
            "CookiesConfig": {"CookieBehavior": "none"},
            "QueryStringsConfig": {
                "QueryStringBehavior": "whitelist",
                "QueryStrings": {"Quantity": 3, "Items": ["q", "types", "mode"]}
            }
        }
    }' --query CachePolicy.Id --output text)
fi
echo "$CACHE_POLICY_ID"

#
# 6. Distribution origin + behavior
#

log "CloudFront distribution ${CLOUDFRONT_ID}"
WORK=$(mktemp -d)
aws cloudfront get-distribution-config --id "$CLOUDFRONT_ID" > "${WORK}/current.json"
ETAG=$(jq -r .ETag "${WORK}/current.json")

jq --arg origin_id "$ORIGIN_ID" \
   --arg host "$FUNCTION_HOST" \
   --arg oac "$OAC_ID" \
   --arg cache_policy "$CACHE_POLICY_ID" \
   --arg origin_request_policy "$ORIGIN_REQUEST_POLICY_ID" '
    .DistributionConfig
    | .Origins.Items = ([.Origins.Items[] | select(.Id != $origin_id)] + [{
        Id: $origin_id,
        DomainName: $host,
        OriginPath: "",
        CustomHeaders: {Quantity: 0},
        CustomOriginConfig: {
            HTTPPort: 80,
            HTTPSPort: 443,
            OriginProtocolPolicy: "https-only",
            OriginSslProtocols: {Quantity: 1, Items: ["TLSv1.2"]},
            OriginReadTimeout: 30,
            OriginKeepaliveTimeout: 5
        },
        ConnectionAttempts: 3,
        ConnectionTimeout: 10,
        OriginShield: {Enabled: false},
        OriginAccessControlId: $oac
    }])
    | .Origins.Quantity = (.Origins.Items | length)
    | .CacheBehaviors.Items = ([(.CacheBehaviors.Items // [])[] | select(.PathPattern != "/api/*")] + [{
        PathPattern: "/api/*",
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
' "${WORK}/current.json" > "${WORK}/new.json"

echo "Changes to distribution config:"
diff <(jq -S .DistributionConfig "${WORK}/current.json") <(jq -S . "${WORK}/new.json") || true

read -r -p "Apply these changes to ${CLOUDFRONT_ID}? [y/N] " answer
if [ "$answer" != "y" ]; then
    echo "Not applied. New config is at ${WORK}/new.json"
    exit 1
fi

aws cloudfront update-distribution --id "$CLOUDFRONT_ID" --if-match "$ETAG" \
    --distribution-config "file://${WORK}/new.json" --query Distribution.Status --output text

log "Done"
cat <<EOF

The distribution is deploying (usually a few minutes). Then try:

    curl -s 'https://brandur.org/api/search?q=postgres' | jq '.results[].title'

CI deploys code changes to the function on every production deploy. Its AWS
credentials need lambda:UpdateFunctionCode, lambda:GetFunction, and
lambda:GetFunctionConfiguration on the function.
EOF
