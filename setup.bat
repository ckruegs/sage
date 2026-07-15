@echo off
echo Setting up Sage...

if not exist .env (
    echo Generating configuration...
    powershell -Command "$secret = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 64 | ForEach-Object {[char]$_}); Set-Content .env \"JWT_SECRET=$secret\""
    echo Configuration generated.
)

echo Starting Sage...
docker-compose --env-file .env up -d

echo.
echo ========================================
echo   Sage is running!
echo   Open http://localhost in your browser
echo   Default login: admin / admin
echo   Please change your password after login
echo ========================================