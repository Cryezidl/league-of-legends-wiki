param(
    [string]$BaseUrl = 'http://127.0.0.1:8080'
)

$ErrorActionPreference = 'Stop'
$BaseUrl = $BaseUrl.TrimEnd('/')

function Read-DemoPassword([string]$VariableName, [string]$Username) {
    $value = [Environment]::GetEnvironmentVariable($VariableName)
    if ($value) { return $value }
    $secret = Read-Host "Пароль пользователя $Username" -AsSecureString
    return [System.Net.NetworkCredential]::new('', $secret).Password
}

function Invoke-DemoApi {
    param([string]$Method = 'Get', [string]$Path, $Session, [hashtable]$Body)
    $request = @{ Uri = "$BaseUrl$Path"; Method = $Method; TimeoutSec = 20 }
    if ($null -ne $Session) { $request.WebSession = $Session }
    if ($PSBoundParameters.ContainsKey('Body')) {
        $request.ContentType = 'application/json; charset=utf-8'
        $request.Body = [Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 8 -Compress))
    }
    Invoke-RestMethod @request
}

function Assert-DemoStatus {
    param([int]$Status, [string]$Method = 'Get', [string]$Path, $Session, [hashtable]$Body)
    $request = @{ Method = $Method; Path = $Path; Session = $Session }
    if ($PSBoundParameters.ContainsKey('Body')) { $request.Body = $Body }
    try {
        $null = Invoke-DemoApi @request
    } catch {
        if ($_.Exception.Response -and [int]$_.Exception.Response.StatusCode -eq $Status) { return }
        throw
    }
    throw "$Method $Path succeeded unexpectedly (expected HTTP $Status)"
}

function Start-DemoSession([string]$Username, [string]$PasswordVariable) {
    $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $identity = Invoke-DemoApi -Method Post -Path '/api/auth/login' -Session $session -Body @{
        username = $Username
        password = Read-DemoPassword $PasswordVariable $Username
    }
    if ($identity.role -ne $Username) { throw "Unexpected role for $Username" }
    return $session
}

$editor = Start-DemoSession 'editor' 'WIKI_EDITOR_PASSWORD'
$moderator = $null
try {
    $moderator = Start-DemoSession 'moderator' 'WIKI_MODERATOR_PASSWORD'
    $character = Invoke-DemoApi -Path '/api/editorial/references/lux' -Session $editor
    $location = Invoke-DemoApi -Path '/api/editorial/references/great-city-of-demacia' -Session $editor
    $video = Invoke-DemoApi -Method Post -Path '/api/editorial/media/youtube' -Session $editor -Body @{
        url = 'https://youtu.be/aR-KAldshAE'; title = 'Warriors'
    }

    $slug = 'demo-review-' + [Guid]::NewGuid().ToString('N').Substring(0, 10)
    $content = @{
        kind = 'event'; slug = $slug; title = "Учебное событие ($slug)"
        body = 'Черновик для демонстрации модерации.'
        links = @(
            @{ target_id = $character.id; kind = 'event_participation' },
            @{ target_id = $location.id; kind = 'event_location' }
        )
        event = @{ time_label = 'Учебный пример'; order = 30 }
        media = @(@{ media_id = $video.id; caption = 'Warriors'; position = 0 })
    }
    $draft = Invoke-DemoApi -Method Post -Path '/api/editorial/articles' -Session $editor -Body $content
    $managed = "/api/editorial/articles/$($draft.id)"
    $public = "/api/articles/$slug"
    Assert-DemoStatus -Status 404 -Path $public
    Assert-DemoStatus -Status 403 -Method Post -Path "$managed/publish" -Session $editor -Body @{ revision = $draft.revision }
    Write-Host "Создан черновик $($draft.id). Проверены ограничения для читателя и редактора."

    $null = Invoke-DemoApi -Method Post -Path "$managed/submit" -Session $editor -Body @{ revision = $draft.revision }
    $review = Invoke-DemoApi -Path $managed -Session $moderator
    $attachment = Invoke-DemoApi -Path "$managed/media/$($video.id)" -Session $moderator
    if ($attachment.youtube_video_id -ne 'aR-KAldshAE') { throw 'Moderator could not verify the attachment' }
    $note = 'Уточни, что это учебная запись.'
    $null = Invoke-DemoApi -Method Post -Path "$managed/return" -Session $moderator -Body @{ revision = $review.revision; note = $note }
    $returned = Invoke-DemoApi -Path $managed -Session $editor
    if ($returned.review_note -ne $note) { throw 'Review note did not reach the editor' }
    Write-Host 'Модератор открыл вложение и вернул черновик с замечанием.'

    $content.revision = $returned.revision
    $content.body = 'Учебная статья для демонстрации редакторского цикла.'
    $updated = Invoke-DemoApi -Method Put -Path $managed -Session $editor -Body $content
    $null = Invoke-DemoApi -Method Post -Path "$managed/submit" -Session $editor -Body @{ revision = $updated.revision }
    Assert-DemoStatus -Status 409 -Method Post -Path "$managed/publish" -Session $moderator -Body @{ revision = $review.revision }
    $current = Invoke-DemoApi -Path $managed -Session $moderator
    $null = Invoke-DemoApi -Method Post -Path "$managed/publish" -Session $moderator -Body @{ revision = $current.revision }

    $published = Invoke-DemoApi -Path $public
    $offset = 0
    do {
        $entries = Invoke-DemoApi -Path "/api/timeline?region=demacia&character=lux&limit=100&offset=$offset"
        $found = $entries.items.article.slug -contains $slug
        $offset += 100
    } while (-not $found -and $entries.items.Count -eq 100)
    if ($published.body -ne $content.body -or $published.media.youtube_video_id -notcontains 'aR-KAldshAE' -or -not $found) {
        throw 'Published article, video or timeline entry is missing'
    }
    Write-Host "Статья опубликована и доступна в таймлайне. $BaseUrl/articles/$slug"
} finally {
    foreach ($session in @($editor, $moderator)) {
        if ($null -ne $session) {
            try { $null = Invoke-DemoApi -Method Post -Path '/api/auth/logout' -Session $session }
            catch { Write-Warning 'Could not close a demo session.' }
        }
    }
}
