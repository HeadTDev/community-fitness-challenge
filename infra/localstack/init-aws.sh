#!/bin/bash
set -e

echo "------------------------------------------------------------"
echo "🚀 Initializing LocalStack AWS Resources..."
echo "------------------------------------------------------------"

# --- S3 Buckets ---
echo "📦 Creating S3 buckets..."
awslocal s3api head-bucket --bucket fitchallenge-assets 2>/dev/null \
    || awslocal s3 mb s3://fitchallenge-assets

# CORS Configuration for S3
cat <<EOF > /tmp/cors-config.json
{
  "CORSRules": [
    {
      "AllowedOrigins": ["*"],
      "AllowedMethods": ["GET", "PUT", "POST", "DELETE", "HEAD"],
      "AllowedHeaders": ["*"],
      "ExposeHeaders": ["ETag"]
    }
  ]
}
EOF
awslocal s3api put-bucket-cors --bucket fitchallenge-assets --cors-configuration file:///tmp/cors-config.json

# --- SQS Queues ---
echo "📨 Creating SQS queues..."
awslocal sqs create-queue --queue-name fitchallenge-jobs-dlq
awslocal sqs create-queue --queue-name fitchallenge-jobs --attributes '{
  "RedrivePolicy": "{\"deadLetterTargetArn\":\"arn:aws:sqs:us-east-1:000000000000:fitchallenge-jobs-dlq\",\"maxReceiveCount\":\"5\"}",
  "VisibilityTimeout": "30"
}'

# --- SNS Topics ---
echo "🔔 Creating SNS topics..."
awslocal sns create-topic --name fitchallenge-notifications

# --- SES Identities ---
echo "📧 Verifying SES email identities..."
awslocal ses verify-email-identity --email-address noreply@fitchallenge.local

# --- Secrets Manager ---
echo "🔐 Provisioning secrets..."
# Idempotent: with PERSISTENCE=1 secrets survive restarts and create-secret would fail.
create_secret_if_missing() {
    local name="$1" description="$2" value="$3"
    if awslocal secretsmanager describe-secret --secret-id "$name" >/dev/null 2>&1; then
        echo "Secret $name already exists, skipping"
        return
    fi
    awslocal secretsmanager create-secret --name "$name" --description "$description" --secret-string "$value"
}

create_secret_if_missing fitchallenge/jwt-secret \
    "JWT signing key for the API" \
    "fitchallenge_super_secret_dev_key_2026"

create_secret_if_missing fitchallenge/db-credentials \
    "Database credentials for the API" \
    '{"username":"fc_user","password":"fc_password","dbname":"fitchallenge"}'

echo "------------------------------------------------------------"
echo "✅ AWS Resources Provisioned Successfully!"
echo "------------------------------------------------------------"
awslocal s3 ls
awslocal sqs list-queues
awslocal secretsmanager list-secrets --query 'SecretList[].Name'
