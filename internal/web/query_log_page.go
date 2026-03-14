package web

const queryLogHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ .Title }}</title>
  <link rel="stylesheet" href="/assets/requests-log/requests-log.css">
</head>
<body>
  <header>
    <div class="header-row">
      <div>
        <h1>Caddy OPNsense Blocker</h1>
        <div class="muted">Local-only review and enforcement console</div>
      </div>
      <nav class="nav">
        <a class="nav-link" href="/">Dashboard</a>
        <a class="nav-link active" href="/requests">Requests Log</a>
      </nav>
    </div>
  </header>
  <main>
    <div id="requests-log-app"></div>
  </main>
  <script>
    window.__REQUESTS_LOG_BOOTSTRAP__ = {{ .RequestLogBootstrap }};
  </script>
  <script type="module" src="/assets/requests-log/requests-log.js"></script>
</body>
</html>
`
