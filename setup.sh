#!/bin/sh

echo "Setting up Sage..."

# Generate a random JWT secret if not already set
if [ ! -f .env ]; then
    JWT_SECRET=$(cat /dev/urandom | tr -dc 'a-zA-Z0-9' | fold -w 64 | head -n 1)
    echo "JWT_SECRET=$JWT_SECRET" > .env
    echo "Generated JWT secret."
fi

# Start the stack
docker-compose --env-file .env up -d

echo ""
echo "========================================"
echo "  Sage is running!"
echo "  Open http://localhost in your browser"
echo "  Default login: admin / admin"
echo "  Please change your password after login"
echo "========================================"