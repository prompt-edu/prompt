#!/bin/sh
set -e

# Use envsubst to replace the placeholders with environment variables.
envsubst < /usr/share/nginx/html/env.template.js > /usr/share/nginx/html/env.js

# The app's own origin is not enough: the API, Keycloak, the phase services and
# the S3 gateway may each live on another one. Those are exactly the *_HOST
# values that go into env.js, plus the endpoint presigned URLs point at.
origins=$(env | sed -nE 's#^([A-Z_]+_HOST|S3_PUBLIC_ENDPOINT)=(https?://[A-Za-z0-9.:-]+).*#\2#p' | sort -u | tr '\n' ' ')

# Included by spa.conf for the entry document. 'unsafe-inline' styles are needed
# by Radix and the chart library, which position elements through style attributes.
cat > /etc/nginx/csp.conf <<EOF
add_header Content-Security-Policy "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://avatars.githubusercontent.com ${origins}; font-src 'self' data:; connect-src 'self' https://api.github.com ${origins}; frame-src 'self' blob:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'" always;
EOF

# Execute the original CMD to start Nginx.
exec nginx -g "daemon off;"
