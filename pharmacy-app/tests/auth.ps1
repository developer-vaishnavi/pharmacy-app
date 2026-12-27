$ErrorActionPreference = "Stop"
$base = "http://localhost:9090/api/v1"
function Post($path, $body) {
  Invoke-RestMethod "$base$path" -Method Post -ContentType "application/json" -Body ($body | ConvertTo-Json) -WebSession $s
}
$s = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$n = Get-Random -Minimum 10000000 -Maximum 99999999
$user = @{ slug="shop-$n"; type="retail"; name="Test Shop"; address="Noida"; holder_name="Test"
  holder_address="Noida"; email="u$n@example.com"; phone="98$n"; password="test-password-123" }
Post "/auth/signup" $user
Invoke-RestMethod "$base/me" -WebSession $s | Format-List | Out-Host
Post "/auth/logout" @{}
Post "/auth/login" @{ email=$user.email; password=$user.password }
Post "/auth/logout" @{}
Post "/auth/otp/request" @{ phone=$user.phone }
docker compose logs app --tail 3
$code = Read-Host "Enter the OTP shown above"
Post "/auth/otp/verify" @{ phone=$user.phone; code=$code }
Invoke-RestMethod "$base/me" -WebSession $s | Format-List | Out-Host
